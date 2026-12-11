package handler

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"keuangan/internal/repository"
	"keuangan/internal/service"
)

var panelFilterTerbuka = regexp.MustCompile(`<details[^>]*\bopen\b`)

func TestRiwayatFilterDariQuery(t *testing.T) {
	h, trx := newTransaksiRouter(t)
	rec := do(h, http.MethodGet, "/transaksi?rekening_id=2&jenis=transfer&kategori_id=5&dari=2026-11-01&sampai=2026-11-30&page=3", nil, withSession, withHTMX)
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d\n%s", rec.Code, rec.Body.String())
	}
	want := service.FilterTransaksi{
		RekeningID: 2,
		Jenis:      repository.TransaksiJenisTransfer,
		KategoriID: 5,
		Dari:       time.Date(2026, 11, 1, 0, 0, 0, 0, time.Local),
		Sampai:     time.Date(2026, 11, 30, 0, 0, 0, 0, time.Local),
	}
	if trx.lastFilter != want || trx.lastPage != 3 {
		t.Errorf("filter = %+v page %d, mau %+v page 3", trx.lastFilter, trx.lastPage, want)
	}

	t.Run("tanpa filter", func(t *testing.T) {
		do(h, http.MethodGet, "/transaksi?page=abc", nil, withSession, withHTMX)
		if trx.lastFilter != (service.FilterTransaksi{}) || trx.lastPage != 0 {
			t.Errorf("filter = %+v page %d, mau kosong page 0 (service anggap 1)", trx.lastFilter, trx.lastPage)
		}
	})
}

func TestRiwayatFragmentVsFullPage(t *testing.T) {
	h, _ := newTransaksiRouter(t)
	q := "/transaksi?rekening_id=2&jenis=pemasukan&dari=2026-11-01"

	t.Run("htmx: fragment riwayat saja", func(t *testing.T) {
		body := do(h, http.MethodGet, q, nil, withSession, withHTMX).Body.String()
		if !isFragment(body) || !strings.Contains(body, `<tbody id="transaksi-list">`) || strings.Contains(body, "<summary>Filter</summary>") {
			t.Errorf("bukan fragment riwayat:\n%s", body)
		}
	})

	for name, opts := range map[string][]reqOpt{
		"navigasi biasa":       {withSession},
		"restore history htmx": {withSession, withHTMX, func(r *http.Request) { r.Header.Set("HX-History-Restore-Request", "true") }},
	} {
		t.Run(name+": full page dengan isian filter", func(t *testing.T) {
			body := do(h, http.MethodGet, q, nil, opts...).Body.String()
			for _, want := range []string{"<html", `<option value="2" selected>BNI</option>`,
				`name="jenis" value="pemasukan" checked`, `name="dari" value="2026-11-01"`, `name="sampai" value=""`} {
				if !strings.Contains(body, want) {
					t.Errorf("tidak ada %q", want)
				}
			}
			if !panelFilterTerbuka.MatchString(body) {
				t.Error("panel filter tertutup padahal ada filter")
			}
		})
	}

	t.Run("tanpa filter: panel filter tertutup", func(t *testing.T) {
		body := do(h, http.MethodGet, "/transaksi", nil, withSession).Body.String()
		if panelFilterTerbuka.MatchString(body) {
			t.Errorf("panel filter terbuka padahal tanpa filter")
		}
	})
}

func halaman(page, totalPage int, total int64, n int) *service.HalamanTransaksi {
	h := &service.HalamanTransaksi{Page: page, TotalPage: totalPage, Total: total}
	for i := range n {
		h.Items = append(h.Items, service.TransaksiItem{ID: int64(i + 1), Jenis: repository.TransaksiJenisPemasukan, Jumlah: 1, Tanggal: tanggalContoh, NamaBank: "BCA"})
	}
	return h
}

func TestRiwayatPaginasi(t *testing.T) {
	filter := "rekening_id=2&jenis=pemasukan&kategori_id=5&dari=2026-11-01"
	tests := []struct {
		name       string
		hal        *service.HalamanTransaksi
		info       string
		prev, next string // "" = tidak ada link
	}{
		{"halaman tengah", halaman(2, 3, 45, 20), "Menampilkan 21–40 dari 45 transaksi",
			`/transaksi?dari=2026-11-01&amp;jenis=pemasukan&amp;kategori_id=5&amp;page=1&amp;rekening_id=2`,
			`/transaksi?dari=2026-11-01&amp;jenis=pemasukan&amp;kategori_id=5&amp;page=3&amp;rekening_id=2`},
		{"halaman pertama", halaman(1, 3, 45, 20), "Menampilkan 1–20 dari 45 transaksi", "",
			`/transaksi?dari=2026-11-01&amp;jenis=pemasukan&amp;kategori_id=5&amp;page=2&amp;rekening_id=2`},
		{"halaman terakhir", halaman(3, 3, 45, 5), "Menampilkan 41–45 dari 45 transaksi",
			`/transaksi?dari=2026-11-01&amp;jenis=pemasukan&amp;kategori_id=5&amp;page=2&amp;rekening_id=2`, ""},
		{"lewat halaman terakhir", halaman(9, 3, 45, 0), "Tidak ada transaksi di halaman ini.",
			`/transaksi?dari=2026-11-01&amp;jenis=pemasukan&amp;kategori_id=5&amp;page=3&amp;rekening_id=2`, ""},
		{"hasil filter kosong", halaman(1, 0, 0, 0), "Tidak ada transaksi.", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, trx := newTransaksiRouter(t)
			trx.riwayat = tt.hal
			body := do(h, http.MethodGet, "/transaksi?"+filter, nil, withSession, withHTMX).Body.String()
			if !strings.Contains(body, tt.info) {
				t.Errorf("tidak ada %q\n%s", tt.info, body)
			}
			cek := func(label, url string) {
				ada := strings.Contains(body, label)
				if url == "" && ada {
					t.Errorf("ada link %q padahal tidak seharusnya", label)
				}
				if url != "" && !strings.Contains(body, `href="`+url+`" hx-get="`+url+`" hx-target="#riwayat" hx-push-url="true">`+label) {
					t.Errorf("link %q ke %s tidak ada\n%s", label, url, body)
				}
			}
			cek("‹ Sebelumnya", tt.prev)
			cek("Berikutnya ›", tt.next)
		})
	}

	t.Run("satu halaman: tanpa navigasi", func(t *testing.T) {
		h, trx := newTransaksiRouter(t)
		trx.riwayat = halaman(1, 1, 3, 3)
		if body := do(h, http.MethodGet, "/transaksi", nil, withSession, withHTMX).Body.String(); strings.Contains(body, `aria-label="Halaman"`) {
			t.Error("navigasi halaman muncul padahal cuma 1 halaman")
		}
	})
}

func TestRiwayatFilterTidakValid(t *testing.T) {
	tests := []struct {
		name, q, want string
		svcErr        error
	}{
		{"tanggal awal salah", "dari=01-11-2026", "Tanggal awal tidak valid.", nil},
		{"tanggal akhir salah", "sampai=kemarin", "Tanggal akhir tidak valid.", nil},
		{"dari setelah sampai", "dari=2026-11-10&sampai=2026-11-01", "Tanggal awal tidak boleh setelah tanggal akhir.",
			service.ValidationError{Pesan: "Tanggal awal tidak boleh setelah tanggal akhir."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, trx := newTransaksiRouter(t)
			trx.riwayatErr = tt.svcErr
			rec := do(h, http.MethodGet, "/transaksi?"+tt.q, nil, withSession, withHTMX)
			if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), tt.want) {
				t.Errorf("got %d\n%s", rec.Code, rec.Body.String())
			}
			full := do(h, http.MethodGet, "/transaksi?"+tt.q, nil, withSession)
			if full.Code != http.StatusUnprocessableEntity || isFragment(full.Body.String()) || !strings.Contains(full.Body.String(), tt.want) {
				t.Errorf("full page: got %d", full.Code)
			}
		})
	}
}

func TestRiwayatDropdownKategori(t *testing.T) {
	h, _ := newTransaksiRouter(t)
	body := do(h, http.MethodGet, "/transaksi?kategori_id=2", nil, withSession).Body.String()
	for _, want := range []string{
		`<option value="">Semua kategori</option>`,
		`<optgroup label="Pemasukan"><option value="1" >Gaji</option></optgroup>`,
		`<optgroup label="Pengeluaran"><option value="2" selected>Makan</option></optgroup>`,
		`<details class="card p-4" open>`, // filter aktif -> panel filter terbuka
	} {
		if !strings.Contains(body, want) {
			t.Errorf("tidak ada %q", want)
		}
	}
}

// F27: q dari URL di-trim, digabung filter F7, ikut di link paginasi, dan tidak membuka panel filter.
func TestRiwayatCariCatatan(t *testing.T) {
	h, trx := newTransaksiRouter(t)
	trx.riwayat = halaman(2, 3, 45, 20)
	body := do(h, http.MethodGet, "/transaksi?q=+50%25+bensin_+&jenis=pengeluaran&rekening_id=2&page=2", nil, withSession, withHTMX).Body.String()
	want := service.FilterTransaksi{RekeningID: 2, Jenis: repository.TransaksiJenisPengeluaran, Q: "50% bensin_"}
	if trx.lastFilter != want || trx.lastPage != 2 {
		t.Errorf("filter = %+v page %d, mau %+v", trx.lastFilter, trx.lastPage, want)
	}
	for _, link := range []string{
		`/transaksi?jenis=pengeluaran&amp;page=1&amp;q=50%25&#43;bensin_&amp;rekening_id=2`,
		`/transaksi?jenis=pengeluaran&amp;page=3&amp;q=50%25&#43;bensin_&amp;rekening_id=2`,
	} {
		if !strings.Contains(body, link) {
			t.Errorf("link paginasi tanpa q: tidak ada %s\n%s", link, body)
		}
	}

	t.Run("full page: kotak cari terisi, panel filter tertutup", func(t *testing.T) {
		h, _ := newTransaksiRouter(t)
		body := do(h, http.MethodGet, "/transaksi?q=bensin", nil, withSession).Body.String()
		if !strings.Contains(body, `name="q" value="bensin" maxlength="100"`) || panelFilterTerbuka.MatchString(body) ||
			!strings.Contains(body, `hx-trigger="input changed delay:300ms, search"`) || !strings.Contains(body, `hx-include="closest form"`) {
			t.Errorf("kotak cari salah:\n%s", body)
		}
	})

	t.Run("kosong/spasi = tanpa filter cari", func(t *testing.T) {
		h, trx := newTransaksiRouter(t)
		do(h, http.MethodGet, "/transaksi?q=+++", nil, withSession, withHTMX)
		if trx.lastFilter != (service.FilterTransaksi{}) {
			t.Errorf("filter = %+v", trx.lastFilter)
		}
	})

	t.Run("tidak ada hasil", func(t *testing.T) {
		h, trx := newTransaksiRouter(t)
		trx.riwayat = halaman(1, 0, 0, 0)
		body := do(h, http.MethodGet, "/transaksi?q=parkir", nil, withSession, withHTMX).Body.String()
		if !strings.Contains(body, "Tidak ada transaksi dengan catatan “parkir”") {
			t.Errorf("empty state:\n%s", body)
		}
	})

	t.Run("lebih dari 100 karakter ditolak", func(t *testing.T) {
		h, trx := newTransaksiRouter(t)
		trx.riwayatErr = service.ValidationError{Pesan: "Kata cari maksimal 100 karakter."}
		rec := do(h, http.MethodGet, "/transaksi?q="+strings.Repeat("a", 101), nil, withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Kata cari maksimal 100 karakter.") {
			t.Errorf("got %d\n%s", rec.Code, rec.Body.String())
		}
	})
}
