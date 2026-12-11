package handler

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"keuangan/internal/repository"
	"keuangan/internal/service"
	"keuangan/web"
)

type TemplateService interface {
	List(ctx context.Context) ([]service.TemplateRingkas, error)
	Get(ctx context.Context, id int64) (service.Template, error)
	Create(ctx context.Context, in service.TemplateInput) (service.Template, error)
	Update(ctx context.Context, id int64, in service.TemplateInput) (service.Template, error)
	SetDefault(ctx context.Context, id int64) error
	Duplikat(ctx context.Context, id int64) (service.Template, error)
	Delete(ctx context.Context, id int64) error
	Items(ctx context.Context, templateID int64) ([]service.TemplateItem, error)
	GetItem(ctx context.Context, id int64) (service.TemplateItem, error)
	CreateItem(ctx context.Context, templateID int64, in service.PlanningItemInput) (service.TemplateItem, error)
	UpdateItem(ctx context.Context, id int64, in service.PlanningItemInput) (service.TemplateItem, error)
	DeleteItem(ctx context.Context, id int64) error
	Pemasukan(ctx context.Context, templateID int64) ([]service.TemplatePemasukan, error)
	GetPemasukan(ctx context.Context, id int64) (service.TemplatePemasukan, error)
	CreatePemasukan(ctx context.Context, templateID int64, in service.PemasukanInput) error
	UpdatePemasukan(ctx context.Context, id int64, in service.PemasukanInput) error
	DeletePemasukan(ctx context.Context, id int64) error
}

type templateHandler struct {
	svc      TemplateService
	planning *planningHandler // pilihan rekening/kategori form item
	render   *web.Renderer
}

type templateForm struct {
	ID    int64
	Nama  string
	Tipe  repository.PlanningTemplateTipe
	Error string
}

type templateListPage struct {
	Templates []service.TemplateRingkas
	Form      *templateForm
}

type templateGrup struct {
	Grup  repository.PlanningItemGrup
	Judul string
	Items []service.TemplateItem
}

// templateDetailPage: template bulanan menampilkan item per grup (Grup), template event satu list (Items).
type templateDetailPage struct {
	Template      service.Template
	Ringkasan     templateRingkasan
	Pemasukan     []service.TemplatePemasukan
	Grup          []templateGrup
	Items         []service.TemplateItem
	Error         string
	Form          *templateForm
	ItemForm      *planningItemForm
	PemasukanForm *pemasukanForm
}

func (p templateDetailPage) Event() bool {
	return p.Template.Tipe == repository.PlanningTemplateTipeEvent
}

// templateRingkasan: kartu ringkasan & grafik template (F20). OOB: dikirim bersama respons item/pemasukan.
type templateRingkasan struct {
	service.RingkasanPlanning
	Event bool
	OOB   bool
}

// templateRespons: baris item atau blok pemasukan (keduanya nil untuk hapus item) + ringkasan OOB.
type templateRespons struct {
	Item      *service.TemplateItem
	Pemasukan *pemasukanList
	Ringkasan templateRingkasan
}

func (p templateDetailPage) PemasukanList() pemasukanList {
	return listPemasukanTemplate(p.Template, p.Pemasukan)
}

func listPemasukanTemplate(t service.Template, baris []service.TemplatePemasukan) pemasukanList {
	return pemasukanList{
		DOMID: "template-pemasukan", Total: t.Pemasukan, Baris: baris,
		TambahURL: urlTemplate(t.ID) + "/pemasukan/new", Dasar: "/planning/template/pemasukan/",
	}
}

func urlTemplate(id int64) string {
	return "/planning/template/" + strconv.FormatInt(id, 10)
}

func (h *templateHandler) list(w http.ResponseWriter, r *http.Request) {
	h.listPage(w, r, http.StatusOK, nil)
}

func (h *templateHandler) listPage(w http.ResponseWriter, r *http.Request, status int, form *templateForm) {
	list, err := h.svc.List(r.Context())
	if err != nil {
		serverError(w, r, err)
		return
	}
	if err := h.render.Page(w, status, "planning_template.html", templateListPage{Templates: list, Form: form}); err != nil {
		serverError(w, r, err)
	}
}

func (h *templateHandler) detail(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	h.detailPage(w, r, http.StatusOK, id, &templateDetailPage{})
}

func (h *templateHandler) detailPage(w http.ResponseWriter, r *http.Request, status int, id int64, data *templateDetailPage) {
	t, err := h.svc.Get(r.Context(), id)
	if errors.Is(err, service.ErrTemplateTidakAda) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	items, err := h.svc.Items(r.Context(), id)
	if err != nil {
		serverError(w, r, err)
		return
	}
	if data.Pemasukan, err = h.svc.Pemasukan(r.Context(), id); err != nil {
		serverError(w, r, err)
		return
	}
	data.Template = t
	data.Ringkasan = templateRingkasan{RingkasanPlanning: service.RingkasanTemplate(t, items), Event: data.Event()}
	if data.Event() {
		data.Items = items
	} else {
		data.Grup = []templateGrup{
			{Grup: repository.PlanningItemGrupLiving, Judul: "Living"},
			{Grup: repository.PlanningItemGrupPlaying, Judul: "Playing"},
			{Grup: repository.PlanningItemGrupSaving, Judul: "Saving"},
		}
		for _, it := range items {
			for i := range data.Grup {
				if string(data.Grup[i].Grup) == string(it.Grup.PlanningTemplateItemGrup) {
					data.Grup[i].Items = append(data.Grup[i].Items, it)
				}
			}
		}
	}
	if err := h.render.Page(w, status, "planning_template_detail.html", data); err != nil {
		serverError(w, r, err)
	}
}

// showForm: form template (tambah dari halaman list, edit dari halaman detail).
func (h *templateHandler) showForm(w http.ResponseWriter, r *http.Request, status int, form *templateForm) {
	switch {
	case isHTMX(r):
		if err := h.render.Partial(w, status, "template_form.html", form); err != nil {
			serverError(w, r, err)
		}
	case form.ID == 0:
		h.listPage(w, r, status, form)
	default:
		h.detailPage(w, r, status, form.ID, &templateDetailPage{Form: form})
	}
}

func (h *templateHandler) newForm(w http.ResponseWriter, r *http.Request) {
	h.showForm(w, r, http.StatusOK, &templateForm{Tipe: repository.PlanningTemplateTipeBulanan})
}

func (h *templateHandler) editForm(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	t, err := h.svc.Get(r.Context(), id)
	if errors.Is(err, service.ErrTemplateTidakAda) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	h.showForm(w, r, http.StatusOK, &templateForm{ID: t.ID, Nama: t.Nama, Tipe: t.Tipe})
}

func (h *templateHandler) create(w http.ResponseWriter, r *http.Request) {
	h.save(w, r, 0)
}

func (h *templateHandler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	h.save(w, r, id)
}

// save: tambah -> buka halaman detail template baru; edit -> muat ulang halaman detail.
func (h *templateHandler) save(w http.ResponseWriter, r *http.Request, id int64) {
	form := &templateForm{ID: id, Nama: r.FormValue("nama"), Tipe: repository.PlanningTemplateTipe(r.FormValue("tipe"))}
	in := service.TemplateInput{Nama: form.Nama, Tipe: form.Tipe}
	var t service.Template
	var err error
	if id == 0 {
		t, err = h.svc.Create(r.Context(), in)
	} else {
		t, err = h.svc.Update(r.Context(), id, in)
	}
	if errors.Is(err, service.ErrTemplateTidakAda) {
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
			pesanError(w, r, h.render, "#pesan-form", msg)
			return
		}
		form.Error = msg
		h.showForm(w, r, http.StatusUnprocessableEntity, form)
		return
	}
	if id != 0 && isHTMX(r) {
		w.Header().Set("HX-Refresh", "true")
		return
	}
	redirect(w, r, urlTemplate(t.ID))
}

func (h *templateHandler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	err := h.svc.Delete(r.Context(), id)
	if errors.Is(err, service.ErrTemplateTidakAda) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	redirect(w, r, "/planning/template")
}

// aksiTemplate: hasil aksi duplikat / jadikan default. Sukses -> halaman template tujuan.
func (h *templateHandler) aksiTemplate(w http.ResponseWriter, r *http.Request, id int64, err error, tujuan string) {
	if errors.Is(err, service.ErrTemplateTidakAda) {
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
			pesanError(w, r, h.render, "#pesan-template", msg)
			return
		}
		h.detailPage(w, r, http.StatusUnprocessableEntity, id, &templateDetailPage{Error: msg})
		return
	}
	redirect(w, r, tujuan)
}

func (h *templateHandler) duplikat(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	t, err := h.svc.Duplikat(r.Context(), id)
	h.aksiTemplate(w, r, id, err, urlTemplate(t.ID))
}

func (h *templateHandler) setDefault(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	h.aksiTemplate(w, r, id, h.svc.SetDefault(r.Context(), id), urlTemplate(id))
}

func (form *planningItemForm) aksiTemplate(templateID int64) {
	form.BatalURL = urlTemplate(templateID)
	if form.ID == 0 {
		form.Aksi = urlTemplate(templateID) + "/item"
		return
	}
	form.Aksi = "/planning/template/item/" + strconv.FormatInt(form.ID, 10)
	form.Target = "#template-item-" + strconv.FormatInt(form.ID, 10)
}

func (h *templateHandler) showItemForm(w http.ResponseWriter, r *http.Request, status int, templateID int64, form *planningItemForm) {
	form.aksiTemplate(templateID)
	if err := h.planning.isiPilihan(r.Context(), form); err != nil {
		serverError(w, r, err)
		return
	}
	if !isHTMX(r) {
		h.detailPage(w, r, status, templateID, &templateDetailPage{ItemForm: form})
		return
	}
	if err := h.render.Partial(w, status, "planning_item_form.html", form); err != nil {
		serverError(w, r, err)
	}
}

// templateDariPath: template {id}; menulis 404/500 sendiri kalau gagal.
func (h *templateHandler) templateDariPath(w http.ResponseWriter, r *http.Request) (service.Template, bool) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return service.Template{}, false
	}
	t, err := h.svc.Get(r.Context(), id)
	if errors.Is(err, service.ErrTemplateTidakAda) {
		http.NotFound(w, r)
		return t, false
	}
	if err != nil {
		serverError(w, r, err)
		return t, false
	}
	return t, true
}

func (h *templateHandler) newItemForm(w http.ResponseWriter, r *http.Request) {
	t, ok := h.templateDariPath(w, r)
	if !ok {
		return
	}
	form := &planningItemForm{Event: t.Tipe == repository.PlanningTemplateTipeEvent, Jenis: repository.PlanningItemJenisPengeluaran}
	if !form.Event {
		form.Grup = repository.PlanningItemGrup(r.URL.Query().Get("grup"))
	}
	h.showItemForm(w, r, http.StatusOK, t.ID, form)
}

func (h *templateHandler) item(w http.ResponseWriter, r *http.Request) (service.TemplateItem, bool) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return service.TemplateItem{}, false
	}
	it, err := h.svc.GetItem(r.Context(), id)
	if errors.Is(err, service.ErrTemplateItemTidakAda) {
		http.NotFound(w, r)
		return it, false
	}
	if err != nil {
		serverError(w, r, err)
		return it, false
	}
	return it, true
}

func (h *templateHandler) editItemForm(w http.ResponseWriter, r *http.Request) {
	it, ok := h.item(w, r)
	if !ok {
		return
	}
	h.showItemForm(w, r, http.StatusOK, it.TemplateID, &planningItemForm{
		ID:               it.ID,
		Event:            !it.Grup.Valid,
		Nama:             it.Nama,
		Grup:             repository.PlanningItemGrup(it.Grup.PlanningTemplateItemGrup),
		Jenis:            repository.PlanningItemJenis(it.Jenis),
		KategoriID:       it.KategoriID.Int64,
		RekeningTujuanID: it.RekeningTujuanID.Int64,
		Nominal:          strconv.FormatInt(it.Nominal, 10),
		Catatan:          it.Catatan.String,
	})
}

func (h *templateHandler) createItem(w http.ResponseWriter, r *http.Request) {
	t, ok := h.templateDariPath(w, r)
	if !ok {
		return
	}
	h.saveItem(w, r, t.ID, &planningItemForm{Event: t.Tipe == repository.PlanningTemplateTipeEvent})
}

func (h *templateHandler) updateItem(w http.ResponseWriter, r *http.Request) {
	it, ok := h.item(w, r)
	if !ok {
		return
	}
	h.saveItem(w, r, it.TemplateID, &planningItemForm{ID: it.ID, Event: !it.Grup.Valid, Grup: repository.PlanningItemGrup(it.Grup.PlanningTemplateItemGrup)})
}

// saveItem: pola sama dengan item planning (form.ID 0 = tambah; form.Grup = grup lama saat edit).
func (h *templateHandler) saveItem(w http.ResponseWriter, r *http.Request, templateID int64, form *planningItemForm) {
	grupLama := form.Grup
	in, msg := bacaFormItem(r, form)
	var it service.TemplateItem
	if msg == "" {
		var err error
		if form.ID == 0 {
			it, err = h.svc.CreateItem(r.Context(), templateID, in)
		} else {
			it, err = h.svc.UpdateItem(r.Context(), form.ID, in)
		}
		if errors.Is(err, service.ErrTemplateTidakAda) || errors.Is(err, service.ErrTemplateItemTidakAda) {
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
		h.showItemForm(w, r, http.StatusUnprocessableEntity, templateID, form)
		return
	}
	if !isHTMX(r) {
		http.Redirect(w, r, urlTemplate(templateID), http.StatusSeeOther)
		return
	}
	switch {
	case form.ID == 0:
		target := "#template-item-list"
		if !form.Event {
			target = "#template-grup-" + string(it.Grup.PlanningTemplateItemGrup)
		}
		w.Header().Set("HX-Retarget", target)
		w.Header().Set("HX-Reswap", "beforeend")
	case string(it.Grup.PlanningTemplateItemGrup) != string(grupLama):
		w.Header().Set("HX-Refresh", "true")
		return
	}
	h.responsTemplate(w, r, templateID, &it, false, "Item template disimpan.")
}

// responsTemplate: respons sukses aksi item/pemasukan template = baris item (atau blok pemasukan kalau
// pemasukan true) + ringkasan & grafik template (hx-swap-oob).
func (h *templateHandler) responsTemplate(w http.ResponseWriter, r *http.Request, templateID int64, it *service.TemplateItem, pemasukan bool, pesan string) {
	t, err := h.svc.Get(r.Context(), templateID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	items, err := h.svc.Items(r.Context(), templateID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	data := templateRespons{Item: it, Ringkasan: templateRingkasan{
		RingkasanPlanning: service.RingkasanTemplate(t, items), Event: t.Tipe == repository.PlanningTemplateTipeEvent, OOB: true,
	}}
	if pemasukan {
		baris, err := h.svc.Pemasukan(r.Context(), templateID)
		if err != nil {
			serverError(w, r, err)
			return
		}
		list := listPemasukanTemplate(t, baris)
		data.Pemasukan = &list
	}
	suksesModal(w, pesan)
	if err := h.render.Partial(w, http.StatusOK, "template_respons.html", data); err != nil {
		serverError(w, r, err)
	}
}

func (h *templateHandler) deleteItem(w http.ResponseWriter, r *http.Request) {
	it, ok := h.item(w, r)
	if !ok {
		return
	}
	err := h.svc.DeleteItem(r.Context(), it.ID)
	if errors.Is(err, service.ErrTemplateItemTidakAda) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	// Tanpa baris: htmx mengganti baris dengan kosong; ringkasan lewat OOB.
	h.responsTemplate(w, r, it.TemplateID, nil, false, "Item template dihapus.")
}

func (h *templateHandler) showPemasukanForm(w http.ResponseWriter, r *http.Request, status int, templateID int64, form *pemasukanForm) {
	form.BatalURL = urlTemplate(templateID)
	form.Target = "#template-pemasukan"
	if !isHTMX(r) {
		h.detailPage(w, r, status, templateID, &templateDetailPage{PemasukanForm: form})
		return
	}
	if err := h.render.Partial(w, status, "planning_pemasukan_form.html", form); err != nil {
		serverError(w, r, err)
	}
}

func formPemasukanTemplate(templateID int64) *pemasukanForm {
	return &pemasukanForm{Aksi: urlTemplate(templateID) + "/pemasukan"}
}

func formPemasukanTemplateBaris(b service.TemplatePemasukan) *pemasukanForm {
	return &pemasukanForm{
		ID: b.ID, Aksi: "/planning/template/pemasukan/" + strconv.FormatInt(b.ID, 10),
		Nama: b.Nama, Nominal: strconv.FormatInt(b.Nominal, 10),
	}
}

func (h *templateHandler) newPemasukanForm(w http.ResponseWriter, r *http.Request) {
	t, ok := h.templateDariPath(w, r)
	if !ok {
		return
	}
	h.showPemasukanForm(w, r, http.StatusOK, t.ID, formPemasukanTemplate(t.ID))
}

// pemasukanDariPath: baris pemasukan template {id}; menulis 404/500 sendiri kalau gagal.
func (h *templateHandler) pemasukanDariPath(w http.ResponseWriter, r *http.Request) (service.TemplatePemasukan, bool) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return service.TemplatePemasukan{}, false
	}
	b, err := h.svc.GetPemasukan(r.Context(), id)
	if errors.Is(err, service.ErrTemplatePemasukanTidakAda) {
		http.NotFound(w, r)
		return b, false
	}
	if err != nil {
		serverError(w, r, err)
		return b, false
	}
	return b, true
}

func (h *templateHandler) editPemasukanForm(w http.ResponseWriter, r *http.Request) {
	b, ok := h.pemasukanDariPath(w, r)
	if !ok {
		return
	}
	h.showPemasukanForm(w, r, http.StatusOK, b.TemplateID, formPemasukanTemplateBaris(b))
}

func (h *templateHandler) createPemasukan(w http.ResponseWriter, r *http.Request) {
	t, ok := h.templateDariPath(w, r)
	if !ok {
		return
	}
	form := formPemasukanTemplate(t.ID)
	in, msg := bacaFormPemasukan(r, form)
	if msg == "" {
		if msg, ok = pesanPemasukan(w, r, h.svc.CreatePemasukan(r.Context(), t.ID, in)); !ok {
			return
		}
	}
	h.selesaiPemasukan(w, r, t.ID, form, msg, "Pemasukan ditambahkan.")
}

func (h *templateHandler) updatePemasukan(w http.ResponseWriter, r *http.Request) {
	b, ok := h.pemasukanDariPath(w, r)
	if !ok {
		return
	}
	form := formPemasukanTemplateBaris(b)
	in, msg := bacaFormPemasukan(r, form)
	if msg == "" {
		if msg, ok = pesanPemasukan(w, r, h.svc.UpdatePemasukan(r.Context(), b.ID, in)); !ok {
			return
		}
	}
	h.selesaiPemasukan(w, r, b.TemplateID, form, msg, "Pemasukan disimpan.")
}

func (h *templateHandler) deletePemasukan(w http.ResponseWriter, r *http.Request) {
	b, ok := h.pemasukanDariPath(w, r)
	if !ok {
		return
	}
	if _, ok := pesanPemasukan(w, r, h.svc.DeletePemasukan(r.Context(), b.ID)); !ok {
		return
	}
	h.selesaiPemasukan(w, r, b.TemplateID, nil, "", "Pemasukan dihapus.")
}

// selesaiPemasukan: pola sama dengan planning; respons sukses htmx = blok pemasukan template.
func (h *templateHandler) selesaiPemasukan(w http.ResponseWriter, r *http.Request, templateID int64, form *pemasukanForm, msg, pesan string) {
	switch {
	case msg != "" && isHTMX(r):
		pesanError(w, r, h.render, "#pesan-form", msg)
		return
	case msg != "":
		form.Error = msg
		h.showPemasukanForm(w, r, http.StatusUnprocessableEntity, templateID, form)
		return
	case !isHTMX(r):
		http.Redirect(w, r, urlTemplate(templateID), http.StatusSeeOther)
		return
	}
	h.responsTemplate(w, r, templateID, nil, true, pesan)
}
