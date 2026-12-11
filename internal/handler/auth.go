package handler

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"

	"keuangan/internal/middleware"
	"keuangan/internal/service"
	"keuangan/web"
)

type authHandler struct {
	svc          AuthService
	render       *web.Renderer
	secureCookie bool
}

type loginData struct {
	Username string
	Error    string
}

func (h *authHandler) loginPage(w http.ResponseWriter, r *http.Request) {
	if err := h.render.Page(w, http.StatusOK, "login.html", loginData{}); err != nil {
		serverError(w, r, err)
	}
}

func (h *authHandler) login(w http.ResponseWriter, r *http.Request) {
	username := r.FormValue("username")
	sess, err := h.svc.Login(r.Context(), middleware.IPKlien(r.Context()), username, r.FormValue("password"))
	var terkunci service.ErrLoginTerkunci
	switch {
	case err == nil:
	case errors.Is(err, service.ErrLoginGagal):
		h.loginError(w, r, http.StatusUnprocessableEntity, username, "Username atau password salah.")
		return
	case errors.As(err, &terkunci):
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(time.Until(terkunci.Sampai).Seconds()))))
		msg := fmt.Sprintf("Terlalu banyak percobaan gagal. Login dikunci sampai %s.", terkunci.Sampai.Format("15:04"))
		h.loginError(w, r, http.StatusTooManyRequests, username, msg)
		return
	default:
		serverError(w, r, err)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     middleware.SessionCookie,
		Value:    sess.Token,
		Path:     "/",
		Expires:  sess.ExpiresAt,
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteLaxMode,
	})
	redirect(w, r, "/")
}

func (h *authHandler) loginError(w http.ResponseWriter, r *http.Request, status int, username, msg string) {
	var err error
	if isHTMX(r) {
		err = h.render.Partial(w, status, "error.html", msg)
	} else {
		err = h.render.Page(w, status, "login.html", loginData{Username: username, Error: msg})
	}
	if err != nil {
		serverError(w, r, err)
	}
}

func (h *authHandler) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(middleware.SessionCookie); err == nil {
		if err := h.svc.Logout(r.Context(), c.Value); err != nil {
			serverError(w, r, err)
			return
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name:     middleware.SessionCookie,
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteLaxMode,
	})
	redirect(w, r, "/login")
}
