package handler

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"keuangan/internal/repository"
	"keuangan/internal/service"
)

const konfirmasiHapusMassal = "HAPUS"

// hapusMassalForm: isi modal hapus massal F18. Lingkup "semua" (semua waktu) atau "bulan".
type hapusMassalForm struct {
	Lingkup    string
	Bulan      string // YYYY-MM
	RekeningID int64
	Konfirmasi string
	Jumlah     int64 // transaksi yang akan terhapus dengan pilihan ini
	BulanList  []time.Time
	Rekening   []repository.Rekening
	Error      string
}

// isiHapusMassal membaca pilihan (query untuk GET, body untuk POST), melengkapi daftar pilihan dan jumlah.
// Pilihan tidak valid -> form.Error terisi, Jumlah 0.
func (h *transaksiHandler) isiHapusMassal(ctx context.Context, r *http.Request) (*hapusMassalForm, service.FilterHapusMassal, error) {
	form := &hapusMassalForm{
		Lingkup:    r.FormValue("lingkup"),
		Bulan:      r.FormValue("bulan"),
		RekeningID: formID(r, "rekening_id"),
		Konfirmasi: strings.TrimSpace(r.FormValue("konfirmasi")),
	}
	f := service.FilterHapusMassal{RekeningID: form.RekeningID}
	var err error
	if form.BulanList, err = h.svc.ListBulan(ctx); err != nil {
		return nil, f, err
	}
	if form.Rekening, err = h.rekening.List(ctx); err != nil {
		return nil, f, err
	}
	if form.Lingkup != "bulan" {
		form.Lingkup = "semua"
	} else {
		if form.Bulan == "" && len(form.BulanList) > 0 {
			form.Bulan = form.BulanList[0].Format(formatKodeBulan)
		}
		if f.Bulan, err = time.ParseInLocation(formatKodeBulan, form.Bulan, time.Local); err != nil {
			form.Error = "Pilih bulan yang valid."
			return form, f, nil
		}
	}
	if form.Jumlah, err = h.svc.HitungHapusMassal(ctx, f); err != nil {
		return nil, f, err
	}
	return form, f, nil
}

func (h *transaksiHandler) hapusMassalModal(w http.ResponseWriter, r *http.Request) {
	form, _, err := h.isiHapusMassal(r.Context(), r)
	if err != nil {
		serverError(w, r, err)
		return
	}
	h.tampilHapusMassal(w, r, http.StatusOK, form)
}

func (h *transaksiHandler) tampilHapusMassal(w http.ResponseWriter, r *http.Request, status int, form *hapusMassalForm) {
	if !isHTMX(r) {
		h.pageModal(w, r, status, transaksiPage{HapusMassal: form})
		return
	}
	// Form POST menargetkan #riwayat; modal yang dirender ulang (error) diarahkan balik ke #modal-isi.
	w.Header().Set("HX-Retarget", "#modal-isi")
	w.Header().Set("HX-Reswap", "innerHTML")
	if err := h.render.Partial(w, status, "transaksi_hapus_massal.html", form); err != nil {
		serverError(w, r, err)
	}
}

func (h *transaksiHandler) hapusMassal(w http.ResponseWriter, r *http.Request) {
	form, f, err := h.isiHapusMassal(r.Context(), r)
	if err != nil {
		serverError(w, r, err)
		return
	}
	if form.Error == "" && form.Konfirmasi != konfirmasiHapusMassal {
		form.Error = "Ketik HAPUS (huruf besar) untuk konfirmasi."
	}
	if form.Error != "" {
		h.tampilHapusMassal(w, r, http.StatusUnprocessableEntity, form)
		return
	}
	n, err := h.svc.HapusMassal(r.Context(), f)
	if msg, ok := pesanBisnis(err); ok {
		form.Error = "Tidak ada yang dihapus: " + msg
		h.tampilHapusMassal(w, r, http.StatusUnprocessableEntity, form)
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	if !isHTMX(r) {
		redirect(w, r, "/transaksi")
		return
	}
	// Riwayat dirender ulang dengan filter halaman yang sedang dibuka (bukan isian modal).
	kini := r.Clone(r.Context())
	kini.Method, kini.Body, kini.Form, kini.PostForm = http.MethodGet, http.NoBody, nil, nil
	kini.URL.RawQuery = ""
	if u, err := url.Parse(r.Header.Get("HX-Current-URL")); err == nil {
		kini.URL.RawQuery = u.RawQuery
	}
	data, status, err := h.riwayat(kini)
	if err != nil {
		serverError(w, r, err)
		return
	}
	suksesModal(w, fmt.Sprintf("%d transaksi dihapus.", n))
	if err := h.render.Partial(w, status, "transaksi_riwayat.html", data); err != nil {
		serverError(w, r, err)
	}
}
