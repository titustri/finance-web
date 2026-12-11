package handler

import (
	"context"
	"errors"
	"net/http"

	"keuangan/internal/repository"
	"keuangan/internal/service"
	"keuangan/web"
)

type KategoriService interface {
	ListByJenis(ctx context.Context, jenis repository.KategoriJenis) ([]repository.Kategori, error)
	Get(ctx context.Context, id int64) (repository.Kategori, error)
	Create(ctx context.Context, nama string, jenis repository.KategoriJenis) (repository.Kategori, error)
	Update(ctx context.Context, id int64, nama string, jenis repository.KategoriJenis) (repository.Kategori, error)
	Delete(ctx context.Context, id int64) error
}

type kategoriHandler struct {
	svc    KategoriService
	render *web.Renderer
}

type kategoriForm struct {
	ID    int64
	Nama  string
	Jenis repository.KategoriJenis
	Error string
}

// kategoriSelect: data partial kategori_select.html (dropdown + tambah cepat F13).
type kategoriSelect struct {
	Jenis    repository.KategoriJenis
	List     []repository.Kategori
	Terpilih int64
	Nama     string
	Error    string
}

type kategoriSection struct {
	Jenis repository.KategoriJenis
	Judul string
	List  []repository.Kategori
}

type kategoriPage struct {
	Sections []kategoriSection
	Form     *kategoriForm
}

func (h *kategoriHandler) list(w http.ResponseWriter, r *http.Request) {
	h.page(w, r, http.StatusOK, nil)
}

func (h *kategoriHandler) page(w http.ResponseWriter, r *http.Request, status int, form *kategoriForm) {
	data := kategoriPage{
		Sections: []kategoriSection{
			{Jenis: repository.KategoriJenisPemasukan, Judul: "Pemasukan"},
			{Jenis: repository.KategoriJenisPengeluaran, Judul: "Pengeluaran"},
		},
		Form: form,
	}
	for i := range data.Sections {
		list, err := h.svc.ListByJenis(r.Context(), data.Sections[i].Jenis)
		if err != nil {
			serverError(w, r, err)
			return
		}
		data.Sections[i].List = list
	}
	if err := h.render.Page(w, status, "kategori.html", data); err != nil {
		serverError(w, r, err)
	}
}

func (h *kategoriHandler) showForm(w http.ResponseWriter, r *http.Request, form *kategoriForm) {
	if !isHTMX(r) {
		h.page(w, r, http.StatusOK, form)
		return
	}
	if err := h.render.Partial(w, http.StatusOK, "kategori_form.html", form); err != nil {
		serverError(w, r, err)
	}
}

func (h *kategoriHandler) newForm(w http.ResponseWriter, r *http.Request) {
	h.showForm(w, r, &kategoriForm{Jenis: repository.KategoriJenis(r.URL.Query().Get("jenis"))})
}

func (h *kategoriHandler) editForm(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	k, err := h.svc.Get(r.Context(), id)
	if errors.Is(err, service.ErrKategoriTidakAda) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	h.showForm(w, r, &kategoriForm{ID: k.ID, Nama: k.Nama, Jenis: k.Jenis})
}

func (h *kategoriHandler) create(w http.ResponseWriter, r *http.Request) {
	form := &kategoriForm{Nama: r.FormValue("nama"), Jenis: repository.KategoriJenis(r.FormValue("jenis"))}
	k, err := h.svc.Create(r.Context(), form.Nama, form.Jenis)
	if !h.handleSaveErr(w, r, form, err) {
		return
	}
	// Baris baru masuk ke tabel sesuai jenisnya, yang baru diketahui setelah submit.
	w.Header().Set("HX-Retarget", "#kategori-list-"+string(k.Jenis))
	w.Header().Set("HX-Reswap", "beforeend")
	h.saved(w, r, k)
}

// createCepat (F13) membalas fragment dropdown saja supaya isian lain di form pemanggil tidak tersentuh.
func (h *kategoriHandler) createCepat(w http.ResponseWriter, r *http.Request) {
	if !isHTMX(r) {
		redirect(w, r, "/kategori")
		return
	}
	sel := kategoriSelect{Jenis: repository.KategoriJenis(r.FormValue("kategori_jenis")), Nama: r.FormValue("kategori_nama")}
	status := http.StatusOK
	k, err := h.svc.Create(r.Context(), sel.Nama, sel.Jenis)
	if err != nil {
		msg, ok := pesanBisnis(err)
		if !ok {
			serverError(w, r, err)
			return
		}
		sel.Error = msg
		status = http.StatusUnprocessableEntity
	} else {
		sel.Terpilih = k.ID
		sel.Nama = ""
	}
	if sel.List, err = h.svc.ListByJenis(r.Context(), sel.Jenis); err != nil {
		serverError(w, r, err)
		return
	}
	if err := h.render.Partial(w, status, "kategori_select.html", sel); err != nil {
		serverError(w, r, err)
	}
}

func (h *kategoriHandler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	lama, err := h.svc.Get(r.Context(), id)
	if !h.handleSaveErr(w, r, &kategoriForm{}, err) {
		return
	}
	form := &kategoriForm{ID: id, Nama: r.FormValue("nama"), Jenis: repository.KategoriJenis(r.FormValue("jenis"))}
	k, err := h.svc.Update(r.Context(), id, form.Nama, form.Jenis)
	if !h.handleSaveErr(w, r, form, err) {
		return
	}
	// Jenis berubah: baris harus pindah ke tabel jenis lain, cukup muat ulang halaman.
	if k.Jenis != lama.Jenis && isHTMX(r) {
		w.Header().Set("HX-Refresh", "true")
		return
	}
	h.saved(w, r, k)
}

// handleSaveErr menulis respons error kalau ada; true berarti lanjut (tidak ada error).
func (h *kategoriHandler) handleSaveErr(w http.ResponseWriter, r *http.Request, form *kategoriForm, err error) bool {
	if err == nil {
		return true
	}
	if errors.Is(err, service.ErrKategoriTidakAda) {
		http.NotFound(w, r)
		return false
	}
	msg, ok := pesanBisnis(err)
	if !ok {
		serverError(w, r, err)
		return false
	}
	if isHTMX(r) {
		pesanError(w, r, h.render, "#pesan-form", msg)
		return false
	}
	form.Error = msg
	h.page(w, r, http.StatusUnprocessableEntity, form)
	return false
}

func (h *kategoriHandler) saved(w http.ResponseWriter, r *http.Request, k repository.Kategori) {
	if !isHTMX(r) {
		http.Redirect(w, r, "/kategori", http.StatusSeeOther)
		return
	}
	suksesModal(w, "Kategori disimpan.")
	if err := h.render.Partial(w, http.StatusOK, "kategori_row.html", k); err != nil {
		serverError(w, r, err)
	}
}

func (h *kategoriHandler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	err := h.svc.Delete(r.Context(), id)
	if errors.Is(err, service.ErrKategoriTidakAda) {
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
	suksesModal(w, "Kategori dihapus.")
	w.WriteHeader(http.StatusOK)
}
