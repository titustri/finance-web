package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"

	"keuangan/internal/repository"
)

var (
	ErrKategoriTidakAda        = errors.New("kategori tidak ada")
	ErrKategoriDipakai         = errors.New("kategori masih dipakai transaksi")
	ErrKategoriDipakaiPlanning = errors.New("kategori masih dipakai item planning atau template planning")
)

const mysqlDuplicateEntry = 1062

type Kategori struct {
	q    *repository.Queries
	inTx TxFunc
}

func NewKategori(q *repository.Queries, inTx TxFunc) *Kategori {
	return &Kategori{q: q, inTx: inTx}
}

func normalisasiNamaKategori(nama string) (string, error) {
	nama = strings.TrimSpace(nama)
	switch {
	case nama == "":
		return "", ValidationError{"Nama kategori wajib diisi."}
	case utf8.RuneCountInString(nama) > 100:
		return "", ValidationError{"Nama kategori maksimal 100 karakter."}
	}
	return nama, nil
}

// duplikatError: UNIQUE (jenis, nama) di DB yang menjaga keunikan, termasuk beda huruf besar/kecil
// (collation case-insensitive).
func duplikatError(err error, jenis repository.KategoriJenis, nama string) error {
	var me *mysql.MySQLError
	if errors.As(err, &me) && me.Number == mysqlDuplicateEntry {
		return ValidationError{fmt.Sprintf("Kategori %s %q sudah ada.", jenis, nama)}
	}
	return nil
}

// ListByJenis dipakai halaman kategori dan pilihan kategori di form pemasukan/pengeluaran.
func (s *Kategori) ListByJenis(ctx context.Context, jenis repository.KategoriJenis) ([]repository.Kategori, error) {
	list, err := s.q.ListKategoriByJenis(ctx, jenis)
	if err != nil {
		return nil, fmt.Errorf("list kategori %s: %w", jenis, err)
	}
	return list, nil
}

func (s *Kategori) Get(ctx context.Context, id int64) (repository.Kategori, error) {
	k, err := s.q.GetKategori(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return k, ErrKategoriTidakAda
	}
	if err != nil {
		return k, fmt.Errorf("get kategori %d: %w", id, err)
	}
	return k, nil
}

func validasiJenisKategori(jenis repository.KategoriJenis) error {
	if jenis != repository.KategoriJenisPemasukan && jenis != repository.KategoriJenisPengeluaran {
		return ValidationError{"Jenis kategori harus pemasukan atau pengeluaran."}
	}
	return nil
}

func (s *Kategori) Create(ctx context.Context, nama string, jenis repository.KategoriJenis) (repository.Kategori, error) {
	if err := validasiJenisKategori(jenis); err != nil {
		return repository.Kategori{}, err
	}
	nama, err := normalisasiNamaKategori(nama)
	if err != nil {
		return repository.Kategori{}, err
	}
	id, err := s.q.CreateKategori(ctx, repository.CreateKategoriParams{Nama: nama, Jenis: jenis})
	if dup := duplikatError(err, jenis, nama); dup != nil {
		return repository.Kategori{}, dup
	}
	if err != nil {
		return repository.Kategori{}, fmt.Errorf("buat kategori: %w", err)
	}
	return s.Get(ctx, id)
}

// Update mengganti nama (selalu boleh) dan jenis (hanya kalau kategori belum dipakai
// transaksi, supaya transaksi yang ada tetap cocok jenisnya).
func (s *Kategori) Update(ctx context.Context, id int64, nama string, jenis repository.KategoriJenis) (repository.Kategori, error) {
	if err := validasiJenisKategori(jenis); err != nil {
		return repository.Kategori{}, err
	}
	nama, err := normalisasiNamaKategori(nama)
	if err != nil {
		return repository.Kategori{}, err
	}
	err = s.inTx(ctx, func(q *repository.Queries) error {
		k, err := q.LockKategori(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrKategoriTidakAda
		}
		if err != nil {
			return fmt.Errorf("lock kategori %d: %w", id, err)
		}
		if k.Jenis != jenis {
			n, err := q.CountTransaksiKategori(ctx, sql.NullInt64{Int64: id, Valid: true})
			if err != nil {
				return fmt.Errorf("hitung transaksi kategori %d: %w", id, err)
			}
			if n > 0 {
				return ValidationError{"Jenis kategori tidak bisa diganti karena sudah dipakai transaksi."}
			}
		}
		err = q.UpdateKategori(ctx, repository.UpdateKategoriParams{ID: id, Nama: nama, Jenis: jenis})
		if dup := duplikatError(err, jenis, nama); dup != nil {
			return dup
		}
		if err != nil {
			return fmt.Errorf("update kategori %d: %w", id, err)
		}
		return nil
	})
	if err != nil {
		return repository.Kategori{}, err
	}
	return s.Get(ctx, id)
}

func (s *Kategori) Delete(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(q *repository.Queries) error {
		// Lock supaya tidak ada transaksi baru memakai kategori ini di antara cek dan hapus.
		if _, err := q.LockKategori(ctx, id); errors.Is(err, sql.ErrNoRows) {
			return ErrKategoriTidakAda
		} else if err != nil {
			return fmt.Errorf("lock kategori %d: %w", id, err)
		}
		n, err := q.CountTransaksiKategori(ctx, sql.NullInt64{Int64: id, Valid: true})
		if err != nil {
			return fmt.Errorf("hitung transaksi kategori %d: %w", id, err)
		}
		if n > 0 {
			return ErrKategoriDipakai
		}
		dipakai, err := q.CountPlanningItemKategori(ctx, repository.CountPlanningItemKategoriParams{ID: sql.NullInt64{Int64: id, Valid: true}})
		if err != nil {
			return fmt.Errorf("hitung item planning kategori %d: %w", id, err)
		}
		if dipakai > 0 {
			return ErrKategoriDipakaiPlanning
		}
		if err := q.DeleteKategori(ctx, id); err != nil {
			return fmt.Errorf("hapus kategori %d: %w", id, err)
		}
		return nil
	})
}
