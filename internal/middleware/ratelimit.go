package middleware

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"keuangan/web"
)

// Batas rate limit & request (docs/architecture.md bagian 7a).
const (
	MaksBody = 1 << 20 // 1 MB; semua form kecil
	// Upload import F15: file maks 5 MB (dicek handler) + kelonggaran 64 KB untuk header multipart.
	MaksBodyImport = 5<<20 + 64<<10
	// Upload restore F25: file maks 20 MB (dicek handler) + kelonggaran yang sama.
	MaksBodyBackup = 20<<20 + 64<<10
	maksEntri      = 10_000
	idleEntri      = 15 * time.Minute
	jedaLog        = time.Minute
)

// limiter: token bucket per key. Token pakai float64 (bukan uang) supaya isi ulang bisa pecahan per detik.
type limiter struct {
	rate  float64 // token per detik
	burst float64
	entri map[string]*bucket
}

type bucket struct {
	token    float64
	terakhir time.Time
}

func newLimiter(rate float64, burst int) limiter {
	return limiter{rate: rate, burst: float64(burst), entri: map[string]*bucket{}}
}

// ambil memakai satu token; hasil > 0 = ditolak, berapa lama sampai token berikutnya tersedia.
func (l *limiter) ambil(key string, now time.Time) time.Duration {
	b := l.entri[key]
	if b == nil {
		if len(l.entri) >= maksEntri {
			l.buangTertua()
		}
		b = &bucket{token: l.burst, terakhir: now}
		l.entri[key] = b
	}
	b.token = min(l.burst, b.token+now.Sub(b.terakhir).Seconds()*l.rate)
	b.terakhir = now
	if b.token >= 1 {
		b.token--
		return 0
	}
	return time.Duration((1 - b.token) / l.rate * float64(time.Second))
}

func (l *limiter) buangTertua() {
	var tertua string
	var waktu time.Time
	for k, b := range l.entri {
		if tertua == "" || b.terakhir.Before(waktu) {
			tertua, waktu = k, b.terakhir
		}
	}
	delete(l.entri, tertua)
}

func (l *limiter) buangIdle(now time.Time) int {
	n := 0
	for k, b := range l.entri {
		if now.Sub(b.terakhir) > idleEntri {
			delete(l.entri, k)
			n++
		}
	}
	return n
}

// RateLimit: limit per IP untuk semua route (kecuali /static/*, /healthz) dan limit lebih ketat untuk POST /login dan /profil/*.
type RateLimit struct {
	render  *web.Renderer
	trusted []netip.Prefix
	now     func() time.Time

	mu          sync.Mutex
	umum        limiter
	login       limiter
	terakhirLog map[string]time.Time
}

// NewRateLimit: trusted = TRUSTED_PROXIES (kosong = X-Forwarded-For diabaikan); now bisa diganti di test.
func NewRateLimit(render *web.Renderer, trusted []netip.Prefix, now func() time.Time) *RateLimit {
	return &RateLimit{
		render:      render,
		trusted:     trusted,
		now:         now,
		umum:        newLimiter(10, 40),
		login:       newLimiter(5.0/60, 5),
		terakhirLog: map[string]time.Time{},
	}
}

type ctxIPKey struct{}

// IPKlien: key IP klien hasil RateLimit (IPv6 per prefix /64), dipakai lockout login.
func IPKlien(ctx context.Context) string {
	ip, _ := ctx.Value(ctxIPKey{}).(string)
	return ip
}

func (rl *RateLimit) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if p == "/healthz" || strings.HasPrefix(p, "/static/") {
			next.ServeHTTP(w, r)
			return
		}
		ip := rl.ipKlien(r)
		if tunggu, lingkup, catat := rl.cek(ip, r); tunggu > 0 {
			rl.tolak(w, r, ip, lingkup, catat, tunggu)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxIPKey{}, ip)))
	})
}

// rutePassword: route yang memverifikasi/mengganti password, berbagi limiter ketat "login" (F28).
func rutePassword(path string) bool {
	return path == "/login" || path == "/profil/username" || path == "/profil/password"
}

// cek: lingkup = "umum" atau "login"; catat = boleh log (maksimal 1 log per IP per jedaLog).
func (rl *RateLimit) cek(ip string, r *http.Request) (time.Duration, string, bool) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := rl.now()
	tunggu, lingkup := rl.umum.ambil(ip, now), "umum"
	if tunggu == 0 && r.Method == http.MethodPost && rutePassword(r.URL.Path) {
		tunggu, lingkup = rl.login.ambil(ip, now), "login"
	}
	if tunggu == 0 {
		return 0, "", false
	}
	catat := now.Sub(rl.terakhirLog[ip]) >= jedaLog
	if catat {
		rl.terakhirLog[ip] = now
	}
	return tunggu, lingkup, catat
}

func (rl *RateLimit) tolak(w http.ResponseWriter, r *http.Request, ip, lingkup string, catat bool, tunggu time.Duration) {
	detik := int(math.Ceil(tunggu.Seconds()))
	if catat {
		slog.WarnContext(r.Context(), "rate limit", "ip", ip, "method", r.Method, "path", r.URL.Path, "lingkup", lingkup)
	}
	TulisTerlaluBanyak(w, r, rl.render, detik, fmt.Sprintf("Terlalu banyak request. Coba lagi dalam %d detik.", detik))
}

// TulisTerlaluBanyak: respons 429 + Retry-After; htmx dapat fragment error.html, selain itu teks biasa.
func TulisTerlaluBanyak(w http.ResponseWriter, r *http.Request, render *web.Renderer, detik int, pesan string) {
	w.Header().Set("Retry-After", strconv.Itoa(detik))
	if r.Header.Get("HX-Request") != "true" {
		http.Error(w, pesan, http.StatusTooManyRequests)
		return
	}
	if err := render.Partial(w, http.StatusTooManyRequests, "error.html", pesan); err != nil {
		slog.ErrorContext(r.Context(), "render 429", "err", err)
	}
}

// Cleanup membuang entri limiter yang idle > 15 menit dan catatan log yang sudah lewat jedaLog.
func (rl *RateLimit) Cleanup() int {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := rl.now()
	n := rl.umum.buangIdle(now) + rl.login.buangIdle(now)
	for ip, t := range rl.terakhirLog {
		if now.Sub(t) >= jedaLog {
			delete(rl.terakhirLog, ip)
		}
	}
	return n
}

// ipKlien: r.RemoteAddr; X-Forwarded-For hanya dipercaya kalau RemoteAddr proxy tepercaya
// (ambil IP paling kanan yang bukan proxy tepercaya). IPv6 di-key per prefix /64.
func (rl *RateLimit) ipKlien(r *http.Request) string {
	ap, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	ip := ap.Addr().Unmap().WithZone("")
	if rl.tepercaya(ip) {
		hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
		for i := len(hops) - 1; i >= 0; i-- {
			h, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
			if err != nil {
				break
			}
			ip = h.Unmap().WithZone("")
			if !rl.tepercaya(ip) {
				break
			}
		}
	}
	if ip.Is6() {
		return netip.PrefixFrom(ip, 64).Masked().String()
	}
	return ip.String()
}

func (rl *RateLimit) tepercaya(ip netip.Addr) bool {
	for _, p := range rl.trusted {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// BatasBody membatasi body request MaksBody (upload import/restore: MaksBodyImport/MaksBodyBackup); lebih -> 413. Form di-parse
// di sini supaya kelebihan terdeteksi sebelum handler (r.FormValue di handler mengabaikan error parse);
// body multipart tidak ikut di-parse ParseForm, jadi upload tetap dibaca handler.
func BatasBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		batas := int64(MaksBody)
		if r.Method == http.MethodPost {
			switch r.URL.Path {
			case "/transaksi/import":
				batas = MaksBodyImport
			case "/backup/restore":
				batas = MaksBodyBackup
			}
		}
		if r.ContentLength > batas {
			http.Error(w, "Request terlalu besar", http.StatusRequestEntityTooLarge)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, batas)
		var mbe *http.MaxBytesError
		if err := r.ParseForm(); errors.As(err, &mbe) {
			http.Error(w, "Request terlalu besar", http.StatusRequestEntityTooLarge)
			return
		}
		next.ServeHTTP(w, r)
	})
}
