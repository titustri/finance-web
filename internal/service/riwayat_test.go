package service

import (
	"strings"
	"testing"
	"time"

	"keuangan/internal/repository"
)

func tgl(hari int) time.Time { return time.Date(2026, 11, hari, 0, 0, 0, 0, time.Local) }

// riwayatFixture: transaksi di BCA/BNI fixture (rekening baru, jadi filter rekening
// mengisolasi dari data lain di DB).
//
//	1 Nov pemasukan BCA 1.000.000
//	5 Nov pengeluaran BCA 10.000
//	10 Nov transfer BCA -> BNI 50.000
//	15 Nov pemasukan BNI 20.000
//	20 Nov pengeluaran BNI 5.000
func riwayatFixture(t *testing.T) (transaksiFixture, map[string]int64) {
	t.Helper()
	f := newTransaksiFixture(t)
	buat := func(in TransaksiInput, hari int) int64 {
		in.Tanggal = tgl(hari)
		return f.mustTransaksi(t, in)
	}
	return f, map[string]int64{
		"masukBCA":  buat(f.masuk(f.bca, 1_000_000), 1),
		"keluarBCA": buat(f.keluar(f.bca, 10_000), 5),
		"transfer":  buat(f.transfer(f.bca, f.bni, 50_000, 0), 10),
		"masukBNI":  buat(f.masuk(f.bni, 20_000), 15),
		"keluarBNI": buat(f.keluar(f.bni, 5_000), 20),
	}
}

func ids(items []TransaksiItem) []int64 {
	out := make([]int64, len(items))
	for i, it := range items {
		out[i] = it.ID
	}
	return out
}

func sama(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestRiwayatFilter(t *testing.T) {
	f, id := riwayatFixture(t)
	tests := []struct {
		name   string
		filter FilterTransaksi
		want   []string // urut terbaru dulu
	}{
		{"rekening BCA", FilterTransaksi{RekeningID: f.bca}, []string{"transfer", "keluarBCA", "masukBCA"}},
		{"rekening BNI termasuk transfer masuk", FilterTransaksi{RekeningID: f.bni}, []string{"keluarBNI", "masukBNI", "transfer"}},
		{"rekening + jenis", FilterTransaksi{RekeningID: f.bca, Jenis: jenisMasuk}, []string{"masukBCA"}},
		{"rekening + jenis transfer", FilterTransaksi{RekeningID: f.bni, Jenis: repository.TransaksiJenisTransfer}, []string{"transfer"}},
		{"rekening + rentang tanggal (inklusif)", FilterTransaksi{RekeningID: f.bca, Dari: tgl(5), Sampai: tgl(10)}, []string{"transfer", "keluarBCA"}},
		{"rekening + dari saja", FilterTransaksi{RekeningID: f.bni, Dari: tgl(15)}, []string{"keluarBNI", "masukBNI"}},
		{"rekening + sampai saja", FilterTransaksi{RekeningID: f.bca, Sampai: tgl(4)}, []string{"masukBCA"}},
		{"rekening + jenis + rentang", FilterTransaksi{RekeningID: f.bni, Jenis: jenisKeluar, Dari: tgl(1), Sampai: tgl(20)}, []string{"keluarBNI"}},
		// Kategori fixture bernama unik, jadi filter kategori saja sudah terisolasi dari data lain.
		{"kategori saja", FilterTransaksi{KategoriID: f.makan}, []string{"keluarBNI", "keluarBCA"}},
		{"kategori + rekening tanpa transfer", FilterTransaksi{KategoriID: f.makan, RekeningID: f.bca}, []string{"keluarBCA"}},
		{"kategori pemasukan + rentang", FilterTransaksi{KategoriID: f.gaji, Dari: tgl(10)}, []string{"masukBNI"}},
		{"kategori + jenis transfer kosong", FilterTransaksi{KategoriID: f.makan, Jenis: repository.TransaksiJenisTransfer}, nil},
		{"kategori + jenis lain kosong", FilterTransaksi{KategoriID: f.gaji, Jenis: jenisKeluar}, nil},
		{"tidak ada yang cocok", FilterTransaksi{RekeningID: f.bca, Jenis: jenisKeluar, Dari: tgl(6)}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, err := f.s.Riwayat(t.Context(), tt.filter, 1)
			if err != nil {
				t.Fatalf("Riwayat: %v", err)
			}
			var want []int64
			for _, k := range tt.want {
				want = append(want, id[k])
			}
			if got := ids(h.Items); !sama(got, want) {
				t.Errorf("ids = %v, mau %v (%v)", got, want, tt.want)
			}
			if h.Total != int64(len(want)) {
				t.Errorf("Total = %d, mau %d", h.Total, len(want))
			}
		})
	}
}

func TestRiwayatTanpaFilterDanJenisSaja(t *testing.T) {
	f, id := riwayatFixture(t)
	for _, tc := range []struct {
		name   string
		filter FilterTransaksi
		ada    []string
		bukan  []string
	}{
		{"tanpa filter", FilterTransaksi{}, []string{"masukBCA", "keluarBCA", "transfer", "masukBNI", "keluarBNI"}, nil},
		{"jenis pengeluaran", FilterTransaksi{Jenis: jenisKeluar}, []string{"keluarBCA", "keluarBNI"}, []string{"masukBCA", "transfer", "masukBNI"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, err := f.s.Riwayat(t.Context(), tc.filter, 1)
			if err != nil {
				t.Fatal(err)
			}
			// DB dev bisa berisi transaksi lain; cek lewat semua halaman.
			semua := map[int64]bool{}
			for p := 1; p <= h.TotalPage; p++ {
				hp, err := f.s.Riwayat(t.Context(), tc.filter, p)
				if err != nil {
					t.Fatal(err)
				}
				for _, it := range hp.Items {
					semua[it.ID] = true
					if tc.filter.Jenis != "" && it.Jenis != tc.filter.Jenis {
						t.Errorf("transaksi %d jenis %s lolos filter %s", it.ID, it.Jenis, tc.filter.Jenis)
					}
				}
			}
			for _, k := range tc.ada {
				if !semua[id[k]] {
					t.Errorf("%s tidak ada", k)
				}
			}
			for _, k := range tc.bukan {
				if semua[id[k]] {
					t.Errorf("%s seharusnya tersaring", k)
				}
			}
		})
	}
}

func TestRiwayatPaginasi(t *testing.T) {
	f := newTransaksiFixture(t)
	// 45 transaksi: tanggal acak-ish dan beberapa tanggal sama, supaya urutan id ikut teruji.
	for i := range 45 {
		in := f.masuk(f.bni, int64(i+1))
		in.Tanggal = tgl(1 + (i*7)%28)
		f.mustTransaksi(t, in)
	}
	filter := FilterTransaksi{RekeningID: f.bni}

	var semua []TransaksiItem
	for _, tc := range []struct{ page, n int }{{1, 20}, {2, 20}, {3, 5}} {
		h, err := f.s.Riwayat(t.Context(), filter, tc.page)
		if err != nil {
			t.Fatal(err)
		}
		if len(h.Items) != tc.n || h.Total != 45 || h.TotalPage != 3 || h.Page != tc.page {
			t.Errorf("page %d: items=%d total=%d totalPage=%d page=%d", tc.page, len(h.Items), h.Total, h.TotalPage, h.Page)
		}
		semua = append(semua, h.Items...)
	}

	unik := map[int64]bool{}
	for i, it := range semua {
		unik[it.ID] = true
		if i == 0 {
			continue
		}
		prev := semua[i-1]
		if it.Tanggal.After(prev.Tanggal) || (it.Tanggal.Equal(prev.Tanggal) && it.ID > prev.ID) {
			t.Errorf("urutan salah di posisi %d: %v/%d setelah %v/%d", i, it.Tanggal, it.ID, prev.Tanggal, prev.ID)
		}
	}
	if len(unik) != 45 {
		t.Errorf("ada %d transaksi unik dari 3 halaman, mau 45 (ada yang dobel/hilang)", len(unik))
	}

	for _, page := range []int{4, 1_000_000_000} {
		h, err := f.s.Riwayat(t.Context(), filter, page)
		if err != nil || len(h.Items) != 0 {
			t.Errorf("page %d: items=%d err=%v, mau kosong", page, len(h.Items), err)
		}
	}
	h, err := f.s.Riwayat(t.Context(), filter, 0)
	if err != nil || h.Page != 1 || len(h.Items) != 20 {
		t.Errorf("page 0: page=%d items=%d err=%v, mau diperlakukan page 1", h.Page, len(h.Items), err)
	}
}

func TestRiwayatValidasi(t *testing.T) {
	f := newTransaksiFixture(t)
	_, err := f.s.Riwayat(t.Context(), FilterTransaksi{Dari: tgl(10), Sampai: tgl(9)}, 1)
	wantValidasi(t, err, "Tanggal awal tidak boleh setelah tanggal akhir.")
	_, err = f.s.Riwayat(t.Context(), FilterTransaksi{Jenis: "ngasal"}, 1)
	wantValidasi(t, err, "Jenis transaksi tidak valid.")
}

// F27: cari catatan. Semua kasus memakai filter rekening fixture supaya terisolasi dari data lain.
func TestRiwayatCari(t *testing.T) {
	f := newTransaksiFixture(t)
	buat := func(in TransaksiInput, hari int, catatan string) int64 {
		in.Tanggal, in.Catatan = tgl(hari), catatan
		return f.mustTransaksi(t, in)
	}
	id := map[string]int64{
		"motor":  buat(f.masuk(f.bni, 1_000), 1, "Bensin motor"),
		"diskon": buat(f.masuk(f.bni, 1_000), 2, "Diskon 50% bensin"),
		"liter":  buat(f.masuk(f.bni, 1_000), 3, "Beli 500 liter"),
		"kode":   buat(f.masuk(f.bni, 1_000), 4, "kode_promo"),
		"kodeX":  buat(f.masuk(f.bni, 1_000), 5, "kodeXpromo"),
		"slash":  buat(f.masuk(f.bni, 1_000), 6, `folder\data`),
		"tanpa":  buat(f.masuk(f.bni, 1_000), 7, ""),
		"mobil":  buat(f.keluar(f.bca, 10_000), 8, "BENSIN mobil"),
	}
	tests := []struct {
		name   string
		filter FilterTransaksi
		want   []string
	}{
		{"sebagian & tidak case-sensitive", FilterTransaksi{RekeningID: f.bni, Q: "BENS"}, []string{"diskon", "motor"}},
		{"spasi tepi diabaikan", FilterTransaksi{RekeningID: f.bni, Q: "  bensin  "}, []string{"diskon", "motor"}},
		{"% huruf biasa", FilterTransaksi{RekeningID: f.bni, Q: "50%"}, []string{"diskon"}},
		{"_ huruf biasa", FilterTransaksi{RekeningID: f.bni, Q: "kode_promo"}, []string{"kode"}},
		{`\ huruf biasa`, FilterTransaksi{RekeningID: f.bni, Q: `folder\data`}, []string{"slash"}},
		{"kosong = tanpa filter cari", FilterTransaksi{RekeningID: f.bni, Q: ""}, []string{"tanpa", "slash", "kodeX", "kode", "liter", "diskon", "motor"}},
		{"spasi saja = tanpa filter cari", FilterTransaksi{RekeningID: f.bni, Q: "   "}, []string{"tanpa", "slash", "kodeX", "kode", "liter", "diskon", "motor"}},
		{"gabung rekening lain", FilterTransaksi{RekeningID: f.bca, Q: "bensin"}, []string{"mobil"}},
		{"gabung jenis", FilterTransaksi{RekeningID: f.bca, Jenis: jenisMasuk, Q: "bensin"}, nil},
		{"gabung kategori & tanggal", FilterTransaksi{RekeningID: f.bni, KategoriID: f.gaji, Dari: tgl(2), Sampai: tgl(5), Q: "o"}, []string{"kodeX", "kode", "diskon"}},
		{"tidak ada yang cocok", FilterTransaksi{RekeningID: f.bni, Q: "parkir"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, err := f.s.Riwayat(t.Context(), tt.filter, 1)
			if err != nil {
				t.Fatalf("Riwayat: %v", err)
			}
			var want []int64
			for _, k := range tt.want {
				want = append(want, id[k])
			}
			if got := ids(h.Items); !sama(got, want) || h.Total != int64(len(want)) {
				t.Errorf("ids = %v total %d, mau %v (%v)", got, h.Total, want, tt.want)
			}
		})
	}

	t.Run("paginasi ikut filter cari", func(t *testing.T) {
		for i := range 25 {
			buat(f.masuk(f.bni, 1_000), 10+i%10, "Parkir mall")
		}
		h, err := f.s.Riwayat(t.Context(), FilterTransaksi{RekeningID: f.bni, Q: "parkir"}, 2)
		if err != nil || h.Total != 25 || h.TotalPage != 2 || len(h.Items) != 5 {
			t.Errorf("total=%d totalPage=%d items=%d err=%v", h.Total, h.TotalPage, len(h.Items), err)
		}
	})

	t.Run("maks 100 karakter", func(t *testing.T) {
		if _, err := f.s.Riwayat(t.Context(), FilterTransaksi{RekeningID: f.bni, Q: " " + strings.Repeat("é", 100) + " "}, 1); err != nil {
			t.Errorf("100 karakter: %v", err)
		}
		_, err := f.s.Riwayat(t.Context(), FilterTransaksi{RekeningID: f.bni, Q: strings.Repeat("a", 101)}, 1)
		wantValidasi(t, err, "Kata cari maksimal 100 karakter.")
	})
}
