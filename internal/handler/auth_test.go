package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"keuangan/internal/middleware"
	"keuangan/internal/repository"
	"keuangan/internal/service"
	"keuangan/web"
)

const validToken = "token-valid"

type fakeAuth struct {
	loginErr    error
	validateErr error
	loggedOut   []string
	loginIP     []string
	// F28: token sesi & nilai baru dari ganti username/password terakhir yang sukses.
	gantiToken, usernameBaru, passwordBaru string
}

func (f *fakeAuth) Login(_ context.Context, ip, username, password string) (service.Session, error) {
	f.loginIP = append(f.loginIP, ip)
	if f.loginErr != nil {
		return service.Session{}, f.loginErr
	}
	if username != "titus" || password != "titus@2020" {
		return service.Session{}, service.ErrLoginGagal
	}
	return service.Session{Token: validToken, ExpiresAt: time.Now().Add(time.Hour)}, nil
}

func (f *fakeAuth) Logout(_ context.Context, token string) error {
	f.loggedOut = append(f.loggedOut, token)
	return nil
}

func (f *fakeAuth) ValidateSession(_ context.Context, token string) error {
	if f.validateErr != nil {
		return f.validateErr
	}
	if token != validToken {
		return service.ErrSesiTidakValid
	}
	return nil
}

func (f *fakeAuth) Username(context.Context) (string, error) { return "titus", nil }

func (f *fakeAuth) GantiUsername(_ context.Context, token, usernameBaru, passwordSekarang string) error {
	if passwordSekarang != "titus@2020" {
		return service.ValidationError{Pesan: "Password sekarang salah."}
	}
	f.gantiToken, f.usernameBaru = token, usernameBaru
	return nil
}

func (f *fakeAuth) GantiPassword(_ context.Context, token, baru, ulang string) error {
	if baru != ulang {
		return service.ValidationError{Pesan: "Ulangi password tidak sama."}
	}
	f.gantiToken, f.passwordBaru = token, baru
	return nil
}

// tanpaLimit: rate limiter yang jamnya maju 1 jam tiap request, jadi token selalu penuh;
// test handler lain tidak boleh kena 429. Rate limit sendiri dites di package middleware.
func tanpaLimit(render *web.Renderer) *middleware.RateLimit {
	jam := time.Now()
	return middleware.NewRateLimit(render, nil, func() time.Time {
		jam = jam.Add(time.Hour)
		return jam
	})
}

func newTestRouter(t *testing.T, auth *fakeAuth, secure bool) http.Handler {
	t.Helper()
	render, err := web.NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	return NewRouter(Deps{DB: fakePinger{}, Auth: auth, Rekening: newFakeRekening(), Kategori: newFakeKategori(), Transaksi: &fakeTransaksi{data: map[int64]repository.Transaksi{}}, Analitik: &fakeAnalitik{}, Render: render, RateLimit: tanpaLimit(render), SecureCookie: secure})
}

type reqOpt func(*http.Request)

func withHTMX(r *http.Request) { r.Header.Set("HX-Request", "true") }
func withSession(r *http.Request) {
	r.AddCookie(&http.Cookie{Name: middleware.SessionCookie, Value: validToken})
}

func do(h http.Handler, method, target string, form url.Values, opts ...reqOpt) *httptest.ResponseRecorder {
	var body *strings.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	} else {
		body = strings.NewReader("")
	}
	r := httptest.NewRequest(method, target, body)
	if form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for _, o := range opts {
		o(r)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == middleware.SessionCookie {
			return c
		}
	}
	t.Fatal("cookie session tidak di-set")
	return nil
}

func TestTanpaSesiDiarahkanKeLogin(t *testing.T) {
	h := newTestRouter(t, &fakeAuth{}, false)
	for _, p := range []string{"/", "/rekening", "/transaksi", "/kategori", "/planning", "/planning/2026-12"} {
		t.Run(p, func(t *testing.T) {
			rec := do(h, http.MethodGet, p, nil)
			if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
				t.Errorf("got %d Location=%q, mau 303 /login", rec.Code, rec.Header().Get("Location"))
			}
		})
	}

	t.Run("sesi tidak valid", func(t *testing.T) {
		rec := do(h, http.MethodGet, "/", nil, func(r *http.Request) {
			r.AddCookie(&http.Cookie{Name: middleware.SessionCookie, Value: "ngasal"})
		})
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
			t.Errorf("got %d Location=%q", rec.Code, rec.Header().Get("Location"))
		}
	})

	t.Run("htmx", func(t *testing.T) {
		rec := do(h, http.MethodGet, "/", nil, withHTMX)
		if rec.Code != http.StatusUnauthorized || rec.Header().Get("HX-Redirect") != "/login" {
			t.Errorf("got %d HX-Redirect=%q, mau 401 /login", rec.Code, rec.Header().Get("HX-Redirect"))
		}
	})
}

func TestPathPublikTanpaSesi(t *testing.T) {
	h := newTestRouter(t, &fakeAuth{}, false)
	for _, p := range []string{"/login", "/healthz", "/static/htmx.min.js", "/static/app.css", "/static/fonts/inter-latin-wght-normal.woff2"} {
		if rec := do(h, http.MethodGet, p, nil); rec.Code != http.StatusOK {
			t.Errorf("%s: got %d, mau 200", p, rec.Code)
		}
	}
}

func TestDenganSesiValid(t *testing.T) {
	h := newTestRouter(t, &fakeAuth{}, false)
	rec := do(h, http.MethodGet, "/", nil, withSession)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Dashboard") {
		t.Errorf("got %d", rec.Code)
	}
}

func TestValidasiSesiErrorInternal(t *testing.T) {
	h := newTestRouter(t, &fakeAuth{validateErr: errors.New("db mati")}, false)
	if rec := do(h, http.MethodGet, "/", nil, withSession); rec.Code != http.StatusInternalServerError {
		t.Errorf("got %d, mau 500", rec.Code)
	}
}

func TestTidakAdaRegistrasi(t *testing.T) {
	h := newTestRouter(t, &fakeAuth{}, false)
	for _, p := range []string{"/register", "/daftar", "/signup", "/ganti-password", "/password"} {
		for _, m := range []string{http.MethodGet, http.MethodPost} {
			if rec := do(h, m, p, url.Values{}, withSession); rec.Code != http.StatusNotFound {
				t.Errorf("%s %s: got %d, mau 404", m, p, rec.Code)
			}
		}
	}
	login := do(h, http.MethodGet, "/login", nil).Body.String()
	for _, s := range []string{"register", "daftar", "ganti-password"} {
		if strings.Contains(strings.ToLower(login), s) {
			t.Errorf("halaman login mengandung %q", s)
		}
	}
}

func TestLoginSukses(t *testing.T) {
	form := url.Values{"username": {"titus"}, "password": {"titus@2020"}}

	t.Run("form biasa", func(t *testing.T) {
		rec := do(newTestRouter(t, &fakeAuth{}, false), http.MethodPost, "/login", form)
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" {
			t.Fatalf("got %d Location=%q, mau 303 /", rec.Code, rec.Header().Get("Location"))
		}
		c := sessionCookie(t, rec)
		if c.Value != validToken || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Secure || c.Path != "/" {
			t.Errorf("cookie salah: %+v", c)
		}
	})

	t.Run("htmx", func(t *testing.T) {
		rec := do(newTestRouter(t, &fakeAuth{}, false), http.MethodPost, "/login", form, withHTMX)
		if rec.Code != http.StatusOK || rec.Header().Get("HX-Redirect") != "/" {
			t.Errorf("got %d HX-Redirect=%q", rec.Code, rec.Header().Get("HX-Redirect"))
		}
		sessionCookie(t, rec)
	})

	t.Run("prod cookie secure", func(t *testing.T) {
		rec := do(newTestRouter(t, &fakeAuth{}, true), http.MethodPost, "/login", form)
		if c := sessionCookie(t, rec); !c.Secure {
			t.Error("cookie tidak Secure di prod")
		}
	})
}

func TestLoginGagal(t *testing.T) {
	salah := url.Values{"username": {"titus"}, "password": {"salah"}}
	h := newTestRouter(t, &fakeAuth{}, false)

	t.Run("htmx fragment", func(t *testing.T) {
		rec := do(h, http.MethodPost, "/login", salah, withHTMX)
		body := rec.Body.String()
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(body, "Username atau password salah.") || strings.Contains(body, "<html") {
			t.Errorf("got %d %q", rec.Code, body)
		}
		if len(rec.Result().Cookies()) != 0 {
			t.Error("cookie di-set padahal login gagal")
		}
	})

	t.Run("form biasa full page", func(t *testing.T) {
		rec := do(h, http.MethodPost, "/login", salah)
		body := rec.Body.String()
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(body, "<html") ||
			!strings.Contains(body, "Username atau password salah.") || !strings.Contains(body, `value="titus"`) {
			t.Errorf("got %d %q", rec.Code, body)
		}
	})
}

func TestLoginTerkunci(t *testing.T) {
	sampai := time.Now().Add(time.Hour).Truncate(time.Minute)
	pesan := "Login dikunci sampai " + sampai.Format("15:04")
	auth := &fakeAuth{loginErr: service.ErrLoginTerkunci{Sampai: sampai}}
	h := newTestRouter(t, auth, false)
	form := url.Values{"username": {"titus"}, "password": {"titus@2020"}}
	cekRetryAfter := func(t *testing.T, rec *httptest.ResponseRecorder) {
		t.Helper()
		detik, err := strconv.Atoi(rec.Header().Get("Retry-After"))
		if want := int(time.Until(sampai).Seconds()); err != nil || detik < want-1 || detik > want+1 {
			t.Errorf("Retry-After = %q, mau sekitar %d", rec.Header().Get("Retry-After"), want)
		}
	}

	rec := do(h, http.MethodPost, "/login", form, withHTMX)
	if body := rec.Body.String(); rec.Code != http.StatusTooManyRequests || !strings.Contains(body, pesan) || strings.Contains(body, "<html") {
		t.Errorf("htmx: got %d %q", rec.Code, body)
	}
	cekRetryAfter(t, rec)

	rec = do(h, http.MethodPost, "/login", form)
	if body := rec.Body.String(); rec.Code != http.StatusTooManyRequests || !strings.Contains(body, pesan) || !strings.Contains(body, "<html") {
		t.Errorf("non-htmx: got %d", rec.Code)
	}
	cekRetryAfter(t, rec)

	// IP klien dari RemoteAddr (httptest: 192.0.2.1) diteruskan ke lockout.
	if len(auth.loginIP) != 2 || auth.loginIP[0] != "192.0.2.1" {
		t.Errorf("IP ke service = %v", auth.loginIP)
	}
}

func TestLogout(t *testing.T) {
	auth := &fakeAuth{}
	rec := do(newTestRouter(t, auth, false), http.MethodPost, "/logout", url.Values{}, withSession)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
		t.Fatalf("got %d Location=%q, mau 303 /login", rec.Code, rec.Header().Get("Location"))
	}
	if len(auth.loggedOut) != 1 || auth.loggedOut[0] != validToken {
		t.Errorf("Logout dipanggil dengan %v", auth.loggedOut)
	}
	if c := sessionCookie(t, rec); c.MaxAge >= 0 || c.Value != "" {
		t.Errorf("cookie tidak dihapus: %+v", c)
	}
}

func TestCSRFCrossOriginDitolak(t *testing.T) {
	form := url.Values{"username": {"titus"}, "password": {"titus@2020"}}
	tests := []struct {
		name string
		opt  reqOpt
	}{
		{"sec-fetch-site cross-site", func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }},
		{"origin beda", func(r *http.Request) { r.Header.Set("Origin", "https://jahat.example") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newTestRouter(t, &fakeAuth{}, false)
			for _, p := range []string{"/login", "/logout"} {
				if rec := do(h, http.MethodPost, p, form, tt.opt, withSession); rec.Code != http.StatusForbidden {
					t.Errorf("POST %s: got %d, mau 403", p, rec.Code)
				}
			}
		})
	}

	t.Run("same-origin lolos", func(t *testing.T) {
		h := newTestRouter(t, &fakeAuth{}, false)
		rec := do(h, http.MethodPost, "/login", form, func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-origin") })
		if rec.Code != http.StatusSeeOther {
			t.Errorf("got %d, mau 303", rec.Code)
		}
	})
}

// wantSuksesModal: respons sukses htmx harus memicu tutup modal + toast lewat HX-Trigger.
func wantSuksesModal(t *testing.T, rec *httptest.ResponseRecorder, pesan string) {
	t.Helper()
	var trigger struct {
		TutupModal bool              `json:"tutupModal"`
		Toast      map[string]string `json:"toast"`
	}
	if err := json.Unmarshal([]byte(rec.Header().Get("HX-Trigger")), &trigger); err != nil {
		t.Fatalf("HX-Trigger %q: %v", rec.Header().Get("HX-Trigger"), err)
	}
	if !trigger.TutupModal || trigger.Toast["pesan"] != pesan {
		t.Errorf("HX-Trigger = %+v, mau tutupModal + toast %q", trigger, pesan)
	}
}

// teksElemen: teks langsung di dalam elemen ber-id (sampai tag berikutnya).
func teksElemen(body, id string) string {
	i := strings.Index(body, `id="`+id+`"`)
	if i < 0 {
		return ""
	}
	s := body[i:]
	s = s[strings.Index(s, ">")+1:]
	return strings.TrimSpace(s[:strings.Index(s, "<")])
}
