package handler

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"keuangan/internal/repository"
	"keuangan/internal/service"
)

var oktober = time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local)

func TestHapusMassalModal(t *testing.T) {
	h, trx := newTransaksiRouter(t)
	trx.jumlahMassal = map[string]int64{"|0": 8, "2026-11|0": 0, "2026-10|1": 3}

	if body := do(h, http.MethodGet, "/transaksi", nil, withSession).Body.String(); !strings.Contains(body, `hx-get="/transaksi/hapus-massal" hx-target="#modal-isi">Hapus massal</a>`) {
		t.Error("tombol Hapus massal tidak ada di halaman Transaksi")
	}
	tests := []struct {
		name, query string
		want        []string
	}{
		{"default semua waktu & semua rekening", "", []string{`value="semua" checked`, "<strong>8 transaksi</strong>", `name="konfirmasi"`}},
		{"per bulan tanpa pilihan -> bulan terbaru", "?lingkup=bulan", []string{`<option value="2026-11" selected>`, "Tidak ada transaksi untuk pilihan ini.", "btn-destructive\" disabled"}},
		{"per bulan + rekening", "?lingkup=bulan&bulan=2026-10&rekening_id=1", []string{`<option value="2026-10" selected>`, `<option value="1" selected>BCA</option>`,
			"<strong>3 transaksi</strong> akan dihapus permanen, termasuk transfer"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := do(h, http.MethodGet, "/transaksi/hapus-massal"+tt.query, nil, withSession, withHTMX)
			body := rec.Body.String()
			if rec.Code != http.StatusOK || !isFragment(body) {
				t.Fatalf("got %d", rec.Code)
			}
			for _, w := range tt.want {
				if !strings.Contains(body, w) {
					t.Errorf("tidak ada %q\n%s", w, body)
				}
			}
		})
	}
	if body := do(h, http.MethodGet, "/transaksi/hapus-massal", nil, withSession).Body.String(); !strings.Contains(body, "<html") || !strings.Contains(body, `<dialog class="modal" open><h2 id="modal-judul" class="text-h2">Hapus transaksi massal</h2>`) {
		t.Error("non-htmx: mau full page dengan modal terbuka")
	}
}

func TestHapusMassalDitolak(t *testing.T) {
	tests := []struct {
		name string
		form url.Values
		err  error
		want string
	}{
		{"tanpa konfirmasi", url.Values{"lingkup": {"semua"}}, nil, "Ketik HAPUS (huruf besar) untuk konfirmasi."},
		{"konfirmasi huruf kecil", url.Values{"lingkup": {"semua"}, "konfirmasi": {"hapus"}}, nil, "Ketik HAPUS (huruf besar) untuk konfirmasi."},
		{"bulan tidak valid", url.Values{"lingkup": {"bulan"}, "bulan": {"2026-13"}, "konfirmasi": {"HAPUS"}}, nil, "Pilih bulan yang valid."},
		{"saldo jadi minus", url.Values{"lingkup": {"bulan"}, "bulan": {"2026-10"}, "rekening_id": {"1"}, "konfirmasi": {"HAPUS"}},
			service.ErrSaldoTidakCukup{Rekening: "BCA", Saldo: 150_000}, "Tidak ada yang dihapus: Saldo BCA tidak cukup (saldo: Rp 150.000)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, trx := newTransaksiRouter(t)
			trx.jumlahMassal = map[string]int64{"|0": 8, "2026-10|1": 3}
			trx.hapusErr = tt.err
			rec := do(h, http.MethodPost, "/transaksi/hapus-massal", tt.form, withSession, withHTMX)
			body := rec.Body.String()
			if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#modal-isi" || !strings.Contains(body, tt.want) {
				t.Errorf("got %d retarget=%q\n%s", rec.Code, rec.Header().Get("HX-Retarget"), body)
			}
			if len(trx.hapusFilter) != 0 {
				t.Errorf("tetap terhapus: %v", trx.hapusFilter)
			}
		})
	}
}

func TestHapusMassalSukses(t *testing.T) {
	h, trx := newTransaksiRouter(t)
	trx.jumlahMassal = map[string]int64{"2026-10|1": 3}
	form := url.Values{"lingkup": {"bulan"}, "bulan": {"2026-10"}, "rekening_id": {"1"}, "konfirmasi": {" HAPUS "}}
	halamanKini := func(r *http.Request) {
		r.Header.Set("HX-Current-URL", "http://localhost:8080/transaksi?jenis=pemasukan")
	}

	rec := do(h, http.MethodPost, "/transaksi/hapus-massal", form, withSession, withHTMX, halamanKini)
	if rec.Code != http.StatusOK || !isFragment(rec.Body.String()) || rec.Header().Get("HX-Retarget") != "" {
		t.Fatalf("got %d retarget=%q", rec.Code, rec.Header().Get("HX-Retarget"))
	}
	wantSuksesModal(t, rec, "3 transaksi dihapus.")
	if want := (service.FilterHapusMassal{Bulan: oktober, RekeningID: 1}); len(trx.hapusFilter) != 1 || trx.hapusFilter[0] != want {
		t.Errorf("dihapus dengan filter %v, mau %v", trx.hapusFilter, want)
	}
	// Riwayat dirender ulang memakai filter halaman yang sedang dibuka, bukan isian modal.
	if want := (service.FilterTransaksi{Jenis: repository.TransaksiJenisPemasukan}); trx.lastFilter != want {
		t.Errorf("riwayat difilter %+v, mau %+v", trx.lastFilter, want)
	}

	semua := url.Values{"lingkup": {"semua"}, "konfirmasi": {"HAPUS"}}
	if rec := do(h, http.MethodPost, "/transaksi/hapus-massal", semua, withSession); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/transaksi" {
		t.Errorf("non-htmx: got %d Location=%q", rec.Code, rec.Header().Get("Location"))
	}
	if len(trx.hapusFilter) != 2 || trx.hapusFilter[1] != (service.FilterHapusMassal{}) {
		t.Errorf("semua waktu & semua rekening: filter %v", trx.hapusFilter)
	}
}
