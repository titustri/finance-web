package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"time"

	"keuangan/internal/config"
	"keuangan/internal/repository"
	"keuangan/internal/service"
)

// resetPassword (F28 lupa password): password acak baru ke stdout (satu baris, sekali), keterangan ke stderr;
// semua sesi dihapus. Tidak butuh login, hanya akses ke server.
func resetPassword(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("reset-password", flag.ContinueOnError)
	fs.SetOutput(stderr)
	username := fs.String("username", "", "sekalian ganti username (wajib kalau akun belum ada)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	time.Local = cfg.Location
	db, err := openDB(ctx, cfg.DatabaseDSN)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	pw, err := service.NewAuth(repository.New(db), service.NewTxFunc(db), cfg.SessionTTL).ResetPassword(ctx, *username)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintln(stderr, "Password baru (catat sekarang, tidak ditampilkan lagi). Semua sesi sudah logout; login lalu ganti lewat menu Profil:")
	_, err = fmt.Fprintln(stdout, pw)
	return err
}
