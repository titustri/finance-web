package middleware

import (
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"

	"keuangan/web"
)

type jam struct{ t time.Time }

func (j *jam) now() time.Time       { return j.t }
func (j *jam) maju(d time.Duration) { j.t = j.t.Add(d) }

// rlTes: RateLimit dengan jam palsu; handler berikutnya mencatat IP klien dan membalas 200.
type rlTes struct {
	rl  *RateLimit
	jam *jam
	h   http.Handler
	ip  string
}

func newRLTes(t *testing.T, trusted ...string) *rlTes {
	t.Helper()
	render, err := web.NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	var prefix []netip.Prefix
	for _, s := range trusted {
		prefix = append(prefix, netip.MustParsePrefix(s))
	}
	x := &rlTes{jam: &jam{t: time.Date(2026, 11, 28, 10, 0, 0, 0, time.Local)}}
	x.rl = NewRateLimit(render, prefix, x.jam.now)
	x.h = x.rl.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		x.ip = IPKlien(r.Context())
	}))
	return x
}

func (x *rlTes) kirim(method, path, remote string, header ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	r.RemoteAddr = remote
	for i := 0; i+1 < len(header); i += 2 {
		r.Header.Add(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	x.h.ServeHTTP(rec, r)
	return rec
}

// kirimN mengirim n request dan mengembalikan jumlah yang lolos (bukan 429).
func (x *rlTes) kirimN(n int, method, path, remote string) int {
	lolos := 0
	for range n {
		if x.kirim(method, path, remote).Code != http.StatusTooManyRequests {
			lolos++
		}
	}
	return lolos
}

const ipA, ipB = "198.51.100.1:5000", "198.51.100.2:5000"

func TestLimitPerIPDanBurst(t *testing.T) {
	x := newRLTes(t)
	if n := x.kirimN(40, http.MethodGet, "/", ipA); n != 40 {
		t.Fatalf("burst: %d lolos, mau 40", n)
	}
	rec := x.kirim(http.MethodGet, "/", ipA)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "1" {
		t.Fatalf("request 41: got %d Retry-After=%q, mau 429 & 1", rec.Code, rec.Header().Get("Retry-After"))
	}
	if n := x.kirimN(40, http.MethodGet, "/", ipB); n != 40 {
		t.Errorf("IP lain: %d lolos, mau 40", n)
	}

	// 10 req/detik: 100ms mengisi 1 token.
	x.jam.maju(100 * time.Millisecond)
	if n := x.kirimN(2, http.MethodGet, "/", ipA); n != 1 {
		t.Errorf("setelah 100ms: %d lolos, mau 1", n)
	}
	// Isi ulang dibatasi burst: diam 1 menit tetap cuma 40.
	x.jam.maju(time.Minute)
	if n := x.kirimN(50, http.MethodGet, "/", ipA); n != 40 {
		t.Errorf("setelah 1 menit: %d lolos, mau 40", n)
	}
}

func TestLimitLoginLebihKetat(t *testing.T) {
	x := newRLTes(t)
	if n := x.kirimN(5, http.MethodPost, "/login", ipA); n != 5 {
		t.Fatalf("%d POST /login lolos, mau 5", n)
	}
	rec := x.kirim(http.MethodPost, "/login", ipA)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "12" {
		t.Fatalf("POST ke-6: got %d Retry-After=%q, mau 429 & 12 (5/menit)", rec.Code, rec.Header().Get("Retry-After"))
	}
	if rec := x.kirim(http.MethodGet, "/login", ipA); rec.Code != http.StatusOK {
		t.Errorf("GET /login ikut limit login: %d", rec.Code)
	}
	if rec := x.kirim(http.MethodPost, "/login", ipB); rec.Code != http.StatusOK {
		t.Errorf("IP lain: %d", rec.Code)
	}
	x.jam.maju(11 * time.Second)
	if rec := x.kirim(http.MethodPost, "/login", ipA); rec.Code != http.StatusTooManyRequests {
		t.Errorf("11 detik: got %d, mau masih 429", rec.Code)
	}
	x.jam.maju(time.Second)
	if rec := x.kirim(http.MethodPost, "/login", ipA); rec.Code != http.StatusOK {
		t.Errorf("12 detik: got %d, mau lolos", rec.Code)
	}
}

// F28: POST ganti username/password memakai limiter yang sama dengan POST /login (5/menit per IP).
func TestLimitProfilSamaDenganLogin(t *testing.T) {
	for _, path := range []string{"/profil/username", "/profil/password"} {
		x := newRLTes(t)
		if n := x.kirimN(5, http.MethodPost, path, ipA); n != 5 {
			t.Fatalf("%d POST %s lolos, mau 5", n, path)
		}
		if rec := x.kirim(http.MethodPost, path, ipA); rec.Code != http.StatusTooManyRequests {
			t.Errorf("POST %s ke-6: got %d, mau 429", path, rec.Code)
		}
		if rec := x.kirim(http.MethodPost, "/login", ipA); rec.Code != http.StatusTooManyRequests {
			t.Errorf("POST /login setelah 5 POST %s: got %d, mau 429 (limiter sama)", path, rec.Code)
		}
		if rec := x.kirim(http.MethodGet, "/profil", ipA); rec.Code != http.StatusOK {
			t.Errorf("GET /profil ikut limit login: %d", rec.Code)
		}
	}
}

func TestRespons429(t *testing.T) {
	x := newRLTes(t)
	x.kirimN(40, http.MethodGet, "/", ipA)

	rec := x.kirim(http.MethodGet, "/rekening", ipA, "HX-Request", "true")
	body := rec.Body.String()
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "1" ||
		!strings.Contains(body, `class="alert alert-error"`) || !strings.Contains(body, "Terlalu banyak request. Coba lagi dalam 1 detik.") {
		t.Errorf("htmx: got %d Retry-After=%q\n%s", rec.Code, rec.Header().Get("Retry-After"), body)
	}

	rec = x.kirim(http.MethodGet, "/rekening", ipA)
	body = rec.Body.String()
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "1" ||
		strings.Contains(body, "<div") || !strings.Contains(body, "Terlalu banyak request.") {
		t.Errorf("non-htmx: got %d Retry-After=%q\n%s", rec.Code, rec.Header().Get("Retry-After"), body)
	}
}

func TestStaticDanHealthzTidakDilimit(t *testing.T) {
	x := newRLTes(t)
	for _, p := range []string{"/static/app.css", "/healthz"} {
		if n := x.kirimN(100, http.MethodGet, p, ipA); n != 100 {
			t.Errorf("%s: %d dari 100 lolos", p, n)
		}
	}
	if n := x.kirimN(40, http.MethodGet, "/", ipA); n != 40 {
		t.Errorf("static/healthz memakan token: %d lolos", n)
	}
}

func TestXForwardedFor(t *testing.T) {
	t.Run("tanpa TRUSTED_PROXIES header diabaikan", func(t *testing.T) {
		x := newRLTes(t)
		for i := range 40 {
			x.kirim(http.MethodGet, "/", "10.0.0.1:80", "X-Forwarded-For", fmt.Sprint("203.0.113.", i))
		}
		if x.ip != "10.0.0.1" {
			t.Errorf("IP = %q, mau RemoteAddr", x.ip)
		}
		if rec := x.kirim(http.MethodGet, "/", "10.0.0.1:80", "X-Forwarded-For", "203.0.113.99"); rec.Code != http.StatusTooManyRequests {
			t.Errorf("ganti X-Forwarded-For lolos dari limit: %d", rec.Code)
		}
	})

	tests := []struct {
		name, remote string
		xff          []string
		want         string
	}{
		{"klien di kanan proxy", "10.0.0.1:80", []string{"203.0.113.5"}, "203.0.113.5"},
		{"nilai kiri palsu diabaikan", "10.0.0.1:80", []string{"1.1.1.1, 203.0.113.5"}, "203.0.113.5"},
		{"rantai proxy tepercaya dilewati", "10.0.0.1:80", []string{"203.0.113.5, 10.0.0.2"}, "203.0.113.5"},
		{"beberapa header digabung", "10.0.0.1:80", []string{"1.1.1.1", "203.0.113.5"}, "203.0.113.5"},
		{"RemoteAddr bukan proxy", "198.51.100.9:80", []string{"203.0.113.5"}, "198.51.100.9"},
		{"nilai rusak berhenti di proxy", "10.0.0.1:80", []string{"bukan-ip"}, "10.0.0.1"},
		{"IPv6 klien di-key /64", "10.0.0.1:80", []string{"2001:db8::1"}, "2001:db8::/64"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			x := newRLTes(t, "10.0.0.0/8")
			var header []string
			for _, v := range tt.xff {
				header = append(header, "X-Forwarded-For", v)
			}
			x.kirim(http.MethodGet, "/", tt.remote, header...)
			if x.ip != tt.want {
				t.Errorf("IP = %q, mau %q", x.ip, tt.want)
			}
		})
	}
}

func TestIPv6Prefix64(t *testing.T) {
	x := newRLTes(t)
	for _, tt := range []struct{ remote, want string }{
		{"[2001:db8:0:0:1::1]:80", "2001:db8::/64"},
		{"[2001:db8::ffff:abcd]:80", "2001:db8::/64"},
		{"[2001:db8:0:1::1]:80", "2001:db8:0:1::/64"},
		{"[fe80::1%eth0]:80", "fe80::/64"},
		{"[::ffff:192.0.2.7]:80", "192.0.2.7"},
	} {
		x.kirim(http.MethodGet, "/", tt.remote)
		if x.ip != tt.want {
			t.Errorf("%s: key %q, mau %q", tt.remote, x.ip, tt.want)
		}
	}

	// Ganti alamat di /64 yang sama tetap satu bucket.
	x = newRLTes(t)
	for i := range 40 {
		x.kirim(http.MethodGet, "/", fmt.Sprintf("[2001:db8::%x]:80", i+1))
	}
	if rec := x.kirim(http.MethodGet, "/", "[2001:db8::beef]:80"); rec.Code != http.StatusTooManyRequests {
		t.Errorf("alamat baru di /64 sama: %d, mau 429", rec.Code)
	}
	if rec := x.kirim(http.MethodGet, "/", "[2001:db8:0:1::1]:80"); rec.Code != http.StatusOK {
		t.Errorf("/64 lain: %d, mau 200", rec.Code)
	}
}

// Banjir request tidak membanjiri log: maksimal 1 log per IP per jedaLog.
func TestLogRateLimitDibatasi(t *testing.T) {
	var buf bytes.Buffer
	lama := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(lama) })
	jumlahLog := func() int { return strings.Count(buf.String(), "msg=\"rate limit\"") }

	x := newRLTes(t)
	x.kirimN(100, http.MethodGet, "/", ipA) // 60 ditolak
	if n := jumlahLog(); n != 1 {
		t.Fatalf("60 penolakan IP A: %d log, mau 1", n)
	}
	x.kirimN(41, http.MethodGet, "/", ipB)
	if n := jumlahLog(); n != 2 {
		t.Errorf("IP B ditolak: %d log, mau 2 (log per IP)", n)
	}
	x.jam.maju(jedaLog - time.Second)
	x.kirimN(50, http.MethodGet, "/", ipA)
	if n := jumlahLog(); n != 2 {
		t.Errorf("sebelum jedaLog: %d log, mau tetap 2", n)
	}
	x.jam.maju(time.Second)
	x.kirimN(50, http.MethodGet, "/", ipA)
	if n := jumlahLog(); n != 3 {
		t.Errorf("setelah jedaLog: %d log, mau 3", n)
	}
}

func TestCleanupEntri(t *testing.T) {
	x := newRLTes(t)
	x.kirim(http.MethodPost, "/login", ipA)
	x.kirimN(40, http.MethodGet, "/", ipA) // request ke-41 (termasuk login) ditolak -> ada catatan log
	x.jam.maju(10 * time.Minute)
	x.kirim(http.MethodGet, "/", ipB)

	x.jam.maju(5 * time.Minute)
	if n := x.rl.Cleanup(); n != 0 || len(x.rl.terakhirLog) != 0 {
		t.Errorf("idle tepat 15 menit: %d dibuang, log %v; mau 0 dibuang, log kosong", n, x.rl.terakhirLog)
	}
	x.jam.maju(time.Second)
	if n := x.rl.Cleanup(); n != 2 {
		t.Errorf("dibuang %d, mau 2 (A di limiter umum & login)", n)
	}
	if _, ada := x.rl.umum.entri["198.51.100.1"]; ada || len(x.rl.umum.entri) != 1 || len(x.rl.login.entri) != 0 {
		t.Errorf("sisa umum %v login %v, mau hanya B", x.rl.umum.entri, x.rl.login.entri)
	}
}

func TestMaksEntriBuangTertua(t *testing.T) {
	l := newLimiter(10, 40)
	awal := time.Date(2026, 11, 28, 10, 0, 0, 0, time.Local)
	for i := range maksEntri {
		l.ambil(fmt.Sprint("ip-", i), awal.Add(time.Duration(i+1)*time.Millisecond))
	}
	l.ambil("ip-0", awal.Add(time.Hour)) // ip-0 jadi yang terbaru, ip-1 tertua
	l.ambil("ip-baru", awal.Add(2*time.Hour))
	if len(l.entri) != maksEntri {
		t.Errorf("%d entri, mau %d", len(l.entri), maksEntri)
	}
	if _, ada := l.entri["ip-1"]; ada {
		t.Error("entri tertua tidak dibuang")
	}
	if _, ada := l.entri["ip-0"]; !ada {
		t.Error("entri yang baru dipakai ikut dibuang")
	}
}

func TestBatasBody(t *testing.T) {
	var nama string
	h := BatasBody(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nama = r.FormValue("nama")
	}))
	kirim := func(body io.Reader, panjang int64) int {
		r := httptest.NewRequest(http.MethodPost, "/rekening", body)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.ContentLength = panjang
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec.Code
	}
	besar := "nama=" + strings.Repeat("a", MaksBody)

	if code := kirim(strings.NewReader(besar), int64(len(besar))); code != http.StatusRequestEntityTooLarge {
		t.Errorf("Content-Length > 1 MB: got %d, mau 413", code)
	}
	// Tanpa Content-Length (chunked): ketahuan saat body dibaca.
	if code := kirim(strings.NewReader(besar), -1); code != http.StatusRequestEntityTooLarge {
		t.Errorf("chunked > 1 MB: got %d, mau 413", code)
	}
	kecil := url.Values{"nama": {"BCA"}}.Encode()
	if code := kirim(strings.NewReader(kecil), -1); code != http.StatusOK || nama != "BCA" {
		t.Errorf("form kecil: got %d nama=%q", code, nama)
	}
}

func TestBatasBodyUpload(t *testing.T) {
	h := BatasBody(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	for _, c := range []struct {
		path    string
		panjang int64
		mau     int
	}{
		{"/transaksi/import", MaksBodyImport, http.StatusOK},
		{"/transaksi/import", MaksBodyImport + 1, http.StatusRequestEntityTooLarge},
		{"/backup/restore", MaksBodyBackup, http.StatusOK},
		{"/backup/restore", MaksBodyBackup + 1, http.StatusRequestEntityTooLarge},
		{"/backup/restore/abc", MaksBody + 1, http.StatusRequestEntityTooLarge},
	} {
		r := httptest.NewRequest(http.MethodPost, c.path, strings.NewReader(""))
		r.Header.Set("Content-Type", "multipart/form-data; boundary=x")
		r.ContentLength = c.panjang
		rec := httptest.NewRecorder()
		if h.ServeHTTP(rec, r); rec.Code != c.mau {
			t.Errorf("%s %d byte: got %d, mau %d", c.path, c.panjang, rec.Code, c.mau)
		}
	}
}
