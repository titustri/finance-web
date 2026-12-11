package handler

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"keuangan/internal/repository"
	"keuangan/internal/service"
	"keuangan/web"
)

const formatKodeBulan = "2006-01"

type PlanningService interface {
	ListBulan(ctx context.Context) ([]time.Time, error)
	Detail(ctx context.Context, bulan time.Time) (service.PlanningDetail, error)
	GetSection(ctx context.Context, id int64) (service.Section, error)
	RingkasanBulan(ctx context.Context, planningID int64) (service.RingkasanPlanning, error)
	Create(ctx context.Context, bulan time.Time, sumber service.SumberPlanning, templateID int64) (repository.Planning, error)
	Delete(ctx context.Context, bulan time.Time) error
	UpdateSection(ctx context.Context, id int64, nama string) (service.Section, error)
	TambahEvent(ctx context.Context, bulan time.Time, in service.EventInput) (int64, error)
	Terapkan(ctx context.Context, bulan time.Time, templateID int64) error
	Lepas(ctx context.Context, bulan time.Time, templateID int64) error
	HapusSection(ctx context.Context, id int64) error
	GetPemasukan(ctx context.Context, id int64) (service.PemasukanPlanning, error)
	CreatePemasukan(ctx context.Context, sectionID int64, in service.PemasukanInput) error
	UpdatePemasukan(ctx context.Context, id int64, in service.PemasukanInput) error
	DeletePemasukan(ctx context.Context, id int64) error
	GetItem(ctx context.Context, id int64) (service.PlanningItem, error)
	CreateItem(ctx context.Context, sectionID int64, in service.PlanningItemInput) (service.PlanningItem, error)
	UpdateItem(ctx context.Context, id int64, in service.PlanningItemInput) (service.PlanningItem, error)
	DeleteItem(ctx context.Context, id int64) error
	Centang(ctx context.Context, itemID int64, in service.CentangInput) (service.PlanningItem, error)
	Uncheck(ctx context.Context, itemID int64) (service.PlanningItem, error)
}

// ringkasanView: kartu ringkasan bulan (F17). OOB: dikirim sebagai hx-swap-oob bersama respons item.
type ringkasanView struct {
	service.RingkasanPlanning
	OOB bool
}

// sectionView: satu section di halaman. Grup hanya untuk section bulanan (item per grup);
// TemplateBulanan = pilihan "Terapkan template". OOB: ringkasan section dikirim sebagai hx-swap-oob bersama respons item.
type sectionView struct {
	service.Section
	Grup            []planningGrup
	TemplateBulanan []service.TemplateRingkas
	OOB             bool
}

func (v sectionView) PemasukanList() pemasukanList {
	id := strconv.FormatInt(v.ID, 10)
	return pemasukanList{
		DOMID: "section-" + id + "-pemasukan", Total: v.Pemasukan, Baris: v.BarisPemasukan,
		TambahURL: "/planning/section/" + id + "/pemasukan/new", Dasar: "/planning/pemasukan/",
	}
}

// pemasukanList: blok "Pemasukan" (F19) di section planning dan detail template.
// Baris: []service.BarisPemasukan atau []service.TemplatePemasukan (template hanya membaca ID, Nama, Nominal).
type pemasukanList struct {
	DOMID     string // id blok, target swap respons tambah/edit/hapus
	Total     int64
	Baris     any
	TambahURL string
	Dasar     string // URL baris = Dasar + id
}

// pemasukanForm: form baris pemasukan di modal, dipakai planning & template.
type pemasukanForm struct {
	ID       int64
	Aksi     string // URL POST (tambah) atau PUT (edit)
	Target   string // blok pemasukan yang diganti
	BatalURL string
	Nama     string
	Nominal  string
	Error    string
}

// itemRespons: baris item (nil untuk hapus/pemasukan) + ringkasan bulan & section OOB.
type itemRespons struct {
	Item      *service.PlanningItem
	Ringkasan ringkasanView
	Section   sectionView
}

type planningHandler struct {
	svc      PlanningService
	template TemplateService // pilihan template untuk buat planning, terapkan, dan tambah event
	rekening RekeningService
	kategori KategoriService
	render   *web.Renderer
}

type planningGrup struct {
	service.RingkasanGrup
	Items []service.PlanningItem
}

type planningPage struct {
	Bulan           time.Time
	History         []time.Time
	Planning        *service.PlanningDetail // nil: bulan ini belum punya planning
	Ringkasan       ringkasanView
	Sections        []sectionView
	TemplateDefault *service.TemplateRingkas
	TemplateBulanan []service.TemplateRingkas
	TemplateEvent   []service.TemplateRingkas
	AdaBulanLalu    bool   // opsi "Duplikat dari bulan lalu"
	Sumber          string // isian form "Buat planning"
	Error           string
	Form            *planningItemForm
	Centang         *centangForm
	PemasukanForm   *pemasukanForm
}

func (p planningPage) BulanLalu() time.Time { return p.Bulan.AddDate(0, -1, 0) }

// centangForm: isian modal centang (F10).
type centangForm struct {
	Item       service.PlanningItem
	RekeningID int64
	Jumlah     string
	BiayaAdmin string
	Tanggal    string
	Error      string
	Rekening   []repository.Rekening
}

// planningItemForm dipakai item planning dan item template (F12); URL aksi diisi pemakainya.
// Event: form item event (tanpa grup).
type planningItemForm struct {
	ID               int64
	SectionID        int64
	Event            bool
	Bulan            time.Time
	Aksi             string // URL POST (tambah) atau PUT (edit)
	Target           string // baris yang diganti saat edit
	BatalURL         string
	Nama             string
	Grup             repository.PlanningItemGrup
	Jenis            repository.PlanningItemJenis
	KategoriID       int64
	RekeningTujuanID int64
	Nominal          string
	Catatan          string
	Error            string
	Kategori         []repository.Kategori
	Rekening         []repository.Rekening
}

// PilihanKategori: kategori item planning/template selalu jenis pengeluaran.
func (f planningItemForm) PilihanKategori() kategoriSelect {
	return kategoriSelect{Jenis: repository.KategoriJenisPengeluaran, List: f.Kategori, Terpilih: f.KategoriID}
}

// pathBulan membaca {bulan} berformat YYYY-MM.
func pathBulan(r *http.Request) (time.Time, bool) {
	t, err := time.ParseInLocation(formatKodeBulan, r.PathValue("bulan"), time.Local)
	return t, err == nil
}

func urlPlanning(bulan time.Time) string {
	return "/planning/" + bulan.Format(formatKodeBulan)
}

// index: default bulan depan (PRD F9).
func (h *planningHandler) index(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, urlPlanning(service.AwalBulan(time.Now()).AddDate(0, 1, 0)), http.StatusSeeOther)
}

func (h *planningHandler) show(w http.ResponseWriter, r *http.Request) {
	bulan, ok := pathBulan(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	h.page(w, r, http.StatusOK, &planningPage{Bulan: bulan})
}

// page melengkapi data halaman (history, pilihan template, section & item) lalu render.
func (h *planningHandler) page(w http.ResponseWriter, r *http.Request, status int, data *planningPage) {
	ctx := r.Context()
	var err error
	if data.History, err = h.svc.ListBulan(ctx); err != nil {
		serverError(w, r, err)
		return
	}
	templates, err := h.template.List(ctx)
	if err != nil {
		serverError(w, r, err)
		return
	}
	for _, t := range templates {
		if t.Tipe == repository.PlanningTemplateTipeEvent {
			data.TemplateEvent = append(data.TemplateEvent, t)
			continue
		}
		data.TemplateBulanan = append(data.TemplateBulanan, t)
		if t.IsDefault {
			data.TemplateDefault = &t
		}
	}
	d, err := h.svc.Detail(ctx, data.Bulan)
	switch {
	case errors.Is(err, service.ErrPlanningTidakAda):
		data.AdaBulanLalu = slices.ContainsFunc(data.History, data.BulanLalu().Equal)
		if data.Sumber == "" {
			data.Sumber = string(service.SumberKosong)
			if data.TemplateDefault != nil {
				data.Sumber = string(service.SumberDefault)
			}
		}
	case err != nil:
		serverError(w, r, err)
		return
	default:
		data.Planning = &d
		data.Ringkasan = ringkasanView{RingkasanPlanning: d.Ringkasan}
		for _, sec := range d.Sections {
			v := viewSection(sec)
			v.TemplateBulanan = data.TemplateBulanan
			data.Sections = append(data.Sections, v)
		}
	}
	if err := h.render.Page(w, status, "planning.html", data); err != nil {
		serverError(w, r, err)
	}
}

func viewSection(sec service.Section) sectionView {
	v := sectionView{Section: sec}
	if sec.Event() {
		return v
	}
	for _, g := range sec.Ringkasan.Grup {
		v.Grup = append(v.Grup, planningGrup{RingkasanGrup: g})
	}
	for _, it := range sec.Items {
		for i := range v.Grup {
			if v.Grup[i].Grup == it.Grup.PlanningItemGrup {
				v.Grup[i].Items = append(v.Grup[i].Items, it)
			}
		}
	}
	return v
}

func (h *planningHandler) create(w http.ResponseWriter, r *http.Request) {
	bulan, ok := pathBulan(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	data := &planningPage{Bulan: bulan, Sumber: r.FormValue("sumber")}
	_, err := h.svc.Create(r.Context(), bulan, service.SumberPlanning(data.Sumber), formID(r, "template_id"))
	if err != nil {
		msg, ok := pesanBisnis(err)
		if !ok {
			serverError(w, r, err)
			return
		}
		if isHTMX(r) {
			pesanError(w, r, h.render, "#pesan-buat", msg)
			return
		}
		data.Error = msg
		h.page(w, r, http.StatusUnprocessableEntity, data)
		return
	}
	redirect(w, r, urlPlanning(bulan))
}

func (h *planningHandler) delete(w http.ResponseWriter, r *http.Request) {
	bulan, ok := pathBulan(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	err := h.svc.Delete(r.Context(), bulan)
	if errors.Is(err, service.ErrPlanningTidakAda) {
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
	redirect(w, r, urlPlanning(bulan))
}

// aksiBulan: hasil aksi tingkat section (ubah section, event, template). Sukses -> muat ulang halaman bulan;
// gagal validasi -> pesan di target (htmx) atau halaman dengan pesan.
func (h *planningHandler) aksiBulan(w http.ResponseWriter, r *http.Request, bulan time.Time, target string, err error) {
	if errors.Is(err, service.ErrPlanningTidakAda) || errors.Is(err, service.ErrSectionTidakAda) || errors.Is(err, service.ErrTemplateTidakDiterapkan) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		msg, ok := pesanBisnis(err)
		if !ok {
			serverError(w, r, err)
			return
		}
		if isHTMX(r) {
			pesanError(w, r, h.render, target, msg)
			return
		}
		h.page(w, r, http.StatusUnprocessableEntity, &planningPage{Bulan: bulan, Error: msg})
		return
	}
	redirect(w, r, urlPlanning(bulan))
}

// sectionDariPath: section {id}; menulis 404/500 sendiri kalau gagal.
func (h *planningHandler) sectionDariPath(w http.ResponseWriter, r *http.Request) (service.Section, bool) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return service.Section{}, false
	}
	sec, err := h.svc.GetSection(r.Context(), id)
	if errors.Is(err, service.ErrSectionTidakAda) {
		http.NotFound(w, r)
		return sec, false
	}
	if err != nil {
		serverError(w, r, err)
		return sec, false
	}
	return sec, true
}

func (h *planningHandler) updateSection(w http.ResponseWriter, r *http.Request) {
	sec, ok := h.sectionDariPath(w, r)
	if !ok {
		return
	}
	_, err := h.svc.UpdateSection(r.Context(), sec.ID, r.FormValue("nama"))
	h.aksiBulan(w, r, sec.Bulan, "#pesan-section-"+strconv.FormatInt(sec.ID, 10), err)
}

func (h *planningHandler) hapusSection(w http.ResponseWriter, r *http.Request) {
	sec, ok := h.sectionDariPath(w, r)
	if !ok {
		return
	}
	h.aksiBulan(w, r, sec.Bulan, "#pesan-konfirmasi", h.svc.HapusSection(r.Context(), sec.ID))
}

// tambahEvent: template_id terisi = dari template event; kosong = event ad-hoc (nama).
func (h *planningHandler) tambahEvent(w http.ResponseWriter, r *http.Request) {
	bulan, ok := pathBulan(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	_, err := h.svc.TambahEvent(r.Context(), bulan, service.EventInput{TemplateID: formID(r, "template_id"), Nama: r.FormValue("nama")})
	h.aksiBulan(w, r, bulan, "#pesan-event", err)
}

func (h *planningHandler) terapkan(w http.ResponseWriter, r *http.Request) {
	bulan, ok := pathBulan(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	h.aksiBulan(w, r, bulan, "#pesan-terapkan", h.svc.Terapkan(r.Context(), bulan, formID(r, "template_id")))
}

// lepas: lepas template dari section (bulanan: template yang diterapkan; event: template asalnya).
// Lewat section, bukan /planning/{bulan}/template/{id}, karena pola itu bentrok dengan /planning/item/{id}/centang di ServeMux.
func (h *planningHandler) lepas(w http.ResponseWriter, r *http.Request) {
	sec, ok := h.sectionDariPath(w, r)
	if !ok {
		return
	}
	templateID := sec.TerapanTemplateID
	if sec.Event() {
		templateID = sec.TemplateID
	}
	if !templateID.Valid {
		http.NotFound(w, r)
		return
	}
	h.aksiBulan(w, r, sec.Bulan, "#pesan-konfirmasi", h.svc.Lepas(r.Context(), sec.Bulan, templateID.Int64))
}

func (h *planningHandler) isiPilihan(ctx context.Context, form *planningItemForm) error {
	var err error
	if form.Rekening, err = h.rekening.List(ctx); err != nil {
		return err
	}
	form.Kategori, err = h.kategori.ListByJenis(ctx, repository.KategoriJenisPengeluaran)
	return err
}

func (form *planningItemForm) aksiPlanning() {
	form.BatalURL = urlPlanning(form.Bulan)
	if form.ID == 0 {
		form.Aksi = "/planning/section/" + strconv.FormatInt(form.SectionID, 10) + "/item"
		return
	}
	form.Aksi = "/planning/item/" + strconv.FormatInt(form.ID, 10)
	form.Target = "#planning-item-" + strconv.FormatInt(form.ID, 10)
}

func (h *planningHandler) showForm(w http.ResponseWriter, r *http.Request, form *planningItemForm) {
	form.aksiPlanning()
	if err := h.isiPilihan(r.Context(), form); err != nil {
		serverError(w, r, err)
		return
	}
	if !isHTMX(r) {
		h.page(w, r, http.StatusOK, &planningPage{Bulan: form.Bulan, Form: form})
		return
	}
	if err := h.render.Partial(w, http.StatusOK, "planning_item_form.html", form); err != nil {
		serverError(w, r, err)
	}
}

func formItemSection(sec service.Section) *planningItemForm {
	return &planningItemForm{SectionID: sec.ID, Event: sec.Event(), Bulan: sec.Bulan}
}

func (h *planningHandler) newItemForm(w http.ResponseWriter, r *http.Request) {
	sec, ok := h.sectionDariPath(w, r)
	if !ok {
		return
	}
	form := formItemSection(sec)
	form.Jenis = repository.PlanningItemJenisPengeluaran
	if !form.Event {
		form.Grup = repository.PlanningItemGrup(r.URL.Query().Get("grup"))
	}
	h.showForm(w, r, form)
}

func (h *planningHandler) editItemForm(w http.ResponseWriter, r *http.Request) {
	it, ok := h.itemDariPath(w, r)
	if !ok {
		return
	}
	h.showForm(w, r, &planningItemForm{
		ID:               it.ID,
		SectionID:        it.SectionID,
		Event:            it.TipeSection == repository.PlanningSectionTipeEvent,
		Bulan:            it.Bulan,
		Nama:             it.Nama,
		Grup:             it.Grup.PlanningItemGrup,
		Jenis:            it.Jenis,
		KategoriID:       it.KategoriID.Int64,
		RekeningTujuanID: it.RekeningTujuanID.Int64,
		Nominal:          strconv.FormatInt(it.Nominal, 10),
		Catatan:          it.Catatan.String,
	})
}

func (h *planningHandler) createItem(w http.ResponseWriter, r *http.Request) {
	sec, ok := h.sectionDariPath(w, r)
	if !ok {
		return
	}
	h.saveItem(w, r, formItemSection(sec))
}

func (h *planningHandler) updateItem(w http.ResponseWriter, r *http.Request) {
	lama, ok := h.itemDariPath(w, r)
	if !ok {
		return
	}
	h.saveItem(w, r, &planningItemForm{
		ID: lama.ID, SectionID: lama.SectionID, Event: lama.TipeSection == repository.PlanningSectionTipeEvent,
		Bulan: lama.Bulan, Grup: lama.Grup.PlanningItemGrup,
	})
}

// saveItem: form.ID 0 = tambah ke section form.SectionID; selain itu edit (form.Grup = grup lama).
func (h *planningHandler) saveItem(w http.ResponseWriter, r *http.Request, form *planningItemForm) {
	grupLama := form.Grup
	in, msg := bacaFormItem(r, form)
	var it service.PlanningItem
	if msg == "" {
		var err error
		if form.ID == 0 {
			it, err = h.svc.CreateItem(r.Context(), form.SectionID, in)
		} else {
			it, err = h.svc.UpdateItem(r.Context(), form.ID, in)
		}
		if errors.Is(err, service.ErrItemTidakAda) || errors.Is(err, service.ErrSectionTidakAda) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			var ok bool
			if msg, ok = pesanBisnis(err); !ok {
				serverError(w, r, err)
				return
			}
		}
	}
	if msg != "" {
		if isHTMX(r) {
			pesanError(w, r, h.render, "#pesan-form", msg)
			return
		}
		form.Error = msg
		form.aksiPlanning()
		if err := h.isiPilihan(r.Context(), form); err != nil {
			serverError(w, r, err)
			return
		}
		h.page(w, r, http.StatusUnprocessableEntity, &planningPage{Bulan: form.Bulan, Form: form})
		return
	}

	if !isHTMX(r) {
		http.Redirect(w, r, urlPlanning(form.Bulan), http.StatusSeeOther)
		return
	}
	switch {
	case form.ID == 0:
		// Grup dipilih di form, jadi daftar tujuan baru diketahui setelah submit.
		target := "#section-" + strconv.FormatInt(it.SectionID, 10) + "-item"
		if !form.Event {
			target = "#section-" + strconv.FormatInt(it.SectionID, 10) + "-grup-" + string(it.Grup.PlanningItemGrup)
		}
		w.Header().Set("HX-Retarget", target)
		w.Header().Set("HX-Reswap", "beforeend")
	case it.Grup.PlanningItemGrup != grupLama:
		w.Header().Set("HX-Refresh", "true")
		return
	}
	h.responsItem(w, r, &it, it.SectionID, "Item planning disimpan.")
}

func (h *planningHandler) deleteItem(w http.ResponseWriter, r *http.Request) {
	it, ok := h.itemDariPath(w, r)
	if !ok {
		return
	}
	err := h.svc.DeleteItem(r.Context(), it.ID)
	if errors.Is(err, service.ErrItemTidakAda) {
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
	// Tanpa baris: htmx mengganti baris dengan kosong (baris hilang); ringkasan lewat OOB.
	h.responsItem(w, r, nil, it.SectionID, "Item planning dihapus.")
}

// responsItem: respons sukses aksi item = baris item + ringkasan bulan & section (hx-swap-oob).
func (h *planningHandler) responsItem(w http.ResponseWriter, r *http.Request, it *service.PlanningItem, sectionID int64, pesan string) {
	h.responsSection(w, r, "planning_item_respons.html", it, sectionID, pesan)
}

// responsSection: respons sukses aksi item/pemasukan (partial nama) beserta ringkasan bulan & section.
func (h *planningHandler) responsSection(w http.ResponseWriter, r *http.Request, nama string, it *service.PlanningItem, sectionID int64, pesan string) {
	sec, err := h.svc.GetSection(r.Context(), sectionID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	bulan, err := h.svc.RingkasanBulan(r.Context(), sec.PlanningID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	suksesModal(w, pesan)
	data := itemRespons{
		Item:      it,
		Ringkasan: ringkasanView{RingkasanPlanning: bulan, OOB: true},
		Section:   sectionView{Section: sec, OOB: true},
	}
	if err := h.render.Partial(w, http.StatusOK, nama, data); err != nil {
		serverError(w, r, err)
	}
}

func (h *planningHandler) showCentang(w http.ResponseWriter, r *http.Request, status int, form *centangForm) {
	var err error
	if form.Rekening, err = h.rekening.List(r.Context()); err != nil {
		serverError(w, r, err)
		return
	}
	if !isHTMX(r) {
		h.page(w, r, status, &planningPage{Bulan: form.Item.Bulan, Centang: form})
		return
	}
	if err := h.render.Partial(w, status, "planning_centang_form.html", form); err != nil {
		serverError(w, r, err)
	}
}

// itemDariPath: item {id}; menulis 404/500 sendiri kalau gagal.
func (h *planningHandler) itemDariPath(w http.ResponseWriter, r *http.Request) (service.PlanningItem, bool) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return service.PlanningItem{}, false
	}
	it, err := h.svc.GetItem(r.Context(), id)
	if errors.Is(err, service.ErrItemTidakAda) {
		http.NotFound(w, r)
		return it, false
	}
	if err != nil {
		serverError(w, r, err)
		return it, false
	}
	return it, true
}

// centangForm: default nominal = nominal rencana, tanggal = hari ini, biaya admin 0.
func (h *planningHandler) centangForm(w http.ResponseWriter, r *http.Request) {
	it, ok := h.itemDariPath(w, r)
	if !ok {
		return
	}
	if it.TransaksiID.Valid {
		http.Error(w, "Item sudah tercentang.", http.StatusConflict)
		return
	}
	h.showCentang(w, r, http.StatusOK, &centangForm{
		Item:       it,
		Jumlah:     strconv.FormatInt(it.Nominal, 10),
		BiayaAdmin: "0",
		Tanggal:    time.Now().Format(time.DateOnly),
	})
}

func (h *planningHandler) centang(w http.ResponseWriter, r *http.Request) {
	it, ok := h.itemDariPath(w, r)
	if !ok {
		return
	}
	form := &centangForm{
		Item:       it,
		RekeningID: formID(r, "rekening_id"),
		Jumlah:     strings.TrimSpace(r.FormValue("jumlah")),
		BiayaAdmin: strings.TrimSpace(r.FormValue("biaya_admin")),
		Tanggal:    strings.TrimSpace(r.FormValue("tanggal")),
	}
	in := service.CentangInput{RekeningID: form.RekeningID}
	var msg string
	in.Jumlah, msg = parseRupiah(form.Jumlah, "Nominal")
	if msg == "" && form.BiayaAdmin != "" {
		in.BiayaAdmin, msg = parseRupiah(form.BiayaAdmin, "Biaya admin")
	}
	if msg == "" {
		in.Tanggal, msg = parseTanggal(form.Tanggal)
	}
	if msg == "" {
		hasil, err := h.svc.Centang(r.Context(), it.ID, in)
		switch {
		case err == nil:
			if !isHTMX(r) {
				http.Redirect(w, r, urlPlanning(it.Bulan), http.StatusSeeOther)
				return
			}
			h.responsItem(w, r, &hasil, hasil.SectionID, "Item dicentang.")
			return
		case errors.Is(err, service.ErrItemTercentang):
			msg = "Item sudah tercentang."
		default:
			var ok bool
			if msg, ok = pesanBisnis(err); !ok {
				serverError(w, r, err)
				return
			}
		}
	}
	if isHTMX(r) {
		pesanError(w, r, h.render, "#pesan-form", msg)
		return
	}
	form.Error = msg
	h.showCentang(w, r, http.StatusUnprocessableEntity, form)
}

func (h *planningHandler) uncheck(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	it, err := h.svc.Uncheck(r.Context(), id)
	switch {
	case errors.Is(err, service.ErrItemTidakAda):
		http.NotFound(w, r)
		return
	case errors.Is(err, service.ErrItemBelumTercentang):
		pesanError(w, r, h.render, "#pesan-konfirmasi", "Item belum tercentang.")
		return
	case err != nil:
		if msg, ok := pesanBisnis(err); ok {
			pesanError(w, r, h.render, "#pesan-konfirmasi", msg)
			return
		}
		serverError(w, r, err)
		return
	}
	h.responsItem(w, r, &it, it.SectionID, "Centang dibatalkan.")
}

// bacaFormItem mengisi form dari request dan menyusun input service (item planning & item template).
// Pesan tidak kosong = isian nominal tidak valid.
func bacaFormItem(r *http.Request, form *planningItemForm) (service.PlanningItemInput, string) {
	form.Nama = r.FormValue("nama")
	form.Grup = repository.PlanningItemGrup(r.FormValue("grup"))
	form.Jenis = repository.PlanningItemJenis(r.FormValue("jenis"))
	form.Nominal = strings.TrimSpace(r.FormValue("nominal"))
	form.Catatan = r.FormValue("catatan")
	// Form menampilkan kategori dan rekening tujuan sekaligus; yang dipakai hanya sesuai jenis.
	if form.Jenis == repository.PlanningItemJenisTransfer {
		form.RekeningTujuanID = formID(r, "rekening_tujuan_id")
	} else {
		form.KategoriID = formID(r, "kategori_id")
	}
	nominal, msg := parseRupiah(form.Nominal, "Nominal rencana")
	return service.PlanningItemInput{
		Nama: form.Nama, Grup: form.Grup, Jenis: form.Jenis, KategoriID: form.KategoriID,
		RekeningTujuanID: form.RekeningTujuanID, Nominal: nominal, Catatan: form.Catatan,
	}, msg
}

// showPemasukanForm: modal form baris pemasukan (htmx) atau halaman planning dengan modal terbuka.
func (h *planningHandler) showPemasukanForm(w http.ResponseWriter, r *http.Request, status int, bulan time.Time, form *pemasukanForm) {
	form.BatalURL = urlPlanning(bulan)
	if !isHTMX(r) {
		h.page(w, r, status, &planningPage{Bulan: bulan, PemasukanForm: form})
		return
	}
	if err := h.render.Partial(w, status, "planning_pemasukan_form.html", form); err != nil {
		serverError(w, r, err)
	}
}

func formPemasukanSection(sec service.Section) *pemasukanForm {
	v := sectionView{Section: sec}.PemasukanList()
	return &pemasukanForm{Aksi: "/planning/section/" + strconv.FormatInt(sec.ID, 10) + "/pemasukan", Target: "#" + v.DOMID}
}

func formPemasukanBaris(b service.PemasukanPlanning) *pemasukanForm {
	return &pemasukanForm{
		ID: b.ID, Aksi: "/planning/pemasukan/" + strconv.FormatInt(b.ID, 10),
		Target: "#section-" + strconv.FormatInt(b.SectionID, 10) + "-pemasukan",
		Nama:   b.Nama, Nominal: strconv.FormatInt(b.Nominal, 10),
	}
}

func (h *planningHandler) newPemasukanForm(w http.ResponseWriter, r *http.Request) {
	sec, ok := h.sectionDariPath(w, r)
	if !ok {
		return
	}
	h.showPemasukanForm(w, r, http.StatusOK, sec.Bulan, formPemasukanSection(sec))
}

// pemasukanDariPath: baris pemasukan {id}; menulis 404/500 sendiri kalau gagal.
func (h *planningHandler) pemasukanDariPath(w http.ResponseWriter, r *http.Request) (service.PemasukanPlanning, bool) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return service.PemasukanPlanning{}, false
	}
	b, err := h.svc.GetPemasukan(r.Context(), id)
	if errors.Is(err, service.ErrPemasukanTidakAda) {
		http.NotFound(w, r)
		return b, false
	}
	if err != nil {
		serverError(w, r, err)
		return b, false
	}
	return b, true
}

func (h *planningHandler) editPemasukanForm(w http.ResponseWriter, r *http.Request) {
	b, ok := h.pemasukanDariPath(w, r)
	if !ok {
		return
	}
	h.showPemasukanForm(w, r, http.StatusOK, b.Bulan, formPemasukanBaris(b))
}

func (h *planningHandler) createPemasukan(w http.ResponseWriter, r *http.Request) {
	sec, ok := h.sectionDariPath(w, r)
	if !ok {
		return
	}
	form := formPemasukanSection(sec)
	in, msg := bacaFormPemasukan(r, form)
	if msg == "" {
		if msg, ok = pesanPemasukan(w, r, h.svc.CreatePemasukan(r.Context(), sec.ID, in)); !ok {
			return
		}
	}
	h.selesaiPemasukan(w, r, sec.Bulan, sec.ID, form, msg, "Pemasukan ditambahkan.")
}

func (h *planningHandler) updatePemasukan(w http.ResponseWriter, r *http.Request) {
	b, ok := h.pemasukanDariPath(w, r)
	if !ok {
		return
	}
	form := formPemasukanBaris(b)
	in, msg := bacaFormPemasukan(r, form)
	if msg == "" {
		if msg, ok = pesanPemasukan(w, r, h.svc.UpdatePemasukan(r.Context(), b.ID, in)); !ok {
			return
		}
	}
	h.selesaiPemasukan(w, r, b.Bulan, b.SectionID, form, msg, "Pemasukan disimpan.")
}

func (h *planningHandler) deletePemasukan(w http.ResponseWriter, r *http.Request) {
	b, ok := h.pemasukanDariPath(w, r)
	if !ok {
		return
	}
	if _, ok := pesanPemasukan(w, r, h.svc.DeletePemasukan(r.Context(), b.ID)); !ok {
		return
	}
	h.selesaiPemasukan(w, r, b.Bulan, b.SectionID, nil, "", "Pemasukan dihapus.")
}

// pesanPemasukan: err service -> pesan validasi; ok false = respons 404/500 sudah ditulis.
func pesanPemasukan(w http.ResponseWriter, r *http.Request, err error) (string, bool) {
	if err == nil {
		return "", true
	}
	if errors.Is(err, service.ErrPemasukanTidakAda) || errors.Is(err, service.ErrSectionTidakAda) ||
		errors.Is(err, service.ErrTemplatePemasukanTidakAda) || errors.Is(err, service.ErrTemplateTidakAda) {
		http.NotFound(w, r)
		return "", false
	}
	msg, ok := pesanBisnis(err)
	if !ok {
		serverError(w, r, err)
	}
	return msg, ok
}

// selesaiPemasukan: gagal validasi -> pesan di form; sukses -> blok pemasukan + ringkasan (htmx) atau redirect.
func (h *planningHandler) selesaiPemasukan(w http.ResponseWriter, r *http.Request, bulan time.Time, sectionID int64, form *pemasukanForm, msg, pesan string) {
	switch {
	case msg != "" && isHTMX(r):
		pesanError(w, r, h.render, "#pesan-form", msg)
	case msg != "":
		form.Error = msg
		h.showPemasukanForm(w, r, http.StatusUnprocessableEntity, bulan, form)
	case !isHTMX(r):
		http.Redirect(w, r, urlPlanning(bulan), http.StatusSeeOther)
	default:
		h.responsSection(w, r, "planning_pemasukan_respons.html", nil, sectionID, pesan)
	}
}

// bacaFormPemasukan mengisi form dari request (planning & template). Pesan tidak kosong = nominal tidak valid.
func bacaFormPemasukan(r *http.Request, form *pemasukanForm) (service.PemasukanInput, string) {
	form.Nama = r.FormValue("nama")
	form.Nominal = strings.TrimSpace(r.FormValue("nominal"))
	nominal, msg := parseRupiah(form.Nominal, "Nominal pemasukan")
	return service.PemasukanInput{Nama: form.Nama, Nominal: nominal}, msg
}
