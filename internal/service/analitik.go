package service

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"keuangan/internal/repository"
)

const (
	maksBarisRanking = 10
	maksBarisHeatmap = 15
	NamaBiayaAdmin   = "Biaya admin transfer"
	bulanTren        = 12
	tingkatHeatmap   = 5
)

// Analitik (F14): agregasi read-only dari transaksi; zero-fill, "Lainnya", dan persen dihitung di Go.
type Analitik struct {
	q   *repository.Queries
	now func() time.Time
}

func NewAnalitik(q *repository.Queries) *Analitik {
	return &Analitik{q: q, now: time.Now}
}

// TitikHarian: satu tanggal di grafik harian; tag JSON untuk data grafik di web/static/charts.js.
type TitikHarian struct {
	Tanggal     time.Time `json:"tanggal"`
	Pemasukan   int64     `json:"pemasukan"`
	Pengeluaran int64     `json:"pengeluaran"`
}

type TitikTren struct {
	Bulan time.Time `json:"bulan"`
	Total int64     `json:"total"`
}

// BarisRanking: KategoriID 0 untuk baris "Biaya admin transfer" dan "Lainnya".
// Persen = total / total pengeluaran bulan itu ("45,0%"); Lebar = panjang bar (format CSS).
type BarisRanking struct {
	KategoriID int64
	Nama       string
	Total      int64
	Persen     string
	Lebar      string
}

// AnalitikBulan: Kosong kalau bulan itu tidak punya transaksi sama sekali.
type AnalitikBulan struct {
	Kosong  bool
	Harian  []TitikHarian
	Ranking []BarisRanking
}

func (s *Analitik) Bulan(ctx context.Context, bulan time.Time) (AnalitikBulan, error) {
	dari := AwalBulan(bulan)
	sampai := dari.AddDate(0, 1, 0)
	harian, err := s.q.AnalitikHarian(ctx, repository.AnalitikHarianParams{Dari: dari, Sampai: sampai})
	if err != nil {
		return AnalitikBulan{}, fmt.Errorf("analitik harian: %w", err)
	}
	kategori, err := s.q.AnalitikRankingKategori(ctx, repository.AnalitikRankingKategoriParams{Dari: dari, Sampai: sampai})
	if err != nil {
		return AnalitikBulan{}, fmt.Errorf("ranking kategori: %w", err)
	}
	return susunAnalitik(dari, harian, kategori), nil
}

// Tren: total pengeluaran satu kategori per bulan, 12 bulan yang berakhir di bulan terpilih.
func (s *Analitik) Tren(ctx context.Context, bulan time.Time, kategoriID int64) ([]TitikTren, error) {
	akhir := AwalBulan(bulan)
	dari := akhir.AddDate(0, 1-bulanTren, 0)
	rows, err := s.q.AnalitikTrenKategori(ctx, repository.AnalitikTrenKategoriParams{
		KategoriID: nullInt64(kategoriID), Dari: dari, Sampai: akhir.AddDate(0, 1, 0),
	})
	if err != nil {
		return nil, fmt.Errorf("tren kategori %d: %w", kategoriID, err)
	}
	return isiTren(dari, rows), nil
}

// TitikSurplus: satu bulan di grafik surplus/minus (F21). Berjalan = bulan ini (data belum lengkap).
type TitikSurplus struct {
	Bulan       time.Time `json:"bulan"`
	Pemasukan   int64     `json:"pemasukan"`
	Pengeluaran int64     `json:"pengeluaran"`
	Selisih     int64     `json:"selisih"`
	Berjalan    bool      `json:"berjalan"`
}

// SurplusBulanan (F21): 12 bulan berakhir di bulan terpilih. Total = jumlah selisih 12 bulan.
type SurplusBulanan struct {
	Titik       []TitikSurplus
	JumlahMinus int
	Total       int64
}

// AdaBerjalan: keterangan "* bulan berjalan" hanya kalau bulan ini masuk rentang.
func (s SurplusBulanan) AdaBerjalan() bool {
	return slices.ContainsFunc(s.Titik, func(t TitikSurplus) bool { return t.Berjalan })
}

func (s *Analitik) Surplus(ctx context.Context, bulan time.Time) (SurplusBulanan, error) {
	akhir := AwalBulan(bulan)
	dari := akhir.AddDate(0, 1-bulanTren, 0)
	rows, err := s.q.AnalitikSurplusBulanan(ctx, repository.AnalitikSurplusBulananParams{Dari: dari, Sampai: akhir.AddDate(0, 1, 0)})
	if err != nil {
		return SurplusBulanan{}, fmt.Errorf("surplus bulanan: %w", err)
	}
	return susunSurplus(dari, rows, AwalBulan(s.now())), nil
}

func susunSurplus(dari time.Time, rows []repository.AnalitikSurplusBulananRow, bulanIni time.Time) SurplusBulanan {
	perBulan := make(map[int64]repository.AnalitikSurplusBulananRow, len(rows))
	for _, r := range rows {
		perBulan[r.Bulan] = r
	}
	s := SurplusBulanan{Titik: make([]TitikSurplus, bulanTren)}
	for i := range s.Titik {
		b := dari.AddDate(0, i, 0)
		r := perBulan[int64(b.Year()*100+int(b.Month()))]
		t := TitikSurplus{Bulan: b, Pemasukan: r.Pemasukan, Pengeluaran: r.Pengeluaran, Selisih: r.Pemasukan - r.Pengeluaran, Berjalan: b.Equal(bulanIni)}
		if t.Selisih < 0 {
			s.JumlahMinus++
		}
		s.Total += t.Selisih
		s.Titik[i] = t
	}
	return s
}

func susunAnalitik(dari time.Time, harian []repository.AnalitikHarianRow, kategori []repository.AnalitikRankingKategoriRow) AnalitikBulan {
	a := AnalitikBulan{Kosong: len(harian) == 0}
	perTanggal := make(map[string]repository.AnalitikHarianRow, len(harian))
	var biayaAdmin int64
	for _, h := range harian {
		perTanggal[h.Tanggal.Format(time.DateOnly)] = h
		biayaAdmin += h.BiayaAdmin
	}
	for t := dari; t.Month() == dari.Month(); t = t.AddDate(0, 0, 1) {
		h := perTanggal[t.Format(time.DateOnly)]
		a.Harian = append(a.Harian, TitikHarian{Tanggal: t, Pemasukan: h.Pemasukan, Pengeluaran: h.Pengeluaran + h.BiayaAdmin})
	}
	a.Ranking = susunRanking(kategori, biayaAdmin)
	return a
}

func susunRanking(kategori []repository.AnalitikRankingKategoriRow, biayaAdmin int64) []BarisRanking {
	baris := make([]BarisRanking, 0, len(kategori)+1)
	var total int64
	for _, k := range kategori {
		baris = append(baris, BarisRanking{KategoriID: k.ID, Nama: k.Nama, Total: k.Total})
		total += k.Total
	}
	if biayaAdmin > 0 {
		baris = append(baris, BarisRanking{Nama: NamaBiayaAdmin, Total: biayaAdmin})
		total += biayaAdmin
	}
	baris = urutGabungLainnya(baris, func(b BarisRanking) int64 { return b.Total }, maksBarisRanking, func(sisa []BarisRanking) BarisRanking {
		lainnya := BarisRanking{Nama: "Lainnya"}
		for _, b := range sisa {
			lainnya.Total += b.Total
		}
		return lainnya
	})
	for i := range baris {
		p := permil(baris[i].Total, total)
		baris[i].Persen = persenTeks(p)
		baris[i].Lebar = persenCSS(p)
	}
	return baris
}

func isiTren(dari time.Time, rows []repository.AnalitikTrenKategoriRow) []TitikTren {
	perBulan := make(map[int64]int64, len(rows))
	for _, r := range rows {
		perBulan[r.Bulan] = r.Total
	}
	titik := make([]TitikTren, bulanTren)
	for i := range titik {
		b := dari.AddDate(0, i, 0)
		titik[i] = TitikTren{Bulan: b, Total: perBulan[int64(b.Year()*100+int(b.Month()))]}
	}
	return titik
}

// urutGabungLainnya: aturan baris pengeluaran yang sama untuk ranking F14 & heatmap F16: urut total terbesar
// (stabil, urutan masukan jadi penentu kalau seri); lebih dari maks baris -> sisanya digabung lewat gabung.
func urutGabungLainnya[T any](baris []T, total func(T) int64, maks int, gabung func(sisa []T) T) []T {
	slices.SortStableFunc(baris, func(a, b T) int { return cmp.Compare(total(b), total(a)) })
	if len(baris) > maks {
		baris = append(baris[:maks], gabung(baris[maks:]))
	}
	return baris
}

// SelHeatmap: Tingkat 0 (nilai 0) sampai 5 relatif terhadap sel terbesar setahun.
// Satu = terbesar di bulan itu (semua yang seri ikut). Kosong = bulan belum lewat dan belum ada data.
type SelHeatmap struct {
	Bulan   time.Time
	Nilai   int64
	Tingkat int
	Satu    bool
	Kosong  bool
}

// BarisHeatmap: KategoriID 0 untuk baris "Biaya admin transfer" dan "Lainnya".
type BarisHeatmap struct {
	KategoriID int64
	Nama       string
	Sel        [12]SelHeatmap
	Total      int64
}

// HeatmapTahunan (F16): kategori pengeluaran × Jan–Des. TotalBulan hanya memakai Bulan, Nilai, Kosong.
type HeatmapTahunan struct {
	Tahun      int
	Kosong     bool
	Baris      []BarisHeatmap
	TotalBulan [12]SelHeatmap
	Total      int64
}

// Sebelum & Sesudah: tahun untuk pemilih ‹ ›.
func (h HeatmapTahunan) Sebelum() int { return h.Tahun - 1 }
func (h HeatmapTahunan) Sesudah() int { return h.Tahun + 1 }

func (s *Analitik) Tahunan(ctx context.Context, tahun int) (HeatmapTahunan, error) {
	dari := time.Date(tahun, 1, 1, 0, 0, 0, 0, time.Local)
	rows, err := s.q.HeatmapPengeluaran(ctx, repository.HeatmapPengeluaranParams{Dari: dari, Sampai: dari.AddDate(1, 0, 0)})
	if err != nil {
		return HeatmapTahunan{}, fmt.Errorf("heatmap %d: %w", tahun, err)
	}
	return susunHeatmap(tahun, rows, AwalBulan(s.now())), nil
}

func susunHeatmap(tahun int, rows []repository.HeatmapPengeluaranRow, bulanIni time.Time) HeatmapTahunan {
	h := HeatmapTahunan{Tahun: tahun, Kosong: len(rows) == 0}
	indeks := map[int64]int{}
	var baris []BarisHeatmap
	for _, r := range rows {
		i, ada := indeks[r.KategoriID]
		if !ada {
			nama := r.Nama.String
			if r.KategoriID == 0 {
				nama = NamaBiayaAdmin
			}
			i = len(baris)
			indeks[r.KategoriID] = i
			baris = append(baris, BarisHeatmap{KategoriID: r.KategoriID, Nama: nama})
		}
		baris[i].Sel[r.Bulan-1].Nilai += r.Total
		baris[i].Total += r.Total
	}
	// Urutan saat total seri sama dengan ranking F14: kategori urut nama, biaya admin paling akhir.
	slices.SortFunc(baris, func(a, b BarisHeatmap) int {
		if (a.KategoriID == 0) != (b.KategoriID == 0) {
			if a.KategoriID == 0 {
				return 1
			}
			return -1
		}
		return cmp.Compare(a.Nama, b.Nama)
	})

	// #1 ditentukan sebelum digabung: kalau kategori terbesar bulan itu masuk "Lainnya", sel Lainnya yang ditandai.
	for m := range 12 {
		var maks int64
		for _, b := range baris {
			maks = max(maks, b.Sel[m].Nilai)
		}
		for i := range baris {
			baris[i].Sel[m].Satu = maks > 0 && baris[i].Sel[m].Nilai == maks
		}
	}
	h.Baris = urutGabungLainnya(baris, func(b BarisHeatmap) int64 { return b.Total }, maksBarisHeatmap, func(sisa []BarisHeatmap) BarisHeatmap {
		lainnya := BarisHeatmap{Nama: "Lainnya"}
		for _, b := range sisa {
			for m := range 12 {
				lainnya.Sel[m].Nilai += b.Sel[m].Nilai
				lainnya.Sel[m].Satu = lainnya.Sel[m].Satu || b.Sel[m].Satu
			}
			lainnya.Total += b.Total
		}
		return lainnya
	})

	var maks int64
	for _, b := range h.Baris {
		for _, sel := range b.Sel {
			maks = max(maks, sel.Nilai)
		}
	}
	dari := time.Date(tahun, 1, 1, 0, 0, 0, 0, time.Local)
	for m := range 12 {
		bulan := dari.AddDate(0, m, 0)
		total := &h.TotalBulan[m]
		total.Bulan = bulan
		for i := range h.Baris {
			sel := &h.Baris[i].Sel[m]
			sel.Bulan = bulan
			sel.Kosong = bulan.After(bulanIni) && sel.Nilai == 0
			if sel.Nilai > 0 {
				// ceil(nilai / maks * 5) dengan integer math.
				sel.Tingkat = int((sel.Nilai*tingkatHeatmap + maks - 1) / maks)
			}
			total.Nilai += sel.Nilai
		}
		total.Kosong = bulan.After(bulanIni) && total.Nilai == 0
		h.Total += total.Nilai
	}
	return h
}
