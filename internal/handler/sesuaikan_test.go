package handler

import (
	"database/sql"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"keuangan/internal/repository"
	"keuangan/internal/service"
	"keuangan/web"
)

// newSesuaikanRouter: rekening 1 "BCA · Utama" saldo 150.000.
func newSesuaikanRouter(t *testing.T) (http.Handler, *fakeTransaksi) {
	t.Helper()
	render, err := web.NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	rek := newFakeRekening()
	rek.data[1] = repository.Rekening{ID: 1, NamaBank: "BCA", NamaRekening: sql.NullString{String: "Utama", Valid: true}, SaldoAwal: 150_000}
	rek.nextID = 2
	trx := &fakeTransaksi{data: map[int64]repository.Transaksi{}}
	return NewRouter(Deps{DB: fakePinger{}, Auth: &fakeAuth{}, Rekening: rek, Transaksi: trx, Render: render, RateLimit: tanpaLimit(render)}), trx
}

func TestFormSesuaikanSaldo(t *testing.T) {
	h, _ := newSesuaikanRouter(t)
	rec := do(h, http.MethodGet, "/rekening/1/sesuaikan", nil, withSession, withHTMX)
	body := rec.Body.String()
	for _, want := range []string{"Sesuaikan saldo BCA · Utama", `<p class="text-amount tabular-nums text-muted">Rp 150.000</p>`,
		`hx-get="/rekening/1/sesuaikan/selisih"`, `name="catatan" value="Penyesuaian saldo"`, `hx-post="/rekening/1/sesuaikan" hx-swap="none"`,
		`<button type="submit" id="sesuaikan-simpan" class="btn btn-primary"  >`} {
		if !strings.Contains(body, want) {
			t.Errorf("tidak ada %q\n%s", want, body)
		}
	}
	if !isFragment(body) {
		t.Error("htmx harus fragment")
	}
	if body := do(h, http.MethodGet, "/rekening/1/sesuaikan", nil, withSession).Body.String(); isFragment(body) || !strings.Contains(body, `<dialog class="modal" open><h2 id="modal-judul" class="text-h2">Sesuaikan saldo`) {
		t.Errorf("full page:\n%s", body)
	}
	if rec := do(h, http.MethodGet, "/rekening/99/sesuaikan", nil, withSession, withHTMX); rec.Code != http.StatusNotFound {
		t.Errorf("rekening tidak ada: got %d", rec.Code)
	}
	if body := do(h, http.MethodGet, "/rekening", nil, withSession).Body.String(); !strings.Contains(body, `hx-get="/rekening/1/sesuaikan" hx-target="#modal-isi">Sesuaikan saldo</button>`) {
		t.Error("tombol Sesuaikan saldo tidak ada di baris rekening")
	}
}

func TestSelisihSesuaikanSaldo(t *testing.T) {
	h, _ := newSesuaikanRouter(t)
	tests := []struct {
		saldo, teks, kelas string
		nonaktif           bool
	}{
		{"175000", "&#43;Rp 25.000 · dicatat sebagai pemasukan", "text-chart-pemasukan", false},
		{"25000", "−Rp 125.000 · dicatat sebagai pengeluaran", "text-error", false},
		{"0", "−Rp 150.000 · dicatat sebagai pengeluaran", "text-error", false},
		{"150000", "Saldo sudah sesuai", "text-muted", true},
		{"-5", "Saldo sebenarnya tidak boleh negatif.", "text-error", false},
		{"1.5", "Saldo sebenarnya harus bilangan bulat Rupiah tanpa desimal.", "text-error", false},
		{"", "", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.saldo, func(t *testing.T) {
			body := do(h, http.MethodGet, "/rekening/1/sesuaikan/selisih?saldo="+url.QueryEscape(tt.saldo), nil, withSession, withHTMX).Body.String()
			if !strings.Contains(body, tt.kelas+`" aria-live="polite">`+tt.teks+"</p>") {
				t.Errorf("baris selisih salah:\n%s", body)
			}
			tombol := `id="sesuaikan-simpan" class="btn btn-primary" hx-swap-oob="true" `
			if tt.nonaktif {
				tombol += "disabled>"
			} else {
				tombol += ">"
			}
			if !strings.Contains(body, tombol) {
				t.Errorf("tombol Simpan (nonaktif=%v) salah:\n%s", tt.nonaktif, body)
			}
		})
	}
	if rec := do(h, http.MethodGet, "/rekening/99/sesuaikan/selisih?saldo=1", nil, withSession, withHTMX); rec.Code != http.StatusNotFound {
		t.Errorf("rekening tidak ada: got %d", rec.Code)
	}
}

func TestSimpanSesuaikanSaldo(t *testing.T) {
	t.Run("htmx sukses: tutup modal + refresh", func(t *testing.T) {
		h, trx := newSesuaikanRouter(t)
		rec := do(h, http.MethodPost, "/rekening/1/sesuaikan", url.Values{"saldo": {" 175000 "}, "catatan": {"Cek m-banking"}}, withSession, withHTMX)
		wantSuksesModal(t, rec, "Saldo disesuaikan.")
		if rec.Header().Get("HX-Refresh") != "true" || !slices.Equal(trx.sesuaikan, []sesuaikanCall{{1, 175_000, "Cek m-banking"}}) {
			t.Errorf("HX-Refresh=%q panggilan=%v", rec.Header().Get("HX-Refresh"), trx.sesuaikan)
		}
	})

	t.Run("form biasa redirect", func(t *testing.T) {
		h, _ := newSesuaikanRouter(t)
		rec := do(h, http.MethodPost, "/rekening/1/sesuaikan", url.Values{"saldo": {"175000"}}, withSession)
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/rekening" {
			t.Errorf("got %d Location=%q", rec.Code, rec.Header().Get("Location"))
		}
	})

	t.Run("input tidak valid tidak memanggil service", func(t *testing.T) {
		h, trx := newSesuaikanRouter(t)
		for _, v := range []string{"", "abc"} {
			rec := do(h, http.MethodPost, "/rekening/1/sesuaikan", url.Values{"saldo": {v}}, withSession, withHTMX)
			if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#pesan-form" || !strings.Contains(rec.Body.String(), "Saldo sebenarnya") {
				t.Errorf("%q: got %d\n%s", v, rec.Code, rec.Body.String())
			}
		}
		if len(trx.sesuaikan) != 0 {
			t.Errorf("service dipanggil: %v", trx.sesuaikan)
		}
	})

	t.Run("ditolak service", func(t *testing.T) {
		h, trx := newSesuaikanRouter(t)
		trx.saldoErr = service.ValidationError{Pesan: "Saldo sudah sesuai."}
		rec := do(h, http.MethodPost, "/rekening/1/sesuaikan", url.Values{"saldo": {"150000"}}, withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Refresh") != "" || !strings.Contains(rec.Body.String(), "Saldo sudah sesuai.") {
			t.Errorf("got %d\n%s", rec.Code, rec.Body.String())
		}
		body := do(h, http.MethodPost, "/rekening/1/sesuaikan", url.Values{"saldo": {"150000"}, "catatan": {"x"}}, withSession).Body.String()
		for _, want := range []string{`<dialog class="modal" open>`, `name="saldo" value="150000"`, `name="catatan" value="x"`, "Saldo sudah sesuai."} {
			if !strings.Contains(body, want) {
				t.Errorf("full page tanpa %q", want)
			}
		}
	})

	t.Run("rekening tidak ada", func(t *testing.T) {
		h, trx := newSesuaikanRouter(t)
		trx.saldoErr = service.ErrRekeningTidakAda
		if rec := do(h, http.MethodPost, "/rekening/99/sesuaikan", url.Values{"saldo": {"1"}}, withSession, withHTMX); rec.Code != http.StatusNotFound {
			t.Errorf("got %d", rec.Code)
		}
	})
}
