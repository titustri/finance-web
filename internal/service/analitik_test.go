package service

import (
	"database/sql"
	"fmt"
	"testing"
	"time"

	"keuangan/internal/repository"
)

func hari(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.Local)
}

// TestAnalitikBulan: zero-fill tanggal, biaya admin masuk pengeluaran, pokok transfer tidak dihitung,
// ranking + persen. Bulan 2097 dibersihkan dulu di dalam tx test supaya data dev tidak ikut terhitung.
func TestAnalitikBulan(t *testing.T) {
	f := newTransaksiFixture(t)
	if _, err := f.tx.ExecContext(t.Context(), "DELETE FROM transaksi WHERE tanggal >= '2096-01-01'"); err != nil {
		t.Fatal(err)
	}
	a := NewAnalitik(f.q)
	masuk := f.masuk(f.bca, 500_000)
	masuk.Tanggal = hari(2097, 2, 3)
	f.mustTransaksi(t, masuk)
	for _, k := range []struct {
		jumlah  int64
		tanggal time.Time
	}{{20_000, hari(2097, 2, 3)}, {30_000, hari(2097, 2, 10)}, {5_000, hari(2097, 3, 1)}, {7_000, hari(2097, 1, 31)}} {
		in := f.keluar(f.bca, k.jumlah)
		in.Tanggal = k.tanggal
		f.mustTransaksi(t, in)
	}
	f.mustTransaksi(t, TransaksiInput{Jenis: repository.TransaksiJenisTransfer, RekeningID: f.bca, RekeningTujuanID: f.bni,
		Jumlah: 100_000, BiayaAdmin: 2_500, Tanggal: hari(2097, 2, 10)})

	got, err := a.Bulan(t.Context(), hari(2097, 2, 14))
	if err != nil {
		t.Fatal(err)
	}
	if got.Kosong || len(got.Harian) != 28 {
		t.Fatalf("Kosong=%v, %d titik, mau 28 (Februari 2097)", got.Kosong, len(got.Harian))
	}
	for i, h := range got.Harian {
		var mauMasuk, mauKeluar int64
		switch i + 1 {
		case 3:
			mauMasuk, mauKeluar = 500_000, 20_000
		case 10:
			mauKeluar = 32_500 // 30.000 + biaya admin 2.500; pokok transfer 100.000 tidak dihitung
		}
		if !h.Tanggal.Equal(hari(2097, 2, i+1)) || h.Pemasukan != mauMasuk || h.Pengeluaran != mauKeluar {
			t.Errorf("titik %d = %+v, mau %d/%d", i+1, h, mauMasuk, mauKeluar)
		}
	}
	mauRanking := []BarisRanking{
		{KategoriID: f.makan, Nama: "Makan Fixture", Total: 50_000, Persen: "95,2%", Lebar: "95.2%"},
		{Nama: NamaBiayaAdmin, Total: 2_500, Persen: "4,8%", Lebar: "4.8%"},
	}
	if fmt.Sprint(got.Ranking) != fmt.Sprint(mauRanking) {
		t.Errorf("ranking = %+v\nmau %+v", got.Ranking, mauRanking)
	}

	kosong, err := a.Bulan(t.Context(), hari(2097, 5, 1))
	if err != nil {
		t.Fatal(err)
	}
	if !kosong.Kosong || len(kosong.Harian) != 31 || len(kosong.Ranking) != 0 {
		t.Errorf("bulan tanpa transaksi: Kosong=%v, %d titik, %d ranking", kosong.Kosong, len(kosong.Harian), len(kosong.Ranking))
	}
}

func TestAnalitikTren(t *testing.T) {
	f := newTransaksiFixture(t)
	if _, err := f.tx.ExecContext(t.Context(), "DELETE FROM transaksi WHERE tanggal >= '2096-01-01'"); err != nil {
		t.Fatal(err)
	}
	for _, k := range []struct {
		jumlah  int64
		tanggal time.Time
	}{
		{1_000, hari(2096, 3, 31)}, // di luar 12 bulan
		{2_000, hari(2096, 4, 1)},  // bulan pertama
		{3_000, hari(2096, 12, 5)},
		{4_000, hari(2096, 12, 20)},
		{5_000, hari(2097, 3, 31)}, // bulan terpilih
		{6_000, hari(2097, 4, 1)},  // sesudah bulan terpilih
	} {
		in := f.keluar(f.bca, k.jumlah)
		in.Tanggal = k.tanggal
		f.mustTransaksi(t, in)
	}
	// Transaksi kategori lain tidak ikut.
	masuk := f.masuk(f.bca, 9_000)
	masuk.Tanggal = hari(2096, 12, 5)
	f.mustTransaksi(t, masuk)

	got, err := NewAnalitik(f.q).Tren(t.Context(), hari(2097, 3, 15), f.makan)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 12 {
		t.Fatalf("%d titik, mau 12", len(got))
	}
	mau := map[time.Time]int64{hari(2096, 4, 1): 2_000, hari(2096, 12, 1): 7_000, hari(2097, 3, 1): 5_000}
	for i, p := range got {
		if !p.Bulan.Equal(hari(2096, 4+time.Month(i), 1)) || p.Total != mau[p.Bulan] {
			t.Errorf("titik %d = %+v, mau total %d", i, p, mau[p.Bulan])
		}
	}
}

func TestSusunRankingLainnya(t *testing.T) {
	var kategori []repository.AnalitikRankingKategoriRow
	for i := range 12 {
		kategori = append(kategori, repository.AnalitikRankingKategoriRow{ID: int64(i + 1), Nama: fmt.Sprint("K", i+1), Total: int64(1200 - i*100)})
	}
	// Total 12 kategori = 7.800; biaya admin 1.000 sama besar dengan K3, ditaruh sesudahnya (urutan ke-4).
	got := susunRanking(kategori, 1_000)
	if len(got) != 11 {
		t.Fatalf("%d baris, mau 10 + Lainnya", len(got))
	}
	if got[2].Nama != "K3" || got[3].Nama != NamaBiayaAdmin {
		t.Errorf("urutan biaya admin salah: %+v", got[:5])
	}
	lainnya := got[10]
	if lainnya.Nama != "Lainnya" || lainnya.KategoriID != 0 || lainnya.Total != 300+200+100 {
		t.Errorf("Lainnya = %+v, mau gabungan K10..K12 = 600", lainnya)
	}
	if got[0].Persen != "13,6%" || lainnya.Persen != "6,8%" { // 1.200/8.800, 600/8.800
		t.Errorf("persen K1=%s Lainnya=%s", got[0].Persen, lainnya.Persen)
	}

	if got := susunRanking(kategori[:10], 0); len(got) != 10 || got[9].Nama != "K10" {
		t.Errorf("tepat 10 baris tidak boleh ada Lainnya: %+v", got)
	}
}

// TestAnalitikTahunan: zero-fill, bulan belum lewat kosong, biaya admin transfer, urutan, tingkat warna,
// #1 termasuk seri, total baris & kolom, dan angka sama dengan ranking F14 untuk bulan yang sama.
func TestAnalitikTahunan(t *testing.T) {
	f := newTransaksiFixture(t)
	if _, err := f.tx.ExecContext(t.Context(), "DELETE FROM transaksi WHERE tanggal >= '2096-01-01'"); err != nil {
		t.Fatal(err)
	}
	transport := mustKategori(t, NewKategori(f.q, savepointTx(f.tx)), "Transport Tahunan Tes", pengeluaran).ID
	a := NewAnalitik(f.q)
	a.now = func() time.Time { return time.Date(2097, 6, 15, 10, 0, 0, 0, time.Local) }

	masuk := f.masuk(f.bca, 500_000)
	masuk.Tanggal = hari(2097, 1, 2)
	f.mustTransaksi(t, masuk)
	for _, k := range []struct {
		kategori int64
		jumlah   int64
		tanggal  time.Time
	}{
		{f.makan, 100_000, hari(2097, 1, 10)},
		{f.makan, 30_000, hari(2097, 3, 5)},
		{transport, 50_000, hari(2097, 2, 1)},
		{transport, 30_000, hari(2097, 3, 31)},
		{f.makan, 7_000, hari(2096, 12, 31)}, // tahun lain
	} {
		in := f.keluar(f.bca, k.jumlah)
		in.KategoriID, in.Tanggal = k.kategori, k.tanggal
		f.mustTransaksi(t, in)
	}
	f.mustTransaksi(t, TransaksiInput{Jenis: repository.TransaksiJenisTransfer, RekeningID: f.bca, RekeningTujuanID: f.bni,
		Jumlah: 10_000, BiayaAdmin: 2_500, Tanggal: hari(2097, 2, 20)})

	h, err := a.Tahunan(t.Context(), 2097)
	if err != nil {
		t.Fatal(err)
	}
	if h.Kosong || len(h.Baris) != 3 {
		t.Fatalf("Kosong=%v, %d baris, mau 3", h.Kosong, len(h.Baris))
	}
	type sel struct {
		nilai   int64
		tingkat int
		satu    bool
	}
	mau := []struct {
		nama  string
		total int64
		sel   map[int]sel // bulan (1-12) -> sel; bulan lain sampai Juni bernilai 0
	}{
		{"Makan Fixture", 130_000, map[int]sel{1: {100_000, 5, true}, 3: {30_000, 2, true}}},
		{"Transport Tahunan Tes", 80_000, map[int]sel{2: {50_000, 3, true}, 3: {30_000, 2, true}}}, // Maret seri -> dua-duanya #1
		{NamaBiayaAdmin, 2_500, map[int]sel{2: {2_500, 1, false}}},
	}
	for i, m := range mau {
		b := h.Baris[i]
		if b.Nama != m.nama || b.Total != m.total {
			t.Errorf("baris %d = %s %d, mau %s %d", i, b.Nama, b.Total, m.nama, m.total)
		}
		for bulan := 1; bulan <= 12; bulan++ {
			got, want := b.Sel[bulan-1], m.sel[bulan]
			if got.Nilai != want.nilai || got.Tingkat != want.tingkat || got.Satu != want.satu ||
				got.Kosong != (bulan > 6) || !got.Bulan.Equal(hari(2097, time.Month(bulan), 1)) {
				t.Errorf("%s bulan %d = %+v, mau %+v kosong=%v", b.Nama, bulan, got, want, bulan > 6)
			}
		}
	}
	for bulan, want := range map[int]int64{1: 100_000, 2: 52_500, 3: 60_000, 6: 0} {
		if got := h.TotalBulan[bulan-1]; got.Nilai != want || got.Kosong {
			t.Errorf("total bulan %d = %+v, mau %d", bulan, got, want)
		}
	}
	if !h.TotalBulan[6].Kosong || h.Total != 212_500 {
		t.Errorf("total Juli kosong=%v, total setahun %d (mau 212.500)", h.TotalBulan[6].Kosong, h.Total)
	}

	// Konsisten dengan ranking F14 untuk bulan yang sama.
	for bulan := 1; bulan <= 3; bulan++ {
		f14, err := a.Bulan(t.Context(), hari(2097, time.Month(bulan), 1))
		if err != nil {
			t.Fatal(err)
		}
		ranking := map[string]int64{}
		for _, r := range f14.Ranking {
			ranking[r.Nama] = r.Total
		}
		for _, b := range h.Baris {
			if v := b.Sel[bulan-1].Nilai; v != ranking[b.Nama] {
				t.Errorf("bulan %d %s: heatmap %d, ranking F14 %d", bulan, b.Nama, v, ranking[b.Nama])
			}
		}
	}

	kosong, err := a.Tahunan(t.Context(), 2098)
	if err != nil {
		t.Fatal(err)
	}
	if !kosong.Kosong || len(kosong.Baris) != 0 {
		t.Errorf("tahun tanpa pengeluaran: %+v", kosong)
	}
}

func TestSusunHeatmapLainnya(t *testing.T) {
	var rows []repository.HeatmapPengeluaranRow
	for i := 1; i <= 16; i++ {
		rows = append(rows, repository.HeatmapPengeluaranRow{KategoriID: int64(i), Nama: sql.NullString{String: fmt.Sprintf("K%02d", i), Valid: true},
			Bulan: 1, Total: int64(100_000 - i*1_000)})
	}
	// K17: total setahun terkecil (ikut "Lainnya") tapi terbesar di Desember.
	rows = append(rows, repository.HeatmapPengeluaranRow{KategoriID: 17, Nama: sql.NullString{String: "K17", Valid: true}, Bulan: 12, Total: 5_000})
	h := susunHeatmap(2096, rows, hari(2097, 1, 1))

	if len(h.Baris) != 16 || h.Baris[14].Nama != "K15" {
		t.Fatalf("%d baris, mau 15 + Lainnya", len(h.Baris))
	}
	lainnya := h.Baris[15]
	if lainnya.Nama != "Lainnya" || lainnya.Total != 84_000+5_000 || lainnya.Sel[0].Nilai != 84_000 {
		t.Errorf("Lainnya = %s total %d Jan %d, mau gabungan K16 (84.000) + K17 (5.000)", lainnya.Nama, lainnya.Total, lainnya.Sel[0].Nilai)
	}
	if !lainnya.Sel[11].Satu || lainnya.Sel[0].Satu || !h.Baris[0].Sel[0].Satu {
		t.Error("#1 Desember (K17 di Lainnya) harus menandai sel Lainnya; #1 Januari tetap K01")
	}
	// Tingkat relatif sel terbesar (K01 Jan 99.000): Lainnya Jan 84.000 -> ceil(4,24) = 5; Des 5.000 -> 1.
	if h.Baris[0].Sel[0].Tingkat != 5 || lainnya.Sel[0].Tingkat != 5 || lainnya.Sel[11].Tingkat != 1 || h.Baris[0].Sel[1].Tingkat != 0 {
		t.Errorf("tingkat: K01 Jan %d, Lainnya Jan %d, Lainnya Des %d, K01 Feb %d",
			h.Baris[0].Sel[0].Tingkat, lainnya.Sel[0].Tingkat, lainnya.Sel[11].Tingkat, h.Baris[0].Sel[1].Tingkat)
	}
	for _, s := range h.Baris[0].Sel {
		if s.Kosong {
			t.Fatal("tahun yang sudah lewat tidak boleh punya bulan kosong")
		}
	}
}

// TestAnalitikSurplus (F21): 12 bulan lintas tahun berakhir di bulan terpilih, zero-fill, biaya admin ikut
// pengeluaran, pokok transfer tidak dihitung, hitung bulan minus, total selisih, tanda bulan berjalan.
func TestAnalitikSurplus(t *testing.T) {
	f := newTransaksiFixture(t)
	if _, err := f.tx.ExecContext(t.Context(), "DELETE FROM transaksi WHERE tanggal >= '2096-01-01'"); err != nil {
		t.Fatal(err)
	}
	tambah := func(in TransaksiInput, tanggal time.Time) {
		in.Tanggal = tanggal
		f.mustTransaksi(t, in)
	}
	tambah(f.masuk(f.bca, 900_000), hari(2096, 2, 29))  // di luar 12 bulan
	tambah(f.masuk(f.bca, 1_000_000), hari(2096, 3, 1)) // bulan pertama: surplus
	tambah(f.keluar(f.bca, 400_000), hari(2096, 3, 31))
	tambah(f.keluar(f.bca, 50_000), hari(2096, 12, 31)) // Desember: minus
	tambah(f.masuk(f.bca, 300_000), hari(2097, 1, 5))   // Januari: minus karena biaya admin
	tambah(f.keluar(f.bca, 290_000), hari(2097, 1, 6))
	tambah(TransaksiInput{Jenis: repository.TransaksiJenisTransfer, RekeningID: f.bca, RekeningTujuanID: f.bni,
		Jumlah: 200_000, BiayaAdmin: 15_000, Tanggal: hari(2097, 1, 7)}, hari(2097, 1, 7))
	tambah(f.masuk(f.bca, 100_000), hari(2097, 2, 28)) // bulan terpilih
	tambah(f.keluar(f.bca, 70_000), hari(2097, 3, 1))  // sesudah bulan terpilih

	a := NewAnalitik(f.q)
	a.now = func() time.Time { return time.Date(2097, 2, 10, 10, 0, 0, 0, time.Local) }
	got, err := a.Surplus(t.Context(), hari(2097, 2, 14))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Titik) != 12 {
		t.Fatalf("%d titik, mau 12", len(got.Titik))
	}
	mau := map[time.Time][3]int64{
		hari(2096, 3, 1):  {1_000_000, 400_000, 600_000},
		hari(2096, 12, 1): {0, 50_000, -50_000},
		hari(2097, 1, 1):  {300_000, 305_000, -5_000}, // 290.000 + admin 15.000; pokok 200.000 tidak dihitung
		hari(2097, 2, 1):  {100_000, 0, 100_000},
	}
	for i, p := range got.Titik {
		m := mau[p.Bulan]
		if !p.Bulan.Equal(hari(2096, 3+time.Month(i), 1)) || p.Pemasukan != m[0] || p.Pengeluaran != m[1] || p.Selisih != m[2] {
			t.Errorf("titik %d = %+v, mau %v", i, p, m)
		}
		if p.Berjalan != (i == 11) {
			t.Errorf("titik %d berjalan = %v", i, p.Berjalan)
		}
	}
	if got.JumlahMinus != 2 || got.Total != 645_000 || !got.AdaBerjalan() {
		t.Errorf("minus %d, total %d, berjalan %v; mau 2, 645.000, true", got.JumlahMinus, got.Total, got.AdaBerjalan())
	}

	lalu, err := a.Surplus(t.Context(), hari(2096, 12, 1))
	if err != nil {
		t.Fatal(err)
	}
	if lalu.AdaBerjalan() || lalu.Titik[0].Bulan != hari(2096, 1, 1) {
		t.Errorf("rentang lalu: berjalan %v, mulai %v", lalu.AdaBerjalan(), lalu.Titik[0].Bulan)
	}
}
