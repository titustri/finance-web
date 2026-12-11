package handler

import (
	"errors"
	"net/http"
	"strings"

	"keuangan/internal/service"
)

// sesuaikanForm: modal penyesuaian saldo (F26).
type sesuaikanForm struct {
	RekeningID      int64
	Label           string
	Saldo           int64 // saldo di aplikasi saat form dibuka
	SaldoSebenarnya string
	Catatan         string
	Selisih         sesuaikanSelisih
	Error           string
}

// sesuaikanSelisih: baris selisih live + tombol Simpan (nonaktif kalau selisih 0). OOB = respons preview,
// tombol ikut diganti lewat hx-swap-oob.
type sesuaikanSelisih struct {
	Ada   bool   // input saldo valid
	Nilai int64  // saldo sebenarnya - saldo aplikasi
	Pesan string // input tidak valid
	OOB   bool
}

func hitungSelisih(input string, saldo int64) sesuaikanSelisih {
	if input == "" {
		return sesuaikanSelisih{}
	}
	v, msg := parseRupiah(input, "Saldo sebenarnya")
	if msg == "" && v < 0 {
		msg = "Saldo sebenarnya tidak boleh negatif."
	}
	if msg != "" {
		return sesuaikanSelisih{Pesan: msg}
	}
	return sesuaikanSelisih{Ada: true, Nilai: v - saldo}
}

// muatSesuaikan: form untuk rekening {id} dengan saldo terkini; menulis 404/500 sendiri kalau gagal.
func (h *rekeningHandler) muatSesuaikan(w http.ResponseWriter, r *http.Request) (*sesuaikanForm, bool) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return nil, false
	}
	rek, err := h.svc.Get(r.Context(), id)
	if err == nil {
		var saldo int64
		saldo, err = h.svc.Saldo(r.Context(), id)
		if err == nil {
			return &sesuaikanForm{RekeningID: id, Label: service.LabelRekening(rek), Saldo: saldo}, true
		}
	}
	if errors.Is(err, service.ErrRekeningTidakAda) {
		http.NotFound(w, r)
	} else {
		serverError(w, r, err)
	}
	return nil, false
}

func (h *rekeningHandler) sesuaikanForm(w http.ResponseWriter, r *http.Request) {
	form, ok := h.muatSesuaikan(w, r)
	if !ok {
		return
	}
	form.Catatan = "Penyesuaian saldo"
	if !isHTMX(r) {
		h.page(w, r, http.StatusOK, rekeningPage{Sesuaikan: form})
		return
	}
	if err := h.render.Partial(w, http.StatusOK, "rekening_sesuaikan.html", form); err != nil {
		serverError(w, r, err)
	}
}

// sesuaikanSelisih: preview saat mengetik; saldo dibaca tanpa lock, angka final dihitung ulang di service.
func (h *rekeningHandler) sesuaikanSelisih(w http.ResponseWriter, r *http.Request) {
	form, ok := h.muatSesuaikan(w, r)
	if !ok {
		return
	}
	s := hitungSelisih(strings.TrimSpace(r.URL.Query().Get("saldo")), form.Saldo)
	s.OOB = true
	if err := h.render.Partial(w, http.StatusOK, "rekening_sesuaikan_selisih.html", s); err != nil {
		serverError(w, r, err)
	}
}

func (h *rekeningHandler) sesuaikan(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	input := strings.TrimSpace(r.FormValue("saldo"))
	saldo, msg := parseRupiah(input, "Saldo sebenarnya")
	if msg == "" {
		_, err := h.transaksi.SesuaikanSaldo(r.Context(), id, saldo, r.FormValue("catatan"))
		if errors.Is(err, service.ErrRekeningTidakAda) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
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
		form, ok := h.muatSesuaikan(w, r)
		if !ok {
			return
		}
		form.SaldoSebenarnya, form.Catatan, form.Error = input, r.FormValue("catatan"), msg
		form.Selisih = hitungSelisih(input, form.Saldo)
		h.page(w, r, http.StatusUnprocessableEntity, rekeningPage{Sesuaikan: form})
		return
	}
	if !isHTMX(r) {
		http.Redirect(w, r, "/rekening", http.StatusSeeOther)
		return
	}
	suksesModal(w, "Saldo disesuaikan.")
	w.Header().Set("HX-Refresh", "true")
}
