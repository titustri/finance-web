package service

import (
	"bytes"
	"database/sql"
	"errors"
	"log/slog"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func wantPesan(t *testing.T, err error, pesan string) {
	t.Helper()
	var ve ValidationError
	if !errors.As(err, &ve) || ve.Pesan != pesan {
		t.Fatalf("err = %v, mau ValidationError %q", err, pesan)
	}
}

func akunDB(t *testing.T, tx *sql.Tx) (username, hash string) {
	t.Helper()
	if err := tx.QueryRowContext(t.Context(), "SELECT username, password_hash FROM akun WHERE id = 1").Scan(&username, &hash); err != nil {
		t.Fatal(err)
	}
	return username, hash
}

func bisaLogin(t *testing.T, a *Auth, user, pass string) bool {
	t.Helper()
	_, err := a.Login(t.Context(), ipB, user, pass)
	if err != nil && !errors.Is(err, ErrLoginGagal) {
		t.Fatalf("login: %v", err)
	}
	return err == nil
}

// duaSesi: sesi "saat ini" dan sesi device lain.
func duaSesi(t *testing.T, a *Auth) (ini, lain Session) {
	t.Helper()
	ini, err := a.Login(t.Context(), ipA, testUser, testPass)
	if err != nil {
		t.Fatal(err)
	}
	lain, err = a.Login(t.Context(), ipA, testUser, testPass)
	if err != nil {
		t.Fatal(err)
	}
	return ini, lain
}

// tangkapLog mengalihkan slog default ke buffer selama test.
func tangkapLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	lama := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(lama) })
	return &buf
}

func TestSiapkanAkun(t *testing.T) {
	a, tx, _ := newTestAuth(t)
	if _, err := tx.ExecContext(t.Context(), "DELETE FROM akun"); err != nil {
		t.Fatal(err)
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte("password-env-123"), bcrypt.MinCost)

	if err := a.SiapkanAkun(t.Context(), "", ""); err == nil || !strings.Contains(err.Error(), "APP_USERNAME dan APP_PASSWORD_HASH wajib diisi") {
		t.Fatalf("tabel kosong tanpa env: err = %v", err)
	}
	if err := a.SiapkanAkun(t.Context(), "dari-env", string(hash)); err != nil {
		t.Fatalf("seed awal: %v", err)
	}
	if u, h := akunDB(t, tx); u != "dari-env" || h != string(hash) {
		t.Fatalf("akun = %q %q", u, h)
	}
	if !bisaLogin(t, a, "dari-env", "password-env-123") {
		t.Fatal("login pakai akun hasil seed gagal")
	}

	// Akun sudah ada: env lain diabaikan, login tetap pakai data DB.
	log := tangkapLog(t)
	hashLain, _ := bcrypt.GenerateFromPassword([]byte("password-lain-456"), bcrypt.MinCost)
	if err := a.SiapkanAkun(t.Context(), "orang-lain", string(hashLain)); err != nil {
		t.Fatal(err)
	}
	if u, _ := akunDB(t, tx); u != "dari-env" {
		t.Errorf("username berubah jadi %q", u)
	}
	if !strings.Contains(log.String(), "APP_USERNAME/APP_PASSWORD_HASH diabaikan, akun sudah ada di DB") {
		t.Errorf("log info tidak ada:\n%s", log)
	}
	if bisaLogin(t, a, "orang-lain", "password-lain-456") || !bisaLogin(t, a, "dari-env", "password-env-123") {
		t.Error("login harus pakai data DB, bukan env")
	}
	log.Reset()
	if err := a.SiapkanAkun(t.Context(), "", ""); err != nil || log.Len() != 0 {
		t.Errorf("akun ada, env kosong: err = %v, log = %q", err, log)
	}
}

func TestGantiUsername(t *testing.T) {
	a, tx, _ := newTestAuth(t)
	ini, lain := duaSesi(t, a)
	_, hashAwal := akunDB(t, tx)

	ditolak := []struct{ username, password, pesan string }{
		{"ab", testPass, "Username 3–50 karakter, hanya huruf, angka, titik, minus, dan underscore."},
		{strings.Repeat("a", 51), testPass, "Username 3–50 karakter, hanya huruf, angka, titik, minus, dan underscore."},
		{"titus doe", testPass, "Username 3–50 karakter, hanya huruf, angka, titik, minus, dan underscore."},
		{"titus@rumah", testPass, "Username 3–50 karakter, hanya huruf, angka, titik, minus, dan underscore."},
		{"", testPass, "Username 3–50 karakter, hanya huruf, angka, titik, minus, dan underscore."},
		{testUser, testPass, "Username baru sama dengan username sekarang."},
		{"titus.baru", "salah", "Password sekarang salah."},
		{"titus.baru", "", "Password sekarang salah."},
	}
	for _, tt := range ditolak {
		wantPesan(t, a.GantiUsername(t.Context(), ini.Token, tt.username, tt.password), tt.pesan)
	}
	if u, h := akunDB(t, tx); u != testUser || h != hashAwal || !sessionExists(t, tx, lain.Token) {
		t.Fatal("akun/sesi berubah setelah ganti username ditolak")
	}

	if err := a.GantiUsername(t.Context(), ini.Token, "  Titus_2.0-x  ", testPass); err != nil {
		t.Fatalf("ganti username: %v", err)
	}
	if u, h := akunDB(t, tx); u != "Titus_2.0-x" || h != hashAwal {
		t.Errorf("akun = %q, hash berubah = %v", u, h != hashAwal)
	}
	if !sessionExists(t, tx, ini.Token) || sessionExists(t, tx, lain.Token) {
		t.Error("sesi saat ini harus tetap, sesi lain terhapus")
	}
	if bisaLogin(t, a, testUser, testPass) || !bisaLogin(t, a, "Titus_2.0-x", testPass) {
		t.Error("login harus pakai username baru")
	}
}

func TestGantiPassword(t *testing.T) {
	a, tx, _ := newTestAuth(t)
	ini, lain := duaSesi(t, a)
	_, hashAwal := akunDB(t, tx)

	ditolak := []struct{ baru, ulang, pesan string }{
		{"12345678901", "12345678901", "Password minimal 12 karakter."},
		{"", "", "Password minimal 12 karakter."},
		{strings.Repeat("a", 73), strings.Repeat("a", 73), "Password maksimal 72 byte (huruf non-Latin dan emoji dihitung lebih dari 1)."},
		// 19 karakter tapi 76 byte.
		{strings.Repeat("🔑", 19), strings.Repeat("🔑", 19), "Password maksimal 72 byte (huruf non-Latin dan emoji dihitung lebih dari 1)."},
		{"password-baru-123", "password-baru-124", "Ulangi password tidak sama."},
	}
	for _, tt := range ditolak {
		wantPesan(t, a.GantiPassword(t.Context(), ini.Token, tt.baru, tt.ulang), tt.pesan)
	}
	if _, h := akunDB(t, tx); h != hashAwal || !sessionExists(t, tx, lain.Token) {
		t.Fatal("akun/sesi berubah setelah ganti password ditolak")
	}

	baru := strings.Repeat("k", 72)
	if err := a.GantiPassword(t.Context(), ini.Token, baru, baru); err != nil {
		t.Fatalf("ganti password 72 byte: %v", err)
	}
	if _, h := akunDB(t, tx); h == hashAwal || !strings.HasPrefix(h, "$2a$10$") {
		t.Errorf("hash = %q, mau bcrypt cost default", h)
	}
	if !sessionExists(t, tx, ini.Token) || sessionExists(t, tx, lain.Token) {
		t.Error("sesi saat ini harus tetap, sesi lain terhapus")
	}
	if bisaLogin(t, a, testUser, testPass) || !bisaLogin(t, a, testUser, baru) {
		t.Error("login harus pakai password baru")
	}
	wantPesan(t, a.GantiPassword(t.Context(), ini.Token, baru, baru), "Password baru harus beda dari password lama.")
	if err := a.GantiPassword(t.Context(), ini.Token, "tepat-12-byt", "tepat-12-byt"); err != nil {
		t.Errorf("ganti password 12 byte: %v", err)
	}
}

func TestResetPassword(t *testing.T) {
	a, tx, _ := newTestAuth(t)
	ini, lain := duaSesi(t, a)

	pw, err := a.ResetPassword(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[A-Za-z0-9]{20}$`).MatchString(pw) {
		t.Errorf("password = %q, mau 20 huruf/angka", pw)
	}
	if sessionExists(t, tx, ini.Token) || sessionExists(t, tx, lain.Token) {
		t.Error("semua sesi harus terhapus")
	}
	if bisaLogin(t, a, testUser, testPass) || !bisaLogin(t, a, testUser, pw) {
		t.Error("login harus pakai password hasil reset")
	}
	if pw2, _ := a.ResetPassword(t.Context(), ""); pw2 == pw {
		t.Error("password reset tidak acak")
	}

	pw, err = a.ResetPassword(t.Context(), "admin.baru")
	if err != nil {
		t.Fatal(err)
	}
	if u, _ := akunDB(t, tx); u != "admin.baru" || !bisaLogin(t, a, "admin.baru", pw) {
		t.Errorf("--username: akun = %q", u)
	}
	if _, err := a.ResetPassword(t.Context(), "admin baru"); err == nil {
		t.Error("--username tidak valid harus ditolak")
	}

	if _, err := tx.ExecContext(t.Context(), "DELETE FROM akun"); err != nil {
		t.Fatal(err)
	}
	wantPesan(t, func() error { _, err := a.ResetPassword(t.Context(), ""); return err }(), "Akun belum ada di DB, isi --username.")
	if pw, err = a.ResetPassword(t.Context(), "pemilik"); err != nil || !bisaLogin(t, a, "pemilik", pw) {
		t.Errorf("akun belum ada + --username: err = %v", err)
	}
}

// Password (plain maupun hash) tidak pernah masuk log, termasuk saat seed, gagal login, ganti, dan reset.
func TestPasswordTidakMasukLog(t *testing.T) {
	a, tx, _ := newTestAuth(t)
	log := tangkapLog(t)
	ini, _ := duaSesi(t, a)
	_, _ = a.Login(t.Context(), ipA, testUser, "salah-tapi-rahasia")
	_ = a.GantiUsername(t.Context(), ini.Token, "titus2", "salah-lagi-rahasia")
	baru := "password-baru-rahasia"
	if err := a.GantiPassword(t.Context(), ini.Token, baru, baru); err != nil {
		t.Fatal(err)
	}
	pw, err := a.ResetPassword(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	_, hash := akunDB(t, tx)
	_ = a.SiapkanAkun(t.Context(), testUser, hash)
	if _, err := tx.ExecContext(t.Context(), "DELETE FROM akun"); err != nil {
		t.Fatal(err)
	}
	if err := a.SiapkanAkun(t.Context(), testUser, hash); err != nil {
		t.Fatal(err)
	}
	for _, rahasia := range []string{testPass, "salah-tapi-rahasia", "salah-lagi-rahasia", baru, pw, hash, "$2a$"} {
		if strings.Contains(log.String(), rahasia) {
			t.Errorf("log memuat %q:\n%s", rahasia, log)
		}
	}
}
