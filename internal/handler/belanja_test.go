package handler

import (
	"context"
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

// fakeBelanja meniru service: nama wajib, plan arsip read-only, ringkasan dihitung dari barang.
type fakeBelanja struct {
	plans   map[int64]service.PlanBelanja
	items   map[int64]service.BarangBelanja
	nextID  int64
	dihapus []int64
}

var errPlanArsip = service.ValidationError{Pesan: "Plan diarsip, kembalikan dulu untuk mengubah."}

func newFakeBelanja() *fakeBelanja {
	return &fakeBelanja{
		plans: map[int64]service.PlanBelanja{
			1: {ID: 1, Nama: "Rumah baru", Ringkasan: service.RingkasanBelanja{Budget: 1_000_000}},
			2: {ID: 2, Nama: "Lebaran 2025", Diarsip: true, Ringkasan: service.RingkasanBelanja{Budget: 500_000}},
		},
		items: map[int64]service.BarangBelanja{
			10: barangFake(10, 1, "Kasur", 900_000, 1, repository.BelanjaItemPrioritasWajib, "https://www.tokopedia.com/kasur"),
			11: barangFake(11, 1, "Lampu", 50_000, 4, repository.BelanjaItemPrioritasOpsional, ""),
			20: barangFake(20, 2, "Baju", 300_000, 1, repository.BelanjaItemPrioritasWajib, ""),
		},
		nextID: 30,
	}
}

func barangFake(id, planID int64, nama string, harga int64, jumlah int32, p repository.BelanjaItemPrioritas, link string) service.BarangBelanja {
	return service.BarangBelanja{GetBelanjaItemRow: repository.GetBelanjaItemRow{
		ID: id, PlanID: planID, Nama: nama, Harga: harga, Jumlah: jumlah, Subtotal: harga * int64(jumlah),
		Url: sql.NullString{String: link, Valid: link != ""}, Prioritas: p,
	}}
}

func (f *fakeBelanja) ringkasan(p service.PlanBelanja) service.PlanBelanja {
	s := service.RingkasanBelanja{Budget: p.Ringkasan.Budget}
	for _, b := range f.items {
		if b.PlanID != p.ID {
			continue
		}
		s.Total += b.Subtotal
		s.JumlahBarang++
		if b.Prioritas == repository.BelanjaItemPrioritasWajib {
			s.TotalWajib += b.Subtotal
		}
		if b.Dibeli {
			s.TotalDibeli += b.Subtotal
			s.JumlahDibeli++
		}
	}
	s.TotalOpsional, s.TotalBelum, s.Sisa = s.Total-s.TotalWajib, s.Total-s.TotalDibeli, s.Budget-s.Total
	if s.Sisa < 0 {
		s.Over, s.Lebih = true, -s.Sisa
	}
	p.Ringkasan = s
	return p
}

func (f *fakeBelanja) List(_ context.Context, arsip bool) ([]service.PlanBelanja, error) {
	var list []service.PlanBelanja
	for _, p := range f.plans {
		if p.Diarsip == arsip {
			list = append(list, f.ringkasan(p))
		}
	}
	return list, nil
}

func (f *fakeBelanja) Get(_ context.Context, id int64) (service.PlanBelanja, error) {
	p, ok := f.plans[id]
	if !ok {
		return p, service.ErrPlanBelanjaTidakAda
	}
	return f.ringkasan(p), nil
}

func (f *fakeBelanja) simpanPlan(id int64, in service.PlanBelanjaInput) (service.PlanBelanja, error) {
	if strings.TrimSpace(in.Nama) == "" {
		return service.PlanBelanja{}, service.ValidationError{Pesan: "Nama plan wajib diisi."}
	}
	p := f.plans[id]
	p.ID, p.Nama, p.Ringkasan.Budget = id, in.Nama, in.Budget
	f.plans[id] = p
	return f.ringkasan(p), nil
}

func (f *fakeBelanja) Create(_ context.Context, in service.PlanBelanjaInput) (service.PlanBelanja, error) {
	f.nextID++
	return f.simpanPlan(f.nextID, in)
}

func (f *fakeBelanja) Update(_ context.Context, id int64, in service.PlanBelanjaInput) (service.PlanBelanja, error) {
	p, ok := f.plans[id]
	switch {
	case !ok:
		return p, service.ErrPlanBelanjaTidakAda
	case p.Diarsip:
		return p, errPlanArsip
	}
	return f.simpanPlan(id, in)
}

func (f *fakeBelanja) SetArsip(_ context.Context, id int64, arsip bool) error {
	p, ok := f.plans[id]
	if !ok {
		return service.ErrPlanBelanjaTidakAda
	}
	p.Diarsip = arsip
	f.plans[id] = p
	return nil
}

func (f *fakeBelanja) Delete(_ context.Context, id int64) error {
	if _, ok := f.plans[id]; !ok {
		return service.ErrPlanBelanjaTidakAda
	}
	delete(f.plans, id)
	f.dihapus = append(f.dihapus, id)
	return nil
}

func (f *fakeBelanja) Items(_ context.Context, planID int64) ([]service.BarangBelanja, error) {
	var list []service.BarangBelanja
	for _, b := range f.items {
		if b.PlanID == planID {
			list = append(list, b)
		}
	}
	slices.SortFunc(list, func(a, b service.BarangBelanja) int { return int(a.ID - b.ID) })
	return list, nil
}

func (f *fakeBelanja) GetItem(_ context.Context, id int64) (service.BarangBelanja, error) {
	b, ok := f.items[id]
	if !ok {
		return b, service.ErrBarangBelanjaTidakAda
	}
	return b, nil
}

func (f *fakeBelanja) ubah(planID int64) error {
	p, ok := f.plans[planID]
	switch {
	case !ok:
		return service.ErrPlanBelanjaTidakAda
	case p.Diarsip:
		return errPlanArsip
	}
	return nil
}

func (f *fakeBelanja) simpanBarang(id, planID int64, in service.BarangBelanjaInput) (service.BarangBelanja, error) {
	if err := f.ubah(planID); err != nil {
		return service.BarangBelanja{}, err
	}
	if strings.TrimSpace(in.Nama) == "" {
		return service.BarangBelanja{}, service.ValidationError{Pesan: "Nama barang wajib diisi."}
	}
	b := barangFake(id, planID, in.Nama, in.Harga, int32(in.Jumlah), in.Prioritas, in.URL)
	b.Dibeli = f.items[id].Dibeli
	f.items[id] = b
	return b, nil
}

func (f *fakeBelanja) CreateItem(_ context.Context, planID int64, in service.BarangBelanjaInput) (service.BarangBelanja, error) {
	f.nextID++
	return f.simpanBarang(f.nextID, planID, in)
}

func (f *fakeBelanja) UpdateItem(_ context.Context, id int64, in service.BarangBelanjaInput) (service.BarangBelanja, error) {
	b, ok := f.items[id]
	if !ok {
		return b, service.ErrBarangBelanjaTidakAda
	}
	return f.simpanBarang(id, b.PlanID, in)
}

func (f *fakeBelanja) SetDibeli(_ context.Context, id int64, dibeli bool) (service.BarangBelanja, error) {
	b, ok := f.items[id]
	if !ok {
		return b, service.ErrBarangBelanjaTidakAda
	}
	if err := f.ubah(b.PlanID); err != nil {
		return b, err
	}
	b.Dibeli = dibeli
	f.items[id] = b
	return b, nil
}

func (f *fakeBelanja) DeleteItem(_ context.Context, id int64) error {
	b, ok := f.items[id]
	if !ok {
		return service.ErrBarangBelanjaTidakAda
	}
	if err := f.ubah(b.PlanID); err != nil {
		return err
	}
	delete(f.items, id)
	return nil
}

func newBelanjaRouter(t *testing.T) (http.Handler, *fakeBelanja) {
	t.Helper()
	render, err := web.NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	blj := newFakeBelanja()
	return NewRouter(Deps{DB: fakePinger{}, Auth: &fakeAuth{}, Rekening: newFakeRekening(), Belanja: blj, Render: render, RateLimit: tanpaLimit(render)}), blj
}

func barangValues(nama, harga, jumlah, prioritas, link string) url.Values {
	return url.Values{"nama": {nama}, "harga": {harga}, "jumlah": {jumlah}, "prioritas": {prioritas}, "url": {link}, "catatan": {""}}
}

func TestListBelanja(t *testing.T) {
	h, _ := newBelanjaRouter(t)

	rec := do(h, http.MethodGet, "/belanja", nil, withSession)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || isFragment(body) || !strings.Contains(body, `href="/belanja/1"`) || strings.Contains(body, `href="/belanja/2"`) ||
		!strings.Contains(body, `<a href="/belanja" class="chip-filter" aria-current="page">Belanja</a>`) {
		t.Errorf("aktif: got %d\n%s", rec.Code, body)
	}
	// Budget 1.000.000, barang 900.000 + 4 × 50.000 = 1.100.000 -> lebih 100.000.
	if !strings.Contains(body, "Lebih Rp 100.000") || !strings.Contains(body, "0/2 dibeli") {
		t.Errorf("ringkasan kartu salah:\n%s", body)
	}

	rec = do(h, http.MethodGet, "/belanja?arsip=1", nil, withSession)
	if body := rec.Body.String(); !strings.Contains(body, `href="/belanja/2"`) || strings.Contains(body, `href="/belanja/1"`) {
		t.Errorf("arsip:\n%s", body)
	}
}

func TestPlanBelanjaHandler(t *testing.T) {
	t.Run("tambah htmx buka halaman detail", func(t *testing.T) {
		h, blj := newBelanjaRouter(t)
		rec := do(h, http.MethodPost, "/belanja", url.Values{"nama": {"Kos"}, "budget": {"2000000"}}, withSession, withHTMX)
		if rec.Header().Get("HX-Redirect") != "/belanja/31" || blj.plans[31].Ringkasan.Budget != 2_000_000 {
			t.Errorf("got %d HX-Redirect=%q", rec.Code, rec.Header().Get("HX-Redirect"))
		}
	})

	t.Run("tambah tidak valid", func(t *testing.T) {
		h, _ := newBelanjaRouter(t)
		rec := do(h, http.MethodPost, "/belanja", url.Values{"nama": {" "}, "budget": {"0"}}, withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#pesan-form" || !strings.Contains(rec.Body.String(), "Nama plan wajib diisi.") {
			t.Errorf("htmx: got %d\n%s", rec.Code, rec.Body.String())
		}
		rec = do(h, http.MethodPost, "/belanja", url.Values{"nama": {"Kos"}, "budget": {"abc"}}, withSession)
		body := rec.Body.String()
		if rec.Code != http.StatusUnprocessableEntity || isFragment(body) || !strings.Contains(body, `<dialog class="modal" open>`) || !strings.Contains(body, `value="Kos"`) {
			t.Errorf("form biasa: got %d\n%s", rec.Code, body)
		}
	})

	t.Run("edit htmx update nama & ringkasan", func(t *testing.T) {
		h, _ := newBelanjaRouter(t)
		rec := do(h, http.MethodGet, "/belanja/1/edit", nil, withSession, withHTMX)
		if body := rec.Body.String(); !strings.Contains(body, `hx-put="/belanja/1"`) || !strings.Contains(body, `value="1000000"`) {
			t.Errorf("form edit:\n%s", body)
		}
		rec = do(h, http.MethodPut, "/belanja/1", url.Values{"nama": {"Rumah"}, "budget": {"1200000"}}, withSession, withHTMX)
		body := rec.Body.String()
		wantSuksesModal(t, rec, "Plan belanja disimpan.")
		if !strings.Contains(body, `<h1 id="belanja-nama" class="min-w-0 text-h1 break-words" hx-swap-oob="true">Rumah</h1>`) ||
			!strings.Contains(body, `<section id="belanja-ringkasan" class="card" hx-swap-oob="true">`) || strings.Contains(body, "melebihi budget") {
			t.Errorf("respons edit:\n%s", body)
		}
	})

	t.Run("plan arsip tidak bisa diedit", func(t *testing.T) {
		h, _ := newBelanjaRouter(t)
		rec := do(h, http.MethodPut, "/belanja/2", url.Values{"nama": {"X"}, "budget": {"0"}}, withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Plan diarsip") {
			t.Errorf("got %d\n%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("arsip, kembalikan, hapus", func(t *testing.T) {
		h, blj := newBelanjaRouter(t)
		if rec := do(h, http.MethodPost, "/belanja/1/arsip", nil, withSession, withHTMX); rec.Header().Get("HX-Redirect") != "/belanja/1" || !blj.plans[1].Diarsip {
			t.Errorf("arsip: HX-Redirect=%q", rec.Header().Get("HX-Redirect"))
		}
		if do(h, http.MethodPost, "/belanja/1/kembalikan", nil, withSession, withHTMX); blj.plans[1].Diarsip {
			t.Error("kembalikan gagal")
		}
		if rec := do(h, http.MethodDelete, "/belanja/1", nil, withSession, withHTMX); rec.Header().Get("HX-Redirect") != "/belanja" || !slices.Equal(blj.dihapus, []int64{1}) {
			t.Errorf("hapus: HX-Redirect=%q", rec.Header().Get("HX-Redirect"))
		}
		if rec := do(h, http.MethodDelete, "/belanja/99", nil, withSession, withHTMX); rec.Code != http.StatusNotFound {
			t.Errorf("hapus tidak ada: got %d", rec.Code)
		}
	})
}

func TestDetailBelanja(t *testing.T) {
	h, _ := newBelanjaRouter(t)

	rec := do(h, http.MethodGet, "/belanja/1", nil, withSession)
	body := rec.Body.String()
	wajib, kasur := strings.Index(body, `id="belanja-list-wajib"`), strings.Index(body, `id="belanja-item-10"`)
	opsional, lampu := strings.Index(body, `id="belanja-list-opsional"`), strings.Index(body, `id="belanja-item-11"`)
	if rec.Code != http.StatusOK || wajib < 0 || wajib > kasur || kasur > opsional || opsional > lampu {
		t.Errorf("barang tidak di grup prioritasnya: got %d\n%s", rec.Code, body)
	}
	for _, want := range []string{
		"Rp 50.000 × 4", "Belanja melebihi budget Rp 100.000",
		`href="https://www.tokopedia.com/kasur" target="_blank" rel="noopener noreferrer nofollow"`, ">tokopedia.com<",
		`hx-post="/belanja/item/10/dibeli"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("tidak ada %s", want)
		}
	}

	rec = do(h, http.MethodGet, "/belanja/2", nil, withSession)
	body = rec.Body.String()
	if !strings.Contains(body, `hx-post="/belanja/2/kembalikan"`) || strings.Contains(body, `role="checkbox"`) ||
		strings.Contains(body, "/belanja/2/item/new") || strings.Contains(body, "/belanja/item/20/edit") {
		t.Errorf("plan arsip harus read-only:\n%s", body)
	}

	if rec := do(h, http.MethodGet, "/belanja/99", nil, withSession); rec.Code != http.StatusNotFound {
		t.Errorf("tidak ada: got %d", rec.Code)
	}
}

func TestBarangBelanjaHandler(t *testing.T) {
	t.Run("form tambah", func(t *testing.T) {
		h, _ := newBelanjaRouter(t)
		rec := do(h, http.MethodGet, "/belanja/1/item/new", nil, withSession, withHTMX)
		body := rec.Body.String()
		if !isFragment(body) || !strings.Contains(body, `hx-post="/belanja/1/item"`) || !strings.Contains(body, `value="wajib" checked`) || !strings.Contains(body, `id="jumlah" name="jumlah" value="1"`) {
			t.Errorf("got %d\n%s", rec.Code, body)
		}
		if rec := do(h, http.MethodGet, "/belanja/1/item/new", nil, withSession); isFragment(rec.Body.String()) || !strings.Contains(rec.Body.String(), `<dialog class="modal" open>`) {
			t.Errorf("full page: got %d", rec.Code)
		}
	})

	t.Run("tambah masuk ke grup prioritasnya", func(t *testing.T) {
		h, blj := newBelanjaRouter(t)
		rec := do(h, http.MethodPost, "/belanja/1/item", barangValues("Rak", "75000", "2", "opsional", "https://shopee.co.id/rak"), withSession, withHTMX)
		body := rec.Body.String()
		if rec.Header().Get("HX-Retarget") != "#belanja-list-opsional" || rec.Header().Get("HX-Reswap") != "beforeend" ||
			!strings.Contains(body, `<div id="belanja-item-31" class="list-baris`) || !strings.Contains(body, "Rp 75.000 × 2") {
			t.Errorf("got %d retarget=%q\n%s", rec.Code, rec.Header().Get("HX-Retarget"), body)
		}
		wantSuksesModal(t, rec, "Barang disimpan.")
		// Opsional 200.000 + 150.000 -> subtotal grup ikut ter-update lewat OOB.
		if !strings.Contains(body, `<p id="belanja-subtotal-opsional" class="text-body-sm font-semibold tabular-nums" hx-swap-oob="true">Rp 350.000</p>`) {
			t.Errorf("subtotal OOB salah:\n%s", body)
		}
		if blj.items[31].Subtotal != 150_000 {
			t.Errorf("subtotal = %d", blj.items[31].Subtotal)
		}
	})

	t.Run("tambah tidak valid", func(t *testing.T) {
		h, _ := newBelanjaRouter(t)
		for _, tt := range []struct {
			v    url.Values
			want string
		}{
			{barangValues("Rak", "75000", "abc", "wajib", ""), "Jumlah harus 1 sampai 9.999."},
			{barangValues("Rak", "", "1", "wajib", ""), "Harga"},
			{barangValues(" ", "75000", "1", "wajib", ""), "Nama barang wajib diisi."},
		} {
			rec := do(h, http.MethodPost, "/belanja/1/item", tt.v, withSession, withHTMX)
			if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#pesan-form" || !strings.Contains(rec.Body.String(), tt.want) {
				t.Errorf("%v: got %d\n%s", tt.v, rec.Code, rec.Body.String())
			}
		}
		rec := do(h, http.MethodPost, "/belanja/1/item", barangValues("Rak", "75000", "abc", "opsional", ""), withSession)
		if body := rec.Body.String(); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(body, `<dialog class="modal" open>`) || !strings.Contains(body, `value="opsional" checked`) {
			t.Errorf("form biasa: got %d\n%s", rec.Code, body)
		}
	})

	t.Run("edit", func(t *testing.T) {
		h, _ := newBelanjaRouter(t)
		rec := do(h, http.MethodGet, "/belanja/item/10/edit", nil, withSession, withHTMX)
		if body := rec.Body.String(); !strings.Contains(body, `hx-put="/belanja/item/10" hx-target="#belanja-item-10"`) || !strings.Contains(body, `value="https://www.tokopedia.com/kasur"`) {
			t.Errorf("form edit:\n%s", body)
		}
		rec = do(h, http.MethodPut, "/belanja/item/10", barangValues("Kasur", "800000", "1", "wajib", ""), withSession, withHTMX)
		if body := rec.Body.String(); rec.Header().Get("HX-Retarget") != "" || !strings.Contains(body, `id="belanja-item-10"`) || strings.Contains(body, "tokopedia") {
			t.Errorf("edit: got %d\n%s", rec.Code, body)
		}
		wantSuksesModal(t, rec, "Barang disimpan.")

		// Pindah prioritas = pindah grup -> muat ulang halaman.
		rec = do(h, http.MethodPut, "/belanja/item/10", barangValues("Kasur", "800000", "1", "opsional", ""), withSession, withHTMX)
		if rec.Header().Get("HX-Refresh") != "true" {
			t.Errorf("ganti prioritas: HX-Refresh=%q", rec.Header().Get("HX-Refresh"))
		}
	})

	t.Run("plan arsip menolak perubahan barang", func(t *testing.T) {
		h, _ := newBelanjaRouter(t)
		rec := do(h, http.MethodPost, "/belanja/2/item", barangValues("Sarung", "100000", "1", "wajib", ""), withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Plan diarsip") {
			t.Errorf("tambah: got %d\n%s", rec.Code, rec.Body.String())
		}
		rec = do(h, http.MethodPost, "/belanja/item/20/dibeli", nil, withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#pesan-belanja" {
			t.Errorf("centang: got %d retarget=%q", rec.Code, rec.Header().Get("HX-Retarget"))
		}
		rec = do(h, http.MethodDelete, "/belanja/item/20", nil, withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#pesan-konfirmasi" {
			t.Errorf("hapus: got %d retarget=%q", rec.Code, rec.Header().Get("HX-Retarget"))
		}
	})

	t.Run("centang tanpa toast", func(t *testing.T) {
		h, blj := newBelanjaRouter(t)
		rec := do(h, http.MethodPost, "/belanja/item/10/dibeli", nil, withSession, withHTMX)
		body := rec.Body.String()
		if rec.Code != http.StatusOK || rec.Header().Get("HX-Trigger") != "" || !strings.Contains(body, `aria-checked="true"`) ||
			!strings.Contains(body, `hx-delete="/belanja/item/10/dibeli"`) || !strings.Contains(body, "1 dari 2 barang") {
			t.Errorf("tandai: got %d trigger=%q\n%s", rec.Code, rec.Header().Get("HX-Trigger"), body)
		}
		rec = do(h, http.MethodDelete, "/belanja/item/10/dibeli", nil, withSession, withHTMX)
		if !strings.Contains(rec.Body.String(), `aria-checked="false"`) || blj.items[10].Dibeli {
			t.Errorf("batal:\n%s", rec.Body.String())
		}
		if rec := do(h, http.MethodPost, "/belanja/item/99/dibeli", nil, withSession, withHTMX); rec.Code != http.StatusNotFound {
			t.Errorf("tidak ada: got %d", rec.Code)
		}
	})

	t.Run("hapus barang", func(t *testing.T) {
		h, blj := newBelanjaRouter(t)
		rec := do(h, http.MethodDelete, "/belanja/item/11", nil, withSession, withHTMX)
		body := rec.Body.String()
		wantSuksesModal(t, rec, "Barang dihapus.")
		if strings.Contains(body, "belanja-item-") || !strings.Contains(body, `hx-swap-oob="true">Rp 0</p>`) {
			t.Errorf("respons hapus:\n%s", body)
		}
		if _, ada := blj.items[11]; ada {
			t.Error("barang masih ada")
		}
	})
}
