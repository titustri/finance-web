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

type RekeningService interface {
	List(ctx context.Context) ([]repository.Rekening, error)
	Ringkasan(ctx context.Context) (service.RingkasanSaldo, error)
	Get(ctx context.Context, id int64) (repository.Rekening, error)
	Saldo(ctx context.Context, id int64) (int64, error)
	Create(ctx context.Context, in service.RekeningInput) (repository.Rekening, error)
	Update(ctx context.Context, id int64, in service.RekeningInput) (repository.Rekening, error)
	Delete(ctx context.Context, id int64) error
}

type rekeningHandler struct {
	svc       RekeningService
	transaksi TransaksiService // penyesuaian saldo (F26)
	render    *web.Renderer
}

// rekeningForm menyimpan isian mentah supaya form bisa ditampilkan ulang saat error.
type rekeningForm struct {
	ID           int64
	NamaBank     string
	NamaRekening string
	SaldoAwal    string
	Error        string
}

type rekeningPage struct {
	Rekening  []repository.Rekening
	Form      *rekeningForm
	Sesuaikan *sesuaikanForm
}

func (h *rekeningHandler) list(w http.ResponseWriter, r *http.Request) {
	h.page(w, r, http.StatusOK, rekeningPage{})
}

func (h *rekeningHandler) page(w http.ResponseWriter, r *http.Request, status int, data rekeningPage) {
	var err error
	if data.Rekening, err = h.svc.List(r.Context()); err != nil {
		serverError(w, r, err)
		return
	}
	if err := h.render.Page(w, status, "rekening.html", data); err != nil {
		serverError(w, r, err)
	}
}

func (h *rekeningHandler) showForm(w http.ResponseWriter, r *http.Request, form *rekeningForm) {
	if !isHTMX(r) {
		h.page(w, r, http.StatusOK, rekeningPage{Form: form})
		return
	}
	if err := h.render.Partial(w, http.StatusOK, "rekening_form.html", form); err != nil {
		serverError(w, r, err)
	}
}

func (h *rekeningHandler) newForm(w http.ResponseWriter, r *http.Request) {
	h.showForm(w, r, &rekeningForm{SaldoAwal: "0"})
}

func (h *rekeningHandler) editForm(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	rek, err := h.svc.Get(r.Context(), id)
	if errors.Is(err, service.ErrRekeningTidakAda) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	h.showForm(w, r, &rekeningForm{
		ID:           rek.ID,
		NamaBank:     rek.NamaBank,
		NamaRekening: rek.NamaRekening.String,
		SaldoAwal:    strconv.FormatInt(rek.SaldoAwal, 10),
	})
}

func (h *rekeningHandler) create(w http.ResponseWriter, r *http.Request) {
	h.save(w, r, 0)
}

func (h *rekeningHandler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	h.save(w, r, id)
}

// save membuat rekening baru (id 0) atau meng-update rekening id.
func (h *rekeningHandler) save(w http.ResponseWriter, r *http.Request, id int64) {
	form := &rekeningForm{
		ID:           id,
		NamaBank:     r.FormValue("nama_bank"),
		NamaRekening: r.FormValue("nama_rekening"),
		SaldoAwal:    strings.TrimSpace(r.FormValue("saldo_awal")),
	}
	saldoAwal, msg := parseRupiah(form.SaldoAwal, "Saldo awal")
	if msg != "" {
		h.formError(w, r, form, msg)
		return
	}

	in := service.RekeningInput{NamaBank: form.NamaBank, NamaRekening: form.NamaRekening, SaldoAwal: saldoAwal}
	var rek repository.Rekening
	var err error
	if id == 0 {
		rek, err = h.svc.Create(r.Context(), in)
	} else {
		rek, err = h.svc.Update(r.Context(), id, in)
	}
	if errors.Is(err, service.ErrRekeningTidakAda) {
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
		http.Redirect(w, r, "/rekening", http.StatusSeeOther)
		return
	}
	suksesModal(w, "Rekening disimpan.")
	if err := h.render.Partial(w, http.StatusOK, "rekening_row.html", rek); err != nil {
		serverError(w, r, err)
	}
}

func (h *rekeningHandler) formError(w http.ResponseWriter, r *http.Request, form *rekeningForm, msg string) {
	if isHTMX(r) {
		pesanError(w, r, h.render, "#pesan-form", msg)
		return
	}
	form.Error = msg
	h.page(w, r, http.StatusUnprocessableEntity, rekeningPage{Form: form})
}

func (h *rekeningHandler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	err := h.svc.Delete(r.Context(), id)
	if errors.Is(err, service.ErrRekeningTidakAda) {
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
	// Body kosong: htmx mengganti baris dengan kosong (baris hilang).
	suksesModal(w, "Rekening dihapus.")
	w.WriteHeader(http.StatusOK)
}

// parseRupiah: wajib diisi, bilangan bulat tanpa desimal/pemisah. Pesan kosong = valid.
func parseRupiah(s, label string) (int64, string) {
	if s == "" {
		return 0, label + " wajib diisi."
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, label + " harus bilangan bulat Rupiah tanpa desimal."
	}
	return v, ""
}
