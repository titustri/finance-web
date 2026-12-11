package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"keuangan/internal/repository"
)

var (
	ErrRekeningDipakai         = errors.New("rekening masih punya transaksi")
	ErrRekeningDipakaiPlanning = errors.New("rekening masih dipakai item planning atau template planning")
)

// ValidationError berisi pesan untuk user (bahasa Indonesia).
type ValidationError struct {
	Pesan string
}

func (e ValidationError) Error() string { return e.Pesan }

type RekeningInput struct {
	NamaBank     string
	NamaRekening string
	SaldoAwal    int64
}

func (in RekeningInput) normalisasi() (RekeningInput, error) {
	in.NamaBank = strings.TrimSpace(in.NamaBank)
	in.NamaRekening = strings.TrimSpace(in.NamaRekening)
	switch {
	case in.NamaBank == "":
		return in, ValidationError{"Nama bank wajib diisi."}
	case utf8.RuneCountInString(in.NamaBank) > 100:
		return in, ValidationError{"Nama bank maksimal 100 karakter."}
	case utf8.RuneCountInString(in.NamaRekening) > 100:
		return in, ValidationError{"Nama/nomor rekening maksimal 100 karakter."}
	case in.SaldoAwal < 0:
		return in, ValidationError{"Saldo awal tidak boleh negatif."}
	}
	return in, nil
}

type Rekening struct {
	q    *repository.Queries
	inTx TxFunc
}

func NewRekening(q *repository.Queries, inTx TxFunc) *Rekening {
	return &Rekening{q: q, inTx: inTx}
}

func (s *Rekening) List(ctx context.Context) ([]repository.Rekening, error) {
	list, err := s.q.ListRekening(ctx)
	if err != nil {
		return nil, fmt.Errorf("list rekening: %w", err)
	}
	return list, nil
}

// RingkasanSaldo: saldo terhitung tiap rekening dan totalnya (dashboard).
type RingkasanSaldo struct {
	Rekening []repository.ListSaldoRekeningRow
	Total    int64
}

func (s *Rekening) Ringkasan(ctx context.Context) (RingkasanSaldo, error) {
	rows, err := s.q.ListSaldoRekening(ctx)
	if err != nil {
		return RingkasanSaldo{}, fmt.Errorf("list saldo rekening: %w", err)
	}
	r := RingkasanSaldo{Rekening: rows}
	for _, row := range rows {
		r.Total += row.Saldo
	}
	return r, nil
}

func (s *Rekening) Get(ctx context.Context, id int64) (repository.Rekening, error) {
	r, err := s.q.GetRekening(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrRekeningTidakAda
	}
	if err != nil {
		return r, fmt.Errorf("get rekening %d: %w", id, err)
	}
	return r, nil
}

// Saldo terhitung satu rekening tanpa lock (preview F26; angka final dihitung ulang di Transaksi.SesuaikanSaldo).
func (s *Rekening) Saldo(ctx context.Context, id int64) (int64, error) {
	saldo, err := s.q.GetSaldoRekening(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrRekeningTidakAda
	}
	if err != nil {
		return 0, fmt.Errorf("hitung saldo rekening %d: %w", id, err)
	}
	return saldo, nil
}

func (s *Rekening) Create(ctx context.Context, in RekeningInput) (repository.Rekening, error) {
	in, err := in.normalisasi()
	if err != nil {
		return repository.Rekening{}, err
	}
	id, err := s.q.CreateRekening(ctx, repository.CreateRekeningParams{
		NamaBank:     in.NamaBank,
		NamaRekening: nullString(in.NamaRekening),
		SaldoAwal:    in.SaldoAwal,
	})
	if err != nil {
		return repository.Rekening{}, fmt.Errorf("buat rekening: %w", err)
	}
	return s.Get(ctx, id)
}

// Update ikut aturan saldo karena saldo awal bisa diturunkan.
func (s *Rekening) Update(ctx context.Context, id int64, in RekeningInput) (repository.Rekening, error) {
	in, err := in.normalisasi()
	if err != nil {
		return repository.Rekening{}, err
	}
	err = s.inTx(ctx, func(q *repository.Queries) error {
		return ubahSaldo(ctx, q, []int64{id}, func() error {
			err := q.UpdateRekening(ctx, repository.UpdateRekeningParams{
				ID:           id,
				NamaBank:     in.NamaBank,
				NamaRekening: nullString(in.NamaRekening),
				SaldoAwal:    in.SaldoAwal,
			})
			if err != nil {
				return fmt.Errorf("update rekening %d: %w", id, err)
			}
			return nil
		})
	})
	if err != nil {
		return repository.Rekening{}, err
	}
	return s.Get(ctx, id)
}

func (s *Rekening) Delete(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(q *repository.Queries) error {
		// Lock supaya tidak ada transaksi baru masuk di antara cek dan hapus.
		locked, err := q.LockRekening(ctx, []int64{id})
		if err != nil {
			return fmt.Errorf("lock rekening %d: %w", id, err)
		}
		if len(locked) == 0 {
			return ErrRekeningTidakAda
		}
		n, err := q.CountTransaksiRekening(ctx, repository.CountTransaksiRekeningParams{ID: id})
		if err != nil {
			return fmt.Errorf("hitung transaksi rekening %d: %w", id, err)
		}
		if n > 0 {
			return ErrRekeningDipakai
		}
		dipakai, err := q.CountPlanningItemRekening(ctx, repository.CountPlanningItemRekeningParams{ID: sql.NullInt64{Int64: id, Valid: true}})
		if err != nil {
			return fmt.Errorf("hitung item planning rekening %d: %w", id, err)
		}
		if dipakai > 0 {
			return ErrRekeningDipakaiPlanning
		}
		if err := q.DeleteRekening(ctx, id); err != nil {
			return fmt.Errorf("hapus rekening %d: %w", id, err)
		}
		return nil
	})
}

func nullString(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}
