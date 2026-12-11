// Package service berisi business logic per fitur.
package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"keuangan/internal/repository"
)

// Lockout login (docs/architecture.md bagian Auth).
const (
	maxGagalLogin  = 5   // per IP, berturut-turut
	maxGagalGlobal = 100 // semua IP, dalam jendela durasiKunci
	durasiKunci    = time.Hour
)

var (
	ErrLoginGagal     = errors.New("username atau password salah")
	ErrSesiTidakValid = errors.New("sesi tidak valid")
)

type ErrLoginTerkunci struct {
	Sampai time.Time
}

func (e ErrLoginTerkunci) Error() string {
	return fmt.Sprintf("login dikunci sampai %s", e.Sampai.Format(time.DateTime))
}

type Session struct {
	Token     string
	ExpiresAt time.Time
}

// Auth: akun (username + bcrypt hash) dibaca dari tabel akun di tiap login, tanpa cache (F28).
type Auth struct {
	q    *repository.Queries
	inTx TxFunc
	ttl  time.Duration
	now  func() time.Time

	// Lockout di memori: single user, single instance (docs/architecture.md bagian Auth).
	// perIP tidak perlu batas entri: tiap entri lahir dari login gagal, dan total gagal
	// dibatasi lockout global (maxGagalGlobal per jam); entri idle dibuang CleanupLockout.
	mu           sync.Mutex
	perIP        map[string]*gagalIP
	gagalGlobal  []time.Time // waktu login gagal dalam jendela durasiKunci, urut naik
	globalSampai time.Time
}

type gagalIP struct {
	jumlah   int
	sampai   time.Time
	terakhir time.Time
}

func NewAuth(q *repository.Queries, inTx TxFunc, ttl time.Duration) *Auth {
	return &Auth{
		q:     q,
		inTx:  inTx,
		ttl:   ttl,
		now:   time.Now,
		perIP: map[string]*gagalIP{},
	}
}

// Login mengecek kredensial dari IP klien (key dari middleware.RateLimit) dan membuat sesi baru.
// Lock dipegang selama bcrypt supaya percobaan paralel tidak bisa melewati batas gagal.
// Selama terkunci (IP itu atau global), bcrypt tidak dijalankan.
func (a *Auth) Login(ctx context.Context, ip, username, password string) (Session, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	now := a.now()
	if now.Before(a.globalSampai) {
		return Session{}, ErrLoginTerkunci{Sampai: a.globalSampai}
	}
	if g := a.perIP[ip]; g != nil && now.Before(g.sampai) {
		return Session{}, ErrLoginTerkunci{Sampai: g.sampai}
	}

	akun, err := a.q.GetAkun(ctx)
	if err != nil {
		return Session{}, fmt.Errorf("baca akun: %w", err)
	}
	userOK := subtle.ConstantTimeCompare([]byte(username), []byte(akun.Username)) == 1
	passOK := bcrypt.CompareHashAndPassword([]byte(akun.PasswordHash), []byte(password)) == nil
	if !userOK || !passOK {
		return Session{}, a.catatGagal(ctx, ip, now)
	}
	delete(a.perIP, ip)

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return Session{}, fmt.Errorf("generate token: %w", err)
	}
	sess := Session{
		Token:     base64.RawURLEncoding.EncodeToString(raw),
		ExpiresAt: now.Add(a.ttl),
	}
	err = a.q.CreateSession(ctx, repository.CreateSessionParams{
		TokenHash: hashToken(sess.Token),
		ExpiresAt: sess.ExpiresAt,
		CreatedAt: now,
	})
	if err != nil {
		return Session{}, fmt.Errorf("simpan sesi: %w", err)
	}
	return sess, nil
}

// catatGagal menambah counter IP & global; mengunci kalau batas tercapai. Dipanggil dengan a.mu terkunci.
func (a *Auth) catatGagal(ctx context.Context, ip string, now time.Time) error {
	g := a.perIP[ip]
	if g == nil {
		g = &gagalIP{}
		a.perIP[ip] = g
	}
	g.jumlah++
	g.terakhir = now
	a.gagalGlobal = append(gagalDalamJendela(a.gagalGlobal, now), now)

	switch {
	case len(a.gagalGlobal) >= maxGagalGlobal:
		a.gagalGlobal = nil
		a.globalSampai = now.Add(durasiKunci)
		slog.WarnContext(ctx, "login dikunci untuk semua IP", "gagal", maxGagalGlobal, "sampai", a.globalSampai)
		return ErrLoginTerkunci{Sampai: a.globalSampai}
	case g.jumlah >= maxGagalLogin:
		g.jumlah = 0
		g.sampai = now.Add(durasiKunci)
		slog.WarnContext(ctx, "login dikunci untuk IP", "ip", ip, "sampai", g.sampai)
		return ErrLoginTerkunci{Sampai: g.sampai}
	}
	return ErrLoginGagal
}

// gagalDalamJendela membuang waktu gagal yang lebih tua dari durasiKunci (slice urut naik).
func gagalDalamJendela(waktu []time.Time, now time.Time) []time.Time {
	i := 0
	for i < len(waktu) && now.Sub(waktu[i]) >= durasiKunci {
		i++
	}
	return waktu[i:]
}

// CleanupLockout membuang entri IP yang tidak terkunci dan tidak gagal lagi selama durasiKunci
// (counter berturut-turut IP itu ikut reset). Dipanggil background job tiap 5 menit.
func (a *Auth) CleanupLockout() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	n := 0
	for ip, g := range a.perIP {
		if !now.Before(g.sampai) && now.Sub(g.terakhir) >= durasiKunci {
			delete(a.perIP, ip)
			n++
		}
	}
	a.gagalGlobal = gagalDalamJendela(a.gagalGlobal, now)
	return n
}

func (a *Auth) ValidateSession(ctx context.Context, token string) error {
	_, err := a.q.GetSessionExpiry(ctx, repository.GetSessionExpiryParams{
		TokenHash: hashToken(token),
		ExpiresAt: a.now(),
	})
	if errors.Is(err, sql.ErrNoRows) {
		return ErrSesiTidakValid
	}
	if err != nil {
		return fmt.Errorf("cek sesi: %w", err)
	}
	return nil
}

func (a *Auth) Logout(ctx context.Context, token string) error {
	if err := a.q.DeleteSession(ctx, hashToken(token)); err != nil {
		return fmt.Errorf("hapus sesi: %w", err)
	}
	return nil
}

func (a *Auth) CleanupSessions(ctx context.Context) error {
	n, err := a.q.DeleteExpiredSessions(ctx, a.now())
	if err != nil {
		return fmt.Errorf("hapus sesi expired: %w", err)
	}
	if n > 0 {
		slog.InfoContext(ctx, "sesi expired dihapus", "jumlah", n)
	}
	return nil
}

// RunSessionCleanup memanggil CleanupSessions tiap interval sampai ctx selesai.
func (a *Auth) RunSessionCleanup(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := a.CleanupSessions(ctx); err != nil && ctx.Err() == nil {
				slog.ErrorContext(ctx, "cleanup sesi", "err", err)
			}
		}
	}
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
