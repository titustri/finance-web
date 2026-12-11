package web

import (
	"database/sql"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"keuangan/internal/importer"
	"keuangan/internal/repository"
	"keuangan/internal/service"
)

var contohTransaksi = repository.GetTransaksiItemRow{
	ID:           9,
	Jenis:        repository.TransaksiJenisPengeluaran,
	Tanggal:      time.Date(2026, 11, 27, 0, 0, 0, 0, time.Local),
	Jumlah:       150_000,
	Catatan:      sql.NullString{String: "Makan siang", Valid: true},
	NamaBank:     "BCA",
	NamaKategori: sql.NullString{String: "Makan", Valid: true},
}

type contohTransaksiForm struct {
	ID                                          int64
	Jenis                                       repository.TransaksiJenis
	RekeningID, RekeningTujuanID, KategoriID    int64
	Jumlah, BiayaAdmin, Tanggal, Catatan, Error string
	Alat                                        bool
	Rekening                                    []repository.Rekening
	Kategori                                    []repository.Kategori
}

func (f contohTransaksiForm) PilihanKategori() contohKategoriSelect {
	return contohKategoriSelect{Jenis: repository.KategoriJenis(f.Jenis), List: f.Kategori, Terpilih: f.KategoriID}
}

type contohKategoriSelect struct {
	Jenis       repository.KategoriJenis
	List        []repository.Kategori
	Terpilih    int64
	Nama, Error string
}

type contohTren struct {
	Bulan        time.Time
	KategoriID   int64
	NamaKategori string
	Kategori     []repository.Kategori
	Titik        []service.TitikTren
}

type contohAnalitik struct {
	Bulan   time.Time
	Data    service.AnalitikBulan
	Tren    contohTren
	Surplus service.SurplusBulanan
}

// contohSurplus: Jan–Des 2026, Maret minus, Desember bulan berjalan.
var contohSurplus = func() service.SurplusBulanan {
	s := service.SurplusBulanan{JumlahMinus: 1, Total: 1_450_000}
	for i := range 12 {
		s.Titik = append(s.Titik, service.TitikSurplus{Bulan: time.Date(2026, time.Month(i+1), 1, 0, 0, 0, 0, time.Local), Berjalan: i == 11})
	}
	s.Titik[0] = service.TitikSurplus{Bulan: s.Titik[0].Bulan, Pemasukan: 2_000_000, Pengeluaran: 500_000, Selisih: 1_500_000}
	s.Titik[2] = service.TitikSurplus{Bulan: s.Titik[2].Bulan, Pengeluaran: 50_000, Selisih: -50_000}
	return s
}()

var (
	contohTrenData = contohTren{Bulan: bulanContoh, KategoriID: 3, NamaKategori: "Makan", Kategori: []repository.Kategori{contohKategori},
		Titik: []service.TitikTren{{Bulan: bulanContoh.AddDate(0, -1, 0), Total: 0}, {Bulan: bulanContoh, Total: 1_500_000}}}
	contohAnalitikData = contohAnalitik{Bulan: bulanContoh, Tren: contohTrenData, Surplus: contohSurplus, Data: service.AnalitikBulan{
		Harian: []service.TitikHarian{{Tanggal: bulanContoh, Pemasukan: 10_000_000, Pengeluaran: 0}, {Tanggal: bulanContoh.AddDate(0, 0, 1), Pemasukan: 0, Pengeluaran: 1_506_500}},
		Ranking: []service.BarisRanking{
			{KategoriID: 3, Nama: "Makan", Total: 1_500_000, Persen: "99,6%"},
			{Nama: service.NamaBiayaAdmin, Total: 6_500, Persen: "0,4%"},
		},
	}}
)

type contohImport struct {
	Langkah int
	Error   string
	Preview service.PreviewImport
	Hasil   service.HasilImport
}

var contohPreview = service.PreviewImport{
	ID: "abc123",
	Baris: []service.BarisPreview{
		{BarisImport: importer.BarisImport{Baris: 2, Tanggal: bulanContoh, Jenis: "pemasukan", Rekening: "BCA · Tabungan", Kategori: "Bonus", Jumlah: 500_000}, KategoriBaru: true},
		{BarisImport: importer.BarisImport{Baris: 3, Tanggal: bulanContoh, Jenis: "pengeluaran", Rekening: "BCA · Tabungan", Kategori: "Makan", Jumlah: 20_000}, KategoriID: 3,
			Peringatan: "Sama persis dengan transaksi yang sudah ada."},
	},
	Saldo:            []service.SaldoPreview{{Rekening: "BCA · Tabungan", Sekarang: 1_250_000, Setelah: 1_730_000}},
	KategoriBaru:     []string{"Bonus (pemasukan)"},
	JumlahPeringatan: 1,
}

var contohPreviewError = service.PreviewImport{
	Baris: []service.BarisPreview{{BarisImport: importer.BarisImport{Baris: 7, TanggalTeks: "kemarin", Jenis: "pengeluaran", Rekening: "BCA",
		Kategori: "Makan", JumlahTeks: "abc", Error: "Tanggal harus sel tanggal atau teks DD/MM/YYYY."}}},
	Saldo:       []service.SaldoPreview{{Rekening: "BNI", Sekarang: 0, Setelah: -1_000}},
	JumlahError: 1,
}

// contohHeatmap: 2026, Makan #1 di Jan (1,2jt tingkat 5), Feb nol, Mar-Des belum lewat.
var contohHeatmap = func() service.HeatmapTahunan {
	h := service.HeatmapTahunan{Tahun: 2026, Total: 1_250_000}
	b := service.BarisHeatmap{KategoriID: 3, Nama: "Makan", Total: 1_250_000}
	for m := range 12 {
		bulan := time.Date(2026, time.Month(m+1), 1, 0, 0, 0, 0, time.Local)
		b.Sel[m] = service.SelHeatmap{Bulan: bulan, Kosong: m >= 2}
		h.TotalBulan[m] = service.SelHeatmap{Bulan: bulan, Kosong: m >= 2}
	}
	b.Sel[0] = service.SelHeatmap{Bulan: b.Sel[0].Bulan, Nilai: 1_250_000, Tingkat: 5, Satu: true}
	h.TotalBulan[0].Nilai = 1_250_000
	h.Baris = []service.BarisHeatmap{b}
	return h
}()

type contohHapusMassal struct {
	Lingkup, Bulan, Konfirmasi, Error string
	RekeningID, Jumlah                int64
	BulanList                         []time.Time
	Rekening                          []repository.Rekening
}

var contohHapusBulan = contohHapusMassal{Lingkup: "bulan", Bulan: "2026-11", RekeningID: 7, Jumlah: 12,
	BulanList: []time.Time{time.Date(2026, 11, 1, 0, 0, 0, 0, time.Local), time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local)},
	Rekening:  []repository.Rekening{contohRekening, contohBNI}}

type contohFilter struct {
	RekeningID, KategoriID int64
	Jenis, Dari, Sampai, Q string
}

func (f contohFilter) Aktif() bool {
	f.Q = ""
	return f != contohFilter{}
}

type contohRiwayat struct {
	Filter  contohFilter
	Halaman struct {
		Items           []repository.GetTransaksiItemRow
		Total           int64
		Page, TotalPage int
	}
	Dari, Sampai     int
	PrevURL, NextURL string
	Error            string
}

var contohRiwayatData = func() contohRiwayat {
	r := contohRiwayat{
		Filter:  contohFilter{RekeningID: 8, Jenis: "transfer"},
		Dari:    21,
		Sampai:  22,
		PrevURL: "/transaksi?page=1&rekening_id=8",
		NextURL: "/transaksi?page=3&rekening_id=8",
	}
	r.Halaman.Items = []repository.GetTransaksiItemRow{contohTransaksi, contohTransfer}
	r.Halaman.Total, r.Halaman.Page, r.Halaman.TotalPage = 45, 2, 3
	return r
}()

var (
	bulanContoh    = time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)
	contohPlanning = service.PlanningDetail{Planning: repository.Planning{ID: 4, Bulan: bulanContoh}}
	contohItem     = repository.GetPlanningItemViewRow{
		ID: 11, SectionID: 30, Nama: "Bayar kontrakan", Grup: repository.NullPlanningItemGrup{PlanningItemGrup: repository.PlanningItemGrupLiving, Valid: true},
		Jenis: repository.PlanningItemJenisPengeluaran, KategoriID: sql.NullInt64{Int64: 3, Valid: true},
		Nominal: 2_500_000, NamaKategori: sql.NullString{String: "Rumah", Valid: true}, Bulan: bulanContoh,
	}
	contohItemTransfer = repository.GetPlanningItemViewRow{
		ID: 12, SectionID: 30, Nama: "Tabungan", Grup: repository.NullPlanningItemGrup{PlanningItemGrup: repository.PlanningItemGrupSaving, Valid: true},
		Jenis: repository.PlanningItemJenisTransfer, RekeningTujuanID: sql.NullInt64{Int64: 8, Valid: true},
		Nominal: 1_000_000, NamaBankTujuan: sql.NullString{String: "BNI", Valid: true},
		TransaksiID: sql.NullInt64{Int64: 99, Valid: true}, Bulan: bulanContoh,
		Realisasi: sql.NullInt64{Int64: 950_000, Valid: true},
	}
)

type contohPlanningGrup struct {
	service.RingkasanGrup
	Items []repository.GetPlanningItemViewRow
}

type contohRingkasan struct {
	service.RingkasanPlanning
	OOB bool
}

type contohSection struct {
	service.Section
	Grup            []contohPlanningGrup
	TemplateBulanan []repository.ListPlanningTemplateRow
	OOB             bool
}

func (s contohSection) PemasukanList() contohPemasukanList {
	return contohPemasukanList{DOMID: fmt.Sprintf("section-%d-pemasukan", s.ID), Total: s.Pemasukan, Baris: s.BarisPemasukan,
		TambahURL: fmt.Sprintf("/planning/section/%d/pemasukan/new", s.ID), Dasar: "/planning/pemasukan/"}
}

type contohPemasukanList struct {
	DOMID            string
	Total            int64
	Baris            any
	TambahURL, Dasar string
}

type contohPemasukanForm struct {
	ID                                           int64
	Aksi, Target, BatalURL, Nama, Nominal, Error string
}

// contohBulanan: section bulanan 30 (template Normal diterapkan); contohEvent: section event 31 ad-hoc.
var (
	contohBulanan = service.Section{
		GetPlanningSectionRow: repository.GetPlanningSectionRow{ID: 30, PlanningID: 4, Tipe: repository.PlanningSectionTipeBulanan, Nama: "Bulanan",
			Pemasukan: 10_000_000, Bulan: bulanContoh, TerapanTemplateID: sql.NullInt64{Int64: 21, Valid: true}, NamaTemplate: sql.NullString{String: "Normal", Valid: true}},
		Ringkasan:      contohRingkasanNormal,
		BarisPemasukan: []service.BarisPemasukan{{ID: 40, SectionID: 30, Nama: "Gaji", Nominal: 10_000_000}},
	}
	contohEvent = service.Section{
		GetPlanningSectionRow: repository.GetPlanningSectionRow{ID: 31, PlanningID: 4, Tipe: repository.PlanningSectionTipeEvent, Nama: "Servis motor",
			Pemasukan: 100_000, Bulan: bulanContoh},
		Ringkasan: service.RingkasanPlanning{Pemasukan: 100_000, Total: 250_000, Sisa: -150_000, Over: true, Lebih: 150_000},
	}
)

var contohRingkasanNormal = service.RingkasanPlanning{
	Pemasukan: 10_000_000, Total: 3_500_000, Sisa: 6_500_000, Terpakai: "35,0%",
	Donut: []service.SegmenGrafik{
		{Kunci: "living", Label: "Living", Nilai: 250, Rupiah: 2_500_000, Persen: "25,0%"},
		{Kunci: "playing", Label: "Playing", Persen: "0,0%"},
		{Kunci: "saving", Label: "Saving", Nilai: 100, Rupiah: 1_000_000, Persen: "10,0%"},
		{Kunci: "sisa", Label: "Sisa", Nilai: 650, Rupiah: 6_500_000, Persen: "65,0%"},
	},
	Bar: []service.SegmenGrafik{
		{Kunci: "pemasukan", Label: "Pemasukan", Nilai: 1000, Rupiah: 10_000_000},
		{Kunci: "rencana", Label: "Rencana", Nilai: 350, Rupiah: 3_500_000},
	},
	Grup: []service.RingkasanGrup{
		{Grup: repository.PlanningItemGrupLiving, Judul: "Living", Total: 2_500_000, Persen: "25,0%"},
		{Grup: repository.PlanningItemGrupPlaying, Judul: "Playing", Persen: "0,0%"},
		{Grup: repository.PlanningItemGrupSaving, Judul: "Saving", Total: 1_000_000, Persen: "10,0%"},
	},
}

var contohRingkasanOver = service.RingkasanPlanning{
	Pemasukan: 0, Total: 500_000, Sisa: -500_000, Over: true, Lebih: 500_000, Terpakai: "-",
	Donut: []service.SegmenGrafik{
		{Kunci: "living", Label: "Living", Persen: "-"},
		{Kunci: "playing", Label: "Playing", Nilai: 1000, Rupiah: 500_000, Persen: "-"},
		{Kunci: "saving", Label: "Saving", Persen: "-"},
	},
	Bar: []service.SegmenGrafik{
		{Kunci: "pemasukan", Label: "Pemasukan"},
		{Kunci: "rencana", Label: "Rencana", Nilai: 1000, Rupiah: 500_000},
	},
	Grup: []service.RingkasanGrup{
		{Grup: repository.PlanningItemGrupLiving, Judul: "Living", Persen: "-"},
		{Grup: repository.PlanningItemGrupPlaying, Judul: "Playing", Total: 500_000, Persen: "-"},
		{Grup: repository.PlanningItemGrupSaving, Judul: "Saving", Persen: "-"},
	},
}

type contohItemForm struct {
	ID, SectionID                int64
	Event                        bool
	Bulan                        time.Time
	Nama                         string
	Grup                         repository.PlanningItemGrup
	Jenis                        repository.PlanningItemJenis
	KategoriID, RekeningTujuanID int64
	Aksi, Target, BatalURL       string
	Nominal, Catatan, Error      string
	Kategori                     []repository.Kategori
	Rekening                     []repository.Rekening
}

func (f contohItemForm) PilihanKategori() contohKategoriSelect {
	return contohKategoriSelect{Jenis: repository.KategoriJenisPengeluaran, List: f.Kategori, Terpilih: f.KategoriID}
}

var (
	contohTemplate     = service.Template{ID: 21, Nama: "Normal", Tipe: repository.PlanningTemplateTipeBulanan, Pemasukan: 12_000_000}
	contohTemplateItem = repository.GetPlanningTemplateItemViewRow{
		ID: 22, TemplateID: 21, Nama: "Kontrakan", Grup: repository.NullPlanningTemplateItemGrup{PlanningTemplateItemGrup: repository.PlanningTemplateItemGrupLiving, Valid: true},
		Jenis: repository.PlanningTemplateItemJenisPengeluaran, KategoriID: sql.NullInt64{Int64: 3, Valid: true},
		Nominal: 3_000_000, NamaKategori: sql.NullString{String: "Rumah", Valid: true},
	}
	contohTemplates     = []repository.ListPlanningTemplateRow{{ID: 21, Nama: "Normal", Tipe: repository.PlanningTemplateTipeBulanan, Pemasukan: 12_000_000, IsDefault: true, JumlahItem: 1}}
	contohTemplateEvent = []repository.ListPlanningTemplateRow{{ID: 23, Nama: "Lebaran", Tipe: repository.PlanningTemplateTipeEvent, Pemasukan: 5_000_000, JumlahItem: 2}}
)

type contohTemplateForm struct {
	ID          int64
	Nama, Error string
	Tipe        repository.PlanningTemplateTipe
}

type contohTemplateRingkasan struct {
	service.RingkasanPlanning
	Event, OOB bool
}

type contohTemplateDetail struct {
	Template      service.Template
	Ringkasan     contohTemplateRingkasan
	Pemasukan     []service.TemplatePemasukan
	Grup          []contohTemplateGrup
	Items         []repository.GetPlanningTemplateItemViewRow
	Error         string
	Form          *contohTemplateForm
	ItemForm      *contohItemForm
	PemasukanForm *contohPemasukanForm
}

func (p contohTemplateDetail) Event() bool {
	return p.Template.Tipe == repository.PlanningTemplateTipeEvent
}

func (p contohTemplateDetail) PemasukanList() contohPemasukanList {
	return contohPemasukanList{DOMID: "template-pemasukan", Total: p.Template.Pemasukan, Baris: p.Pemasukan,
		TambahURL: fmt.Sprintf("/planning/template/%d/pemasukan/new", p.Template.ID), Dasar: "/planning/template/pemasukan/"}
}

type contohTemplateGrup struct {
	Grup  repository.PlanningItemGrup
	Judul string
	Items []repository.GetPlanningTemplateItemViewRow
}

type contohPlanningPage struct {
	Bulan           time.Time
	History         []time.Time
	Planning        *service.PlanningDetail
	Ringkasan       contohRingkasan
	Sections        []contohSection
	TemplateDefault *repository.ListPlanningTemplateRow
	TemplateBulanan []repository.ListPlanningTemplateRow
	TemplateEvent   []repository.ListPlanningTemplateRow
	AdaBulanLalu    bool
	Sumber, Error   string
	Form            *contohItemForm
	Centang         *contohCentangForm
	PemasukanForm   *contohPemasukanForm
}

func (p contohPlanningPage) BulanLalu() time.Time { return p.Bulan.AddDate(0, -1, 0) }

type contohCentangForm struct {
	Item                               repository.GetPlanningItemViewRow
	RekeningID                         int64
	Jumlah, BiayaAdmin, Tanggal, Error string
	Rekening                           []repository.Rekening
}

var (
	contohBNI      = repository.Rekening{ID: 8, NamaBank: "BNI"}
	contohTransfer = repository.GetTransaksiItemRow{
		ID: 10, Jenis: repository.TransaksiJenisTransfer, Tanggal: time.Date(2026, 11, 27, 0, 0, 0, 0, time.Local),
		Jumlah: 500_000, BiayaAdmin: 6_500, NamaBank: "BCA", NamaBankTujuan: sql.NullString{String: "BNI", Valid: true},
	}
)

var contohRekening = repository.Rekening{
	ID:           7,
	NamaBank:     "BCA",
	NamaRekening: sql.NullString{String: "Tabungan", Valid: true},
	SaldoAwal:    1_250_000,
}

var contohKategori = repository.Kategori{ID: 3, Nama: "Gaji", Jenis: repository.KategoriJenisPemasukan}

type contohKategoriForm struct {
	ID    int64
	Nama  string
	Jenis repository.KategoriJenis
	Error string
}

type contohKategoriSection struct {
	Jenis repository.KategoriJenis
	Judul string
	List  []repository.Kategori
}

type contohForm struct {
	ID                                       int64
	NamaBank, NamaRekening, SaldoAwal, Error string
}

// cekSemuaTerdaftar memastikan setiap file template punya kasus di test.
func cekSemuaTerdaftar(t *testing.T, pattern string, n int) {
	t.Helper()
	files, err := fs.Glob(FS, pattern)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != n {
		t.Fatalf("%s: ada %d file, test cuma mencakup %d", pattern, len(files), n)
	}
}

func TestRenderPages(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	tests := []struct {
		name string
		data any
		want string
	}{
		{"login.html", struct{ Username, Error string }{"titus", "Username atau password salah."}, "Username atau password salah."},
		{"dashboard.html", struct {
			Saldo struct {
				Rekening []repository.ListSaldoRekeningRow
				Total    int64
			}
			Transaksi []repository.GetTransaksiItemRow
			Analitik  contohAnalitik
			Heatmap   service.HeatmapTahunan
		}{
			Saldo: struct {
				Rekening []repository.ListSaldoRekeningRow
				Total    int64
			}{[]repository.ListSaldoRekeningRow{{ID: 7, NamaBank: "BCA", Saldo: 1_250_000}}, 1_250_000},
			Transaksi: []repository.GetTransaksiItemRow{contohTransaksi, contohTransfer},
			Analitik:  contohAnalitikData,
			Heatmap:   contohHeatmap,
		}, `id="total-saldo" class="mt-2 text-hero-sm tabular-nums lg:text-hero">Rp 1.250.000</p>`},
		{"planning.html", contohPlanningPage{
			Bulan:     bulanContoh,
			History:   []time.Time{bulanContoh, bulanContoh.AddDate(0, -1, 0)},
			Planning:  &contohPlanning,
			Ringkasan: contohRingkasan{RingkasanPlanning: contohRingkasanNormal},
			Sections: []contohSection{
				{Section: contohBulanan, Grup: []contohPlanningGrup{
					{contohRingkasanNormal.Grup[0], []repository.GetPlanningItemViewRow{contohItem}},
					{contohRingkasanNormal.Grup[1], nil},
					{contohRingkasanNormal.Grup[2], []repository.GetPlanningItemViewRow{contohItemTransfer}},
				}},
				{Section: contohEvent},
			},
			TemplateEvent: contohTemplateEvent,
			Error:         "Template tidak ditemukan.",
			Form:          &contohItemForm{Bulan: bulanContoh, Grup: repository.PlanningItemGrupPlaying, Jenis: repository.PlanningItemJenisPengeluaran},
			Centang:       &contohCentangForm{Item: contohItem, Rekening: []repository.Rekening{contohRekening}},
		}, `<a class="nav-item aktif" href="/planning/2026-12">Desember 2026</a>`},
		{"planning.html", contohPlanningPage{Bulan: bulanContoh, Planning: &contohPlanning, Sections: []contohSection{{Section: contohBulanan}},
			PemasukanForm: &contohPemasukanForm{Aksi: "/planning/section/30/pemasukan", Target: "#section-30-pemasukan", BatalURL: "/planning/2026-12"}},
			`action="/planning/section/30/pemasukan"`},
		{"planning.html", contohPlanningPage{Bulan: bulanContoh, Planning: &contohPlanning, Sections: []contohSection{{Section: contohBulanan}}},
			`id="section-30-pemasukan-40"`},
		{"planning.html", contohPlanningPage{Bulan: bulanContoh, Planning: &contohPlanning, Sections: []contohSection{{Section: contohEvent}}, TemplateEvent: contohTemplateEvent},
			`name="template_id" value="23">Lebaran`},
		{"planning.html", contohPlanningPage{Bulan: bulanContoh, Planning: &contohPlanning,
			Sections: []contohSection{{Section: service.Section{GetPlanningSectionRow: repository.GetPlanningSectionRow{ID: 30, Tipe: repository.PlanningSectionTipeBulanan, Nama: "Bulanan", Bulan: bulanContoh}},
				TemplateBulanan: contohTemplates}}}, `hx-post="/planning/2026-12/template"`},
		{"planning.html", contohPlanningPage{Bulan: bulanContoh, TemplateDefault: &contohTemplates[0], TemplateBulanan: contohTemplates, AdaBulanLalu: true, Sumber: "default"},
			`name="sumber" value="bulan_lalu" >Duplikat dari November 2026`},
		{"transaksi_import.html", contohImport{Langkah: 1}, `<div id="import-isi" class="mt-6">`},
		{"backup.html", contohBackup{}, `<a href="/backup" class="nav-item aktif">`},
		{"profil.html", contohProfil{Login: "titus"}, `<p id="profil-login" class="mt-1 text-caption text-muted">Login sebagai titus</p>`},
		{"planning_template.html", struct {
			Templates []repository.ListPlanningTemplateRow
			Form      *contohTemplateForm
		}{contohTemplates, &contohTemplateForm{Nama: "Lebaran", Error: "Nama template wajib diisi."}}, `href="/planning/template/21"`},
		{"planning_template.html", struct {
			Templates []repository.ListPlanningTemplateRow
			Form      *contohTemplateForm
		}{}, "Belum ada template."},
		{"planning_template_detail.html", contohTemplateDetail{
			Template:  contohTemplate,
			Pemasukan: []service.TemplatePemasukan{{ID: 24, TemplateID: 21, Nama: "Gaji", Nominal: 12_000_000}},
			Grup: []contohTemplateGrup{
				{repository.PlanningItemGrupLiving, "Living", []repository.GetPlanningTemplateItemViewRow{contohTemplateItem}},
				{repository.PlanningItemGrupPlaying, "Playing", nil},
				{repository.PlanningItemGrupSaving, "Saving", nil},
			},
			Error:    "Template tidak ditemukan.",
			Form:     &contohTemplateForm{ID: 21, Nama: "Normal"},
			ItemForm: &contohItemForm{Aksi: "/planning/template/21/item", BatalURL: "/planning/template/21", Jenis: repository.PlanningItemJenisPengeluaran},
		}, `id="template-item-22"`},
		{"planning_template_detail.html", contohTemplateDetail{
			Template:      contohTemplate,
			PemasukanForm: &contohPemasukanForm{Aksi: "/planning/template/21/pemasukan", Target: "#template-pemasukan", BatalURL: "/planning/template/21", Error: "Nama pemasukan wajib diisi."},
		}, `action="/planning/template/21/pemasukan"`},
		{"planning_template_detail.html", contohTemplateDetail{
			Template:  contohTemplate,
			Pemasukan: []service.TemplatePemasukan{{ID: 24, TemplateID: 21, Nama: "Gaji", Nominal: 12_000_000}},
		}, `hx-get="/planning/template/pemasukan/24/edit"`},
		{"planning_template_detail.html", contohTemplateDetail{
			Template: service.Template{ID: 23, Nama: "Lebaran", Tipe: repository.PlanningTemplateTipeEvent},
			Items:    []repository.GetPlanningTemplateItemViewRow{contohTemplateItem},
		}, `id="template-item-list"`},
		{"belanja.html", struct {
			Arsip bool
			Plans []service.PlanBelanja
			Form  *contohBelanjaForm
		}{Plans: []service.PlanBelanja{contohPlanBelanja}}, `<p class="text-body-sm tabular-nums text-error">Lebih Rp 100.000</p>`},
		{"belanja.html", struct {
			Arsip bool
			Plans []service.PlanBelanja
			Form  *contohBelanjaForm
		}{Plans: []service.PlanBelanja{contohPlanBelanja}}, `aria-valuemax="2" aria-valuenow="1"><div style="width: 50%"></div></div>`},
		{"belanja.html", struct {
			Arsip bool
			Plans []service.PlanBelanja
			Form  *contohBelanjaForm
		}{Arsip: true}, `<a href="/belanja?arsip=1" class="chip-filter" aria-current="page">Arsip</a>`},
		{"belanja.html", struct {
			Arsip bool
			Plans []service.PlanBelanja
			Form  *contohBelanjaForm
		}{Form: &contohBelanjaForm{Nama: "", Budget: "0", Error: "Nama plan wajib diisi."}}, "Nama plan wajib diisi."},
		{"belanja_detail.html", contohBelanjaDetailData, `<p id="belanja-subtotal-opsional" class="text-body-sm font-semibold tabular-nums">Rp 100.000</p>`},
		{"belanja_detail.html", contohBelanjaDetailData, `hx-post="/belanja/41/arsip"`},
		{"belanja_detail.html", contohBelanjaDetail{
			Plan: service.PlanBelanja{ID: 41, Nama: "Rumah baru", Diarsip: true}, Ringkasan: contohRingkasanBelanja{RingkasanBelanja: contohRingkasanBelanjaOver},
			Grup: []contohGrupBelanja{{repository.BelanjaItemPrioritasWajib, "Wajib", 1_000_000, []contohBarisBelanja{{BarangBelanja: contohBarangBelanja, Arsip: true}}}},
		}, `hx-post="/belanja/41/kembalikan"`},
		{"belanja_detail.html", contohBelanjaDetail{
			Plan: contohPlanBelanja, ItemForm: &contohBarangForm{Aksi: "/belanja/41/item", BatalURL: "/belanja/41", Harga: "0", Jumlah: "1", Error: "Link harus diawali http:// atau https://"},
		}, "Link harus diawali http:// atau https://"},
		{"planning.html", contohPlanningPage{Bulan: bulanContoh, Sumber: "kosong", Error: "Bulan sebelumnya belum punya planning."},
			"Belum ada planning untuk Desember 2026."},
		{"rekening.html", contohRekeningPage{Rekening: []repository.Rekening{contohRekening}, Form: &contohForm{NamaBank: "BNI", SaldoAwal: "0", Error: "Nama bank wajib diisi."}}, "Rp 1.250.000"},
		{"rekening.html", contohRekeningPage{}, "Belum ada rekening."},
		{"rekening.html", contohRekeningPage{Rekening: []repository.Rekening{contohRekening}, Sesuaikan: &contohSesuaikan{RekeningID: 7, Label: "BCA · Tabungan", Saldo: 1_250_000,
			SaldoSebenarnya: "1250000", Selisih: contohSelisih{Ada: true}, Error: "Saldo sudah sesuai."}},
			`<button type="submit" id="sesuaikan-simpan" class="btn btn-primary"  disabled>`},
		{"kategori.html", struct {
			Sections []contohKategoriSection
			Form     *contohKategoriForm
		}{
			[]contohKategoriSection{
				{repository.KategoriJenisPemasukan, "Pemasukan", []repository.Kategori{contohKategori}},
				{repository.KategoriJenisPengeluaran, "Pengeluaran", nil},
			},
			&contohKategoriForm{Nama: "Gaji", Jenis: repository.KategoriJenisPemasukan, Error: "Kategori pemasukan \"Gaji\" sudah ada."},
		}, `id="kategori-list-pengeluaran"`},
		{"transaksi.html", struct {
			Riwayat   contohRiwayat
			Rekening  []repository.Rekening
			JenisList []repository.TransaksiJenis
			Form      *contohTransaksiForm

			KategoriPemasukan, KategoriPengeluaran []repository.Kategori
			HapusMassal                            *contohHapusMassal
		}{
			Riwayat:           contohRiwayatData,
			Rekening:          []repository.Rekening{contohRekening, contohBNI},
			JenisList:         []repository.TransaksiJenis{repository.TransaksiJenisPemasukan, repository.TransaksiJenisTransfer},
			KategoriPemasukan: []repository.Kategori{contohKategori},
			Form: &contohTransaksiForm{
				Jenis: repository.TransaksiJenisPemasukan, RekeningID: 7, Tanggal: "2026-11-27", Error: "Saldo BCA tidak cukup",
				Rekening: []repository.Rekening{contohRekening}, Kategori: []repository.Kategori{contohKategori},
			},
		}, `<option value="8" selected>BNI</option>`},
		{"transaksi.html", struct {
			Riwayat   contohRiwayat
			Rekening  []repository.Rekening
			JenisList []repository.TransaksiJenis
			Form      *contohTransaksiForm

			KategoriPemasukan, KategoriPengeluaran []repository.Kategori
			HapusMassal                            *contohHapusMassal
		}{
			Riwayat:             contohRiwayat{Filter: contohFilter{KategoriID: 3}},
			KategoriPemasukan:   []repository.Kategori{contohKategori},
			KategoriPengeluaran: []repository.Kategori{{ID: 4, Nama: "Makan", Jenis: repository.KategoriJenisPengeluaran}},
		}, `<optgroup label="Pemasukan"><option value="3" selected>Gaji</option></optgroup>`},
	}
	pages := map[string]bool{}
	for _, tt := range tests {
		pages[tt.name] = true
	}
	cekSemuaTerdaftar(t, "templates/pages/*.html", len(pages))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			if err := r.Page(rec, http.StatusOK, tt.name, tt.data); err != nil {
				t.Fatalf("Page: %v", err)
			}
			body := rec.Body.String()
			if !strings.Contains(body, "<html") || !strings.Contains(body, tt.want) {
				t.Errorf("body tidak lengkap:\n%s", body)
			}
			// F22: bubble alat cepat, F25/F28: menu Backup & Profil (sidebar + header HP) hanya setelah login.
			login := tt.name == "login.html"
			for _, alat := range []string{`</svg>Profil</a>`, `class="btn btn-sm btn-ghost" aria-label="Profil"`, `</svg>Backup</a>`, `class="btn btn-sm btn-ghost" aria-label="Backup"`, `id="alat-bubble"`, `data-transaksi="pemasukan"`, `data-transaksi="pengeluaran"`, `data-transaksi="transfer"`, `aria-label="Alat cepat"`, `role="dialog" aria-modal="false"`, `<script src="/static/alat.js" defer></script>`} {
				if strings.Contains(body, alat) == login {
					t.Errorf("login=%v, %s ada=%v", login, alat, !login)
				}
			}
		})
	}
}

func TestRenderPartials(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	tests := []struct {
		name string
		data any
		want string
	}{
		{"error.html", "Saldo BCA tidak cukup (saldo: Rp 150.000)", "Saldo BCA tidak cukup"},
		{"rekening_form.html", contohForm{NamaBank: "BCA", SaldoAwal: "0"}, `hx-post="/rekening"`},
		{"rekening_sesuaikan.html", contohSesuaikan{RekeningID: 7, Label: "BCA · Tabungan", Saldo: 1_250_000, Catatan: "Penyesuaian saldo"},
			`<p class="text-amount tabular-nums text-muted">Rp 1.250.000</p>`},
		{"rekening_sesuaikan.html", contohSesuaikan{RekeningID: 7, Saldo: 100, SaldoSebenarnya: "50", Selisih: contohSelisih{Ada: true, Nilai: -50}},
			`text-error" aria-live="polite">−Rp 50 · dicatat sebagai pengeluaran</p>`},
		{"rekening_sesuaikan_selisih.html", contohSelisih{Ada: true, Nilai: 25_000, OOB: true}, `&#43;Rp 25.000 · dicatat sebagai pemasukan`},
		{"rekening_sesuaikan_selisih.html", contohSelisih{Ada: true, OOB: true}, `hx-swap-oob="true" disabled>`},
		{"rekening_form.html", contohForm{ID: 7, NamaBank: "BCA", SaldoAwal: "100"}, `hx-put="/rekening/7"`},
		{"rekening_row.html", contohRekening, "Rp 1.250.000"},
		{"kategori_form.html", contohKategoriForm{Jenis: repository.KategoriJenisPengeluaran}, `value="pengeluaran" checked`},
		{"kategori_form.html", contohKategoriForm{ID: 3, Nama: "Gaji", Jenis: repository.KategoriJenisPemasukan}, `hx-put="/kategori/3"`},
		{"kategori_row.html", contohKategori, `<tr id="kategori-3">`},
		{"transaksi_hapus_massal.html", contohHapusBulan, `<option value="2026-11" selected>November 2026</option>`},
		{"transaksi_hapus_massal.html", contohHapusBulan, `<option value="7" selected>BCA · Tabungan</option>`},
		{"transaksi_hapus_massal.html", contohHapusBulan, `<strong>12 transaksi</strong> akan dihapus permanen, termasuk transfer masuk &amp; keluar rekening ini.`},
		{"transaksi_hapus_massal.html", contohHapusBulan, `<span class="label-idle">Hapus 12 transaksi</span>`},
		{"transaksi_hapus_massal.html", contohHapusMassal{Lingkup: "semua"}, `<button type="submit" class="btn btn-destructive" disabled>`},
		{"transaksi_hapus_massal.html", contohHapusMassal{Lingkup: "semua"}, "Tidak ada transaksi untuk pilihan ini."},
		{"transaksi_hapus_massal.html", contohHapusMassal{Lingkup: "semua", Jumlah: 3, Error: "Ketik HAPUS (huruf besar) untuk konfirmasi."}, "Ketik HAPUS (huruf besar) untuk konfirmasi."},
		{"import_isi.html", contohImport{Langkah: 1}, `hx-post="/transaksi/import" hx-encoding="multipart/form-data"`},
		{"import_isi.html", contohImport{Langkah: 1, Error: "File harus .xlsx"}, "File harus .xlsx"},
		{"import_isi.html", contohImport{Langkah: 2, Preview: contohPreview}, `hx-post="/transaksi/import/abc123"`},
		{"import_isi.html", contohImport{Langkah: 2, Preview: contohPreview}, `Bonus <span class="chip chip-baru">baru</span>`},
		{"import_isi.html", contohImport{Langkah: 2, Preview: contohPreview}, `<tr class="baris-peringatan">`},
		{"import_isi.html", contohImport{Langkah: 2, Preview: contohPreview}, `<span class="nominal block text-success">+Rp 500.000</span>`},
		{"import_isi.html", contohImport{Langkah: 2, Preview: contohPreviewError}, `<button type="button" class="btn btn-primary" disabled>Import 1 transaksi</button>`},
		{"import_isi.html", contohImport{Langkah: 2, Preview: contohPreviewError}, `<td class="nominal text-error">-Rp 1.000</td>`},
		{"import_isi.html", contohImport{Langkah: 2, Preview: contohPreviewError}, `Baris 7 · kemarin · BCA`},
		{"import_isi.html", contohImport{Langkah: 3, Hasil: service.HasilImport{Transaksi: 12, KategoriBaru: 2}}, "12 transaksi berhasil diimport, 2 kategori baru dibuat."},
		{"import_isi.html", contohImport{Langkah: 1}, `required data-maks-byte="5242880" data-maks-pesan="File maksimal 5 MB.">`},
		{"import_isi.html", contohImport{Langkah: 1}, `<div class="empty:hidden" data-pesan-error></div>`},
		{"profil_username.html", contohProfilUsername{}, `<div class="empty:hidden" data-pesan-error></div>`},
		{"profil_password.html", contohProfilPassword{}, `<div class="empty:hidden" data-pesan-error></div>`},
		{"backup_restore.html", contohBackup{}, `<div class="empty:hidden" data-pesan-error></div>`},
		{"backup_restore.html", contohBackup{}, `required data-maks-byte="20971520" data-maks-pesan="File backup maksimal 20 MB.">`},
		{"profil_username.html", contohProfilUsername{Username: "ti", Error: "Username 3–50 karakter"}, `value="ti"`},
		{"profil_username.html", contohProfilUsername{Username: "ti", Error: "Username 3–50 karakter"}, `<div class="alert alert-error" role="alert">Username 3–50 karakter</div>`},
		{"profil_username.html", contohProfilUsername{Login: "titus.baru"}, `<p id="profil-login" class="mt-1 text-caption text-muted" hx-swap-oob="true">Login sebagai titus.baru</p>`},
		{"profil_password.html", contohProfilPassword{Error: "Ulangi password tidak sama."}, `<div class="alert alert-error" role="alert">Ulangi password tidak sama.</div>`},
		{"profil_password.html", contohProfilPassword{}, `autocomplete="new-password" minlength="12" required aria-describedby="password_baru_ket">`},
		{"backup_restore.html", contohBackup{}, `hx-post="/backup/restore" hx-encoding="multipart/form-data" hx-target="#restore"`},
		{"backup_restore.html", contohBackup{Error: "File bukan backup keuangan."}, `<div class="alert alert-error" role="alert">File bukan backup keuangan.</div>`},
		{"backup_restore.html", contohBackup{Ringkasan: &contohRingkasanBackup}, `<td>Plan belanja</td><td class="text-right tabular-nums">2</td>`},
		{"backup_restore.html", contohBackup{Ringkasan: &contohRingkasanBackup}, `hx-post="/backup/restore/abc123" hx-target="#restore"`},
		{"backup_restore.html", contohBackup{Ringkasan: &contohRingkasanBackup}, `data-cocokkan="RESTORE">`},
		{"backup_restore.html", contohBackup{Ringkasan: &contohRingkasanBackup}, `<button type="submit" class="btn btn-destructive" disabled><span class="label-idle">Restore</span><span class="label-loading">Memulihkan...</span></button>`},
		{"backup_restore.html", contohBackup{Ringkasan: &contohRingkasanBackup}, `<a class="btn btn-secondary mt-4" href="/backup/download">Download backup dulu</a>`},
		{"backup_restore.html", contohBackup{Hasil: &service.HasilRestore{Transaksi: 145, Rekening: 4}}, "Restore selesai: 145 transaksi, 4 rekening"},
		{"analitik.html", contohAnalitikData, `<span class="shrink-0 tabular-nums">Rp 6.500 · 0,4%</span>`},
		{"analitik.html", contohAnalitikData, `hx-get="/analitik?bulan=2026-11" hx-target="#analitik" hx-swap="outerHTML" hx-push-url="/?bulan=2026-11"`},
		{"analitik.html", contohAnalitikData, `<script type="application/json">[{"tanggal":"2026-12-01T00:00:00`},
		{"analitik.html", contohAnalitik{Bulan: bulanContoh, Data: service.AnalitikBulan{Kosong: true}, Surplus: contohSurplus}, "Belum ada transaksi di Desember 2026."},
		{"analitik.html", contohAnalitik{Bulan: bulanContoh, Data: service.AnalitikBulan{Kosong: true}, Surplus: contohSurplus}, `id="analitik-surplus"`},
		{"analitik.html", contohAnalitikData, `id="analitik-surplus"`},
		{"analitik_surplus.html", contohSurplus, "Jan 2026 – Des 2026"},
		{"analitik_surplus.html", contohSurplus, `1 dari 12 bulan minus · Total <span class="font-semibold whitespace-nowrap tabular-nums text-chart-pemasukan">&#43;Rp 1.450.000</span>`},
		{"analitik_surplus.html", contohSurplus, `<td class="nominal text-error">−Rp 50.000</td>`},
		{"analitik_surplus.html", contohSurplus, "<td>Des 2026 (berjalan)</td>"},
		{"analitik_surplus.html", contohSurplus, "* bulan berjalan"},
		{"analitik_surplus.html", contohSurplus, `"selisih":-50000,"berjalan":false}`},
		{"analitik_surplus.html", service.SurplusBulanan{Titik: contohSurplus.Titik, JumlahMinus: 2, Total: -5_000}, `text-error">−Rp 5.000</span>`},
		{"analitik_tren.html", contohTrenData, `hx-get="/analitik/tren?bulan=2026-12" hx-target="#analitik-tren"`},
		{"analitik_tren.html", contohTrenData, `<option value="3" selected>Gaji</option>`},
		{"analitik_tren.html", contohTrenData, `"total":1500000}]</script>`},
		{"analitik_tren.html", contohTren{Bulan: bulanContoh}, "Belum ada kategori pengeluaran."},
		{"analitik_tahunan.html", contohHeatmap, `<td class="heat heat-5 heat-satu" title="Makan · Jan 2026 · Rp 1.250.000"><span aria-hidden="true">1,3jt</span>`},
		{"analitik_tahunan.html", contohHeatmap, `<td class="heat heat-0" title="Makan · Feb 2026 · Rp 0"><span aria-hidden="true">–</span>`},
		{"analitik_tahunan.html", contohHeatmap, `<span class="heat-tanda" aria-hidden="true">#1</span>`},
		{"analitik_tahunan.html", contohHeatmap, `hx-get="/analitik/tahunan?tahun=2025" hx-target="#heatmap" hx-swap="outerHTML"`},
		{"analitik_tahunan.html", contohHeatmap, `<td class="heat-total" title="Total 2026 · Rp 1.250.000">1,3jt</td>`},
		{"analitik_tahunan.html", service.HeatmapTahunan{Tahun: 2027, Kosong: true}, "Belum ada pengeluaran di 2027."},
		{"kategori_select.html", contohKategoriSelect{Jenis: repository.KategoriJenisPengeluaran, List: []repository.Kategori{contohKategori}, Terpilih: 3},
			`<option value="3" selected>`},
		{"kategori_select.html", contohKategoriSelect{Jenis: repository.KategoriJenisPengeluaran},
			`hx-post="/kategori/cepat" hx-include="closest .kategori-select" hx-params="kategori_nama,kategori_jenis" hx-target="closest .kategori-select" hx-swap="outerHTML"`},
		{"kategori_select.html", contohKategoriSelect{Jenis: repository.KategoriJenisPengeluaran, Nama: "Makan", Error: `Kategori pengeluaran "Makan" sudah ada.`},
			`<option value="baru" selected>`},
		{"kategori_select.html", contohKategoriSelect{Jenis: repository.KategoriJenisPengeluaran, Nama: "Makan", Error: "Nama kategori wajib diisi."},
			`value="Makan" maxlength="100" placeholder="Nama kategori pengeluaran" aria-label="Nama kategori baru" aria-invalid="true"`},
		{"planning_ringkasan.html", contohRingkasan{RingkasanPlanning: contohRingkasanNormal}, "Rp 6.500.000"},
		{"planning_ringkasan.html", contohRingkasan{RingkasanPlanning: contohRingkasanOver}, "Rencana melebihi pemasukan Rp 500.000"},
		{"planning_ringkasan.html", contohRingkasan{contohRingkasanNormal, true}, `id="planning-ringkasan" class="card mt-6" hx-swap-oob="true"`},
		{"planning_section_ringkasan.html", contohSection{Section: contohBulanan}, "Living 25,0% · Rp 2.500.000"},
		{"planning_section_ringkasan.html", contohSection{Section: contohBulanan}, `data-chart="donut"`},
		{"planning_section_ringkasan.html", contohSection{Section: contohBulanan, OOB: true}, `<span hx-swap-oob="innerHTML:#section-30-total-living">Rp 2.500.000</span>`},
		{"planning_section_ringkasan.html", contohSection{Section: contohEvent}, `Sisa <span class="text-error">−Rp 150.000</span>`},
		{"planning_section_ringkasan.html", contohSection{Section: contohEvent, OOB: true}, `<p hx-swap-oob="innerHTML:#section-31-total">Rp 250.000</p>`},
		{"planning_item_respons.html", struct {
			Item      *repository.GetPlanningItemViewRow
			Ringkasan contohRingkasan
			Section   contohSection
		}{&contohItem, contohRingkasan{contohRingkasanNormal, true}, contohSection{Section: contohBulanan, OOB: true}}, `id="planning-item-11"`},
		{"planning_item_respons.html", struct {
			Item      *repository.GetPlanningItemViewRow
			Ringkasan contohRingkasan
			Section   contohSection
		}{nil, contohRingkasan{contohRingkasanNormal, true}, contohSection{Section: contohEvent, OOB: true}}, `id="section-31-ringkasan" class="mt-4" hx-swap-oob="true"`},
		{"planning_pemasukan_list.html", contohSection{Section: contohBulanan}.PemasukanList(), `id="section-30-pemasukan-40"`},
		{"planning_pemasukan_list.html", contohSection{Section: contohBulanan}.PemasukanList(), `data-hapus-url="/planning/pemasukan/40" data-hapus-target="#section-30-pemasukan"`},
		{"planning_pemasukan_list.html", contohSection{Section: contohEvent}.PemasukanList(), "Belum ada pemasukan."},
		{"planning_pemasukan_form.html", contohPemasukanForm{Aksi: "/planning/section/30/pemasukan", Target: "#section-30-pemasukan", BatalURL: "/planning/2026-12"},
			`hx-target="#section-30-pemasukan" hx-swap="outerHTML" method="post" action="/planning/section/30/pemasukan" hx-post="/planning/section/30/pemasukan"`},
		{"planning_pemasukan_form.html", contohPemasukanForm{ID: 40, Aksi: "/planning/pemasukan/40", Target: "#section-30-pemasukan", Nama: "Gaji", Nominal: "10000000",
			Error: "Nominal pemasukan harus lebih dari 0."}, `hx-put="/planning/pemasukan/40"`},
		{"planning_pemasukan_respons.html", struct {
			Item      *repository.GetPlanningItemViewRow
			Ringkasan contohRingkasan
			Section   contohSection
		}{nil, contohRingkasan{contohRingkasanNormal, true}, contohSection{Section: contohBulanan, OOB: true}}, `<div id="section-30-pemasukan">`},
		{"planning_pemasukan_respons.html", struct {
			Item      *repository.GetPlanningItemViewRow
			Ringkasan contohRingkasan
			Section   contohSection
		}{nil, contohRingkasan{contohRingkasanNormal, true}, contohSection{Section: contohBulanan, OOB: true}}, `id="planning-ringkasan" class="card mt-6" hx-swap-oob="true"`},
		{"planning_donut.html", contohRingkasanNormal, `<script type="application/json">[{"kunci":"living","label":"Living","nilai":250,"rupiah":2500000,"persen":"25,0%"}`},
		{"planning_donut.html", contohRingkasanNormal, `<p class="text-h2 tabular-nums">35,0%</p>`},
		{"planning_donut.html", contohRingkasanNormal, `<span class="dot dot-sisa"></span>Sisa 65,0% · Rp 6.500.000`},
		{"planning_donut.html", contohRingkasanNormal, `<td>Living</td><td class="nominal">25,0%</td><td class="nominal">Rp 2.500.000</td>`},
		{"planning_donut.html", contohRingkasanOver, `<p class="text-body-sm font-semibold tabular-nums text-error">Rp 500.000</p>`},
		{"planning_donut.html", service.RingkasanPlanning{Terpakai: "-"}, "Isi pemasukan dan item untuk melihat grafik"},
		{"planning_tab.html", "belanja", `<a href="/belanja" class="chip-filter" aria-current="page">Belanja</a>`},
		{"planning_tab.html", "bulanan", `<a href="/planning" class="chip-filter" aria-current="page">Bulanan</a>`},
		{"belanja_form.html", contohBelanjaForm{Budget: "0"}, `hx-post="/belanja"`},
		{"belanja_form.html", contohBelanjaForm{ID: 41, Nama: "Rumah baru", Budget: "1000000"}, `hx-put="/belanja/41" hx-swap="none"`},
		{"belanja_item_form.html", contohBarangForm{Aksi: "/belanja/41/item", BatalURL: "/belanja/41", Jumlah: "1", Prioritas: repository.BelanjaItemPrioritasWajib}, `hx-post="/belanja/41/item"`},
		{"belanja_item_form.html", contohBarangForm{ID: 51, Aksi: "/belanja/item/51", Target: "#belanja-item-51", Prioritas: repository.BelanjaItemPrioritasOpsional}, `value="opsional" checked`},
		{"belanja_item_row.html", contohBarisBelanja{BarangBelanja: contohBarangBelanja}, `<span class="tabular-nums">Rp 250.000 × 4</span>`},
		{"belanja_item_row.html", contohBarisBelanja{BarangBelanja: contohBarangBelanja}, `<a href="https://www.tokopedia.com/kursi?id=1" target="_blank" rel="noopener noreferrer nofollow" class="inline-flex items-center gap-1 text-chart-pemasukan hover:underline">tokopedia.com`},
		{"belanja_item_row.html", contohBarisBelanja{BarangBelanja: contohBarangBelanja}, `aria-checked="true" aria-label="Batal dibeli Kursi"`},
		{"belanja_item_row.html", contohBarisBelanja{BarangBelanja: contohBarangOpsional}, `hx-post="/belanja/item/52/dibeli"`},
		{"belanja_ringkasan.html", contohRingkasanBelanja{RingkasanBelanja: contohRingkasanBelanjaOver}, `<div class="alert alert-error mt-4" role="alert">Belanja melebihi budget Rp 100.000</div>`},
		{"belanja_ringkasan.html", contohRingkasanBelanja{RingkasanBelanja: contohRingkasanBelanjaOver}, "Budget cukup untuk barang Wajib, sisa Rp 0 untuk Opsional"},
		{"belanja_ringkasan.html", contohRingkasanBelanja{RingkasanBelanja: contohRingkasanBelanjaOver}, "1 dari 2 barang"},
		{"belanja_ringkasan.html", contohRingkasanBelanja{RingkasanBelanja: contohRingkasanBelanjaOver}, `{"kunci":"belanja","label":"Belanja","nilai":1000,"rupiah":1100000}`},
		{"belanja_respons.html", struct {
			Baris     *contohBarisBelanja
			Nama      string
			Ringkasan contohRingkasanBelanja
		}{Nama: "Rumah lama", Ringkasan: contohRingkasanBelanja{RingkasanBelanja: contohRingkasanBelanjaOver, OOB: true}}, `<p id="belanja-subtotal-wajib" class="text-body-sm font-semibold tabular-nums" hx-swap-oob="true">Rp 1.000.000</p>`},
		{"belanja_respons.html", struct {
			Baris     *contohBarisBelanja
			Nama      string
			Ringkasan contohRingkasanBelanja
		}{Baris: &contohBarisBelanja{BarangBelanja: contohBarangOpsional}, Ringkasan: contohRingkasanBelanja{OOB: true}}, `<div id="belanja-item-52" class="list-baris`},
		{"planning_bar.html", contohRingkasanNormal, `aria-label="Pemasukan Rp 10.000.000, Rencana Rp 3.500.000"`},
		{"planning_bar.html", contohRingkasanNormal, `{"kunci":"rencana","label":"Rencana","nilai":350,"rupiah":3500000}`},
		{"template_ringkasan.html", contohTemplateRingkasan{RingkasanPlanning: contohRingkasanNormal}, `data-chart="donut"`},
		{"template_ringkasan.html", contohTemplateRingkasan{RingkasanPlanning: contohRingkasanOver, Event: true, OOB: true}, `id="template-ringkasan" class="card mt-6" hx-swap-oob="true"`},
		{"template_respons.html", struct {
			Item      *repository.GetPlanningTemplateItemViewRow
			Pemasukan *contohPemasukanList
			Ringkasan contohTemplateRingkasan
		}{&contohTemplateItem, nil, contohTemplateRingkasan{RingkasanPlanning: contohRingkasanNormal, OOB: true}}, `id="template-item-22"`},
		{"template_respons.html", struct {
			Item      *repository.GetPlanningTemplateItemViewRow
			Pemasukan *contohPemasukanList
			Ringkasan contohTemplateRingkasan
		}{nil, &contohPemasukanList{DOMID: "template-pemasukan"}, contohTemplateRingkasan{RingkasanPlanning: contohRingkasanNormal, OOB: true}}, `<div id="template-pemasukan">`},
		{"planning_item_row.html", contohItem, "Rp 2.500.000"},
		{"planning_item_row.html", contohItemTransfer, "Transfer ke BNI"},
		{"planning_item_row.html", contohItemTransfer, "−Rp 50.000 dari rencana"},
		{"planning_item_row.html", contohItem, `aria-checked="false"`},
		{"planning_centang_form.html", contohCentangForm{Item: contohItem, Jumlah: "2500000", Tanggal: "2026-12-05",
			Rekening: []repository.Rekening{contohRekening}}, `hx-post="/planning/item/11/centang"`},
		{"planning_centang_form.html", contohCentangForm{Item: contohItemTransfer, RekeningID: 7, Jumlah: "1000000", BiayaAdmin: "0",
			Rekening: []repository.Rekening{contohRekening, contohBNI}, Error: "Saldo BCA tidak cukup"}, `name="biaya_admin"`},
		{"planning_item_form.html", contohItemForm{Aksi: "/planning/section/30/item", BatalURL: "/planning/2026-12", Grup: repository.PlanningItemGrupSaving,
			Jenis: repository.PlanningItemJenisPengeluaran, Kategori: []repository.Kategori{contohKategori}}, `hx-post="/planning/section/30/item"`},
		{"planning_item_form.html", contohItemForm{Event: true, Aksi: "/planning/section/31/item", BatalURL: "/planning/2026-12",
			Jenis: repository.PlanningItemJenisPengeluaran, Kategori: []repository.Kategori{contohKategori}}, `<legend class="label">Jenis realisasi</legend>`},
		{"planning_item_form.html", contohItemForm{ID: 12, Aksi: "/planning/item/12", Target: "#planning-item-12", BatalURL: "/planning/2026-12",
			Grup: repository.PlanningItemGrupSaving, Jenis: repository.PlanningItemJenisTransfer,
			RekeningTujuanID: 8, Rekening: []repository.Rekening{contohRekening, contohBNI}}, `<option value="8" selected>BNI</option>`},
		{"template_form.html", contohTemplateForm{}, `hx-post="/planning/template"`},
		{"template_form.html", contohTemplateForm{Tipe: repository.PlanningTemplateTipeEvent}, `name="tipe" value="event" checked`},
		{"template_form.html", contohTemplateForm{ID: 21, Nama: "Normal"}, `hx-put="/planning/template/21"`},
		{"template_item_row.html", contohTemplateItem, `data-hapus-url="/planning/template/item/22"`},
		{"transaksi_form.html", contohTransaksiForm{
			Jenis: repository.TransaksiJenisPemasukan, RekeningID: 7, KategoriID: 3, Tanggal: "2026-11-27",
			Rekening: []repository.Rekening{contohRekening}, Kategori: []repository.Kategori{contohKategori},
		}, `<option value="7" selected>BCA · Tabungan</option>`},
		{"transaksi_form.html", contohTransaksiForm{
			ID: 9, Jenis: repository.TransaksiJenisPengeluaran, Jumlah: "150000",
			Rekening: []repository.Rekening{contohRekening}, Kategori: []repository.Kategori{contohKategori},
		}, `hx-put="/transaksi/9"`},
		{"transaksi_form.html", contohTransaksiForm{Jenis: repository.TransaksiJenisPemasukan}, "Belum ada rekening."},
		{"transaksi_form.html", contohTransaksiForm{Jenis: repository.TransaksiJenisTransfer, Alat: true, Rekening: []repository.Rekening{contohRekening, contohBNI}},
			`hx-post="/transaksi" hx-swap="none">
    <input type="hidden" name="jenis" value="transfer">
    <input type="hidden" name="asal" value="alat">`},
		// F13: belum ada kategori tidak lagi memblokir form; kategori bisa ditambah dari dropdown.
		{"transaksi_form.html", contohTransaksiForm{Jenis: repository.TransaksiJenisPemasukan, Rekening: []repository.Rekening{contohRekening}},
			`<input type="hidden" name="kategori_jenis" value="pemasukan">`},
		{"transaksi_form.html", contohTransaksiForm{Jenis: repository.TransaksiJenisPengeluaran, Rekening: []repository.Rekening{contohRekening}},
			`<input type="hidden" name="kategori_jenis" value="pengeluaran">`},
		{"planning_item_form.html", contohItemForm{Aksi: "/planning/template/21/item", BatalURL: "/planning/template/21", Jenis: repository.PlanningItemJenisPengeluaran},
			`<input type="hidden" name="kategori_jenis" value="pengeluaran">`},
		{"transaksi_form.html", contohTransaksiForm{
			Jenis: repository.TransaksiJenisTransfer, RekeningID: 7, RekeningTujuanID: 8, BiayaAdmin: "6500",
			Rekening: []repository.Rekening{contohRekening, contohBNI},
		}, `<option value="8" selected>BNI</option>`},
		{"transaksi_form.html", contohTransaksiForm{
			Jenis: repository.TransaksiJenisTransfer, Rekening: []repository.Rekening{contohRekening},
		}, "Transfer butuh minimal 2 rekening."},
		{"transaksi_riwayat.html", contohRiwayatData, `href="/transaksi?page=3&amp;rekening_id=8"`},
		{"transaksi_riwayat.html", contohRiwayat{Error: "Tanggal awal tidak valid."}, "Tidak ada transaksi."},
		{"transaksi_riwayat.html", contohRiwayat{Filter: contohFilter{Q: "bens<in"}}, "Tidak ada transaksi dengan catatan “bens&lt;in”"},
		{"transaksi_row.html", contohTransaksi, "27 Nov 2026"},
		{"transaksi_row.html", contohTransaksi, `<span class="text-error">−Rp 150.000</span>`},
		{"transaksi_row.html", contohTransfer, "BCA → BNI"},
	}
	names := map[string]bool{}
	for _, tt := range tests {
		names[tt.name] = true
	}
	cekSemuaTerdaftar(t, "templates/partials/*.html", len(names))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			if err := r.Partial(rec, http.StatusUnprocessableEntity, tt.name, tt.data); err != nil {
				t.Fatalf("Partial: %v", err)
			}
			if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), tt.want) || strings.Contains(rec.Body.String(), "<html") {
				t.Errorf("got %d %q", rec.Code, rec.Body.String())
			}
		})
	}
}

// TestInputUangPunyaDataUang (F22): semua input Rupiah (.input-rp) jadi target "Pakai" kalkulator.
func TestInputUangPunyaDataUang(t *testing.T) {
	paths, err := fs.Glob(FS, "templates/*/*.html")
	if err != nil {
		t.Fatal(err)
	}
	var jumlah int
	for _, p := range paths {
		b, err := fs.ReadFile(FS, p)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile(`<div class="input-rp">\s*<span>Rp</span>\s*(<input[^>]*>)`).FindAllStringSubmatch(string(b), -1) {
			input := m[1]
			jumlah++
			if !strings.Contains(input, " data-uang") {
				t.Errorf("%s: input uang tanpa data-uang: %s", p, input)
			}
		}
	}
	if jumlah < 7 {
		t.Errorf("hanya %d input uang ditemukan, mau >= 7", jumlah)
	}
}

type contohBarisBelanja struct {
	service.BarangBelanja
	Arsip bool
}

type contohRingkasanBelanja struct {
	service.RingkasanBelanja
	OOB bool
}

type contohGrupBelanja struct {
	Prioritas repository.BelanjaItemPrioritas
	Judul     string
	Subtotal  int64
	Baris     []contohBarisBelanja
}

type contohBelanjaForm struct {
	ID           int64
	Nama, Budget string
	Error        string
}

type contohBarangForm struct {
	ID                                          int64
	Aksi, Target, BatalURL, Nama, Harga, Jumlah string
	URL                                         string
	Prioritas                                   repository.BelanjaItemPrioritas
	Catatan, Error                              string
}

type contohBelanjaDetail struct {
	Plan      service.PlanBelanja
	Ringkasan contohRingkasanBelanja
	Grup      []contohGrupBelanja
	Form      *contohBelanjaForm
	ItemForm  *contohBarangForm
	Error     string
}

// Budget 1.000.000, belanja 1.100.000 (Wajib 1.000.000): over, Wajib masih cukup.
var contohRingkasanBelanjaOver = service.RingkasanBelanja{
	Budget: 1_000_000, Total: 1_100_000, Sisa: -100_000, Over: true, Lebih: 100_000,
	TotalWajib: 1_000_000, TotalOpsional: 100_000, Info: "Budget cukup untuk barang Wajib, sisa Rp 0 untuk Opsional",
	TotalDibeli: 1_000_000, TotalBelum: 100_000, JumlahBarang: 2, JumlahDibeli: 1, ProgresCSS: "50%",
	Bar: []service.SegmenGrafik{
		{Kunci: "budget", Label: "Budget", Nilai: 909, Rupiah: 1_000_000},
		{Kunci: "belanja", Label: "Belanja", Nilai: 1000, Rupiah: 1_100_000},
	},
}

var contohPlanBelanja = service.PlanBelanja{ID: 41, Nama: "Rumah baru", Ringkasan: contohRingkasanBelanjaOver}

var contohBarangBelanja = service.BarangBelanja{GetBelanjaItemRow: repository.GetBelanjaItemRow{
	ID: 51, PlanID: 41, Nama: "Kursi", Harga: 250_000, Jumlah: 4, Subtotal: 1_000_000,
	Url:       sql.NullString{String: "https://www.tokopedia.com/kursi?id=1", Valid: true},
	Prioritas: repository.BelanjaItemPrioritasWajib, Catatan: sql.NullString{String: "Warna abu", Valid: true}, Dibeli: true,
}}

var contohBarangOpsional = service.BarangBelanja{GetBelanjaItemRow: repository.GetBelanjaItemRow{
	ID: 52, PlanID: 41, Nama: "Lampu", Harga: 100_000, Jumlah: 1, Subtotal: 100_000, Prioritas: repository.BelanjaItemPrioritasOpsional,
}}

var contohBelanjaDetailData = contohBelanjaDetail{
	Plan:      contohPlanBelanja,
	Ringkasan: contohRingkasanBelanja{RingkasanBelanja: contohRingkasanBelanjaOver},
	Grup: []contohGrupBelanja{
		{repository.BelanjaItemPrioritasWajib, "Wajib", 1_000_000, []contohBarisBelanja{{BarangBelanja: contohBarangBelanja}}},
		{repository.BelanjaItemPrioritasOpsional, "Opsional", 100_000, []contohBarisBelanja{{BarangBelanja: contohBarangOpsional}}},
	},
}

// F23: plan arsip read-only (tanpa centang/Edit/Hapus); respons hapus barang tanpa baris dan judul.
func TestRenderBelanjaReadOnly(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	render := func(name string, data any) string {
		rec := httptest.NewRecorder()
		if err := r.Partial(rec, http.StatusOK, name, data); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return rec.Body.String()
	}
	baris := render("belanja_item_row.html", contohBarisBelanja{BarangBelanja: contohBarangBelanja, Arsip: true})
	for _, s := range []string{`role="checkbox"`, `/belanja/item/51/edit`, `data-hapus-url`} {
		if strings.Contains(baris, s) {
			t.Errorf("baris arsip masih memuat %s", s)
		}
	}
	if !strings.Contains(baris, `<span class="sr-only"> (dibeli)</span>`) {
		t.Errorf("baris arsip dibeli tanpa keterangan sr-only:\n%s", baris)
	}

	hapus := render("belanja_respons.html", struct {
		Baris     *contohBarisBelanja
		Nama      string
		Ringkasan contohRingkasanBelanja
	}{Ringkasan: contohRingkasanBelanja{OOB: true}})
	if strings.Contains(hapus, "belanja-item-") || strings.Contains(hapus, `id="belanja-nama"`) {
		t.Errorf("respons hapus memuat baris/judul:\n%s", hapus)
	}
}

type contohSelisih struct {
	Ada   bool
	Nilai int64
	Pesan string
	OOB   bool
}

type contohSesuaikan struct {
	RekeningID                      int64
	Label                           string
	Saldo                           int64
	SaldoSebenarnya, Catatan, Error string
	Selisih                         contohSelisih
}

type contohRekeningPage struct {
	Rekening  []repository.Rekening
	Form      *contohForm
	Sesuaikan *contohSesuaikan
}

type contohBackup struct {
	Error     string
	Ringkasan *service.RingkasanBackup
	Hasil     *service.HasilRestore
}

var contohRingkasanBackup = service.RingkasanBackup{ID: "abc123", Dibuat: time.Date(2026, 12, 1, 9, 30, 0, 0, time.Local),
	Rekening: 4, Transaksi: 145, Kategori: 17, Planning: 3, Belanja: 2}

type contohProfilUsername struct{ Username, Error, Login string }

type contohProfilPassword struct{ Error string }

type contohProfil struct {
	Login    string
	Username contohProfilUsername
	Password contohProfilPassword
}
