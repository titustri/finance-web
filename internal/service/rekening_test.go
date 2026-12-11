package service

import (
	"database/sql"
	"errors"
	"strings"
	"testing"

	"keuangan/internal/repository"
)

func newTestRekening(t *testing.T) (*Rekening, *sql.Tx) {
	t.Helper()
	tx, q := testTx(t)
	return NewRekening(q, savepointTx(tx)), tx
}

// insertTransaksi langsung ke DB: fitur transaksi (F4-F6) belum ada.
func insertTransaksi(t *testing.T, tx *sql.Tx, jenis string, rekeningID int64, tujuanID any, jumlah, biayaAdmin int64) {
	t.Helper()
	_, err := tx.ExecContext(t.Context(),
		"INSERT INTO transaksi (jenis, rekening_id, rekening_tujuan_id, jumlah, biaya_admin, tanggal) VALUES (?, ?, ?, ?, ?, CURDATE())",
		jenis, rekeningID, tujuanID, jumlah, biayaAdmin)
	if err != nil {
		t.Fatalf("insert transaksi: %v", err)
	}
}

func mustCreate(t *testing.T, s *Rekening, in RekeningInput) int64 {
	t.Helper()
	r, err := s.Create(t.Context(), in)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return r.ID
}

func TestCreateRekening(t *testing.T) {
	s, _ := newTestRekening(t)

	r, err := s.Create(t.Context(), RekeningInput{NamaBank: "  BCA ", NamaRekening: " Tabungan 123 ", SaldoAwal: 1_250_000})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if r.ID == 0 || r.NamaBank != "BCA" || r.NamaRekening.String != "Tabungan 123" || r.SaldoAwal != 1_250_000 {
		t.Errorf("rekening salah: %+v", r)
	}

	t.Run("saldo awal 0 dan nama rekening kosong", func(t *testing.T) {
		r, err := s.Create(t.Context(), RekeningInput{NamaBank: "Mandiri"})
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		if r.SaldoAwal != 0 || r.NamaRekening.Valid {
			t.Errorf("rekening salah: %+v", r)
		}
	})
}

func TestValidasiRekening(t *testing.T) {
	panjang := strings.Repeat("a", 101)
	tests := []struct {
		name string
		in   RekeningInput
		want string
	}{
		{"nama bank kosong", RekeningInput{NamaBank: "   ", SaldoAwal: 1}, "Nama bank wajib diisi."},
		{"saldo awal negatif", RekeningInput{NamaBank: "BCA", SaldoAwal: -1}, "Saldo awal tidak boleh negatif."},
		{"nama bank kepanjangan", RekeningInput{NamaBank: panjang}, "Nama bank maksimal 100 karakter."},
		{"nama rekening kepanjangan", RekeningInput{NamaBank: "BCA", NamaRekening: panjang}, "Nama/nomor rekening maksimal 100 karakter."},
	}
	s, _ := newTestRekening(t)
	id := mustCreate(t, s, RekeningInput{NamaBank: "BCA"})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var ve ValidationError
			if _, err := s.Create(t.Context(), tt.in); !errors.As(err, &ve) || ve.Pesan != tt.want {
				t.Errorf("Create: err = %v, mau %q", err, tt.want)
			}
			if _, err := s.Update(t.Context(), id, tt.in); !errors.As(err, &ve) || ve.Pesan != tt.want {
				t.Errorf("Update: err = %v, mau %q", err, tt.want)
			}
		})
	}
}

func TestUpdateRekening(t *testing.T) {
	s, _ := newTestRekening(t)
	id := mustCreate(t, s, RekeningInput{NamaBank: "BCA", SaldoAwal: 100})

	r, err := s.Update(t.Context(), id, RekeningInput{NamaBank: "BNI", NamaRekening: "Gaji", SaldoAwal: 500})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if r.NamaBank != "BNI" || r.NamaRekening.String != "Gaji" || r.SaldoAwal != 500 {
		t.Errorf("rekening salah: %+v", r)
	}

	if _, err := s.Update(t.Context(), id+1_000_000, RekeningInput{NamaBank: "X"}); !errors.Is(err, ErrRekeningTidakAda) {
		t.Errorf("rekening tidak ada: err = %v", err)
	}
}

func TestEditSaldoAwalTidakBolehBikinSaldoNegatif(t *testing.T) {
	s, tx := newTestRekening(t)
	id := mustCreate(t, s, RekeningInput{NamaBank: "BCA", NamaRekening: "Lama", SaldoAwal: 100_000})
	insertTransaksi(t, tx, "pengeluaran", id, nil, 80_000, 0) // saldo sekarang 20.000

	_, err := s.Update(t.Context(), id, RekeningInput{NamaBank: "BCA", NamaRekening: "Baru", SaldoAwal: 50_000})
	var tc ErrSaldoTidakCukup
	if !errors.As(err, &tc) {
		t.Fatalf("err = %v, mau ErrSaldoTidakCukup", err)
	}
	if tc.Rekening != "BCA · Lama" || tc.Saldo != 20_000 {
		t.Errorf("error = %+v, mau BCA · Lama saldo 20000", tc)
	}

	r, err := s.Get(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	if r.SaldoAwal != 100_000 || r.NamaRekening.String != "Lama" {
		t.Errorf("data berubah padahal ditolak: %+v", r)
	}

	if _, err := s.Update(t.Context(), id, RekeningInput{NamaBank: "BCA", SaldoAwal: 80_000}); err != nil {
		t.Errorf("saldo jadi tepat 0 harus boleh: %v", err)
	}
}

// Rumus PRD F3: saldo awal + pemasukan - pengeluaran - transfer keluar - biaya admin + transfer masuk.
// Dicek di dua query yang memuat rumus ini: GetSaldoRekening (aturan saldo) dan
// ListSaldoRekening (dashboard), plus total di Ringkasan.
func TestRumusSaldo(t *testing.T) {
	s, tx := newTestRekening(t)
	a := mustCreate(t, s, RekeningInput{NamaBank: "A", SaldoAwal: 1_000_000})
	b := mustCreate(t, s, RekeningInput{NamaBank: "B", SaldoAwal: 0})
	c := mustCreate(t, s, RekeningInput{NamaBank: "C", SaldoAwal: 250_000})
	insertTransaksi(t, tx, "pemasukan", a, nil, 500_000, 0)
	insertTransaksi(t, tx, "pengeluaran", a, nil, 200_000, 0)
	insertTransaksi(t, tx, "transfer", a, b, 100_000, 6_500)
	insertTransaksi(t, tx, "transfer", b, a, 50_000, 0)
	insertTransaksi(t, tx, "pengeluaran", b, nil, 10_000, 0)

	want := map[int64]int64{
		a: 1_000_000 + 500_000 - 200_000 - 100_000 - 6_500 + 50_000,
		b: 0 + 100_000 - 50_000 - 10_000,
		c: 250_000, // tanpa transaksi
	}

	q := repository.New(tx)
	for id, w := range want {
		got, err := q.GetSaldoRekening(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		if got != w {
			t.Errorf("GetSaldoRekening(%d) = %d, mau %d", id, got, w)
		}
	}

	r, err := s.Ringkasan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var total int64
	ketemu := 0
	for _, row := range r.Rekening {
		total += row.Saldo
		if w, ok := want[row.ID]; ok {
			ketemu++
			if row.Saldo != w {
				t.Errorf("ListSaldoRekening %s = %d, mau %d", row.NamaBank, row.Saldo, w)
			}
		}
	}
	if ketemu != len(want) {
		t.Errorf("Ringkasan memuat %d dari %d rekening tes", ketemu, len(want))
	}
	if r.Total != total {
		t.Errorf("Total = %d, mau jumlah saldo semua rekening %d", r.Total, total)
	}
}

func TestDeleteRekening(t *testing.T) {
	s, tx := newTestRekening(t)

	t.Run("tanpa transaksi", func(t *testing.T) {
		id := mustCreate(t, s, RekeningInput{NamaBank: "BCA"})
		if err := s.Delete(t.Context(), id); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		if _, err := s.Get(t.Context(), id); !errors.Is(err, ErrRekeningTidakAda) {
			t.Errorf("masih ada: err = %v", err)
		}
	})

	t.Run("masih punya transaksi", func(t *testing.T) {
		asal := mustCreate(t, s, RekeningInput{NamaBank: "Asal", SaldoAwal: 1000})
		tujuan := mustCreate(t, s, RekeningInput{NamaBank: "Tujuan"})
		insertTransaksi(t, tx, "transfer", asal, tujuan, 100, 0)

		for _, id := range []int64{asal, tujuan} {
			if err := s.Delete(t.Context(), id); !errors.Is(err, ErrRekeningDipakai) {
				t.Errorf("rekening %d: err = %v, mau ErrRekeningDipakai", id, err)
			}
			if _, err := s.Get(t.Context(), id); err != nil {
				t.Errorf("rekening %d ikut terhapus: %v", id, err)
			}
		}
	})

	t.Run("tidak ada", func(t *testing.T) {
		if err := s.Delete(t.Context(), 999_999_999); !errors.Is(err, ErrRekeningTidakAda) {
			t.Errorf("err = %v, mau ErrRekeningTidakAda", err)
		}
	})
}

func TestListRekening(t *testing.T) {
	s, _ := newTestRekening(t)
	id := mustCreate(t, s, RekeningInput{NamaBank: "ZZZ Test"})
	list, err := s.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range list {
		if r.ID == id {
			return
		}
	}
	t.Error("rekening baru tidak muncul di list")
}
