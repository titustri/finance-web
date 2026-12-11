package handler

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"keuangan/internal/repository"
	"keuangan/internal/service"
	"keuangan/web"
)

func newDashboardRouter(t *testing.T, rekening []repository.Rekening, jumlahTransaksi int) http.Handler {
	t.Helper()
	render, err := web.NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	rek := newFakeRekening()
	for _, r := range rekening {
		rek.data[r.ID] = r
		rek.nextID = max(rek.nextID, r.ID+1)
	}
	trx := &fakeTransaksi{data: map[int64]repository.Transaksi{}}
	for i := range int64(jumlahTransaksi) {
		trx.data[i+1] = repository.Transaksi{ID: i + 1, Jenis: repository.TransaksiJenisPengeluaran, Jumlah: 1_000 * (i + 1), Tanggal: tanggalContoh}
	}
	return NewRouter(Deps{DB: fakePinger{}, Auth: &fakeAuth{}, Rekening: rek, Kategori: newFakeKategori(), Transaksi: trx,
		Analitik: &fakeAnalitik{data: map[string]service.AnalitikBulan{}}, Render: render, RateLimit: tanpaLimit(render)})
}

// fakeAnalitik: data per bulan ("2006-01"); bulan tanpa data = Kosong. Mencatat argumen panggilan.
type fakeAnalitik struct {
	data       map[string]service.AnalitikBulan
	bulan      []time.Time
	trenBulan  time.Time
	trenKatID  int64
	jumlahTren int
	tahun      []int
	surplus    []time.Time
}

// Surplus: 12 bulan berakhir di bulan terpilih, bulan terakhir minus.
func (f *fakeAnalitik) Surplus(_ context.Context, bulan time.Time) (service.SurplusBulanan, error) {
	f.surplus = append(f.surplus, bulan)
	s := service.SurplusBulanan{JumlahMinus: 1, Total: -75_000}
	for i := range 12 {
		s.Titik = append(s.Titik, service.TitikSurplus{Bulan: bulan.AddDate(0, i-11, 0)})
	}
	s.Titik[11].Pengeluaran, s.Titik[11].Selisih = 75_000, -75_000
	return s, nil
}

// Tahunan: tahun 2025 punya pengeluaran, tahun lain kosong.
func (f *fakeAnalitik) Tahunan(_ context.Context, tahun int) (service.HeatmapTahunan, error) {
	f.tahun = append(f.tahun, tahun)
	if tahun != 2025 {
		return service.HeatmapTahunan{Tahun: tahun, Kosong: true}, nil
	}
	h := service.HeatmapTahunan{Tahun: tahun, Total: 1_250_000,
		Baris: []service.BarisHeatmap{{KategoriID: 2, Nama: "Makan", Total: 1_250_000}}}
	h.Baris[0].Sel[0] = service.SelHeatmap{Bulan: time.Date(2025, 1, 1, 0, 0, 0, 0, time.Local), Nilai: 1_250_000, Tingkat: 5, Satu: true}
	return h, nil
}

func (f *fakeAnalitik) Bulan(_ context.Context, bulan time.Time) (service.AnalitikBulan, error) {
	f.bulan = append(f.bulan, bulan)
	a, ok := f.data[bulan.Format(formatKodeBulan)]
	if !ok {
		return service.AnalitikBulan{Kosong: true}, nil
	}
	return a, nil
}

func (f *fakeAnalitik) Tren(_ context.Context, bulan time.Time, kategoriID int64) ([]service.TitikTren, error) {
	f.trenBulan, f.trenKatID = bulan, kategoriID
	f.jumlahTren++
	return []service.TitikTren{{Bulan: bulan, Total: 1_500_000}}, nil
}

// newAnalitikRouter: kategori Gaji (1, pemasukan), Makan (2) & Transport (3) pengeluaran.
func newAnalitikRouter(t *testing.T) (http.Handler, *fakeAnalitik) {
	t.Helper()
	render, err := web.NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	kat := newFakeKategori()
	kat.data[1] = repository.Kategori{ID: 1, Nama: "Gaji", Jenis: repository.KategoriJenisPemasukan}
	kat.data[2] = repository.Kategori{ID: 2, Nama: "Makan", Jenis: repository.KategoriJenisPengeluaran}
	kat.data[3] = repository.Kategori{ID: 3, Nama: "Transport", Jenis: repository.KategoriJenisPengeluaran}
	ana := &fakeAnalitik{data: map[string]service.AnalitikBulan{}}
	h := NewRouter(Deps{DB: fakePinger{}, Auth: &fakeAuth{}, Rekening: newFakeRekening(), Kategori: kat,
		Transaksi: &fakeTransaksi{data: map[int64]repository.Transaksi{}}, Analitik: ana, Render: render, RateLimit: tanpaLimit(render)})
	return h, ana
}

func TestDashboard(t *testing.T) {
	h := newDashboardRouter(t, []repository.Rekening{
		{ID: 1, NamaBank: "BCA", SaldoAwal: 1_250_000},
		{ID: 2, NamaBank: "BNI", NamaRekening: sql.NullString{String: "Gaji", Valid: true}, SaldoAwal: 750_500},
		{ID: 3, NamaBank: "Jago", SaldoAwal: 0},
	}, 3)

	rec := do(h, http.MethodGet, "/", nil, withSession)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || isFragment(body) {
		t.Fatalf("got %d", rec.Code)
	}
	if got := teksElemen(body, "total-saldo"); got != "Rp 2.000.500" {
		t.Errorf("total = %q, mau Rp 2.000.500", got)
	}
	for id, want := range map[string][]string{
		"saldo-rekening-1": {"BCA", "Rp 1.250.000"},
		"saldo-rekening-2": {"BNI", "Gaji", "Rp 750.500"},
		"saldo-rekening-3": {"Jago", "Rp 0"},
	} {
		i := strings.Index(body, `id="`+id+`"`)
		if i < 0 {
			t.Errorf("kartu %s tidak ada", id)
			continue
		}
		kartu := body[i : i+strings.Index(body[i:], "</article>")]
		for _, w := range want {
			if !strings.Contains(kartu, w) {
				t.Errorf("kartu %s tidak berisi %q", id, w)
			}
		}
	}
	for _, want := range []string{"−Rp 3.000", "−Rp 1.000"} {
		if !strings.Contains(body, want) {
			t.Errorf("tidak ada %q", want)
		}
	}
}

func TestDashboardMaks10TransaksiTerakhir(t *testing.T) {
	render, err := web.NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	trx := &limitSpy{fakeTransaksi: &fakeTransaksi{data: map[int64]repository.Transaksi{}}}
	h := NewRouter(Deps{DB: fakePinger{}, Auth: &fakeAuth{}, Rekening: newFakeRekening(), Kategori: newFakeKategori(), Transaksi: trx,
		Analitik: &fakeAnalitik{}, Render: render, RateLimit: tanpaLimit(render)})
	do(h, http.MethodGet, "/", nil, withSession)
	if trx.limit != 10 {
		t.Errorf("limit = %d, mau 10", trx.limit)
	}
}

func TestDashboardKosong(t *testing.T) {
	h := newDashboardRouter(t, nil, 0)
	body := do(h, http.MethodGet, "/", nil, withSession).Body.String()
	if got := teksElemen(body, "total-saldo"); got != "Rp 0" {
		t.Errorf("total = %q, mau Rp 0", got)
	}
	for _, want := range []string{"Belum ada rekening.", "Belum ada transaksi."} {
		if !strings.Contains(body, want) {
			t.Errorf("tidak ada %q", want)
		}
	}
}

func TestDashboardAnalitik(t *testing.T) {
	bulanIni := service.AwalBulan(time.Now())
	h, ana := newAnalitikRouter(t)
	ana.data[bulanIni.Format(formatKodeBulan)] = service.AnalitikBulan{
		Harian: []service.TitikHarian{{Tanggal: bulanIni, Pemasukan: 10_000_000, Pengeluaran: 1_506_500}},
		// Peringkat 1 biaya admin: default tren melewatinya, ambil kategori pertama di ranking (Transport).
		Ranking: []service.BarisRanking{{Nama: service.NamaBiayaAdmin, Total: 6_500, Persen: "50,0%"}, {KategoriID: 3, Nama: "Transport", Total: 6_500, Persen: "50,0%"}},
	}

	body := do(h, http.MethodGet, "/", nil, withSession).Body.String()
	saldo, analitik, terakhir := strings.Index(body, `id="total-saldo"`), strings.Index(body, `id="analitik"`), strings.Index(body, "Transaksi terakhir")
	if saldo < 0 || analitik < saldo || terakhir < analitik {
		t.Errorf("urutan section salah: saldo=%d analitik=%d transaksi terakhir=%d", saldo, analitik, terakhir)
	}
	if len(ana.bulan) != 1 || !ana.bulan[0].Equal(bulanIni) {
		t.Errorf("bulan default = %v, mau %v", ana.bulan, bulanIni)
	}
	if ana.trenKatID != 3 || !ana.trenBulan.Equal(bulanIni) {
		t.Errorf("tren default kategori %d bulan %v, mau 3 (peringkat 1 selain biaya admin)", ana.trenKatID, ana.trenBulan)
	}
	for _, want := range []string{`<option value="3" selected>Transport</option>`, `<option value="2" >Makan</option>`, "Rp 6.500 · 50,0%", "Lihat tabel",
		`<script src="/static/chart.umd.min.js" defer></script>`} {
		if !strings.Contains(body, want) {
			t.Errorf("tidak ada %q", want)
		}
	}
	if strings.Contains(body, `>Gaji</option>`) {
		t.Error("dropdown tren berisi kategori pemasukan")
	}

	if rec := do(h, http.MethodGet, "/?bulan=2026-13", nil, withSession); rec.Code != http.StatusNotFound {
		t.Errorf("bulan invalid: got %d, mau 404", rec.Code)
	}
}

func TestAnalitikGantiBulan(t *testing.T) {
	h, ana := newAnalitikRouter(t)
	ana.data["2026-12"] = service.AnalitikBulan{Harian: []service.TitikHarian{{Tanggal: time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)}}}

	rec := do(h, http.MethodGet, "/analitik?bulan=2026-12", nil, withSession, withHTMX)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.HasPrefix(strings.TrimSpace(body), `<section id="analitik"`) || strings.Contains(body, "total-saldo") {
		t.Fatalf("got %d, mau fragment section analitik saja\n%s", rec.Code, body)
	}
	if !ana.bulan[0].Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)) || !ana.surplus[0].Equal(ana.bulan[0]) {
		t.Errorf("bulan = %v, surplus = %v", ana.bulan, ana.surplus)
	}
	// F21: ikut pemilih bulan, setelah grafik harian.
	harian, surplus := strings.Index(body, `data-chart="harian"`), strings.Index(body, `id="analitik-surplus"`)
	if harian < 0 || surplus < harian || !strings.Contains(body, "1 dari 12 bulan minus") || !strings.Contains(body, "Jan 2026 – Des 2026") {
		t.Errorf("kartu surplus: harian=%d surplus=%d", harian, surplus)
	}
	// Ranking kosong (bulan hanya berisi transfer tanpa biaya admin): tren pakai kategori pengeluaran pertama.
	if ana.trenKatID != 2 || !strings.Contains(body, "Belum ada pengeluaran di Desember 2026.") {
		t.Errorf("tren kategori %d, mau 2 (kategori pertama)", ana.trenKatID)
	}

	body = do(h, http.MethodGet, "/analitik?bulan=2027-01", nil, withSession, withHTMX).Body.String()
	// F21: kartu surplus/minus tetap tampil walau bulan terpilih kosong.
	if !strings.Contains(body, "Belum ada transaksi di Januari 2027.") || strings.Contains(body, `data-chart="harian"`) ||
		!strings.Contains(body, `data-chart="surplus"`) || !strings.Contains(body, "Feb 2026 – Jan 2027") || ana.jumlahTren != 1 {
		t.Errorf("empty state salah (tren dipanggil %dx):\n%s", ana.jumlahTren, body)
	}

	if rec := do(h, http.MethodGet, "/analitik?bulan=2026-12", nil, withSession); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/?bulan=2026-12" {
		t.Errorf("non-htmx: got %d Location=%q", rec.Code, rec.Header().Get("Location"))
	}
	if rec := do(h, http.MethodGet, "/analitik?bulan=abc", nil, withSession, withHTMX); rec.Code != http.StatusNotFound {
		t.Errorf("bulan invalid: got %d, mau 404", rec.Code)
	}
}

func TestAnalitikGantiKategoriTren(t *testing.T) {
	h, ana := newAnalitikRouter(t)
	rec := do(h, http.MethodGet, "/analitik/tren?bulan=2026-12&kategori_id=2", nil, withSession, withHTMX)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.HasPrefix(strings.TrimSpace(body), `<article id="analitik-tren"`) {
		t.Fatalf("got %d\n%s", rec.Code, body)
	}
	if ana.trenKatID != 2 || !ana.trenBulan.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)) {
		t.Errorf("Tren(%v, %d)", ana.trenBulan, ana.trenKatID)
	}
	for _, want := range []string{`<option value="2" selected>Makan</option>`, `data-label="Makan"`, "Rp 1.500.000"} {
		if !strings.Contains(body, want) {
			t.Errorf("tidak ada %q", want)
		}
	}
	for _, q := range []string{"bulan=2026-12&kategori_id=1", "bulan=2026-12&kategori_id=99", "bulan=2026-12&kategori_id=", "bulan=x&kategori_id=2"} {
		if rec := do(h, http.MethodGet, "/analitik/tren?"+q, nil, withSession, withHTMX); rec.Code != http.StatusNotFound {
			t.Errorf("%s: got %d, mau 404", q, rec.Code)
		}
	}
}

func TestDashboardHeatmap(t *testing.T) {
	h, ana := newAnalitikRouter(t)
	body := do(h, http.MethodGet, "/", nil, withSession).Body.String()
	analitik, heatmap, terakhir := strings.Index(body, `id="analitik"`), strings.Index(body, `id="heatmap"`), strings.Index(body, "Transaksi terakhir")
	if analitik < 0 || heatmap < analitik || terakhir < heatmap {
		t.Errorf("heatmap harus di bawah section analitik F14: analitik=%d heatmap=%d transaksi terakhir=%d", analitik, heatmap, terakhir)
	}
	if tahunIni := time.Now().Year(); len(ana.tahun) != 1 || ana.tahun[0] != tahunIni {
		t.Errorf("tahun default = %v, mau %d", ana.tahun, tahunIni)
	}
	if !strings.Contains(body, fmt.Sprintf("Belum ada pengeluaran di %d.", time.Now().Year())) {
		t.Error("empty state tahun tanpa pengeluaran tidak tampil")
	}

	if body := do(h, http.MethodGet, "/?tahun=2025", nil, withSession).Body.String(); !strings.Contains(body, "Makan · Jan 2025 · Rp 1.250.000") {
		t.Error("?tahun=2025 tidak dipakai heatmap")
	}
	for _, q := range []string{"abc", "1800", "20255"} {
		if rec := do(h, http.MethodGet, "/?tahun="+q, nil, withSession); rec.Code != http.StatusNotFound {
			t.Errorf("tahun %q: got %d, mau 404", q, rec.Code)
		}
	}
}

func TestAnalitikGantiTahun(t *testing.T) {
	h, ana := newAnalitikRouter(t)
	rec := do(h, http.MethodGet, "/analitik/tahunan?tahun=2025", nil, withSession, withHTMX)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.HasPrefix(strings.TrimSpace(body), `<section id="heatmap"`) ||
		strings.Contains(body, `id="analitik"`) || strings.Contains(body, "total-saldo") {
		t.Fatalf("got %d, mau fragment heatmap saja\n%s", rec.Code, body)
	}
	for _, want := range []string{"heat-satu", `hx-get="/analitik/tahunan?tahun=2024"`, `hx-get="/analitik/tahunan?tahun=2026"`} {
		if !strings.Contains(body, want) {
			t.Errorf("tidak ada %q", want)
		}
	}
	if len(ana.bulan) != 0 {
		t.Error("ganti tahun ikut menghitung ulang analitik bulanan")
	}

	if rec := do(h, http.MethodGet, "/analitik/tahunan?tahun=2025", nil, withSession); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/?tahun=2025" {
		t.Errorf("non-htmx: got %d Location=%q", rec.Code, rec.Header().Get("Location"))
	}
	if rec := do(h, http.MethodGet, "/analitik/tahunan?tahun=x", nil, withSession, withHTMX); rec.Code != http.StatusNotFound {
		t.Errorf("tahun invalid: got %d, mau 404", rec.Code)
	}
}
