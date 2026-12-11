// Package middleware berisi HTTP middleware.
package middleware

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"keuangan/internal/service"
)

const SessionCookie = "session"

type SessionValidator interface {
	ValidateSession(ctx context.Context, token string) error
}

// RequireAuth mewajibkan sesi valid untuk semua path kecuali /login, /healthz, /static/*.
func RequireAuth(v SessionValidator, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if p == "/login" || p == "/healthz" || strings.HasPrefix(p, "/static/") {
			next.ServeHTTP(w, r)
			return
		}

		c, err := r.Cookie(SessionCookie)
		if err == nil {
			err = v.ValidateSession(r.Context(), c.Value)
		}
		switch {
		case err == nil:
			next.ServeHTTP(w, r)
		case errors.Is(err, http.ErrNoCookie), errors.Is(err, service.ErrSesiTidakValid):
			if r.Header.Get("HX-Request") == "true" {
				w.Header().Set("HX-Redirect", "/login")
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			http.Redirect(w, r, "/login", http.StatusSeeOther)
		default:
			slog.ErrorContext(r.Context(), "auth: validasi sesi", "err", err)
			http.Error(w, "Terjadi kesalahan internal", http.StatusInternalServerError)
		}
	})
}
