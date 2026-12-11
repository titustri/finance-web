package service

import (
	"errors"
	"slices"
	"testing"
	"time"
)

func (f transaksiFixture) hitung(t *testing.T, filter FilterHapusMassal) int64 {
	t.Helper()
	n, err := f.s.HitungHapusMassal(t.Context(), filter)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestHapusMassalPerBulanSatuRekening(t *testing.T) {
	f, id := riwayatFixture(t)
	// Bulan lain, tidak ikut terhapus.
	lain := f.masuk(f.bca, 30_000)
	lain.Tanggal = time.Date(2026, 10, 31, 0, 0, 0, 0, time.Local)
	f.mustTransaksi(t, lain)

	filter := FilterHapusMassal{Bulan: tgl(15), RekeningID: f.bca}
	if n := f.hitung(t, filter); n != 3 {
		t.Fatalf("hitung = %d, mau 3 (masukBCA, keluarBCA, transfer keluar)", n)
	}
	n, err := f.s.HapusMassal(t.Context(), filter)
	if err != nil || n != 3 {
		t.Fatalf("HapusMassal = %d, %v; mau 3", n, err)
	}
	// BCA: saldo awal 100.000 + pemasukan Oktober; BNI kehilangan transfer masuk 50.000.
	f.wantSaldo(t, f.bca, 130_000)
	f.wantSaldo(t, f.bni, 15_000)
	h, err := f.s.Riwayat(t.Context(), FilterTransaksi{RekeningID: f.bni}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(h.Items); !sama(got, []int64{id["keluarBNI"], id["masukBNI"]}) {
		t.Errorf("sisa transaksi BNI = %v", got)
	}
	if n := f.hitung(t, FilterHapusMassal{RekeningID: f.bca}); n != 1 {
		t.Errorf("sisa transaksi BCA = %d, mau 1 (Oktober)", n)
	}
}

func TestHapusMassalSaldoMinusRollbackSemua(t *testing.T) {
	f := newTransaksiFixture(t)
	masuk := f.masuk(f.bni, 100_000)
	masuk.Tanggal = time.Date(2026, 10, 5, 0, 0, 0, 0, time.Local)
	f.mustTransaksi(t, masuk)
	keluar := f.keluar(f.bni, 80_000)
	keluar.Tanggal = time.Date(2026, 12, 5, 0, 0, 0, 0, time.Local)
	f.mustTransaksi(t, keluar)
	keluarOkt := f.keluar(f.bni, 1_000)
	keluarOkt.Tanggal = time.Date(2026, 10, 6, 0, 0, 0, 0, time.Local)
	f.mustTransaksi(t, keluarOkt)

	// Hapus Oktober BNI: pemasukan 100.000 hilang, pengeluaran Desember 80.000 tetap -> saldo -80.000.
	var stc ErrSaldoTidakCukup
	_, err := f.s.HapusMassal(t.Context(), FilterHapusMassal{Bulan: masuk.Tanggal, RekeningID: f.bni})
	if !errors.As(err, &stc) || stc.Rekening != "BNI" || stc.Saldo != 19_000 {
		t.Fatalf("err = %v, mau ErrSaldoTidakCukup BNI saldo 19.000", err)
	}
	if n := f.hitung(t, FilterHapusMassal{RekeningID: f.bni}); n != 3 {
		t.Errorf("%d transaksi BNI tersisa, mau 3 (tidak ada yang terhapus)", n)
	}
	f.wantSaldo(t, f.bni, 19_000)
}

// Semua waktu & semua rekening: tidak pernah ditolak saldo; semua rekening kembali ke saldo awal.
// (Menghapus semua transaksi di DB dev, tapi di dalam tx test yang di-rollback.)
func TestHapusMassalSemua(t *testing.T) {
	f, _ := riwayatFixture(t)
	total := f.hitung(t, FilterHapusMassal{})
	if total < 5 {
		t.Fatalf("hitung semua = %d, mau >= 5", total)
	}
	n, err := f.s.HapusMassal(t.Context(), FilterHapusMassal{})
	if err != nil || n != total {
		t.Fatalf("HapusMassal = %d, %v; mau %d", n, err, total)
	}
	if sisa := f.hitung(t, FilterHapusMassal{}); sisa != 0 {
		t.Errorf("sisa %d transaksi", sisa)
	}
	f.wantSaldo(t, f.bca, 100_000)
	f.wantSaldo(t, f.bni, 0)
}

func TestListBulanTransaksi(t *testing.T) {
	f, _ := riwayatFixture(t)
	bulan, err := f.s.ListBulan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i < len(bulan); i++ {
		if !bulan[i].Before(bulan[i-1]) {
			t.Fatalf("bulan tidak urut terbaru dulu / ada duplikat: %v", bulan)
		}
	}
	if !slices.ContainsFunc(bulan, func(b time.Time) bool { return b.Equal(tgl(1)) }) {
		t.Errorf("November 2026 (bulan transaksi fixture) tidak ada di %v", bulan)
	}
}
