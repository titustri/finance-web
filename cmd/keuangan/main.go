package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	_ "github.com/go-sql-driver/mysql"

	// Image distroless tidak punya zoneinfo, dibutuhkan untuk TZ dan loc di DSN.
	_ "time/tzdata"

	"keuangan/internal/config"
	"keuangan/internal/handler"
	"keuangan/internal/middleware"
	"keuangan/internal/repository"
	"keuangan/internal/service"
	"keuangan/migrations"
	"keuangan/web"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	if len(os.Args) > 1 {
		var err error
		switch os.Args[1] {
		case "hash-password":
			err = hashPassword(os.Stdin, os.Stdout)
		case "reset-password":
			err = resetPassword(context.Background(), os.Args[2:], os.Stdout, os.Stderr)
		default:
			err = fmt.Errorf("perintah tidak dikenal %q (pilihan: hash-password, reset-password)", os.Args[1])
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	if err := run(); err != nil {
		slog.Error("aplikasi berhenti", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	time.Local = cfg.Location

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := openDB(ctx, cfg.DatabaseDSN)
	if err != nil {
		return err
	}
	defer func() {
		if err := db.Close(); err != nil {
			slog.Error("tutup db", "err", err)
		}
	}()

	if err := migrations.Up(ctx, db); err != nil {
		return err
	}

	render, err := web.NewRenderer()
	if err != nil {
		return err
	}
	q := repository.New(db)
	txFunc := service.NewTxFunc(db)
	auth := service.NewAuth(q, txFunc, cfg.SessionTTL)
	if err := auth.SiapkanAkun(ctx, cfg.Username, cfg.PasswordHash); err != nil {
		return err
	}

	if err := auth.CleanupSessions(ctx); err != nil {
		return err
	}
	var wg sync.WaitGroup
	defer func() {
		stop() // run() bisa keluar karena error listen sebelum ada sinyal.
		wg.Wait()
	}()
	wg.Go(func() { auth.RunSessionCleanup(ctx, time.Hour) })

	rateLimit := middleware.NewRateLimit(render, cfg.TrustedProxies, time.Now)
	importSvc := service.NewImport(q, txFunc)
	backupSvc := service.NewBackup(db)
	wg.Go(func() {
		// Cleanup rate limiter, lockout login, preview import, dan hasil periksa restore (docs/architecture.md bagian Background Job).
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				rateLimit.Cleanup()
				auth.CleanupLockout()
				importSvc.CleanupPreview()
				backupSvc.CleanupPeriksa()
			}
		}
	})

	mux := handler.NewRouter(handler.Deps{
		DB:           db,
		Auth:         auth,
		Rekening:     service.NewRekening(q, txFunc),
		Kategori:     service.NewKategori(q, txFunc),
		Transaksi:    service.NewTransaksi(q, txFunc),
		Planning:     service.NewPlanning(q, txFunc),
		Template:     service.NewPlanningTemplate(q, txFunc),
		Analitik:     service.NewAnalitik(q),
		Belanja:      service.NewBelanja(q, txFunc),
		Backup:       backupSvc,
		Import:       importSvc,
		Render:       render,
		RateLimit:    rateLimit,
		SecureCookie: cfg.Env == "prod",
	})

	srv := newServer(cfg.Addr, mux)

	errCh := make(chan error, 1)
	go func() {
		slog.Info("server jalan", "addr", cfg.Addr, "env", cfg.Env)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("listen: %w", err)
	case <-ctx.Done():
	}

	slog.Info("shutdown")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown server: %w", err)
	}
	if err := <-errCh; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("listen: %w", err)
	}
	return nil
}

func openDB(ctx context.Context, dsn string) (*sql.DB, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, fmt.Errorf("buka db: %w", err)
	}
	db.SetConnMaxLifetime(5 * time.Minute)

	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping db: %w", err)
	}
	return db, nil
}

// newServer: timeout & batas header sesuai docs/architecture.md bagian 7a (anti slowloris).
func newServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}
}
