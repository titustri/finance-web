package service

import (
	"errors"
	"testing"
	"time"

	"keuangan/internal/repository"
)

// Fixture: BCA saldo 100.000, BNI saldo 0.
func (f planningFixture) centangSetup(t *testing.T) (keluar, transfer PlanningItem) {
	t.Helper()
	f.mustPlanning(t, bulanTes, 10_000_000)
	return f.mustItem(t, f.itemKeluar("Bayar listrik", 60_000)), f.mustItem(t, f.itemTransfer("Tabungan", 30_000))
}

func (f planningFixture) transaksiByCatatan(t *testing.T, catatan string) []repository.Transaksi {
	t.Helper()
	rows, err := f.tx.QueryContext(t.Context(),
		"SELECT id, jenis, rekening_id, rekening_tujuan_id, kategori_id, jumlah, biaya_admin, tanggal, catatan FROM transaksi WHERE catatan = ? AND rekening_id IN (?, ?)",
		catatan, f.bca, f.bni)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []repository.Transaksi
	for rows.Next() {
		var tr repository.Transaksi
		if err := rows.Scan(&tr.ID, &tr.Jenis, &tr.RekeningID, &tr.RekeningTujuanID, &tr.KategoriID, &tr.Jumlah, &tr.BiayaAdmin, &tr.Tanggal, &tr.Catatan); err != nil {
			t.Fatal(err)
		}
		out = append(out, tr)
	}
	return out
}

func TestCentangPengeluaran(t *testing.T) {
	f := newPlanningFixture(t)
	keluar, _ := f.centangSetup(t)
	tgl := time.Date(2026, 11, 20, 0, 0, 0, 0, time.Local)

	// Nominal & tanggal diubah dari default (rencana 60.000).
	it, err := f.p.Centang(t.Context(), keluar.ID, CentangInput{RekeningID: f.bca, Jumlah: 55_000, Tanggal: tgl})
	if err != nil {
		t.Fatalf("Centang: %v", err)
	}
	if !it.TransaksiID.Valid || it.Realisasi.Int64 != 55_000 || it.Nominal != 60_000 {
		t.Errorf("item = %+v, mau tercentang, realisasi 55.000, rencana tetap 60.000", it)
	}

	trx := f.transaksiByCatatan(t, "Bayar listrik")
	if len(trx) != 1 {
		t.Fatalf("ada %d transaksi, mau tepat 1", len(trx))
	}
	tr := trx[0]
	if tr.ID != it.TransaksiID.Int64 || tr.Jenis != repository.TransaksiJenisPengeluaran || tr.RekeningID != f.bca ||
		tr.KategoriID.Int64 != f.makan || tr.RekeningTujuanID.Valid || tr.Jumlah != 55_000 || !tr.Tanggal.Equal(tgl) {
		t.Errorf("transaksi = %+v", tr)
	}
	f.wantSaldo(t, f.bca, 45_000)

	if _, err := f.p.Centang(t.Context(), keluar.ID, CentangInput{RekeningID: f.bca, Jumlah: 1, Tanggal: tgl}); !errors.Is(err, ErrItemTercentang) {
		t.Errorf("centang dua kali: err = %v, mau ErrItemTercentang", err)
	}
	if n := len(f.transaksiByCatatan(t, "Bayar listrik")); n != 1 {
		t.Errorf("centang dua kali membuat transaksi baru (%d)", n)
	}
}

func TestCentangTransfer(t *testing.T) {
	f := newPlanningFixture(t)
	_, transfer := f.centangSetup(t)

	it, err := f.p.Centang(t.Context(), transfer.ID, CentangInput{RekeningID: f.bca, Jumlah: 30_000, BiayaAdmin: 2_500, Tanggal: hariIni})
	if err != nil {
		t.Fatalf("Centang: %v", err)
	}
	trx := f.transaksiByCatatan(t, "Tabungan")
	if len(trx) != 1 {
		t.Fatalf("ada %d transaksi, mau tepat 1", len(trx))
	}
	tr := trx[0]
	if tr.Jenis != repository.TransaksiJenisTransfer || tr.RekeningID != f.bca || tr.RekeningTujuanID.Int64 != f.bni ||
		tr.KategoriID.Valid || tr.BiayaAdmin != 2_500 || tr.ID != it.TransaksiID.Int64 {
		t.Errorf("transaksi = %+v", tr)
	}
	f.wantSaldo(t, f.bca, 100_000-30_000-2_500)
	f.wantSaldo(t, f.bni, 30_000)
}

func TestCentangDitolak(t *testing.T) {
	tests := []struct {
		name string
		item func(keluar, transfer PlanningItem) PlanningItem
		in   func(f planningFixture) CentangInput
		cek  func(t *testing.T, err error)
	}{
		{
			name: "saldo tidak cukup",
			item: func(k, _ PlanningItem) PlanningItem { return k },
			in: func(f planningFixture) CentangInput {
				return CentangInput{RekeningID: f.bni, Jumlah: 60_000, Tanggal: hariIni}
			},
			cek: func(t *testing.T, err error) { wantSaldoTidakCukup(t, err, "BNI", 0) },
		},
		{
			name: "transfer ke rekening yang sama",
			item: func(_, tr PlanningItem) PlanningItem { return tr },
			in: func(f planningFixture) CentangInput {
				return CentangInput{RekeningID: f.bni, Jumlah: 30_000, Tanggal: hariIni}
			},
			cek: func(t *testing.T, err error) { wantValidasi(t, err, "Rekening asal dan tujuan tidak boleh sama.") },
		},
		{
			name: "rekening sumber kosong (pengeluaran)",
			item: func(k, _ PlanningItem) PlanningItem { return k },
			in:   func(f planningFixture) CentangInput { return CentangInput{Jumlah: 1, Tanggal: hariIni} },
			cek:  func(t *testing.T, err error) { wantValidasi(t, err, "Rekening wajib dipilih.") },
		},
		{
			name: "rekening sumber kosong (transfer)",
			item: func(_, tr PlanningItem) PlanningItem { return tr },
			in:   func(f planningFixture) CentangInput { return CentangInput{Jumlah: 1, Tanggal: hariIni} },
			cek:  func(t *testing.T, err error) { wantValidasi(t, err, "Rekening asal wajib dipilih.") },
		},
		{
			name: "nominal 0",
			item: func(k, _ PlanningItem) PlanningItem { return k },
			in:   func(f planningFixture) CentangInput { return CentangInput{RekeningID: f.bca, Tanggal: hariIni} },
			cek:  func(t *testing.T, err error) { wantValidasi(t, err, "Jumlah harus lebih dari 0.") },
		},
		{
			name: "biaya admin untuk item pengeluaran",
			item: func(k, _ PlanningItem) PlanningItem { return k },
			in: func(f planningFixture) CentangInput {
				return CentangInput{RekeningID: f.bca, Jumlah: 1, BiayaAdmin: 1, Tanggal: hariIni}
			},
			cek: func(t *testing.T, err error) {
				wantValidasi(t, err, "Rekening tujuan dan biaya admin hanya untuk transfer.")
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newPlanningFixture(t)
			keluar, transfer := f.centangSetup(t)
			it := tt.item(keluar, transfer)

			_, err := f.p.Centang(t.Context(), it.ID, tt.in(f))
			tt.cek(t, err)

			got, _ := f.p.GetItem(t.Context(), it.ID)
			if got.TransaksiID.Valid {
				t.Error("item jadi tercentang padahal ditolak")
			}
			if n := len(f.transaksiByCatatan(t, it.Nama)); n != 0 {
				t.Errorf("ada %d transaksi dibuat padahal ditolak", n)
			}
			f.wantSaldo(t, f.bca, 100_000)
			f.wantSaldo(t, f.bni, 0)
		})
	}

	t.Run("item tidak ada", func(t *testing.T) {
		f := newPlanningFixture(t)
		if _, err := f.p.Centang(t.Context(), 999_999_999, CentangInput{RekeningID: f.bca, Jumlah: 1, Tanggal: hariIni}); !errors.Is(err, ErrItemTidakAda) {
			t.Errorf("err = %v", err)
		}
	})
}

func TestUncheck(t *testing.T) {
	t.Run("hapus transaksi, item kembali belum tercentang", func(t *testing.T) {
		f := newPlanningFixture(t)
		keluar, _ := f.centangSetup(t)
		if _, err := f.p.Centang(t.Context(), keluar.ID, CentangInput{RekeningID: f.bca, Jumlah: 60_000, Tanggal: hariIni}); err != nil {
			t.Fatal(err)
		}
		it, err := f.p.Uncheck(t.Context(), keluar.ID)
		if err != nil {
			t.Fatalf("Uncheck: %v", err)
		}
		if it.TransaksiID.Valid || it.Realisasi.Valid {
			t.Errorf("item masih tercentang: %+v", it)
		}
		if n := len(f.transaksiByCatatan(t, "Bayar listrik")); n != 0 {
			t.Errorf("transaksi hasil centang masih ada (%d)", n)
		}
		f.wantSaldo(t, f.bca, 100_000)
	})

	t.Run("tunduk aturan saldo", func(t *testing.T) {
		f := newPlanningFixture(t)
		_, transfer := f.centangSetup(t)
		if _, err := f.p.Centang(t.Context(), transfer.ID, CentangInput{RekeningID: f.bca, Jumlah: 30_000, Tanggal: hariIni}); err != nil {
			t.Fatal(err)
		}
		f.mustTransaksi(t, f.keluar(f.bni, 25_000)) // BNI tinggal 5.000

		_, err := f.p.Uncheck(t.Context(), transfer.ID)
		wantSaldoTidakCukup(t, err, "BNI", 5_000)
		got, _ := f.p.GetItem(t.Context(), transfer.ID)
		if !got.TransaksiID.Valid {
			t.Error("item jadi belum tercentang padahal uncheck ditolak")
		}
		if n := len(f.transaksiByCatatan(t, "Tabungan")); n != 1 {
			t.Errorf("transaksi hasil centang hilang (%d)", n)
		}
	})

	t.Run("item belum tercentang", func(t *testing.T) {
		f := newPlanningFixture(t)
		keluar, _ := f.centangSetup(t)
		if _, err := f.p.Uncheck(t.Context(), keluar.ID); !errors.Is(err, ErrItemBelumTercentang) {
			t.Errorf("err = %v, mau ErrItemBelumTercentang", err)
		}
	})
}

func TestTransaksiHasilCentangLewatRiwayat(t *testing.T) {
	t.Run("hapus dari riwayat: item kembali belum tercentang", func(t *testing.T) {
		f := newPlanningFixture(t)
		keluar, _ := f.centangSetup(t)
		it, err := f.p.Centang(t.Context(), keluar.ID, CentangInput{RekeningID: f.bca, Jumlah: 60_000, Tanggal: hariIni})
		if err != nil {
			t.Fatal(err)
		}
		if err := f.s.Delete(t.Context(), it.TransaksiID.Int64); err != nil {
			t.Fatalf("hapus transaksi lewat riwayat: %v", err)
		}
		got, err := f.p.GetItem(t.Context(), keluar.ID)
		if err != nil || got.TransaksiID.Valid || got.Realisasi.Valid {
			t.Errorf("item = %+v, %v; mau belum tercentang", got, err)
		}
		// Item bisa diedit lagi (F9) dan dicentang ulang.
		if _, err := f.p.UpdateItem(t.Context(), keluar.ID, f.itemKeluar("Bayar listrik", 70_000)); err != nil {
			t.Errorf("edit setelah transaksi dihapus: %v", err)
		}
	})

	t.Run("edit dari riwayat: nominal realisasi ikut", func(t *testing.T) {
		f := newPlanningFixture(t)
		keluar, _ := f.centangSetup(t)
		it, err := f.p.Centang(t.Context(), keluar.ID, CentangInput{RekeningID: f.bca, Jumlah: 60_000, Tanggal: hariIni})
		if err != nil {
			t.Fatal(err)
		}
		in := f.keluar(f.bca, 72_500)
		in.Catatan = "Bayar listrik"
		if _, err := f.s.Update(t.Context(), it.TransaksiID.Int64, in); err != nil {
			t.Fatalf("edit transaksi lewat riwayat: %v", err)
		}
		got, _ := f.p.GetItem(t.Context(), keluar.ID)
		if got.Realisasi.Int64 != 72_500 || got.Nominal != 60_000 || !got.TransaksiID.Valid {
			t.Errorf("item = realisasi %d rencana %d, mau realisasi 72.500 rencana 60.000", got.Realisasi.Int64, got.Nominal)
		}
	})
}
