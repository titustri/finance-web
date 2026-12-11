package handler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"keuangan/internal/repository"
	"keuangan/internal/service"
	"keuangan/web"
)

// fakeKategori meniru service: nama wajib, unik per jenis (case-insensitive), error hapus bisa dipaksa.
type fakeKategori struct {
	data      map[int64]repository.Kategori
	nextID    int64
	deleteErr error
	dipakai   map[int64]bool // kategori yang dianggap sudah dipakai transaksi
}

func newFakeKategori() *fakeKategori {
	return &fakeKategori{data: map[int64]repository.Kategori{}, nextID: 1}
}

func (f *fakeKategori) ListByJenis(_ context.Context, jenis repository.KategoriJenis) ([]repository.Kategori, error) {
	var list []repository.Kategori
	for _, k := range f.data {
		if k.Jenis == jenis {
			list = append(list, k)
		}
	}
	// Sama dengan query asli (ORDER BY nama).
	slices.SortFunc(list, func(a, b repository.Kategori) int { return strings.Compare(a.Nama, b.Nama) })
	return list, nil
}

func (f *fakeKategori) Get(_ context.Context, id int64) (repository.Kategori, error) {
	k, ok := f.data[id]
	if !ok {
		return k, service.ErrKategoriTidakAda
	}
	return k, nil
}

func (f *fakeKategori) cek(id int64, nama string, jenis repository.KategoriJenis) error {
	if strings.TrimSpace(nama) == "" {
		return service.ValidationError{Pesan: "Nama kategori wajib diisi."}
	}
	for _, k := range f.data {
		if k.ID != id && k.Jenis == jenis && strings.EqualFold(k.Nama, nama) {
			return service.ValidationError{Pesan: fmt.Sprintf("Kategori %s %q sudah ada.", jenis, nama)}
		}
	}
	return nil
}

func (f *fakeKategori) Create(_ context.Context, nama string, jenis repository.KategoriJenis) (repository.Kategori, error) {
	if jenis != repository.KategoriJenisPemasukan && jenis != repository.KategoriJenisPengeluaran {
		return repository.Kategori{}, service.ValidationError{Pesan: "Jenis kategori harus pemasukan atau pengeluaran."}
	}
	if err := f.cek(0, nama, jenis); err != nil {
		return repository.Kategori{}, err
	}
	k := repository.Kategori{ID: f.nextID, Nama: nama, Jenis: jenis}
	f.data[k.ID] = k
	f.nextID++
	return k, nil
}

func (f *fakeKategori) Update(ctx context.Context, id int64, nama string, jenis repository.KategoriJenis) (repository.Kategori, error) {
	k, err := f.Get(ctx, id)
	if err != nil {
		return k, err
	}
	if k.Jenis != jenis && f.dipakai[id] {
		return repository.Kategori{}, service.ValidationError{Pesan: "Jenis kategori tidak bisa diganti karena sudah dipakai transaksi."}
	}
	if err := f.cek(id, nama, jenis); err != nil {
		return repository.Kategori{}, err
	}
	k.Nama, k.Jenis = nama, jenis
	f.data[id] = k
	return k, nil
}

func (f *fakeKategori) Delete(ctx context.Context, id int64) error {
	if _, err := f.Get(ctx, id); err != nil {
		return err
	}
	if f.deleteErr != nil {
		return f.deleteErr
	}
	delete(f.data, id)
	return nil
}

func newKategoriRouter(t *testing.T) (http.Handler, *fakeKategori) {
	t.Helper()
	render, err := web.NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	kat := newFakeKategori()
	kat.data[1] = repository.Kategori{ID: 1, Nama: "Gaji", Jenis: repository.KategoriJenisPemasukan}
	kat.data[2] = repository.Kategori{ID: 2, Nama: "Makan", Jenis: repository.KategoriJenisPengeluaran}
	kat.nextID = 3
	return NewRouter(Deps{DB: fakePinger{}, Auth: &fakeAuth{}, Rekening: newFakeRekening(), Kategori: kat, Render: render, RateLimit: tanpaLimit(render)}), kat
}

func TestListKategoriDikelompokkanPerJenis(t *testing.T) {
	h, _ := newKategoriRouter(t)
	rec := do(h, http.MethodGet, "/kategori", nil, withSession)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || isFragment(body) {
		t.Fatalf("got %d", rec.Code)
	}
	masuk := strings.Index(body, `id="kategori-list-pemasukan"`)
	keluar := strings.Index(body, `id="kategori-list-pengeluaran"`)
	gaji := strings.Index(body, "Gaji")
	makan := strings.Index(body, "Makan")
	if masuk < 0 || keluar < 0 || masuk >= gaji || gaji >= keluar || keluar >= makan {
		t.Errorf("kategori tidak di bagian jenisnya:\n%s", body)
	}
}

func TestFormKategori(t *testing.T) {
	h, _ := newKategoriRouter(t)

	rec := do(h, http.MethodGet, "/kategori/new?jenis=pengeluaran", nil, withSession, withHTMX)
	if body := rec.Body.String(); rec.Code != http.StatusOK || !isFragment(body) || !strings.Contains(body, `value="pengeluaran" checked`) {
		t.Errorf("new: got %d\n%s", rec.Code, body)
	}

	rec = do(h, http.MethodGet, "/kategori/1/edit", nil, withSession, withHTMX)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, `hx-put="/kategori/1"`) || !strings.Contains(body, `value="Gaji"`) || !strings.Contains(body, `value="pemasukan" checked`) {
		t.Errorf("edit: got %d\n%s", rec.Code, body)
	}

	if rec := do(h, http.MethodGet, "/kategori/new", nil, withSession); rec.Code != http.StatusOK || isFragment(rec.Body.String()) {
		t.Errorf("new full page: got %d", rec.Code)
	}
	if rec := do(h, http.MethodGet, "/kategori/99/edit", nil, withSession, withHTMX); rec.Code != http.StatusNotFound {
		t.Errorf("edit tidak ada: got %d, mau 404", rec.Code)
	}
}

func TestCreateKategoriHandler(t *testing.T) {
	t.Run("htmx sukses masuk ke tabel jenisnya", func(t *testing.T) {
		h, kat := newKategoriRouter(t)
		rec := do(h, http.MethodPost, "/kategori", url.Values{"nama": {"Bonus"}, "jenis": {"pemasukan"}}, withSession, withHTMX)
		body := rec.Body.String()
		if rec.Code != http.StatusOK || !strings.Contains(body, `<tr id="kategori-3">`) ||
			rec.Header().Get("HX-Retarget") != "#kategori-list-pemasukan" || rec.Header().Get("HX-Reswap") != "beforeend" {
			t.Errorf("got %d retarget=%q\n%s", rec.Code, rec.Header().Get("HX-Retarget"), body)
		}
		wantSuksesModal(t, rec, "Kategori disimpan.")
		if kat.data[3].Nama != "Bonus" {
			t.Error("tidak tersimpan")
		}
	})

	t.Run("form biasa redirect", func(t *testing.T) {
		h, _ := newKategoriRouter(t)
		rec := do(h, http.MethodPost, "/kategori", url.Values{"nama": {"Listrik"}, "jenis": {"pengeluaran"}}, withSession)
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/kategori" {
			t.Errorf("got %d Location=%q", rec.Code, rec.Header().Get("Location"))
		}
	})

	invalid := []struct {
		name, nama, jenis, want string
	}{
		{"nama kosong", " ", "pemasukan", "Nama kategori wajib diisi."},
		{"duplikat jenis sama", "gaji", "pemasukan", `Kategori pemasukan &#34;gaji&#34; sudah ada.`},
		{"jenis transfer", "Admin bank", "transfer", "Jenis kategori harus pemasukan atau pengeluaran."},
	}
	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			h, kat := newKategoriRouter(t)
			rec := do(h, http.MethodPost, "/kategori", url.Values{"nama": {tt.nama}, "jenis": {tt.jenis}}, withSession, withHTMX)
			if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#pesan-form" || !strings.Contains(rec.Body.String(), tt.want) {
				t.Errorf("got %d retarget=%q\n%s", rec.Code, rec.Header().Get("HX-Retarget"), rec.Body.String())
			}
			if len(kat.data) != 2 {
				t.Error("tersimpan padahal invalid")
			}
		})
	}

	t.Run("nama sama beda jenis boleh", func(t *testing.T) {
		h, _ := newKategoriRouter(t)
		rec := do(h, http.MethodPost, "/kategori", url.Values{"nama": {"Gaji"}, "jenis": {"pengeluaran"}}, withSession, withHTMX)
		if rec.Code != http.StatusOK || rec.Header().Get("HX-Retarget") != "#kategori-list-pengeluaran" {
			t.Errorf("got %d\n%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("form biasa error full page", func(t *testing.T) {
		h, _ := newKategoriRouter(t)
		rec := do(h, http.MethodPost, "/kategori", url.Values{"nama": {"Gaji"}, "jenis": {"pemasukan"}}, withSession)
		body := rec.Body.String()
		if rec.Code != http.StatusUnprocessableEntity || isFragment(body) || !strings.Contains(body, "sudah ada") {
			t.Errorf("got %d\n%s", rec.Code, body)
		}
	})
}

func TestCreateKategoriCepat(t *testing.T) {
	// Isian form induk ikut terkirim (htmx menyertakan form terdekat); handler harus mengabaikannya.
	isianForm := url.Values{"jumlah": {"150000"}, "tanggal": {"2026-11-28"}, "rekening_id": {"7"}, "catatan": {"makan siang"}, "kategori_id": {"baru"}}
	kirim := func(h http.Handler, nama, jenis string) *httptest.ResponseRecorder {
		form := url.Values{"kategori_nama": {nama}, "kategori_jenis": {jenis}}
		for k, v := range isianForm {
			form[k] = v
		}
		return do(h, http.MethodPost, "/kategori/cepat", form, withSession, withHTMX)
	}
	// Respons hanya wrapper dropdown (target outerHTML), jadi field lain di form tidak ikut diganti.
	cekHanyaDropdown := func(t *testing.T, rec *httptest.ResponseRecorder) {
		t.Helper()
		body := strings.TrimSpace(rec.Body.String())
		if !strings.HasPrefix(body, `<div class="kategori-select">`) || strings.Contains(body, "<form") || strings.Contains(body, `name="jumlah"`) {
			t.Errorf("respons bukan fragment dropdown saja:\n%s", body)
		}
		if rec.Header().Get("HX-Retarget") != "" || rec.Header().Get("HX-Trigger") != "" {
			t.Errorf("tidak boleh retarget/trigger (modal tetap terbuka, tanpa toast): %v", rec.Header())
		}
	}

	t.Run("sukses: tersimpan sesuai jenis form, terpilih, input tertutup", func(t *testing.T) {
		for _, tt := range []struct {
			jenis      string
			ada, bukan string
		}{
			{"pemasukan", "Gaji", "Makan"},
			{"pengeluaran", "Makan", "Gaji"},
		} {
			t.Run(tt.jenis, func(t *testing.T) {
				h, kat := newKategoriRouter(t)
				rec := kirim(h, "Bonus", tt.jenis)
				body := rec.Body.String()
				if rec.Code != http.StatusOK {
					t.Fatalf("got %d\n%s", rec.Code, body)
				}
				cekHanyaDropdown(t, rec)
				if k := kat.data[3]; k.Nama != "Bonus" || string(k.Jenis) != tt.jenis {
					t.Errorf("tersimpan %+v", k)
				}
				for _, want := range []string{`<option value="3" selected>Bonus</option>`, ">" + tt.ada + "<", `<option value="baru" >`, `name="kategori_nama" value=""`} {
					if !strings.Contains(body, want) {
						t.Errorf("tidak ada %q\n%s", want, body)
					}
				}
				if strings.Contains(body, ">"+tt.bukan+"<") || strings.Contains(body, "aria-invalid") {
					t.Errorf("kategori jenis lain / error ikut tampil:\n%s", body)
				}
				if page := do(h, http.MethodGet, "/kategori", nil, withSession).Body.String(); !strings.Contains(page, "Bonus") {
					t.Error("kategori baru tidak muncul di menu Kategori")
				}
			})
		}
	})

	invalid := []struct {
		name, nama, jenis, want string
	}{
		{"duplikat", "makan", "pengeluaran", `Kategori pengeluaran &#34;makan&#34; sudah ada.`},
		{"nama kosong", " ", "pengeluaran", "Nama kategori wajib diisi."},
		{"jenis transfer", "Admin", "transfer", "Jenis kategori harus pemasukan atau pengeluaran."},
	}
	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			h, kat := newKategoriRouter(t)
			rec := kirim(h, tt.nama, tt.jenis)
			body := rec.Body.String()
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("got %d\n%s", rec.Code, body)
			}
			cekHanyaDropdown(t, rec)
			for _, want := range []string{tt.want, `<option value="baru" selected>`, `aria-invalid="true"`, `name="kategori_nama" value="` + tt.nama + `"`} {
				if !strings.Contains(body, want) {
					t.Errorf("tidak ada %q\n%s", want, body)
				}
			}
			if len(kat.data) != 2 {
				t.Error("tersimpan padahal invalid")
			}
		})
	}

	t.Run("bukan htmx redirect ke menu Kategori", func(t *testing.T) {
		h, kat := newKategoriRouter(t)
		rec := do(h, http.MethodPost, "/kategori/cepat", url.Values{"kategori_nama": {"Bonus"}, "kategori_jenis": {"pemasukan"}}, withSession)
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/kategori" || len(kat.data) != 2 {
			t.Errorf("got %d Location=%q", rec.Code, rec.Header().Get("Location"))
		}
	})
}

func TestUpdateKategoriHandler(t *testing.T) {
	keluar := func(nama string) url.Values { return url.Values{"nama": {nama}, "jenis": {"pengeluaran"}} }

	t.Run("ganti nama: baris di-swap di tempat", func(t *testing.T) {
		h, kat := newKategoriRouter(t)
		rec := do(h, http.MethodPut, "/kategori/2", keluar("Makan & Minum"), withSession, withHTMX)
		if body := rec.Body.String(); rec.Code != http.StatusOK || !strings.Contains(body, `<tr id="kategori-2">`) ||
			!strings.Contains(body, "Makan &amp; Minum") || rec.Header().Get("HX-Refresh") != "" {
			t.Errorf("got %d refresh=%q\n%s", rec.Code, rec.Header().Get("HX-Refresh"), body)
		}
		if kat.data[2].Nama != "Makan & Minum" || kat.data[2].Jenis != repository.KategoriJenisPengeluaran {
			t.Errorf("update salah: %+v", kat.data[2])
		}
	})

	t.Run("ganti jenis: halaman dimuat ulang", func(t *testing.T) {
		h, kat := newKategoriRouter(t)
		rec := do(h, http.MethodPut, "/kategori/2", url.Values{"nama": {"Makan"}, "jenis": {"pemasukan"}}, withSession, withHTMX)
		if rec.Code != http.StatusOK || rec.Header().Get("HX-Refresh") != "true" {
			t.Errorf("got %d refresh=%q", rec.Code, rec.Header().Get("HX-Refresh"))
		}
		if kat.data[2].Jenis != repository.KategoriJenisPemasukan {
			t.Errorf("jenis tidak berubah: %+v", kat.data[2])
		}
	})

	t.Run("ganti jenis kategori yang dipakai: ditolak", func(t *testing.T) {
		h, kat := newKategoriRouter(t)
		kat.dipakai = map[int64]bool{2: true}
		rec := do(h, http.MethodPut, "/kategori/2", url.Values{"nama": {"Makan"}, "jenis": {"pemasukan"}}, withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#pesan-form" ||
			!strings.Contains(rec.Body.String(), "Jenis kategori tidak bisa diganti karena sudah dipakai transaksi.") {
			t.Errorf("got %d\n%s", rec.Code, rec.Body.String())
		}
		if kat.data[2].Jenis != repository.KategoriJenisPengeluaran {
			t.Error("jenis berubah padahal ditolak")
		}
	})

	t.Run("invalid", func(t *testing.T) {
		h, _ := newKategoriRouter(t)
		if rec := do(h, http.MethodPut, "/kategori/2", keluar(""), withSession, withHTMX); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("nama kosong: got %d, mau 422", rec.Code)
		}
		if rec := do(h, http.MethodPut, "/kategori/99", keluar("X"), withSession, withHTMX); rec.Code != http.StatusNotFound {
			t.Errorf("tidak ada: got %d, mau 404", rec.Code)
		}
	})

	t.Run("form edit punya pilihan jenis", func(t *testing.T) {
		h, _ := newKategoriRouter(t)
		body := do(h, http.MethodGet, "/kategori/2/edit", nil, withSession, withHTMX).Body.String()
		if !strings.Contains(body, `type="radio" name="jenis" value="pemasukan"`) || !strings.Contains(body, `value="pengeluaran" checked`) {
			t.Errorf("form edit tanpa pilihan jenis:\n%s", body)
		}
	})
}

func TestDeleteKategoriHandler(t *testing.T) {
	t.Run("sukses", func(t *testing.T) {
		h, kat := newKategoriRouter(t)
		rec := do(h, http.MethodDelete, "/kategori/1", nil, withSession, withHTMX)
		if rec.Code != http.StatusOK || rec.Body.Len() != 0 {
			t.Errorf("got %d %q", rec.Code, rec.Body.String())
		}
		wantSuksesModal(t, rec, "Kategori dihapus.")
		if _, ok := kat.data[1]; ok {
			t.Error("tidak terhapus")
		}
	})

	t.Run("dipakai transaksi", func(t *testing.T) {
		h, kat := newKategoriRouter(t)
		kat.deleteErr = service.ErrKategoriDipakai
		rec := do(h, http.MethodDelete, "/kategori/1", nil, withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#pesan-konfirmasi" ||
			!strings.Contains(rec.Body.String(), "Kategori masih dipakai transaksi, tidak bisa dihapus.") {
			t.Errorf("got %d\n%s", rec.Code, rec.Body.String())
		}
		if _, ok := kat.data[1]; !ok {
			t.Error("ikut terhapus")
		}
	})

	t.Run("tidak ada", func(t *testing.T) {
		h, _ := newKategoriRouter(t)
		if rec := do(h, http.MethodDelete, "/kategori/99", nil, withSession, withHTMX); rec.Code != http.StatusNotFound {
			t.Errorf("got %d, mau 404", rec.Code)
		}
	})
}
