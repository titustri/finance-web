package service

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"regexp"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"keuangan/internal/repository"
)

const (
	minPassword = 12
	maxPassword = 72 // batas bcrypt, dalam byte
)

var reUsername = regexp.MustCompile(`^[A-Za-z0-9._-]{3,50}$`)

// SiapkanAkun dipanggil saat start: tabel akun kosong -> isi dari env (wajib ada); sudah ada -> env diabaikan.
func (a *Auth) SiapkanAkun(ctx context.Context, username, passwordHash string) error {
	_, err := a.q.GetAkun(ctx)
	switch {
	case err == nil:
		if username != "" || passwordHash != "" {
			slog.InfoContext(ctx, "APP_USERNAME/APP_PASSWORD_HASH diabaikan, akun sudah ada di DB")
		}
		return nil
	case !errors.Is(err, sql.ErrNoRows):
		return fmt.Errorf("baca akun: %w", err)
	case username == "" || passwordHash == "":
		return errors.New("akun belum ada di DB: APP_USERNAME dan APP_PASSWORD_HASH wajib diisi saat start pertama")
	}
	if err := a.q.CreateAkun(ctx, repository.CreateAkunParams{Username: username, PasswordHash: passwordHash}); err != nil {
		return fmt.Errorf("buat akun: %w", err)
	}
	slog.InfoContext(ctx, "akun dibuat dari APP_USERNAME/APP_PASSWORD_HASH", "username", username)
	return nil
}

// Username akun sekarang (halaman Profil).
func (a *Auth) Username(ctx context.Context) (string, error) {
	akun, err := a.q.GetAkun(ctx)
	if err != nil {
		return "", fmt.Errorf("baca akun: %w", err)
	}
	return akun.Username, nil
}

func validasiUsername(u string) error {
	if !reUsername.MatchString(u) {
		return ValidationError{Pesan: "Username 3–50 karakter, hanya huruf, angka, titik, minus, dan underscore."}
	}
	return nil
}

// GantiUsername wajib password sekarang. Sukses: semua sesi selain token (sesi saat ini) dihapus.
func (a *Auth) GantiUsername(ctx context.Context, token, usernameBaru, passwordSekarang string) error {
	usernameBaru = strings.TrimSpace(usernameBaru)
	if err := validasiUsername(usernameBaru); err != nil {
		return err
	}
	return a.inTx(ctx, func(q *repository.Queries) error {
		akun, err := q.GetAkunForUpdate(ctx)
		if err != nil {
			return fmt.Errorf("kunci akun: %w", err)
		}
		if usernameBaru == akun.Username {
			return ValidationError{Pesan: "Username baru sama dengan username sekarang."}
		}
		if bcrypt.CompareHashAndPassword([]byte(akun.PasswordHash), []byte(passwordSekarang)) != nil {
			return ValidationError{Pesan: "Password sekarang salah."}
		}
		return simpanAkun(ctx, q, usernameBaru, akun.PasswordHash, token)
	})
}

// GantiPassword tanpa password sekarang (keputusan user, lihat Keputusan F28). Sukses: sesi lain dihapus.
func (a *Auth) GantiPassword(ctx context.Context, token, baru, ulang string) error {
	switch {
	case len(baru) < minPassword:
		return ValidationError{Pesan: "Password minimal 12 karakter."}
	case len(baru) > maxPassword:
		return ValidationError{Pesan: "Password maksimal 72 byte (huruf non-Latin dan emoji dihitung lebih dari 1)."}
	case ulang != baru:
		return ValidationError{Pesan: "Ulangi password tidak sama."}
	}
	return a.inTx(ctx, func(q *repository.Queries) error {
		akun, err := q.GetAkunForUpdate(ctx)
		if err != nil {
			return fmt.Errorf("kunci akun: %w", err)
		}
		if bcrypt.CompareHashAndPassword([]byte(akun.PasswordHash), []byte(baru)) == nil {
			return ValidationError{Pesan: "Password baru harus beda dari password lama."}
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(baru), bcrypt.DefaultCost)
		if err != nil {
			return fmt.Errorf("hash password: %w", err)
		}
		return simpanAkun(ctx, q, akun.Username, string(hash), token)
	})
}

func simpanAkun(ctx context.Context, q *repository.Queries, username, hash, token string) error {
	if err := q.UpdateAkun(ctx, repository.UpdateAkunParams{Username: username, PasswordHash: hash}); err != nil {
		return fmt.Errorf("update akun: %w", err)
	}
	if err := q.DeleteSessionsKecuali(ctx, hashToken(token)); err != nil {
		return fmt.Errorf("hapus sesi lain: %w", err)
	}
	return nil
}

// ResetPassword (subcommand reset-password): password acak 20 karakter, semua sesi dihapus. usernameBaru kosong = username
// tetap; wajib diisi kalau akun belum ada. Mengembalikan password baru untuk dicetak sekali.
func (a *Auth) ResetPassword(ctx context.Context, usernameBaru string) (string, error) {
	if usernameBaru != "" {
		if err := validasiUsername(usernameBaru); err != nil {
			return "", err
		}
	}
	const huruf = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	pw := make([]byte, 20)
	for i := range pw {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(huruf))))
		if err != nil {
			return "", fmt.Errorf("generate password: %w", err)
		}
		pw[i] = huruf[n.Int64()]
	}
	hash, err := bcrypt.GenerateFromPassword(pw, bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	err = a.inTx(ctx, func(q *repository.Queries) error {
		akun, err := q.GetAkunForUpdate(ctx)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			if usernameBaru == "" {
				return ValidationError{Pesan: "Akun belum ada di DB, isi --username."}
			}
			err = q.CreateAkun(ctx, repository.CreateAkunParams{Username: usernameBaru, PasswordHash: string(hash)})
		case err != nil:
			return fmt.Errorf("kunci akun: %w", err)
		default:
			if usernameBaru == "" {
				usernameBaru = akun.Username
			}
			err = q.UpdateAkun(ctx, repository.UpdateAkunParams{Username: usernameBaru, PasswordHash: string(hash)})
		}
		if err != nil {
			return fmt.Errorf("simpan akun: %w", err)
		}
		if err := q.DeleteAllSessions(ctx); err != nil {
			return fmt.Errorf("hapus semua sesi: %w", err)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return string(pw), nil
}
