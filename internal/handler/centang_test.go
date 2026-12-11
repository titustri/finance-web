package handler

import (
	"database/sql"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"keuangan/internal/service"
)

func TestFormCentang(t *testing.T) {
	h, _ := newPlanningRouter(t)

	body := do(h, http.MethodGet, "/planning/item/2/centang", nil, withSession, withHTMX).Body.String()
	for _, want := range []string{`hx-post="/planning/item/2/centang"`, `name="jumlah" value="2500000"`,
		`name="tanggal" value="` + time.Now().Format(time.DateOnly) + `"`, ">BCA<", ">BNI<", "Rekening sumber"} {
		if !strings.Contains(body, want) {
			t.Errorf("tidak ada %q", want)
		}
	}
	if strings.Contains(body, `name="biaya_admin"`) {
		t.Error("biaya admin tampil untuk item pengeluaran")
	}

	if rec := do(h, http.MethodGet, "/planning/item/3/centang", nil, withSession, withHTMX); rec.Code != http.StatusConflict {
		t.Errorf("item tercentang: got %d, mau 409", rec.Code)
	}
	if rec := do(h, http.MethodGet, "/planning/item/99/centang", nil, withSession, withHTMX); rec.Code != http.StatusNotFound {
		t.Errorf("tidak ada: got %d, mau 404", rec.Code)
	}
}

func TestBarisItemCheckbox(t *testing.T) {
	h, _ := newPlanningRouter(t)
	body := do(h, http.MethodGet, "/planning/2026-12", nil, withSession).Body.String()
	if !strings.Contains(body, `aria-checked="false" aria-label="Centang Bayar kontrakan" hx-get="/planning/item/2/centang" hx-target="#modal-isi"`) {
		t.Error("checkbox item belum tercentang tidak membuka modal centang")
	}
	if !strings.Contains(body, `data-hapus-url="/planning/item/3/centang"`) || !strings.Contains(body, `data-hapus-tombol="Batalkan centang"`) {
		t.Error("checkbox item tercentang tidak membuka konfirmasi uncheck")
	}
}

func formCentang(rekening, jumlah, biaya, tanggal string) url.Values {
	return url.Values{"rekening_id": {rekening}, "jumlah": {jumlah}, "biaya_admin": {biaya}, "tanggal": {tanggal}}
}

func TestCentangHandler(t *testing.T) {
	t.Run("sukses: baris tercentang dengan realisasi", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		rec := do(h, http.MethodPost, "/planning/item/2/centang", formCentang("1", "2450000", "", "2026-12-05"), withSession, withHTMX)
		body := rec.Body.String()
		if rec.Code != http.StatusOK || !strings.Contains(body, `aria-checked="true"`) || !strings.Contains(body, "Realisasi Rp 2.450.000") ||
			!strings.Contains(body, "−Rp 50.000 dari rencana") || strings.Contains(body, `hx-get="/planning/item/2/edit"`) {
			t.Errorf("got %d\n%s", rec.Code, body)
		}
		wantSuksesModal(t, rec, "Item dicentang.")
		want := service.CentangInput{RekeningID: 1, Jumlah: 2_450_000, Tanggal: time.Date(2026, 12, 5, 0, 0, 0, 0, time.Local)}
		if pln.lastCentang != want {
			t.Errorf("input = %+v, mau %+v", pln.lastCentang, want)
		}
	})

	t.Run("form biasa redirect", func(t *testing.T) {
		h, _ := newPlanningRouter(t)
		rec := do(h, http.MethodPost, "/planning/item/2/centang", formCentang("1", "1", "", "2026-12-05"), withSession)
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/planning/2026-12" {
			t.Errorf("got %d Location=%q", rec.Code, rec.Header().Get("Location"))
		}
	})

	tests := []struct {
		name, item string
		form       url.Values
		centangErr error
		want       string
	}{
		{"saldo tidak cukup", "2", formCentang("1", "2500000", "", "2026-12-05"), service.ErrSaldoTidakCukup{Rekening: "BCA", Saldo: 100_000}, "Saldo BCA tidak cukup (saldo: Rp 100.000)"},
		{"transfer ke rekening yang sama", "4", formCentang("2", "1000", "0", "2026-12-05"), nil, "Rekening asal dan tujuan tidak boleh sama."},
		{"nominal kosong", "2", formCentang("1", "", "", "2026-12-05"), nil, "Nominal wajib diisi."},
		{"nominal desimal", "2", formCentang("1", "1.5", "", "2026-12-05"), nil, "Nominal harus bilangan bulat Rupiah tanpa desimal."},
		{"biaya admin desimal", "4", formCentang("1", "1000", "2.5", "2026-12-05"), nil, "Biaya admin harus bilangan bulat Rupiah tanpa desimal."},
		{"tanggal kosong", "2", formCentang("1", "1000", "", ""), nil, "Tanggal wajib diisi."},
		{"sudah tercentang", "3", formCentang("1", "1000", "0", "2026-12-05"), nil, "Item sudah tercentang."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, pln := newPlanningRouter(t)
			// Item 4: transfer ke BNI (id 2), belum tercentang.
			it := pln.items[3]
			it.ID, it.TransaksiID, it.Realisasi = 4, sql.NullInt64{}, sql.NullInt64{}
			pln.items[4] = it
			pln.centangErr = tt.centangErr

			rec := do(h, http.MethodPost, "/planning/item/"+tt.item+"/centang", tt.form, withSession, withHTMX)
			if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#pesan-form" || !strings.Contains(rec.Body.String(), tt.want) {
				t.Errorf("got %d retarget=%q\n%s", rec.Code, rec.Header().Get("HX-Retarget"), rec.Body.String())
			}
			if tt.item == "2" && pln.items[2].TransaksiID.Valid {
				t.Error("item jadi tercentang padahal ditolak")
			}
		})
	}
}

func TestUncheckHandler(t *testing.T) {
	t.Run("sukses: baris kembali belum tercentang", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		rec := do(h, http.MethodDelete, "/planning/item/3/centang", nil, withSession, withHTMX)
		body := rec.Body.String()
		if rec.Code != http.StatusOK || !strings.Contains(body, `aria-checked="false"`) || !strings.Contains(body, `hx-get="/planning/item/3/edit"`) {
			t.Errorf("got %d\n%s", rec.Code, body)
		}
		wantSuksesModal(t, rec, "Centang dibatalkan.")
		if pln.items[3].TransaksiID.Valid {
			t.Error("masih tercentang")
		}
	})

	t.Run("saldo tidak cukup", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		pln.centangErr = service.ErrSaldoTidakCukup{Rekening: "BNI", Saldo: 5_000}
		rec := do(h, http.MethodDelete, "/planning/item/3/centang", nil, withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#pesan-konfirmasi" ||
			!strings.Contains(rec.Body.String(), "Saldo BNI tidak cukup (saldo: Rp 5.000)") {
			t.Errorf("got %d\n%s", rec.Code, rec.Body.String())
		}
		if !pln.items[3].TransaksiID.Valid {
			t.Error("item jadi belum tercentang padahal ditolak")
		}
	})

	t.Run("belum tercentang", func(t *testing.T) {
		h, _ := newPlanningRouter(t)
		rec := do(h, http.MethodDelete, "/planning/item/2/centang", nil, withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Item belum tercentang.") {
			t.Errorf("got %d\n%s", rec.Code, rec.Body.String())
		}
	})
}
