package service

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"keuangan/internal/repository"
)

var ErrRekeningTidakAda = errors.New("rekening tidak ada")

// ErrSaldoTidakCukup: operasi ditolak karena saldo Rekening akan < 0.
// Rekening berisi label "Bank · nama/nomor rekening" supaya dua rekening di bank sama bisa dibedakan.
// Saldo adalah saldo sebelum operasi (yang tetap berlaku karena di-rollback).
type ErrSaldoTidakCukup struct {
	Rekening string
	Saldo    int64
}

func (e ErrSaldoTidakCukup) Error() string {
	return fmt.Sprintf("saldo %s tidak cukup (saldo: %d)", e.Rekening, e.Saldo)
}

// ubahSaldo menjalankan tulis() untuk perubahan yang memengaruhi saldo, sesuai
// docs/architecture.md "Perhitungan & Aturan Saldo". Harus dipanggil di dalam TxFunc:
//  1. kunci semua rekening terdampak FOR UPDATE, urut id (hindari deadlock)
//  2. tulis perubahan
//  3. hitung ulang saldo rekening terdampak
//  4. ada yang < 0 -> ErrSaldoTidakCukup (caller me-rollback lewat TxFunc)
func ubahSaldo(ctx context.Context, q *repository.Queries, ids []int64, tulis func() error) error {
	ids = slices.Clone(ids)
	slices.Sort(ids)
	ids = slices.Compact(ids)

	rekening, err := q.LockRekening(ctx, ids)
	if err != nil {
		return fmt.Errorf("lock rekening: %w", err)
	}
	if len(rekening) != len(ids) {
		return ErrRekeningTidakAda
	}

	sebelum := make([]int64, len(rekening))
	for i, r := range rekening {
		if sebelum[i], err = q.GetSaldoRekening(ctx, r.ID); err != nil {
			return fmt.Errorf("hitung saldo rekening %d: %w", r.ID, err)
		}
	}

	if err := tulis(); err != nil {
		return err
	}

	for i, r := range rekening {
		saldo, err := q.GetSaldoRekening(ctx, r.ID)
		if err != nil {
			return fmt.Errorf("hitung saldo rekening %d: %w", r.ID, err)
		}
		if saldo < 0 {
			return ErrSaldoTidakCukup{Rekening: LabelRekening(r), Saldo: sebelum[i]}
		}
	}
	return nil
}

// LabelRekening: label rekening di dropdown form, pesan saldo, dan template import ("BCA · Tabungan").
func LabelRekening(r repository.Rekening) string {
	if r.NamaRekening.String == "" {
		return r.NamaBank
	}
	return r.NamaBank + " · " + r.NamaRekening.String
}
