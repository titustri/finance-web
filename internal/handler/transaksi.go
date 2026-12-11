package handler

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"keuangan/internal/repository"
	"keuangan/internal/service"
	"keuangan/web"
)

type TransaksiService interface {
	Get(ctx context.Context, id int64) (repository.Transaksi, error)
	ListTerbaru(ctx context.Context, limit int32) ([]service.TransaksiItem, error)
	Riwayat(ctx context.Context, f service.FilterTransaksi, page int) (service.HalamanTransaksi, error)
	SesuaikanSaldo(ctx context.Context, rekeningID, saldoSebenarnya int64, catatan string) (service.TransaksiItem, error)
	Create(ctx context.Context, in service.TransaksiInput) (service.TransaksiItem, error)
	Update(ctx context.Context, id int64, in service.TransaksiInput) (service.TransaksiItem, error)
	Delete(ctx context.Context, id int64) error
	ListBulan(ctx context.Context) ([]time.Time, error)
	HitungHapusMassal(ctx context.Context, f service.FilterHapusMassal) (int64, error)
	HapusMassal(ctx context.Context, f service.FilterHapusMassal) (int64, error)
}

type transaksiHandler struct {
	svc      TransaksiService
	rekening RekeningService
	kategori KategoriService
	render   *web.Renderer
}

type transaksiForm struct {
	ID               int64
	Jenis            repository.TransaksiJenis
	RekeningID       int64
	RekeningTujuanID int64
	KategoriID       int64
	Jumlah           string
	BiayaAdmin       string
	Tanggal          string
	Catatan          string
	Alat             bool // dibuka dari shortcut bubble (F24): tanpa target #transaksi-list
	Error            string
	Rekening         []repository.Rekening
	Kategori         []repository.Kategori
}

func (f transaksiForm) PilihanKategori() kategoriSelect {
	return kategoriSelect{Jenis: repository.KategoriJenis(f.Jenis), List: f.Kategori, Terpilih: f.KategoriID}
}

// riwayatFilter: isian filter mentah dari query string, untuk ditampilkan ulang di form.
type riwayatFilter struct {
	RekeningID int64
	Jenis      string
	KategoriID int64
	Dari       string
	Sampai     string
	Q          string // F27, sudah di-trim
}

// Aktif: ada filter F7 terisi (kartu filter dibuka); cari catatan punya kotak sendiri di luar kartu.
func (f riwayatFilter) Aktif() bool {
	f.Q = ""
	return f != riwayatFilter{}
}

type riwayatData struct {
	Filter  riwayatFilter
	Halaman service.HalamanTransaksi
	Dari    int // nomor urut item pertama di halaman ini
	Sampai  int
	PrevURL string
	NextURL string
	Error   string
}

type transaksiPage struct {
	Riwayat  riwayatData
	Rekening []repository.Rekening
	// Kategori untuk filter, dikelompokkan per jenis (optgroup).
	KategoriPemasukan   []repository.Kategori
	KategoriPengeluaran []repository.Kategori
	JenisList           []repository.TransaksiJenis
	Form                *transaksiForm
	// HapusMassal: modal F18 terbuka (navigasi tanpa htmx / error 422).
	HapusMassal *hapusMassalForm
}

// list: htmx (filter/paginasi) -> partial riwayat; navigasi biasa dan restore history htmx -> full page.
func (h *transaksiHandler) list(w http.ResponseWriter, r *http.Request) {
	if !isHTMX(r) || r.Header.Get("HX-History-Restore-Request") == "true" {
		h.page(w, r, http.StatusOK, nil)
		return
	}
	data, status, err := h.riwayat(r)
	if err != nil {
		serverError(w, r, err)
		return
	}
	if err := h.render.Partial(w, status, "transaksi_riwayat.html", data); err != nil {
		serverError(w, r, err)
	}
}

func (h *transaksiHandler) page(w http.ResponseWriter, r *http.Request, status int, form *transaksiForm) {
	h.pageModal(w, r, status, transaksiPage{Form: form})
}

// pageModal: halaman riwayat penuh; modal yang terbuka (Form / HapusMassal) diambil dari isi.
func (h *transaksiHandler) pageModal(w http.ResponseWriter, r *http.Request, status int, isi transaksiPage) {
	data, riwayatStatus, err := h.riwayat(r)
	if err != nil {
		serverError(w, r, err)
		return
	}
	rekening, err := h.rekening.List(r.Context())
	if err != nil {
		serverError(w, r, err)
		return
	}
	masuk, err := h.kategori.ListByJenis(r.Context(), repository.KategoriJenisPemasukan)
	if err != nil {
		serverError(w, r, err)
		return
	}
	keluar, err := h.kategori.ListByJenis(r.Context(), repository.KategoriJenisPengeluaran)
	if err != nil {
		serverError(w, r, err)
		return
	}
	page := transaksiPage{
		Riwayat:             data,
		Rekening:            rekening,
		KategoriPemasukan:   masuk,
		KategoriPengeluaran: keluar,
		JenisList: []repository.TransaksiJenis{
			repository.TransaksiJenisPemasukan, repository.TransaksiJenisPengeluaran, repository.TransaksiJenisTransfer,
		},
		Form:        isi.Form,
		HapusMassal: isi.HapusMassal,
	}
	if status == http.StatusOK {
		status = riwayatStatus
	}
	if err := h.render.Page(w, status, "transaksi.html", page); err != nil {
		serverError(w, r, err)
	}
}

// riwayat membaca filter & halaman dari query string. Filter tidak valid -> 422 dengan pesan, tanpa item.
func (h *transaksiHandler) riwayat(r *http.Request) (riwayatData, int, error) {
	q := r.URL.Query()
	data := riwayatData{Filter: riwayatFilter{
		RekeningID: formID(r, "rekening_id"),
		Jenis:      q.Get("jenis"),
		KategoriID: formID(r, "kategori_id"),
		Dari:       strings.TrimSpace(q.Get("dari")),
		Sampai:     strings.TrimSpace(q.Get("sampai")),
		Q:          strings.TrimSpace(q.Get("q")),
	}}
	f := service.FilterTransaksi{RekeningID: data.Filter.RekeningID, Jenis: repository.TransaksiJenis(data.Filter.Jenis), KategoriID: data.Filter.KategoriID, Q: data.Filter.Q}
	var err error
	if f.Dari, err = parseTanggalOpsional(data.Filter.Dari); err != nil {
		data.Error = "Tanggal awal tidak valid."
		return data, http.StatusUnprocessableEntity, nil
	}
	if f.Sampai, err = parseTanggalOpsional(data.Filter.Sampai); err != nil {
		data.Error = "Tanggal akhir tidak valid."
		return data, http.StatusUnprocessableEntity, nil
	}
	page, _ := strconv.Atoi(q.Get("page"))

	data.Halaman, err = h.svc.Riwayat(r.Context(), f, page)
	if msg, ok := pesanBisnis(err); ok {
		data.Error = msg
		return data, http.StatusUnprocessableEntity, nil
	}
	if err != nil {
		return data, 0, err
	}

	hal := data.Halaman
	if len(hal.Items) > 0 {
		data.Dari = (hal.Page-1)*service.ItemPerHalaman + 1
		data.Sampai = data.Dari + len(hal.Items) - 1
	}
	// Halaman lewat batas: "Sebelumnya" mengarah ke halaman terakhir.
	if hal.Page > 1 && hal.TotalPage > 0 {
		data.PrevURL = data.Filter.url(min(hal.Page-1, hal.TotalPage))
	}
	if hal.Page < hal.TotalPage {
		data.NextURL = data.Filter.url(hal.Page + 1)
	}
	return data, http.StatusOK, nil
}

// url halaman riwayat dengan filter yang sama.
func (f riwayatFilter) url(page int) string {
	v := url.Values{}
	for k, id := range map[string]int64{"rekening_id": f.RekeningID, "kategori_id": f.KategoriID} {
		if id != 0 {
			v.Set(k, strconv.FormatInt(id, 10))
		}
	}
	for k, s := range map[string]string{"jenis": f.Jenis, "dari": f.Dari, "sampai": f.Sampai, "q": f.Q} {
		if s != "" {
			v.Set(k, s)
		}
	}
	v.Set("page", strconv.Itoa(page))
	return "/transaksi?" + v.Encode()
}

func parseTanggalOpsional(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	return time.ParseInLocation(time.DateOnly, s, time.Local)
}

// isiPilihan mengisi pilihan rekening, dan kategori sesuai jenis (transfer tidak pakai kategori).
func (h *transaksiHandler) isiPilihan(ctx context.Context, form *transaksiForm) error {
	var err error
	if form.Rekening, err = h.rekening.List(ctx); err != nil {
		return err
	}
	if form.Jenis == repository.TransaksiJenisTransfer {
		return nil
	}
	form.Kategori, err = h.kategori.ListByJenis(ctx, repository.KategoriJenis(form.Jenis))
	return err
}

func (h *transaksiHandler) showForm(w http.ResponseWriter, r *http.Request, form *transaksiForm) {
	if err := h.isiPilihan(r.Context(), form); err != nil {
		serverError(w, r, err)
		return
	}
	if !isHTMX(r) {
		h.page(w, r, http.StatusOK, form)
		return
	}
	if err := h.render.Partial(w, http.StatusOK, "transaksi_form.html", form); err != nil {
		serverError(w, r, err)
	}
}

func (h *transaksiHandler) newForm(w http.ResponseWriter, r *http.Request) {
	jenis := repository.TransaksiJenis(r.URL.Query().Get("jenis"))
	switch jenis {
	case repository.TransaksiJenisPemasukan, repository.TransaksiJenisPengeluaran, repository.TransaksiJenisTransfer:
	default:
		http.NotFound(w, r)
		return
	}
	h.showForm(w, r, &transaksiForm{Jenis: jenis, BiayaAdmin: "0", Tanggal: time.Now().Format(time.DateOnly), Alat: r.URL.Query().Get("asal") == "alat"})
}

func (h *transaksiHandler) editForm(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	t, err := h.svc.Get(r.Context(), id)
	if errors.Is(err, service.ErrTransaksiTidakAda) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	h.showForm(w, r, &transaksiForm{
		ID:               t.ID,
		Jenis:            t.Jenis,
		RekeningID:       t.RekeningID,
		RekeningTujuanID: t.RekeningTujuanID.Int64,
		KategoriID:       t.KategoriID.Int64,
		Jumlah:           strconv.FormatInt(t.Jumlah, 10),
		BiayaAdmin:       strconv.FormatInt(t.BiayaAdmin, 10),
		Tanggal:          t.Tanggal.Format(time.DateOnly),
		Catatan:          t.Catatan.String,
	})
}

func (h *transaksiHandler) create(w http.ResponseWriter, r *http.Request) {
	h.save(w, r, 0)
}

func (h *transaksiHandler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	h.save(w, r, id)
}

// save membuat transaksi baru (id 0) atau meng-update transaksi id.
func (h *transaksiHandler) save(w http.ResponseWriter, r *http.Request, id int64) {
	form := &transaksiForm{
		ID:               id,
		Jenis:            repository.TransaksiJenis(r.FormValue("jenis")),
		RekeningID:       formID(r, "rekening_id"),
		RekeningTujuanID: formID(r, "rekening_tujuan_id"),
		KategoriID:       formID(r, "kategori_id"),
		Jumlah:           strings.TrimSpace(r.FormValue("jumlah")),
		BiayaAdmin:       strings.TrimSpace(r.FormValue("biaya_admin")),
		Tanggal:          strings.TrimSpace(r.FormValue("tanggal")),
		Catatan:          r.FormValue("catatan"),
		Alat:             r.FormValue("asal") == "alat",
	}
	jumlah, msg := parseRupiah(form.Jumlah, "Jumlah")
	if msg != "" {
		h.formError(w, r, form, msg)
		return
	}
	// Biaya admin opsional: kosong berarti 0.
	var biayaAdmin int64
	if form.BiayaAdmin != "" {
		if biayaAdmin, msg = parseRupiah(form.BiayaAdmin, "Biaya admin"); msg != "" {
			h.formError(w, r, form, msg)
			return
		}
	}
	tanggal, msg := parseTanggal(form.Tanggal)
	if msg != "" {
		h.formError(w, r, form, msg)
		return
	}

	in := service.TransaksiInput{
		Jenis:            form.Jenis,
		RekeningID:       form.RekeningID,
		RekeningTujuanID: form.RekeningTujuanID,
		KategoriID:       form.KategoriID,
		Jumlah:           jumlah,
		BiayaAdmin:       biayaAdmin,
		Tanggal:          tanggal,
		Catatan:          form.Catatan,
	}
	var item service.TransaksiItem
	var err error
	if id == 0 {
		item, err = h.svc.Create(r.Context(), in)
	} else {
		item, err = h.svc.Update(r.Context(), id, in)
	}
	if errors.Is(err, service.ErrTransaksiTidakAda) {
		http.NotFound(w, r)
		return
	}
	if msg, ok := pesanBisnis(err); ok {
		h.formError(w, r, form, msg)
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}

	if !isHTMX(r) {
		http.Redirect(w, r, "/transaksi", http.StatusSeeOther)
		return
	}
	suksesModal(w, "Transaksi disimpan.")
	if form.Alat && id == 0 {
		// Dari bubble: halaman lain tidak punya daftar transaksi; refresh hanya halaman yang menampilkan saldo/daftar.
		if u, err := url.Parse(r.Header.Get("HX-Current-URL")); err == nil {
			switch u.Path {
			case "/", "/transaksi", "/rekening", "/kategori":
				w.Header().Set("HX-Refresh", "true")
			}
		}
		return
	}
	if err := h.render.Partial(w, http.StatusOK, "transaksi_row.html", item); err != nil {
		serverError(w, r, err)
	}
}

func (h *transaksiHandler) formError(w http.ResponseWriter, r *http.Request, form *transaksiForm, msg string) {
	if isHTMX(r) {
		pesanError(w, r, h.render, "#pesan-form", msg)
		return
	}
	form.Error = msg
	if err := h.isiPilihan(r.Context(), form); err != nil {
		serverError(w, r, err)
		return
	}
	h.page(w, r, http.StatusUnprocessableEntity, form)
}

func (h *transaksiHandler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	err := h.svc.Delete(r.Context(), id)
	if errors.Is(err, service.ErrTransaksiTidakAda) {
		http.NotFound(w, r)
		return
	}
	if msg, ok := pesanBisnis(err); ok {
		pesanError(w, r, h.render, "#pesan-konfirmasi", msg)
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	suksesModal(w, "Transaksi dihapus.")
	w.WriteHeader(http.StatusOK)
}

// formID: id dari <select>; kosong/tidak valid jadi 0 dan ditolak service sebagai "wajib dipilih".
func formID(r *http.Request, key string) int64 {
	id, _ := strconv.ParseInt(r.FormValue(key), 10, 64)
	return id
}

func parseTanggal(s string) (time.Time, string) {
	if s == "" {
		return time.Time{}, "Tanggal wajib diisi."
	}
	t, err := time.ParseInLocation(time.DateOnly, s, time.Local)
	if err != nil {
		return time.Time{}, "Tanggal tidak valid."
	}
	return t, ""
}
