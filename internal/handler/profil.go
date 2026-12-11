package handler

import (
	"net/http"
	"strings"

	"keuangan/internal/middleware"
	"keuangan/web"
)

type profilHandler struct {
	svc    AuthService
	render *web.Renderer
}

// Field password tidak pernah dikirim balik ke template: form selalu kosong setelah respons.
type profilUsernameForm struct {
	Username string
	Error    string
	// Login diisi setelah sukses: caption "Login sebagai" di-update lewat hx-swap-oob.
	Login string
}

type profilPasswordForm struct {
	Error string
}

type profilPage struct {
	Login    string
	Username profilUsernameForm
	Password profilPasswordForm
}

func (h *profilHandler) page(w http.ResponseWriter, r *http.Request) {
	h.tampilPage(w, r, http.StatusOK, profilPage{})
}

func (h *profilHandler) tampilPage(w http.ResponseWriter, r *http.Request, status int, data profilPage) {
	login, err := h.svc.Username(r.Context())
	if err != nil {
		serverError(w, r, err)
		return
	}
	data.Login = login
	if err := h.render.Page(w, status, "profil.html", data); err != nil {
		serverError(w, r, err)
	}
}

func (h *profilHandler) partial(w http.ResponseWriter, r *http.Request, status int, name string, data any) {
	if err := h.render.Partial(w, status, name, data); err != nil {
		serverError(w, r, err)
	}
}

// tokenSesi: RequireAuth sudah memastikan cookie sesi ada dan valid.
func tokenSesi(r *http.Request) string {
	c, _ := r.Cookie(middleware.SessionCookie)
	if c == nil {
		return ""
	}
	return c.Value
}

func (h *profilHandler) gantiUsername(w http.ResponseWriter, r *http.Request) {
	username := strings.TrimSpace(r.FormValue("username"))
	err := h.svc.GantiUsername(r.Context(), tokenSesi(r), username, r.FormValue("password_sekarang"))
	if msg, ok := pesanBisnis(err); ok {
		form := profilUsernameForm{Username: username, Error: msg}
		if isHTMX(r) {
			h.partial(w, r, http.StatusUnprocessableEntity, "profil_username.html", form)
		} else {
			h.tampilPage(w, r, http.StatusUnprocessableEntity, profilPage{Username: form})
		}
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	if !isHTMX(r) {
		redirect(w, r, "/profil")
		return
	}
	suksesModal(w, "Username diganti")
	h.partial(w, r, http.StatusOK, "profil_username.html", profilUsernameForm{Login: username})
}

func (h *profilHandler) gantiPassword(w http.ResponseWriter, r *http.Request) {
	err := h.svc.GantiPassword(r.Context(), tokenSesi(r), r.FormValue("password_baru"), r.FormValue("password_ulang"))
	if msg, ok := pesanBisnis(err); ok {
		form := profilPasswordForm{Error: msg}
		if isHTMX(r) {
			h.partial(w, r, http.StatusUnprocessableEntity, "profil_password.html", form)
		} else {
			h.tampilPage(w, r, http.StatusUnprocessableEntity, profilPage{Password: form})
		}
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	if !isHTMX(r) {
		redirect(w, r, "/profil")
		return
	}
	suksesModal(w, "Password diganti")
	h.partial(w, r, http.StatusOK, "profil_password.html", profilPasswordForm{})
}
