package handler

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestProfilHalaman(t *testing.T) {
	h := newTestRouter(t, &fakeAuth{}, false)
	rec := do(h, http.MethodGet, "/profil", nil, withSession)
	body := rec.Body.String()
	for _, want := range []string{
		`<p id="profil-login" class="mt-1 text-caption text-muted">Login sebagai titus</p>`,
		`<a href="/profil" class="nav-item aktif">`,
		`type="password" id="password_sekarang" name="password_sekarang" autocomplete="current-password" required>`,
		`type="password" id="password_baru" name="password_baru" autocomplete="new-password"`,
		`type="password" id="password_ulang" name="password_ulang" autocomplete="new-password"`,
	} {
		if rec.Code != http.StatusOK || !strings.Contains(body, want) {
			t.Errorf("got %d, tidak ada %s", rec.Code, want)
		}
	}
	if rec := do(h, http.MethodGet, "/profil", nil); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
		t.Errorf("tanpa login: got %d %s", rec.Code, rec.Header().Get("Location"))
	}
}

func TestProfilGantiUsername(t *testing.T) {
	auth := &fakeAuth{}
	h := newTestRouter(t, auth, false)

	rec := do(h, http.MethodPost, "/profil/username", url.Values{"username": {"titus.baru"}, "password_sekarang": {"rahasia-salah"}}, withSession, withHTMX)
	body := rec.Body.String()
	if rec.Code != http.StatusUnprocessableEntity || !isFragment(body) || !strings.Contains(body, "Password sekarang salah.") ||
		!strings.Contains(body, `value="titus.baru"`) || strings.Contains(body, "rahasia-salah") || auth.usernameBaru != "" {
		t.Fatalf("password salah: got %d\n%s", rec.Code, body)
	}
	if rec := do(h, http.MethodPost, "/profil/username", url.Values{"username": {"x"}, "password_sekarang": {"salah"}}, withSession); rec.Code != http.StatusUnprocessableEntity || isFragment(rec.Body.String()) {
		t.Errorf("error non-htmx: got %d, mau 422 full page", rec.Code)
	}

	rec = do(h, http.MethodPost, "/profil/username", url.Values{"username": {" titus.baru "}, "password_sekarang": {"titus@2020"}}, withSession, withHTMX)
	body = rec.Body.String()
	if rec.Code != http.StatusOK || auth.usernameBaru != "titus.baru" || auth.gantiToken != validToken {
		t.Fatalf("sukses: got %d username=%q token=%q", rec.Code, auth.usernameBaru, auth.gantiToken)
	}
	wantSuksesModal(t, rec, "Username diganti")
	if !strings.Contains(body, `hx-swap-oob="true">Login sebagai titus.baru</p>`) || strings.Contains(body, "titus@2020") || strings.Contains(body, `value="titus.baru"`) {
		t.Errorf("respons sukses:\n%s", body)
	}
	if c := rec.Header().Get("Set-Cookie"); c != "" {
		t.Errorf("sesi saat ini tidak boleh diganti: Set-Cookie = %q", c)
	}
	if rec := do(h, http.MethodPost, "/profil/username", url.Values{"username": {"titus.baru"}, "password_sekarang": {"titus@2020"}}, withSession); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/profil" {
		t.Errorf("sukses non-htmx: got %d %s", rec.Code, rec.Header().Get("Location"))
	}
}

func TestProfilGantiPassword(t *testing.T) {
	auth := &fakeAuth{}
	h := newTestRouter(t, auth, false)

	rec := do(h, http.MethodPost, "/profil/password", url.Values{"password_baru": {"rahasia-baru-123"}, "password_ulang": {"rahasia-baru-124"}}, withSession, withHTMX)
	body := rec.Body.String()
	if rec.Code != http.StatusUnprocessableEntity || !isFragment(body) || !strings.Contains(body, "Ulangi password tidak sama.") ||
		strings.Contains(body, "rahasia-baru") || auth.passwordBaru != "" {
		t.Fatalf("ulangi beda: got %d\n%s", rec.Code, body)
	}

	rec = do(h, http.MethodPost, "/profil/password", url.Values{"password_baru": {"rahasia-baru-123"}, "password_ulang": {"rahasia-baru-123"}}, withSession, withHTMX)
	if rec.Code != http.StatusOK || auth.passwordBaru != "rahasia-baru-123" || auth.gantiToken != validToken || strings.Contains(rec.Body.String(), "rahasia-baru") {
		t.Fatalf("sukses: got %d\n%s", rec.Code, rec.Body.String())
	}
	wantSuksesModal(t, rec, "Password diganti")
	if rec := do(h, http.MethodPost, "/profil/password", url.Values{"password_baru": {"rahasia-baru-123"}, "password_ulang": {"rahasia-baru-123"}}, withSession); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/profil" {
		t.Errorf("sukses non-htmx: got %d %s", rec.Code, rec.Header().Get("Location"))
	}
}
