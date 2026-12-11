package handler

import (
	"context"
	"database/sql"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"keuangan/internal/repository"
	"keuangan/internal/service"
	"keuangan/web"
)

// fakeRekening meniru service: validasi nama bank & saldo negatif, plus error yang bisa dipaksa.
type fakeRekening struct {
	data      map[int64]repository.Rekening
	nextID    int64
	updateErr error
	deleteErr error
}

func newFakeRekening() *fakeRekening {
	return &fakeRekening{data: map[int64]repository.Rekening{}, nextID: 1}
}

func (f *fakeRekening) List(context.Context) ([]repository.Rekening, error) {
	var list []repository.Rekening
	for _, r := range f.data {
		list = append(list, r)
	}
	return list, nil
}

// Ringkasan: saldo = saldo awal (fake tidak punya transaksi), urut id supaya deterministik.
func (f *fakeRekening) Ringkasan(context.Context) (service.RingkasanSaldo, error) {
	var r service.RingkasanSaldo
	for id := int64(1); id < f.nextID; id++ {
		rek, ok := f.data[id]
		if !ok {
			continue
		}
		r.Rekening = append(r.Rekening, repository.ListSaldoRekeningRow{ID: rek.ID, NamaBank: rek.NamaBank, NamaRekening: rek.NamaRekening, Saldo: rek.SaldoAwal})
		r.Total += rek.SaldoAwal
	}
	return r, nil
}

// Saldo: fake tidak punya transaksi, jadi saldo = saldo awal.
func (f *fakeRekening) Saldo(ctx context.Context, id int64) (int64, error) {
	r, err := f.Get(ctx, id)
	return r.SaldoAwal, err
}

func (f *fakeRekening) Get(_ context.Context, id int64) (repository.Rekening, error) {
	r, ok := f.data[id]
	if !ok {
		return r, service.ErrRekeningTidakAda
	}
	return r, nil
}

func (f *fakeRekening) validasi(in service.RekeningInput) error {
	if strings.TrimSpace(in.NamaBank) == "" {
		return service.ValidationError{Pesan: "Nama bank wajib diisi."}
	}
	if in.SaldoAwal < 0 {
		return service.ValidationError{Pesan: "Saldo awal tidak boleh negatif."}
	}
	return nil
}

func (f *fakeRekening) Create(_ context.Context, in service.RekeningInput) (repository.Rekening, error) {
	if err := f.validasi(in); err != nil {
		return repository.Rekening{}, err
	}
	r := repository.Rekening{
		ID:           f.nextID,
		NamaBank:     in.NamaBank,
		NamaRekening: sql.NullString{String: in.NamaRekening, Valid: in.NamaRekening != ""},
		SaldoAwal:    in.SaldoAwal,
	}
	f.data[r.ID] = r
	f.nextID++
	return r, nil
}

func (f *fakeRekening) Update(ctx context.Context, id int64, in service.RekeningInput) (repository.Rekening, error) {
	if err := f.validasi(in); err != nil {
		return repository.Rekening{}, err
	}
	if f.updateErr != nil {
		return repository.Rekening{}, f.updateErr
	}
	r, err := f.Get(ctx, id)
	if err != nil {
		return r, err
	}
	r.NamaBank, r.SaldoAwal = in.NamaBank, in.SaldoAwal
	r.NamaRekening = sql.NullString{String: in.NamaRekening, Valid: in.NamaRekening != ""}
	f.data[id] = r
	return r, nil
}

func (f *fakeRekening) Delete(ctx context.Context, id int64) error {
	if _, err := f.Get(ctx, id); err != nil {
		return err
	}
	if f.deleteErr != nil {
		return f.deleteErr
	}
	delete(f.data, id)
	return nil
}

func newRekeningRouter(t *testing.T) (http.Handler, *fakeRekening) {
	t.Helper()
	render, err := web.NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	rek := newFakeRekening()
	rek.data[1] = repository.Rekening{ID: 1, NamaBank: "BCA", SaldoAwal: 1_250_000}
	rek.nextID = 2
	return NewRouter(Deps{DB: fakePinger{}, Auth: &fakeAuth{}, Rekening: rek, Render: render, RateLimit: tanpaLimit(render)}), rek
}

func isFragment(body string) bool { return !strings.Contains(body, "<html") }

func TestListRekening(t *testing.T) {
	h, _ := newRekeningRouter(t)
	rec := do(h, http.MethodGet, "/rekening", nil, withSession)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || isFragment(body) || !strings.Contains(body, "BCA") || !strings.Contains(body, "Rp 1.250.000") {
		t.Errorf("got %d\n%s", rec.Code, body)
	}
}

func TestFormRekening(t *testing.T) {
	h, _ := newRekeningRouter(t)
	tests := []struct {
		name, path string
		htmx       bool
		want       string
	}{
		{"new htmx", "/rekening/new", true, `hx-post="/rekening"`},
		{"new full page", "/rekening/new", false, `hx-post="/rekening"`},
		{"edit htmx", "/rekening/1/edit", true, `hx-put="/rekening/1"`},
		{"edit full page", "/rekening/1/edit", false, `value="1250000"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := []reqOpt{withSession}
			if tt.htmx {
				opts = append(opts, withHTMX)
			}
			rec := do(h, http.MethodGet, tt.path, nil, opts...)
			body := rec.Body.String()
			if rec.Code != http.StatusOK || isFragment(body) != tt.htmx || !strings.Contains(body, tt.want) {
				t.Errorf("got %d fragment=%v\n%s", rec.Code, isFragment(body), body)
			}
		})
	}

	for _, p := range []string{"/rekening/99/edit", "/rekening/abc/edit", "/rekening/0/edit"} {
		if rec := do(h, http.MethodGet, p, nil, withSession, withHTMX); rec.Code != http.StatusNotFound {
			t.Errorf("%s: got %d, mau 404", p, rec.Code)
		}
	}
}

func TestCreateRekeningHandler(t *testing.T) {
	form := func(bank, saldo string) url.Values {
		return url.Values{"nama_bank": {bank}, "nama_rekening": {"Tabungan"}, "saldo_awal": {saldo}}
	}

	t.Run("htmx sukses", func(t *testing.T) {
		h, rek := newRekeningRouter(t)
		rec := do(h, http.MethodPost, "/rekening", form("Mandiri", "500000"), withSession, withHTMX)
		body := rec.Body.String()
		if rec.Code != http.StatusOK || !isFragment(body) || !strings.Contains(body, `id="rekening-2"`) ||
			!strings.Contains(body, "Rp 500.000") {
			t.Errorf("got %d\n%s", rec.Code, body)
		}
		wantSuksesModal(t, rec, "Rekening disimpan.")
		if rek.data[2].NamaBank != "Mandiri" {
			t.Errorf("tidak tersimpan: %+v", rek.data)
		}
	})

	t.Run("saldo awal 0 boleh", func(t *testing.T) {
		h, rek := newRekeningRouter(t)
		if rec := do(h, http.MethodPost, "/rekening", form("BNI", "0"), withSession, withHTMX); rec.Code != http.StatusOK {
			t.Errorf("got %d %s", rec.Code, rec.Body.String())
		}
		if r, ok := rek.data[2]; !ok || r.SaldoAwal != 0 {
			t.Errorf("tidak tersimpan: %+v", rek.data)
		}
	})

	t.Run("form biasa redirect", func(t *testing.T) {
		h, _ := newRekeningRouter(t)
		rec := do(h, http.MethodPost, "/rekening", form("Mandiri", "1"), withSession)
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/rekening" {
			t.Errorf("got %d Location=%q", rec.Code, rec.Header().Get("Location"))
		}
	})

	invalid := []struct {
		name, bank, saldo, want string
	}{
		{"nama bank kosong", "  ", "100", "Nama bank wajib diisi."},
		{"saldo awal kosong", "BCA", "", "Saldo awal wajib diisi."},
		{"saldo awal desimal", "BCA", "1000.5", "Saldo awal harus bilangan bulat Rupiah tanpa desimal."},
		{"saldo awal pakai titik ribuan", "BCA", "1.000", "Saldo awal harus bilangan bulat Rupiah tanpa desimal."},
		{"saldo awal huruf", "BCA", "sejuta", "Saldo awal harus bilangan bulat Rupiah tanpa desimal."},
		{"saldo awal negatif", "BCA", "-5", "Saldo awal tidak boleh negatif."},
	}
	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			h, rek := newRekeningRouter(t)
			rec := do(h, http.MethodPost, "/rekening", form(tt.bank, tt.saldo), withSession, withHTMX)
			body := rec.Body.String()
			if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(body, tt.want) || !isFragment(body) ||
				rec.Header().Get("HX-Retarget") != "#pesan-form" || rec.Header().Get("HX-Reswap") != "innerHTML" {
				t.Errorf("got %d retarget=%q\n%s", rec.Code, rec.Header().Get("HX-Retarget"), body)
			}
			if len(rek.data) != 1 {
				t.Error("data tersimpan padahal invalid")
			}
		})
	}

	t.Run("form biasa error full page dengan isian lama", func(t *testing.T) {
		h, _ := newRekeningRouter(t)
		rec := do(h, http.MethodPost, "/rekening", form("BCA Baru", ""), withSession)
		body := rec.Body.String()
		if rec.Code != http.StatusUnprocessableEntity || isFragment(body) ||
			!strings.Contains(body, "Saldo awal wajib diisi.") || !strings.Contains(body, `value="BCA Baru"`) {
			t.Errorf("got %d\n%s", rec.Code, body)
		}
	})
}

func TestUpdateRekeningHandler(t *testing.T) {
	form := url.Values{"nama_bank": {"BCA Utama"}, "nama_rekening": {""}, "saldo_awal": {"100000"}}

	t.Run("sukses", func(t *testing.T) {
		h, rek := newRekeningRouter(t)
		rec := do(h, http.MethodPut, "/rekening/1", form, withSession, withHTMX)
		body := rec.Body.String()
		if rec.Code != http.StatusOK || !strings.Contains(body, `<tr id="rekening-1">`) || !strings.Contains(body, "Rp 100.000") {
			t.Errorf("got %d\n%s", rec.Code, body)
		}
		if rek.data[1].NamaBank != "BCA Utama" {
			t.Errorf("tidak ter-update: %+v", rek.data[1])
		}
	})

	t.Run("saldo tidak cukup", func(t *testing.T) {
		h, rek := newRekeningRouter(t)
		rek.updateErr = service.ErrSaldoTidakCukup{Rekening: "BCA", Saldo: 150_000}
		rec := do(h, http.MethodPut, "/rekening/1", form, withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Saldo BCA tidak cukup (saldo: Rp 150.000)") ||
			rec.Header().Get("HX-Retarget") != "#pesan-form" {
			t.Errorf("got %d\n%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("tidak ada", func(t *testing.T) {
		h, _ := newRekeningRouter(t)
		if rec := do(h, http.MethodPut, "/rekening/99", form, withSession, withHTMX); rec.Code != http.StatusNotFound {
			t.Errorf("got %d, mau 404", rec.Code)
		}
	})
}

func TestDeleteRekeningHandler(t *testing.T) {
	t.Run("sukses", func(t *testing.T) {
		h, rek := newRekeningRouter(t)
		rec := do(h, http.MethodDelete, "/rekening/1", nil, withSession, withHTMX)
		if rec.Code != http.StatusOK || rec.Body.Len() != 0 {
			t.Errorf("got %d %q, mau 200 kosong", rec.Code, rec.Body.String())
		}
		wantSuksesModal(t, rec, "Rekening dihapus.")
		if _, ok := rek.data[1]; ok {
			t.Error("tidak terhapus")
		}
	})

	t.Run("masih punya transaksi", func(t *testing.T) {
		h, rek := newRekeningRouter(t)
		rek.deleteErr = service.ErrRekeningDipakai
		rec := do(h, http.MethodDelete, "/rekening/1", nil, withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#pesan-konfirmasi" ||
			!strings.Contains(rec.Body.String(), "Rekening masih punya transaksi, tidak bisa dihapus.") {
			t.Errorf("got %d retarget=%q\n%s", rec.Code, rec.Header().Get("HX-Retarget"), rec.Body.String())
		}
		if _, ok := rek.data[1]; !ok {
			t.Error("ikut terhapus")
		}
	})

	t.Run("tidak ada", func(t *testing.T) {
		h, _ := newRekeningRouter(t)
		if rec := do(h, http.MethodDelete, "/rekening/99", nil, withSession, withHTMX); rec.Code != http.StatusNotFound {
			t.Errorf("got %d, mau 404", rec.Code)
		}
	})
}
