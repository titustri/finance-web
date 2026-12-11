package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	testUser = "titus"
	testPass = "titus@2020"
	testTTL  = 168 * time.Hour
	ipA      = "198.51.100.1"
	ipB      = "198.51.100.2"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time      { return c.t }
func (c *fakeClock) add(d time.Duration) { c.t = c.t.Add(d) }

func newTestAuth(t *testing.T) (*Auth, *sql.Tx, *fakeClock) {
	t.Helper()
	tx, q := testTx(t)
	hash, err := bcrypt.GenerateFromPassword([]byte(testPass), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	// Tabel akun di DB dev bisa sudah ter-seed; diganti akun test di dalam transaction yang di-rollback.
	if _, err := tx.ExecContext(t.Context(), "DELETE FROM akun"); err != nil {
		t.Fatal(err)
	}
	clock := &fakeClock{t: time.Now().Truncate(time.Second)}
	a := NewAuth(q, savepointTx(tx), testTTL)
	a.now = clock.now
	if err := a.SiapkanAkun(t.Context(), testUser, string(hash)); err != nil {
		t.Fatal(err)
	}
	return a, tx, clock
}

func sessionExists(t *testing.T, tx *sql.Tx, token string) bool {
	t.Helper()
	var n int
	if err := tx.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM sessions WHERE token_hash = ?", hashToken(token)).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n > 0
}

func TestLoginSukses(t *testing.T) {
	a, tx, clock := newTestAuth(t)

	sess, err := a.Login(t.Context(), ipA, testUser, testPass)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if !sess.ExpiresAt.Equal(clock.t.Add(testTTL)) {
		t.Errorf("ExpiresAt = %v, mau %v", sess.ExpiresAt, clock.t.Add(testTTL))
	}
	if !sessionExists(t, tx, sess.Token) {
		t.Fatal("sesi tidak tersimpan di DB")
	}
	if err := a.ValidateSession(t.Context(), sess.Token); err != nil {
		t.Errorf("ValidateSession: %v", err)
	}
}

func TestSessionDisimpanSebagaiHash(t *testing.T) {
	a, tx, _ := newTestAuth(t)
	sess, err := a.Login(t.Context(), ipA, testUser, testPass)
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err := tx.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM sessions WHERE token_hash = ?", sess.Token).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Error("token mentah tersimpan di DB")
	}
}

func TestLoginGagal(t *testing.T) {
	tests := []struct{ name, user, pass string }{
		{"password salah", testUser, "salah"},
		{"username salah", "orang", testPass},
		{"kosong", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, _, _ := newTestAuth(t)
			if _, err := a.Login(t.Context(), ipA, tt.user, tt.pass); !errors.Is(err, ErrLoginGagal) {
				t.Errorf("err = %v, mau ErrLoginGagal", err)
			}
		})
	}
}

func TestLoginTerkunciSetelah5xGagalDariIPSama(t *testing.T) {
	a, _, clock := newTestAuth(t)
	ctx := t.Context()

	for i := 1; i <= 4; i++ {
		if _, err := a.Login(ctx, ipA, testUser, "salah"); !errors.Is(err, ErrLoginGagal) {
			t.Fatalf("percobaan %d: err = %v, mau ErrLoginGagal", i, err)
		}
	}
	// Gagal dari IP lain tidak menambah counter IP A.
	if _, err := a.Login(ctx, ipB, testUser, "salah"); !errors.Is(err, ErrLoginGagal) {
		t.Fatalf("IP B: err = %v", err)
	}
	var terkunci ErrLoginTerkunci
	if _, err := a.Login(ctx, ipA, testUser, "salah"); !errors.As(err, &terkunci) {
		t.Fatalf("percobaan 5: err = %v, mau ErrLoginTerkunci", err)
	}
	if want := clock.t.Add(time.Hour); !terkunci.Sampai.Equal(want) {
		t.Errorf("Sampai = %v, mau %v", terkunci.Sampai, want)
	}

	clock.add(59 * time.Minute)
	if _, err := a.Login(ctx, ipA, testUser, testPass); !errors.As(err, &terkunci) {
		t.Fatalf("password benar saat terkunci: err = %v, mau ErrLoginTerkunci", err)
	}
	if _, err := a.Login(ctx, ipB, testUser, testPass); err != nil {
		t.Fatalf("IP lain harus tetap bisa login: %v", err)
	}

	clock.add(time.Minute)
	if _, err := a.Login(ctx, ipA, testUser, testPass); err != nil {
		t.Fatalf("setelah 1 jam: %v", err)
	}
}

func TestLockoutGlobal(t *testing.T) {
	a, _, clock := newTestAuth(t)
	ctx := t.Context()
	awal := clock.t

	// 100 gagal dari 100 IP berbeda (tidak ada IP yang kena lockout per IP).
	for i := 1; i < maxGagalGlobal; i++ {
		clock.add(30 * time.Second)
		if _, err := a.Login(ctx, fmt.Sprint("203.0.113.", i), testUser, "salah"); !errors.Is(err, ErrLoginGagal) {
			t.Fatalf("gagal ke-%d: err = %v, mau ErrLoginGagal", i, err)
		}
	}
	clock.add(30 * time.Second)
	var terkunci ErrLoginTerkunci
	if _, err := a.Login(ctx, "203.0.113.200", testUser, "salah"); !errors.As(err, &terkunci) {
		t.Fatalf("gagal ke-100: err = %v, mau ErrLoginTerkunci", err)
	}
	if want := awal.Add(50*time.Minute + time.Hour); !terkunci.Sampai.Equal(want) {
		t.Errorf("Sampai = %v, mau %v", terkunci.Sampai, want)
	}

	clock.add(59 * time.Minute)
	if _, err := a.Login(ctx, ipB, testUser, testPass); !errors.As(err, &terkunci) {
		t.Fatalf("IP yang belum pernah gagal, password benar: err = %v, mau ErrLoginTerkunci (global)", err)
	}
	clock.add(time.Minute)
	if _, err := a.Login(ctx, ipB, testUser, testPass); err != nil {
		t.Fatalf("setelah 1 jam: %v", err)
	}
}

func TestLockoutGlobalHanyaHitungGagal1JamTerakhir(t *testing.T) {
	a, _, clock := newTestAuth(t)
	ctx := t.Context()
	for i := 1; i < maxGagalGlobal; i++ {
		_, _ = a.Login(ctx, fmt.Sprint("203.0.113.", i), testUser, "salah")
	}
	clock.add(time.Hour)
	if _, err := a.Login(ctx, "203.0.113.200", testUser, "salah"); !errors.Is(err, ErrLoginGagal) {
		t.Fatalf("99 gagal sudah lewat 1 jam: err = %v, mau ErrLoginGagal", err)
	}
}

func TestCleanupLockout(t *testing.T) {
	a, _, clock := newTestAuth(t)
	ctx := t.Context()
	for range 2 {
		_, _ = a.Login(ctx, ipA, testUser, "salah")
	}
	for range maxGagalLogin {
		_, _ = a.Login(ctx, ipB, testUser, "salah")
	}
	clock.add(30 * time.Minute)
	for range maxGagalLogin {
		_, _ = a.Login(ctx, "203.0.113.9", testUser, "salah")
	}

	clock.add(29 * time.Minute)
	if n := a.CleanupLockout(); n != 0 {
		t.Errorf("menit 59: %d entri dibuang, mau 0", n)
	}
	clock.add(time.Minute)
	// A idle 1 jam, B lock-nya habis; 203.0.113.9 masih terkunci.
	if n := a.CleanupLockout(); n != 2 || len(a.perIP) != 1 || a.perIP["203.0.113.9"] == nil {
		t.Errorf("menit 60: %d dibuang, sisa %v", n, a.perIP)
	}
	if len(a.gagalGlobal) != maxGagalLogin {
		t.Errorf("gagal global dalam jendela = %d, mau %d", len(a.gagalGlobal), maxGagalLogin)
	}
	// Counter A sudah reset: 4 gagal lagi belum mengunci.
	for i := 1; i <= 4; i++ {
		if _, err := a.Login(ctx, ipA, testUser, "salah"); !errors.Is(err, ErrLoginGagal) {
			t.Fatalf("gagal ke-%d setelah cleanup: %v", i, err)
		}
	}
}

func TestLoginSuksesResetCounterGagal(t *testing.T) {
	a, _, _ := newTestAuth(t)
	ctx := t.Context()

	for range 4 {
		_, _ = a.Login(ctx, ipA, testUser, "salah")
	}
	if _, err := a.Login(ctx, ipA, testUser, testPass); err != nil {
		t.Fatalf("Login: %v", err)
	}
	for i := 1; i <= 4; i++ {
		if _, err := a.Login(ctx, ipA, testUser, "salah"); !errors.Is(err, ErrLoginGagal) {
			t.Fatalf("percobaan %d setelah reset: err = %v, mau ErrLoginGagal", i, err)
		}
	}
}

func TestValidateSessionTidakValid(t *testing.T) {
	a, _, clock := newTestAuth(t)
	sess, err := a.Login(t.Context(), ipA, testUser, testPass)
	if err != nil {
		t.Fatal(err)
	}

	if err := a.ValidateSession(t.Context(), "token-ngasal"); !errors.Is(err, ErrSesiTidakValid) {
		t.Errorf("token asing: err = %v, mau ErrSesiTidakValid", err)
	}
	clock.add(testTTL)
	if err := a.ValidateSession(t.Context(), sess.Token); !errors.Is(err, ErrSesiTidakValid) {
		t.Errorf("sesi expired: err = %v, mau ErrSesiTidakValid", err)
	}
}

func TestLogoutHapusSesi(t *testing.T) {
	a, tx, _ := newTestAuth(t)
	sess, err := a.Login(t.Context(), ipA, testUser, testPass)
	if err != nil {
		t.Fatal(err)
	}

	if err := a.Logout(t.Context(), sess.Token); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if sessionExists(t, tx, sess.Token) {
		t.Error("sesi masih ada di DB")
	}
	if err := a.ValidateSession(t.Context(), sess.Token); !errors.Is(err, ErrSesiTidakValid) {
		t.Errorf("err = %v, mau ErrSesiTidakValid", err)
	}
}

func TestCleanupSessions(t *testing.T) {
	a, tx, clock := newTestAuth(t)
	lama, err := a.Login(t.Context(), ipA, testUser, testPass)
	if err != nil {
		t.Fatal(err)
	}
	clock.add(testTTL)
	baru, err := a.Login(t.Context(), ipA, testUser, testPass)
	if err != nil {
		t.Fatal(err)
	}

	if err := a.CleanupSessions(t.Context()); err != nil {
		t.Fatalf("CleanupSessions: %v", err)
	}
	if sessionExists(t, tx, lama.Token) {
		t.Error("sesi expired tidak dihapus")
	}
	if !sessionExists(t, tx, baru.Token) {
		t.Error("sesi yang masih valid ikut terhapus")
	}
}

func TestRunSessionCleanupBerhentiSaatCtxSelesai(t *testing.T) {
	a := NewAuth(nil, nil, testTTL)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		a.RunSessionCleanup(ctx, time.Hour)
		close(done)
	}()
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("RunSessionCleanup tidak berhenti setelah ctx dibatalkan")
	}
}
