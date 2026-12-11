package service

import (
	"compress/gzip"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"time"

	"keuangan/internal/backup"
	"keuangan/internal/repository"
)

const ttlPeriksaRestore = 30 * time.Minute

// ErrRestoreTidakAda: restore_id tidak dikenal, sudah dipakai, tergeser hasil periksa baru, atau lewat 30 menit.
var ErrRestoreTidakAda = errors.New("hasil periksa restore tidak ada atau kedaluwarsa")

// Backup (F25): download dump .sql.gz dan restore lewat periksa -> konfirmasi. Hasil periksa disimpan di memori,
// maks 1 entri (isinya bisa sampai 200 MB).
type Backup struct {
	db  *sql.DB
	q   *repository.Queries
	now func() time.Time

	mu      sync.Mutex
	periksa *periksaTersimpan
}

type periksaTersimpan struct {
	id     string
	data   *backup.Data
	dibuat time.Time
}

func NewBackup(db *sql.DB) *Backup {
	return &Backup{db: db, q: repository.New(db), now: time.Now}
}

type RingkasanBackup struct {
	ID        string
	Dibuat    time.Time
	Rekening  int
	Transaksi int
	Kategori  int
	Planning  int
	Belanja   int
}

type HasilRestore struct {
	Transaksi int
	Rekening  int
}

// Download menulis dump gzip ke w. Error setelah sebagian data terkirim tidak bisa jadi respons error:
// handler harus memutus koneksi supaya file terpotong (tanpa penutup) dan ditolak saat restore.
func (s *Backup) Download(ctx context.Context, w io.Writer) error {
	gw := gzip.NewWriter(w)
	if err := backup.Dump(ctx, s.db, gw, s.now()); err != nil {
		return err
	}
	if err := gw.Close(); err != nil {
		return fmt.Errorf("tutup gzip: %w", err)
	}
	return nil
}

// Periksa mem-parse file backup terhadap skema DB sekarang tanpa mengubah data. File ditolak -> ValidationError.
func (s *Backup) Periksa(ctx context.Context, r io.Reader) (RingkasanBackup, error) {
	skema, err := backup.BacaSkema(ctx, s.db)
	if err != nil {
		return RingkasanBackup{}, err
	}
	d, err := backup.Parse(r, skema)
	if err != nil {
		var fe backup.ErrFile
		if errors.As(err, &fe) {
			return RingkasanBackup{}, ValidationError{Pesan: fe.Pesan}
		}
		return RingkasanBackup{}, fmt.Errorf("parse backup: %w", err)
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return RingkasanBackup{}, fmt.Errorf("generate restore_id: %w", err)
	}
	ring := RingkasanBackup{ID: hex.EncodeToString(raw), Dibuat: d.Dibuat,
		Rekening: d.Jumlah("rekening"), Transaksi: d.Jumlah("transaksi"), Kategori: d.Jumlah("kategori"),
		Planning: d.Jumlah("planning"), Belanja: d.Jumlah("belanja_plan")}
	s.mu.Lock()
	s.periksa = &periksaTersimpan{id: ring.ID, data: d, dibuat: s.now()}
	s.mu.Unlock()
	return ring, nil
}

// Restore mengganti semua data dengan hasil periksa id (all-or-nothing). Hasil periksa langsung dibuang supaya
// klik ganda tidak me-restore dua kali; kalau gagal, user upload ulang.
func (s *Backup) Restore(ctx context.Context, id string) (HasilRestore, error) {
	s.mu.Lock()
	p := s.periksa
	if p != nil && p.id == id {
		s.periksa = nil
	}
	s.mu.Unlock()
	if p == nil || p.id != id || s.now().Sub(p.dibuat) >= ttlPeriksaRestore {
		return HasilRestore{}, ErrRestoreTidakAda
	}
	if err := backup.Restore(ctx, s.db, p.data); err != nil {
		return HasilRestore{}, err
	}

	// Data backup dianggap sumber kebenaran: saldo minus tidak membatalkan restore, cukup dicatat.
	saldo, err := s.q.ListSaldoRekening(ctx)
	if err != nil {
		slog.Warn("cek saldo setelah restore", "err", err)
	}
	for _, r := range saldo {
		if r.Saldo < 0 {
			slog.Warn("saldo minus setelah restore", "rekening_id", r.ID, "saldo", r.Saldo)
		}
	}
	return HasilRestore{Transaksi: p.data.Jumlah("transaksi"), Rekening: p.data.Jumlah("rekening")}, nil
}

// CleanupPeriksa membuang hasil periksa yang lewat 30 menit; dipanggil background job.
func (s *Backup) CleanupPeriksa() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.periksa != nil && s.now().Sub(s.periksa.dibuat) >= ttlPeriksaRestore {
		s.periksa = nil
		return 1
	}
	return 0
}
