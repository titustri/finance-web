package handler

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"keuangan/internal/repository"
	"keuangan/internal/service"
	"keuangan/web"
)

type BelanjaService interface {
	List(ctx context.Context, arsip bool) ([]service.PlanBelanja, error)
	Get(ctx context.Context, id int64) (service.PlanBelanja, error)
	Create(ctx context.Context, in service.PlanBelanjaInput) (service.PlanBelanja, error)
	Update(ctx context.Context, id int64, in service.PlanBelanjaInput) (service.PlanBelanja, error)
	SetArsip(ctx context.Context, id int64, arsip bool) error
	Delete(ctx context.Context, id int64) error
	Items(ctx context.Context, planID int64) ([]service.BarangBelanja, error)
	GetItem(ctx context.Context, id int64) (service.BarangBelanja, error)
	CreateItem(ctx context.Context, planID int64, in service.BarangBelanjaInput) (service.BarangBelanja, error)
	UpdateItem(ctx context.Context, id int64, in service.BarangBelanjaInput) (service.BarangBelanja, error)
	SetDibeli(ctx context.Context, id int64, dibeli bool) (service.BarangBelanja, error)
	DeleteItem(ctx context.Context, id int64) error
}

// belanjaHandler: planning belanja (F23), terpisah dari planning bulanan.
type belanjaHandler struct {
	svc    BelanjaService
	render *web.Renderer
}

type belanjaForm struct {
	ID     int64
	Nama   string
	Budget string
	Error  string
}

type barangForm struct {
	ID        int64
	Aksi      string // URL POST (tambah) atau PUT (edit)
	Target    string // baris yang diganti saat edit
	BatalURL  string
	Nama      string
	Harga     string
	Jumlah    string
	URL       string
	Prioritas repository.BelanjaItemPrioritas
	Catatan   string
	Error     string
}

type belanjaListPage struct {
	Arsip bool
	Plans []service.PlanBelanja
	Form  *belanjaForm
}

// belanjaBaris: Arsip menyembunyikan checkbox & tombol aksi (plan read-only).
type belanjaBaris struct {
	service.BarangBelanja
	Arsip bool
}

type belanjaGrup struct {
	Prioritas repository.BelanjaItemPrioritas
	Judul     string
	Subtotal  int64
	Baris     []belanjaBaris
}

// belanjaRingkasan: kartu ringkasan + subtotal grup; OOB = ikut respons aksi barang/plan (hx-swap-oob).
type belanjaRingkasan struct {
	service.RingkasanBelanja
	OOB bool
}

type belanjaDetailPage struct {
	Plan      service.PlanBelanja
	Ringkasan belanjaRingkasan
	Grup      []belanjaGrup
	Form      *belanjaForm
	ItemForm  *barangForm
	Error     string
}

// belanjaRespons: respons sukses aksi barang (baris, kosong kalau dihapus) atau ubah plan (Nama).
type belanjaRespons struct {
	Baris     *belanjaBaris
	Nama      string
	Ringkasan belanjaRingkasan
}

func urlBelanja(id int64) string {
	return "/belanja/" + strconv.FormatInt(id, 10)
}

func (h *belanjaHandler) list(w http.ResponseWriter, r *http.Request) {
	h.listPage(w, r, http.StatusOK, nil)
}

func (h *belanjaHandler) listPage(w http.ResponseWriter, r *http.Request, status int, form *belanjaForm) {
	arsip := r.URL.Query().Get("arsip") == "1"
	plans, err := h.svc.List(r.Context(), arsip)
	if err != nil {
		serverError(w, r, err)
		return
	}
	if err := h.render.Page(w, status, "belanja.html", belanjaListPage{Arsip: arsip, Plans: plans, Form: form}); err != nil {
		serverError(w, r, err)
	}
}

// planDariPath: plan {id}; menulis 404/500 sendiri kalau gagal.
func (h *belanjaHandler) planDariPath(w http.ResponseWriter, r *http.Request) (service.PlanBelanja, bool) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return service.PlanBelanja{}, false
	}
	p, err := h.svc.Get(r.Context(), id)
	if errors.Is(err, service.ErrPlanBelanjaTidakAda) {
		http.NotFound(w, r)
		return p, false
	}
	if err != nil {
		serverError(w, r, err)
		return p, false
	}
	return p, true
}

func (h *belanjaHandler) detail(w http.ResponseWriter, r *http.Request) {
	p, ok := h.planDariPath(w, r)
	if !ok {
		return
	}
	h.detailPage(w, r, http.StatusOK, p, &belanjaDetailPage{})
}

func (h *belanjaHandler) detailPage(w http.ResponseWriter, r *http.Request, status int, p service.PlanBelanja, data *belanjaDetailPage) {
	items, err := h.svc.Items(r.Context(), p.ID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	data.Plan = p
	data.Ringkasan = belanjaRingkasan{RingkasanBelanja: p.Ringkasan}
	data.Grup = []belanjaGrup{
		{Prioritas: repository.BelanjaItemPrioritasWajib, Judul: "Wajib", Subtotal: p.Ringkasan.TotalWajib},
		{Prioritas: repository.BelanjaItemPrioritasOpsional, Judul: "Opsional", Subtotal: p.Ringkasan.TotalOpsional},
	}
	for _, b := range items {
		for i := range data.Grup {
			if data.Grup[i].Prioritas == b.Prioritas {
				data.Grup[i].Baris = append(data.Grup[i].Baris, belanjaBaris{BarangBelanja: b, Arsip: p.Diarsip})
			}
		}
	}
	if err := h.render.Page(w, status, "belanja_detail.html", data); err != nil {
		serverError(w, r, err)
	}
}

// showForm: form plan (tambah dari halaman list, edit dari halaman detail).
func (h *belanjaHandler) showForm(w http.ResponseWriter, r *http.Request, status int, form *belanjaForm) {
	switch {
	case isHTMX(r):
		if err := h.render.Partial(w, status, "belanja_form.html", form); err != nil {
			serverError(w, r, err)
		}
	case form.ID == 0:
		h.listPage(w, r, status, form)
	default:
		p, ok := h.planDariPath(w, r)
		if ok {
			h.detailPage(w, r, status, p, &belanjaDetailPage{Form: form})
		}
	}
}

func (h *belanjaHandler) newForm(w http.ResponseWriter, r *http.Request) {
	h.showForm(w, r, http.StatusOK, &belanjaForm{Budget: "0"})
}

func (h *belanjaHandler) editForm(w http.ResponseWriter, r *http.Request) {
	p, ok := h.planDariPath(w, r)
	if !ok {
		return
	}
	h.showForm(w, r, http.StatusOK, &belanjaForm{ID: p.ID, Nama: p.Nama, Budget: strconv.FormatInt(p.Ringkasan.Budget, 10)})
}

func (h *belanjaHandler) create(w http.ResponseWriter, r *http.Request) {
	h.save(w, r, 0)
}

func (h *belanjaHandler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	h.save(w, r, id)
}

// save: tambah -> buka halaman detail plan baru; edit -> ringkasan & nama di halaman detail ter-update (OOB).
func (h *belanjaHandler) save(w http.ResponseWriter, r *http.Request, id int64) {
	form := &belanjaForm{ID: id, Nama: r.FormValue("nama"), Budget: strings.TrimSpace(r.FormValue("budget"))}
	budget, msg := parseRupiah(form.Budget, "Budget")
	var p service.PlanBelanja
	if msg == "" {
		in := service.PlanBelanjaInput{Nama: form.Nama, Budget: budget}
		var err error
		if id == 0 {
			p, err = h.svc.Create(r.Context(), in)
		} else {
			p, err = h.svc.Update(r.Context(), id, in)
		}
		if errors.Is(err, service.ErrPlanBelanjaTidakAda) {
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
		h.showForm(w, r, http.StatusUnprocessableEntity, form)
		return
	}
	if id == 0 || !isHTMX(r) {
		redirect(w, r, urlBelanja(p.ID))
		return
	}
	suksesModal(w, "Plan belanja disimpan.")
	h.renderRespons(w, r, belanjaRespons{Nama: p.Nama, Ringkasan: belanjaRingkasan{RingkasanBelanja: p.Ringkasan, OOB: true}})
}

func (h *belanjaHandler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	err := h.svc.Delete(r.Context(), id)
	if errors.Is(err, service.ErrPlanBelanjaTidakAda) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	redirect(w, r, "/belanja")
}

func (h *belanjaHandler) arsipkan(w http.ResponseWriter, r *http.Request) {
	h.setArsip(w, r, true)
}

func (h *belanjaHandler) kembalikan(w http.ResponseWriter, r *http.Request) {
	h.setArsip(w, r, false)
}

func (h *belanjaHandler) setArsip(w http.ResponseWriter, r *http.Request, arsip bool) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	err := h.svc.SetArsip(r.Context(), id, arsip)
	if errors.Is(err, service.ErrPlanBelanjaTidakAda) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	redirect(w, r, urlBelanja(id))
}

func (form *barangForm) aksi(planID int64) {
	form.BatalURL = urlBelanja(planID)
	if form.ID == 0 {
		form.Aksi = urlBelanja(planID) + "/item"
		return
	}
	form.Aksi = "/belanja/item/" + strconv.FormatInt(form.ID, 10)
	form.Target = "#belanja-item-" + strconv.FormatInt(form.ID, 10)
}

func (h *belanjaHandler) showItemForm(w http.ResponseWriter, r *http.Request, status int, p service.PlanBelanja, form *barangForm) {
	form.aksi(p.ID)
	if !isHTMX(r) {
		h.detailPage(w, r, status, p, &belanjaDetailPage{ItemForm: form})
		return
	}
	if err := h.render.Partial(w, status, "belanja_item_form.html", form); err != nil {
		serverError(w, r, err)
	}
}

func (h *belanjaHandler) newItemForm(w http.ResponseWriter, r *http.Request) {
	p, ok := h.planDariPath(w, r)
	if !ok {
		return
	}
	h.showItemForm(w, r, http.StatusOK, p, &barangForm{Jumlah: "1", Prioritas: repository.BelanjaItemPrioritasWajib})
}

// barangDariPath: barang {id} + plan-nya; menulis 404/500 sendiri kalau gagal.
func (h *belanjaHandler) barangDariPath(w http.ResponseWriter, r *http.Request) (service.BarangBelanja, service.PlanBelanja, bool) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return service.BarangBelanja{}, service.PlanBelanja{}, false
	}
	b, err := h.svc.GetItem(r.Context(), id)
	if errors.Is(err, service.ErrBarangBelanjaTidakAda) {
		http.NotFound(w, r)
		return b, service.PlanBelanja{}, false
	}
	if err != nil {
		serverError(w, r, err)
		return b, service.PlanBelanja{}, false
	}
	p, err := h.svc.Get(r.Context(), b.PlanID)
	if err != nil {
		serverError(w, r, err)
		return b, p, false
	}
	return b, p, true
}

func (h *belanjaHandler) editItemForm(w http.ResponseWriter, r *http.Request) {
	b, p, ok := h.barangDariPath(w, r)
	if !ok {
		return
	}
	h.showItemForm(w, r, http.StatusOK, p, &barangForm{
		ID: b.ID, Nama: b.Nama, Harga: strconv.FormatInt(b.Harga, 10), Jumlah: strconv.Itoa(int(b.Jumlah)),
		URL: b.Url.String, Prioritas: b.Prioritas, Catatan: b.Catatan.String,
	})
}

func (h *belanjaHandler) createItem(w http.ResponseWriter, r *http.Request) {
	p, ok := h.planDariPath(w, r)
	if !ok {
		return
	}
	h.saveItem(w, r, p, &barangForm{})
}

func (h *belanjaHandler) updateItem(w http.ResponseWriter, r *http.Request) {
	b, p, ok := h.barangDariPath(w, r)
	if !ok {
		return
	}
	h.saveItem(w, r, p, &barangForm{ID: b.ID, Prioritas: b.Prioritas})
}

// bacaFormBarang: pesan tidak kosong = isian harga/jumlah tidak valid.
func bacaFormBarang(r *http.Request, form *barangForm) (service.BarangBelanjaInput, string) {
	form.Nama = r.FormValue("nama")
	form.Harga = strings.TrimSpace(r.FormValue("harga"))
	form.Jumlah = strings.TrimSpace(r.FormValue("jumlah"))
	form.URL = r.FormValue("url")
	form.Prioritas = repository.BelanjaItemPrioritas(r.FormValue("prioritas"))
	form.Catatan = r.FormValue("catatan")
	harga, msg := parseRupiah(form.Harga, "Harga")
	jumlah, err := strconv.ParseInt(form.Jumlah, 10, 64)
	if msg == "" && err != nil {
		msg = "Jumlah harus 1 sampai 9.999."
	}
	return service.BarangBelanjaInput{
		Nama: form.Nama, Harga: harga, Jumlah: jumlah, URL: form.URL, Prioritas: form.Prioritas, Catatan: form.Catatan,
	}, msg
}

// saveItem: form.ID 0 = tambah (baris ditambahkan ke grup prioritasnya); edit ganti prioritas -> muat ulang halaman
// karena baris pindah grup. form.Prioritas = prioritas lama saat edit.
func (h *belanjaHandler) saveItem(w http.ResponseWriter, r *http.Request, p service.PlanBelanja, form *barangForm) {
	prioritasLama := form.Prioritas
	in, msg := bacaFormBarang(r, form)
	var b service.BarangBelanja
	if msg == "" {
		var err error
		if form.ID == 0 {
			b, err = h.svc.CreateItem(r.Context(), p.ID, in)
		} else {
			b, err = h.svc.UpdateItem(r.Context(), form.ID, in)
		}
		if errors.Is(err, service.ErrPlanBelanjaTidakAda) || errors.Is(err, service.ErrBarangBelanjaTidakAda) {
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
		h.showItemForm(w, r, http.StatusUnprocessableEntity, p, form)
		return
	}
	if !isHTMX(r) {
		redirect(w, r, urlBelanja(p.ID))
		return
	}
	switch {
	case form.ID == 0:
		w.Header().Set("HX-Retarget", "#belanja-list-"+string(b.Prioritas))
		w.Header().Set("HX-Reswap", "beforeend")
	case b.Prioritas != prioritasLama:
		w.Header().Set("HX-Refresh", "true")
		return
	}
	suksesModal(w, "Barang disimpan.")
	h.responsBarang(w, r, p.ID, &b)
}

// responsBarang: baris barang (nil = dihapus) + ringkasan & subtotal grup lewat hx-swap-oob.
func (h *belanjaHandler) responsBarang(w http.ResponseWriter, r *http.Request, planID int64, b *service.BarangBelanja) {
	p, err := h.svc.Get(r.Context(), planID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	data := belanjaRespons{Ringkasan: belanjaRingkasan{RingkasanBelanja: p.Ringkasan, OOB: true}}
	if b != nil {
		data.Baris = &belanjaBaris{BarangBelanja: *b}
	}
	h.renderRespons(w, r, data)
}

func (h *belanjaHandler) renderRespons(w http.ResponseWriter, r *http.Request, data belanjaRespons) {
	if err := h.render.Partial(w, http.StatusOK, "belanja_respons.html", data); err != nil {
		serverError(w, r, err)
	}
}

func (h *belanjaHandler) tandaiDibeli(w http.ResponseWriter, r *http.Request) {
	h.setDibeli(w, r, true)
}

func (h *belanjaHandler) batalDibeli(w http.ResponseWriter, r *http.Request) {
	h.setDibeli(w, r, false)
}

// setDibeli: centang = tandai dibeli; tidak membuat transaksi. Tanpa modal, jadi tanpa toast.
func (h *belanjaHandler) setDibeli(w http.ResponseWriter, r *http.Request, dibeli bool) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	b, err := h.svc.SetDibeli(r.Context(), id, dibeli)
	if errors.Is(err, service.ErrBarangBelanjaTidakAda) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		h.gagalAksiBarang(w, r, "#pesan-belanja", err)
		return
	}
	h.responsBarang(w, r, b.PlanID, &b)
}

func (h *belanjaHandler) deleteItem(w http.ResponseWriter, r *http.Request) {
	b, _, ok := h.barangDariPath(w, r)
	if !ok {
		return
	}
	err := h.svc.DeleteItem(r.Context(), b.ID)
	if errors.Is(err, service.ErrBarangBelanjaTidakAda) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		h.gagalAksiBarang(w, r, "#pesan-konfirmasi", err)
		return
	}
	suksesModal(w, "Barang dihapus.")
	// Tanpa baris: htmx mengganti baris dengan kosong; ringkasan lewat OOB.
	h.responsBarang(w, r, b.PlanID, nil)
}

// gagalAksiBarang: centang/hapus ditolak (mis. plan diarsip di tab lain) -> pesan di target (htmx) atau 422 biasa.
func (h *belanjaHandler) gagalAksiBarang(w http.ResponseWriter, r *http.Request, target string, err error) {
	msg, ok := pesanBisnis(err)
	if !ok {
		serverError(w, r, err)
		return
	}
	if isHTMX(r) {
		pesanError(w, r, h.render, target, msg)
		return
	}
	http.Error(w, msg, http.StatusUnprocessableEntity)
}
