package handler

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"keuangan/internal/money"
	"keuangan/internal/service"
	"keuangan/web"
)

// pesanBisnis menerjemahkan error validasi / aturan bisnis jadi pesan untuk user (422).
func pesanBisnis(err error) (string, bool) {
	var ve service.ValidationError
	var stc service.ErrSaldoTidakCukup
	switch {
	case errors.As(err, &ve):
		return ve.Pesan, true
	case errors.As(err, &stc):
		return fmt.Sprintf("Saldo %s tidak cukup (saldo: %s)", stc.Rekening, money.Format(stc.Saldo)), true
	case errors.Is(err, service.ErrRekeningDipakai):
		return "Rekening masih punya transaksi, tidak bisa dihapus.", true
	case errors.Is(err, service.ErrKategoriDipakai):
		return "Kategori masih dipakai transaksi, tidak bisa dihapus. Namanya tetap bisa diganti.", true
	case errors.Is(err, service.ErrRekeningDipakaiPlanning):
		return "Rekening masih dipakai di planning atau template planning, tidak bisa dihapus.", true
	case errors.Is(err, service.ErrKategoriDipakaiPlanning):
		return "Kategori masih dipakai di planning atau template planning, tidak bisa dihapus. Namanya tetap bisa diganti.", true
	case errors.Is(err, service.ErrPlanningAdaCentang):
		return "Planning punya item yang sudah tercentang, tidak bisa dihapus. Uncheck dulu itemnya.", true
	case errors.Is(err, service.ErrItemTercentang):
		return "Item sudah tercentang, tidak bisa diedit atau dihapus. Uncheck dulu itemnya.", true
	}
	return "", false
}

// pesanError mengirim fragment error 422 ke elemen target (htmx).
func pesanError(w http.ResponseWriter, r *http.Request, render *web.Renderer, target, msg string) {
	w.Header().Set("HX-Retarget", target)
	w.Header().Set("HX-Reswap", "innerHTML")
	if err := render.Partial(w, http.StatusUnprocessableEntity, "error.html", msg); err != nil {
		serverError(w, r, err)
	}
}

func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}
