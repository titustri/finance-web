package handler

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"keuangan/internal/repository"
	"keuangan/internal/service"
	"keuangan/web"
)

const jumlahTransaksiDashboard = 10

type AnalitikService interface {
	Bulan(ctx context.Context, bulan time.Time) (service.AnalitikBulan, error)
	Tren(ctx context.Context, bulan time.Time, kategoriID int64) ([]service.TitikTren, error)
	Tahunan(ctx context.Context, tahun int) (service.HeatmapTahunan, error)
	Surplus(ctx context.Context, bulan time.Time) (service.SurplusBulanan, error)
}

type dashboardHandler struct {
	rekening  RekeningService
	transaksi TransaksiService
	kategori  KategoriService
	analitik  AnalitikService
	render    *web.Renderer
}

type dashboardPage struct {
	Saldo     service.RingkasanSaldo
	Transaksi []service.TransaksiItem
	Analitik  analitikView
	Heatmap   service.HeatmapTahunan
}

// analitikView: section analitik F14 (partial analitik.html).
type analitikView struct {
	Bulan   time.Time
	Data    service.AnalitikBulan
	Tren    trenView
	Surplus service.SurplusBulanan
}

// trenView: kartu tren 12 bulan (partial analitik_tren.html). KategoriID 0 = belum ada kategori pengeluaran.
type trenView struct {
	Bulan        time.Time
	KategoriID   int64
	NamaKategori string
	Kategori     []repository.Kategori
	Titik        []service.TitikTren
}

// queryBulan membaca ?bulan=YYYY-MM; kosong berarti bulan ini.
func queryBulan(r *http.Request) (time.Time, bool) {
	q := r.URL.Query().Get("bulan")
	if q == "" {
		return service.AwalBulan(time.Now()), true
	}
	t, err := time.ParseInLocation(formatKodeBulan, q, time.Local)
	return t, err == nil
}

// queryTahun membaca ?tahun=YYYY; kosong berarti tahun ini.
func queryTahun(r *http.Request) (int, bool) {
	q := r.URL.Query().Get("tahun")
	if q == "" {
		return time.Now().Year(), true
	}
	t, err := strconv.Atoi(q)
	return t, err == nil && t >= 1900 && t <= 9999
}

func urlDashboard(bulan time.Time) string {
	return "/?bulan=" + bulan.Format(formatKodeBulan)
}

func (h *dashboardHandler) show(w http.ResponseWriter, r *http.Request) {
	bulan, ok := queryBulan(r)
	tahun, okTahun := queryTahun(r)
	if !ok || !okTahun {
		http.NotFound(w, r)
		return
	}
	saldo, err := h.rekening.Ringkasan(r.Context())
	if err != nil {
		serverError(w, r, err)
		return
	}
	items, err := h.transaksi.ListTerbaru(r.Context(), jumlahTransaksiDashboard)
	if err != nil {
		serverError(w, r, err)
		return
	}
	analitik, err := h.analitikView(r.Context(), bulan)
	if err != nil {
		serverError(w, r, err)
		return
	}
	heatmap, err := h.analitik.Tahunan(r.Context(), tahun)
	if err != nil {
		serverError(w, r, err)
		return
	}
	if err := h.render.Page(w, http.StatusOK, "dashboard.html", dashboardPage{Saldo: saldo, Transaksi: items, Analitik: analitik, Heatmap: heatmap}); err != nil {
		serverError(w, r, err)
	}
}

// analitikBulan: fragment section analitik untuk pemilih bulan (kartu saldo tidak ikut di-render ulang).
func (h *dashboardHandler) analitikBulan(w http.ResponseWriter, r *http.Request) {
	bulan, ok := queryBulan(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if !isHTMX(r) {
		redirect(w, r, urlDashboard(bulan))
		return
	}
	v, err := h.analitikView(r.Context(), bulan)
	if err != nil {
		serverError(w, r, err)
		return
	}
	if err := h.render.Partial(w, http.StatusOK, "analitik.html", v); err != nil {
		serverError(w, r, err)
	}
}

// tahunan: fragment heatmap F16 untuk pemilih tahun (section lain tidak di-render ulang).
func (h *dashboardHandler) tahunan(w http.ResponseWriter, r *http.Request) {
	tahun, ok := queryTahun(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if !isHTMX(r) {
		redirect(w, r, "/?tahun="+strconv.Itoa(tahun))
		return
	}
	heatmap, err := h.analitik.Tahunan(r.Context(), tahun)
	if err != nil {
		serverError(w, r, err)
		return
	}
	if err := h.render.Partial(w, http.StatusOK, "analitik_tahunan.html", heatmap); err != nil {
		serverError(w, r, err)
	}
}

func (h *dashboardHandler) tren(w http.ResponseWriter, r *http.Request) {
	bulan, ok := queryBulan(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if !isHTMX(r) {
		redirect(w, r, urlDashboard(bulan))
		return
	}
	k, err := h.kategori.Get(r.Context(), formID(r, "kategori_id"))
	if errors.Is(err, service.ErrKategoriTidakAda) || (err == nil && k.Jenis != repository.KategoriJenisPengeluaran) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	v := trenView{Bulan: bulan, KategoriID: k.ID, NamaKategori: k.Nama}
	if v.Kategori, err = h.kategori.ListByJenis(r.Context(), repository.KategoriJenisPengeluaran); err != nil {
		serverError(w, r, err)
		return
	}
	if v.Titik, err = h.analitik.Tren(r.Context(), bulan, k.ID); err != nil {
		serverError(w, r, err)
		return
	}
	if err := h.render.Partial(w, http.StatusOK, "analitik_tren.html", v); err != nil {
		serverError(w, r, err)
	}
}

func (h *dashboardHandler) analitikView(ctx context.Context, bulan time.Time) (analitikView, error) {
	data, err := h.analitik.Bulan(ctx, bulan)
	if err != nil {
		return analitikView{}, err
	}
	surplus, err := h.analitik.Surplus(ctx, bulan)
	if err != nil {
		return analitikView{}, err
	}
	v := analitikView{Bulan: bulan, Data: data, Tren: trenView{Bulan: bulan}, Surplus: surplus}
	if data.Kosong {
		return v, nil
	}
	if v.Tren.Kategori, err = h.kategori.ListByJenis(ctx, repository.KategoriJenisPengeluaran); err != nil {
		return analitikView{}, err
	}
	// Default tren = peringkat 1 ranking (baris biaya admin/Lainnya dilewati), kalau tidak ada: kategori pertama.
	for _, b := range data.Ranking {
		if b.KategoriID != 0 {
			v.Tren.KategoriID, v.Tren.NamaKategori = b.KategoriID, b.Nama
			break
		}
	}
	if v.Tren.KategoriID == 0 && len(v.Tren.Kategori) > 0 {
		v.Tren.KategoriID, v.Tren.NamaKategori = v.Tren.Kategori[0].ID, v.Tren.Kategori[0].Nama
	}
	if v.Tren.KategoriID != 0 {
		if v.Tren.Titik, err = h.analitik.Tren(ctx, bulan, v.Tren.KategoriID); err != nil {
			return analitikView{}, err
		}
	}
	return v, nil
}
