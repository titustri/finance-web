package service

import (
	"database/sql"
	"errors"
	"strings"
	"testing"

	"keuangan/internal/repository"
)

const (
	pemasukan   = repository.KategoriJenisPemasukan
	pengeluaran = repository.KategoriJenisPengeluaran
)

func newTestKategori(t *testing.T) (*Kategori, *sql.Tx) {
	t.Helper()
	tx, q := testTx(t)
	return NewKategori(q, savepointTx(tx)), tx
}

func mustKategori(t *testing.T, s *Kategori, nama string, jenis repository.KategoriJenis) repository.Kategori {
	t.Helper()
	k, err := s.Create(t.Context(), nama, jenis)
	if err != nil {
		t.Fatalf("Create %s/%s: %v", jenis, nama, err)
	}
	return k
}

// pakaiKategori: transaksi langsung ke DB karena fitur transaksi (F4/F5) belum ada.
func pakaiKategori(t *testing.T, tx *sql.Tx, k repository.Kategori) {
	t.Helper()
	res, err := tx.ExecContext(t.Context(), "INSERT INTO rekening (nama_bank, saldo_awal) VALUES ('Tes', 1000000)")
	if err != nil {
		t.Fatal(err)
	}
	rekID, _ := res.LastInsertId()
	_, err = tx.ExecContext(t.Context(),
		"INSERT INTO transaksi (jenis, rekening_id, kategori_id, jumlah, tanggal) VALUES (?, ?, ?, 1000, CURDATE())",
		string(k.Jenis), rekID, k.ID)
	if err != nil {
		t.Fatal(err)
	}
}

func wantValidasi(t *testing.T, err error, want string) {
	t.Helper()
	var ve ValidationError
	if !errors.As(err, &ve) || ve.Pesan != want {
		t.Errorf("err = %v, mau ValidationError %q", err, want)
	}
}

func TestCreateKategori(t *testing.T) {
	s, _ := newTestKategori(t)
	k := mustKategori(t, s, "  Gaji Tes ", pemasukan)
	if k.ID == 0 || k.Nama != "Gaji Tes" || k.Jenis != pemasukan {
		t.Errorf("kategori salah: %+v", k)
	}
}

func TestValidasiKategori(t *testing.T) {
	s, _ := newTestKategori(t)
	k := mustKategori(t, s, "Makan Tes", pengeluaran)

	tests := []struct {
		name  string
		nama  string
		jenis repository.KategoriJenis
		want  string
	}{
		{"nama kosong", "  ", pemasukan, "Nama kategori wajib diisi."},
		{"nama kepanjangan", strings.Repeat("a", 101), pemasukan, "Nama kategori maksimal 100 karakter."},
		{"jenis transfer", "Admin", "transfer", "Jenis kategori harus pemasukan atau pengeluaran."},
		{"jenis kosong", "Admin", "", "Jenis kategori harus pemasukan atau pengeluaran."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := s.Create(t.Context(), tt.nama, tt.jenis)
			wantValidasi(t, err, tt.want)
		})
	}
	t.Run("rename nama kosong", func(t *testing.T) {
		_, err := s.Update(t.Context(), k.ID, " ", k.Jenis)
		wantValidasi(t, err, "Nama kategori wajib diisi.")
	})
}

func TestKategoriUnikPerJenis(t *testing.T) {
	s, _ := newTestKategori(t)
	mustKategori(t, s, "Bonus Tes", pemasukan)

	_, err := s.Create(t.Context(), "Bonus Tes", pemasukan)
	wantValidasi(t, err, `Kategori pemasukan "Bonus Tes" sudah ada.`)

	_, err = s.Create(t.Context(), "bonus tes", pemasukan)
	wantValidasi(t, err, `Kategori pemasukan "bonus tes" sudah ada.`)

	if _, err := s.Create(t.Context(), "Bonus Tes", pengeluaran); err != nil {
		t.Errorf("nama sama beda jenis harus boleh: %v", err)
	}

	lain := mustKategori(t, s, "Hadiah Tes", pemasukan)
	_, err = s.Update(t.Context(), lain.ID, "Bonus Tes", pemasukan)
	wantValidasi(t, err, `Kategori pemasukan "Bonus Tes" sudah ada.`)
}

func TestUpdateNamaKategoriYangDipakai(t *testing.T) {
	s, tx := newTestKategori(t)
	k := mustKategori(t, s, "Jajan Tes", pengeluaran)
	pakaiKategori(t, tx, k)

	r, err := s.Update(t.Context(), k.ID, "Jajan & Kopi Tes", pengeluaran)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if r.Nama != "Jajan & Kopi Tes" || r.Jenis != pengeluaran {
		t.Errorf("kategori salah: %+v", r)
	}

	if _, err := s.Update(t.Context(), 999_999_999, "X", pemasukan); !errors.Is(err, ErrKategoriTidakAda) {
		t.Errorf("tidak ada: err = %v", err)
	}
}

func TestDeleteKategori(t *testing.T) {
	s, tx := newTestKategori(t)

	t.Run("tidak dipakai", func(t *testing.T) {
		k := mustKategori(t, s, "Hapus Tes", pemasukan)
		if err := s.Delete(t.Context(), k.ID); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		if _, err := s.Get(t.Context(), k.ID); !errors.Is(err, ErrKategoriTidakAda) {
			t.Errorf("masih ada: err = %v", err)
		}
	})

	t.Run("dipakai transaksi", func(t *testing.T) {
		k := mustKategori(t, s, "Dipakai Tes", pengeluaran)
		pakaiKategori(t, tx, k)
		if err := s.Delete(t.Context(), k.ID); !errors.Is(err, ErrKategoriDipakai) {
			t.Errorf("err = %v, mau ErrKategoriDipakai", err)
		}
		if _, err := s.Get(t.Context(), k.ID); err != nil {
			t.Errorf("ikut terhapus: %v", err)
		}
	})

	t.Run("tidak ada", func(t *testing.T) {
		if err := s.Delete(t.Context(), 999_999_999); !errors.Is(err, ErrKategoriTidakAda) {
			t.Errorf("err = %v, mau ErrKategoriTidakAda", err)
		}
	})
}

func TestListKategoriPerJenis(t *testing.T) {
	s, _ := newTestKategori(t)
	masuk := mustKategori(t, s, "Masuk Tes", pemasukan)
	keluar := mustKategori(t, s, "Keluar Tes", pengeluaran)

	for _, tc := range []struct {
		jenis      repository.KategoriJenis
		ada, bukan int64
	}{
		{pemasukan, masuk.ID, keluar.ID},
		{pengeluaran, keluar.ID, masuk.ID},
	} {
		list, err := s.ListByJenis(t.Context(), tc.jenis)
		if err != nil {
			t.Fatal(err)
		}
		ada := false
		for _, k := range list {
			if k.Jenis != tc.jenis || k.ID == tc.bukan {
				t.Errorf("list %s berisi kategori %s: %+v", tc.jenis, k.Jenis, k)
			}
			ada = ada || k.ID == tc.ada
		}
		if !ada {
			t.Errorf("list %s tidak berisi kategori %d", tc.jenis, tc.ada)
		}
	}
}

func TestGantiJenisKategori(t *testing.T) {
	t.Run("belum dipakai: boleh", func(t *testing.T) {
		s, _ := newTestKategori(t)
		k := mustKategori(t, s, "Salah Jenis Tes", pengeluaran)
		r, err := s.Update(t.Context(), k.ID, "Salah Jenis Tes", pemasukan)
		if err != nil {
			t.Fatalf("Update: %v", err)
		}
		if r.Jenis != pemasukan {
			t.Errorf("jenis = %s, mau pemasukan", r.Jenis)
		}
	})

	t.Run("sudah dipakai: ditolak dan data tetap", func(t *testing.T) {
		s, tx := newTestKategori(t)
		k := mustKategori(t, s, "Dipakai Jenis Tes", pengeluaran)
		pakaiKategori(t, tx, k)

		_, err := s.Update(t.Context(), k.ID, "Nama Baru Tes", pemasukan)
		wantValidasi(t, err, "Jenis kategori tidak bisa diganti karena sudah dipakai transaksi.")
		r, _ := s.Get(t.Context(), k.ID)
		if r.Jenis != pengeluaran || r.Nama != "Dipakai Jenis Tes" {
			t.Errorf("data berubah padahal ditolak: %+v", r)
		}
	})

	t.Run("nama sudah ada di jenis tujuan: ditolak", func(t *testing.T) {
		s, _ := newTestKategori(t)
		mustKategori(t, s, "Kembar Tes", pemasukan)
		k := mustKategori(t, s, "Kembar Tes", pengeluaran)
		_, err := s.Update(t.Context(), k.ID, "Kembar Tes", pemasukan)
		wantValidasi(t, err, `Kategori pemasukan "Kembar Tes" sudah ada.`)
	})

	t.Run("jenis tidak valid", func(t *testing.T) {
		s, _ := newTestKategori(t)
		k := mustKategori(t, s, "Jenis Aneh Tes", pengeluaran)
		_, err := s.Update(t.Context(), k.ID, "Jenis Aneh Tes", "transfer")
		wantValidasi(t, err, "Jenis kategori harus pemasukan atau pengeluaran.")
	})
}
