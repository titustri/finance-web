package handler

import (
	"context"
	"database/sql"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"keuangan/internal/repository"
	"keuangan/internal/service"
)

// fakeTemplate: template + item + baris pemasukan di memori; nama unik (case-insensitive).
// Pemasukan template = jumlah baris pemasukannya (F19).
type fakeTemplate struct {
	data      map[int64]service.Template
	items     map[int64]service.TemplateItem
	pemasukan map[int64]service.TemplatePemasukan
	nextID    int64
	lastIn    service.PlanningItemInput
}

func newFakeTemplate() *fakeTemplate {
	return &fakeTemplate{data: map[int64]service.Template{}, items: map[int64]service.TemplateItem{},
		pemasukan: map[int64]service.TemplatePemasukan{}, nextID: 100}
}

func (f *fakeTemplate) Pemasukan(_ context.Context, templateID int64) ([]service.TemplatePemasukan, error) {
	var out []service.TemplatePemasukan
	for _, id := range slices.Sorted(maps.Keys(f.pemasukan)) {
		if b := f.pemasukan[id]; b.TemplateID == templateID {
			out = append(out, b)
		}
	}
	return out, nil
}

func (f *fakeTemplate) totalPemasukan(templateID int64) int64 {
	baris, _ := f.Pemasukan(context.Background(), templateID)
	var total int64
	for _, b := range baris {
		total += b.Nominal
	}
	return total
}

func (f *fakeTemplate) GetPemasukan(_ context.Context, id int64) (service.TemplatePemasukan, error) {
	b, ok := f.pemasukan[id]
	if !ok {
		return b, service.ErrTemplatePemasukanTidakAda
	}
	return b, nil
}

func (f *fakeTemplate) CreatePemasukan(ctx context.Context, templateID int64, in service.PemasukanInput) error {
	if _, err := f.Get(ctx, templateID); err != nil {
		return err
	}
	if err := validasiPemasukan(in); err != nil {
		return err
	}
	f.nextID++
	f.pemasukan[f.nextID] = service.TemplatePemasukan{ID: f.nextID, TemplateID: templateID, Nama: in.Nama, Nominal: in.Nominal}
	return nil
}

func (f *fakeTemplate) UpdatePemasukan(ctx context.Context, id int64, in service.PemasukanInput) error {
	b, err := f.GetPemasukan(ctx, id)
	if err != nil {
		return err
	}
	if err := validasiPemasukan(in); err != nil {
		return err
	}
	b.Nama, b.Nominal = in.Nama, in.Nominal
	f.pemasukan[id] = b
	return nil
}

func (f *fakeTemplate) DeletePemasukan(ctx context.Context, id int64) error {
	if _, err := f.GetPemasukan(ctx, id); err != nil {
		return err
	}
	delete(f.pemasukan, id)
	return nil
}

func (f *fakeTemplate) List(context.Context) ([]service.TemplateRingkas, error) {
	var out []service.TemplateRingkas
	for id := int64(100); id <= f.nextID; id++ {
		t, ok := f.data[id]
		if !ok {
			continue
		}
		var n int64
		for _, it := range f.items {
			if it.TemplateID == id {
				n++
			}
		}
		out = append(out, service.TemplateRingkas{ID: t.ID, Nama: t.Nama, Tipe: t.Tipe, Pemasukan: f.totalPemasukan(id), IsDefault: t.IsDefault, JumlahItem: n})
	}
	return out, nil
}

func (f *fakeTemplate) Get(_ context.Context, id int64) (service.Template, error) {
	t, ok := f.data[id]
	if !ok {
		return t, service.ErrTemplateTidakAda
	}
	t.Pemasukan = f.totalPemasukan(id)
	return t, nil
}

func (f *fakeTemplate) simpan(id int64, in service.TemplateInput) (service.Template, error) {
	if strings.TrimSpace(in.Nama) == "" {
		return service.Template{}, service.ValidationError{Pesan: "Nama template wajib diisi."}
	}
	for _, t := range f.data {
		if t.ID != id && strings.EqualFold(t.Nama, in.Nama) {
			return service.Template{}, service.ValidationError{Pesan: `Template "` + in.Nama + `" sudah ada.`}
		}
	}
	t := f.data[id]
	t.ID, t.Nama, t.Tipe = id, in.Nama, in.Tipe
	f.data[id] = t
	return t, nil
}

func (f *fakeTemplate) Create(_ context.Context, in service.TemplateInput) (service.Template, error) {
	f.nextID++
	return f.simpan(f.nextID, in)
}

func (f *fakeTemplate) Update(ctx context.Context, id int64, in service.TemplateInput) (service.Template, error) {
	if _, err := f.Get(ctx, id); err != nil {
		return service.Template{}, err
	}
	return f.simpan(id, in)
}

func (f *fakeTemplate) SetDefault(ctx context.Context, id int64) error {
	t, err := f.Get(ctx, id)
	if err != nil {
		return err
	}
	if t.Tipe != repository.PlanningTemplateTipeBulanan {
		return service.ValidationError{Pesan: "Hanya template bulanan yang bisa jadi default."}
	}
	for tid, lain := range f.data {
		lain.IsDefault = tid == id
		f.data[tid] = lain
	}
	return nil
}

func (f *fakeTemplate) Duplikat(ctx context.Context, id int64) (service.Template, error) {
	t, err := f.Get(ctx, id)
	if err != nil {
		return t, err
	}
	salinan, err := f.Create(ctx, service.TemplateInput{Nama: t.Nama + " (salinan)", Tipe: t.Tipe})
	if err != nil {
		return salinan, err
	}
	baris, _ := f.Pemasukan(ctx, id)
	for _, b := range baris {
		if err := f.CreatePemasukan(ctx, salinan.ID, service.PemasukanInput{Nama: b.Nama, Nominal: b.Nominal}); err != nil {
			return salinan, err
		}
	}
	return f.Get(ctx, salinan.ID)
}

func (f *fakeTemplate) Delete(ctx context.Context, id int64) error {
	if _, err := f.Get(ctx, id); err != nil {
		return err
	}
	delete(f.data, id)
	return nil
}

func (f *fakeTemplate) Items(_ context.Context, templateID int64) ([]service.TemplateItem, error) {
	var out []service.TemplateItem
	for id := int64(1); id <= f.nextID; id++ {
		if it, ok := f.items[id]; ok && it.TemplateID == templateID {
			out = append(out, it)
		}
	}
	return out, nil
}

func (f *fakeTemplate) GetItem(_ context.Context, id int64) (service.TemplateItem, error) {
	it, ok := f.items[id]
	if !ok {
		return it, service.ErrTemplateItemTidakAda
	}
	return it, nil
}

func (f *fakeTemplate) simpanItem(it service.TemplateItem, in service.PlanningItemInput) (service.TemplateItem, error) {
	f.lastIn = in
	if in.Nominal <= 0 {
		return it, service.ValidationError{Pesan: "Nominal rencana harus lebih dari 0."}
	}
	it.Nama, it.Nominal = in.Nama, in.Nominal
	it.Grup = repository.NullPlanningTemplateItemGrup{PlanningTemplateItemGrup: repository.PlanningTemplateItemGrup(in.Grup), Valid: in.Grup != ""}
	it.Jenis = repository.PlanningTemplateItemJenis(in.Jenis)
	it.KategoriID = sql.NullInt64{Int64: in.KategoriID, Valid: in.KategoriID != 0}
	f.items[it.ID] = it
	return it, nil
}

func (f *fakeTemplate) CreateItem(ctx context.Context, templateID int64, in service.PlanningItemInput) (service.TemplateItem, error) {
	if _, err := f.Get(ctx, templateID); err != nil {
		return service.TemplateItem{}, err
	}
	f.nextID++
	return f.simpanItem(service.TemplateItem{ID: f.nextID, TemplateID: templateID}, in)
}

func (f *fakeTemplate) UpdateItem(ctx context.Context, id int64, in service.PlanningItemInput) (service.TemplateItem, error) {
	it, err := f.GetItem(ctx, id)
	if err != nil {
		return it, err
	}
	return f.simpanItem(it, in)
}

func (f *fakeTemplate) DeleteItem(ctx context.Context, id int64) error {
	if _, err := f.GetItem(ctx, id); err != nil {
		return err
	}
	delete(f.items, id)
	return nil
}

// isiTemplate: template bulanan "Normal" (id 101, default, baris pemasukan 106 "Gaji" 12jt, item 102 living),
// "Kosong" (id 103, pemasukan 7jt, tanpa item), dan template event "Lebaran Template" (id 104, pemasukan 3jt,
// item 105 tanpa grup).
func isiTemplate(f *fakeTemplate) {
	bulanan, event := repository.PlanningTemplateTipeBulanan, repository.PlanningTemplateTipeEvent
	f.data[101] = service.Template{ID: 101, Nama: "Normal", Tipe: bulanan, IsDefault: true}
	f.items[102] = service.TemplateItem{ID: 102, TemplateID: 101, Nama: "Kontrakan",
		Grup:  repository.NullPlanningTemplateItemGrup{PlanningTemplateItemGrup: repository.PlanningTemplateItemGrupLiving, Valid: true},
		Jenis: repository.PlanningTemplateItemJenisPengeluaran, KategoriID: sql.NullInt64{Int64: 2, Valid: true}, Nominal: 3_000_000,
		NamaKategori: sql.NullString{String: "Makan", Valid: true}}
	f.data[103] = service.Template{ID: 103, Nama: "Kosong", Tipe: bulanan}
	f.data[104] = service.Template{ID: 104, Nama: "Lebaran Template", Tipe: event}
	f.items[105] = service.TemplateItem{ID: 105, TemplateID: 104, Nama: "Baju", Jenis: repository.PlanningTemplateItemJenisPengeluaran,
		KategoriID: sql.NullInt64{Int64: 2, Valid: true}, Nominal: 1_000_000, NamaKategori: sql.NullString{String: "Makan", Valid: true}}
	f.pemasukan[106] = service.TemplatePemasukan{ID: 106, TemplateID: 101, Nama: "Gaji", Nominal: 12_000_000}
	f.pemasukan[107] = service.TemplatePemasukan{ID: 107, TemplateID: 103, Nama: "Pemasukan", Nominal: 7_000_000}
	f.pemasukan[108] = service.TemplatePemasukan{ID: 108, TemplateID: 104, Nama: "THR", Nominal: 3_000_000}
	f.nextID = 108
}

func TestHalamanTemplate(t *testing.T) {
	h, pln := newPlanningRouter(t)
	isiTemplate(pln.template)

	body := do(h, http.MethodGet, "/planning/template", nil, withSession).Body.String()
	for _, want := range []string{`href="/planning" class="nav-item aktif"`, `href="/planning/template/101"`, "Normal", "1 item", "Rp 12.000.000", "Kosong", "0 item"} {
		if !strings.Contains(body, want) {
			t.Errorf("list: tidak ada %q", want)
		}
	}

	body = do(h, http.MethodGet, "/planning/template/101", nil, withSession).Body.String()
	for _, want := range []string{"<h1 class=\"text-h1\">Normal</h1>", `id="template-pemasukan"`, `id="template-pemasukan-106"`, "Gaji",
		`hx-get="/planning/template/101/pemasukan/new"`, `hx-get="/planning/template/pemasukan/106/edit"`, `id="template-grup-living"`, `id="template-item-102"`,
		`hx-get="/planning/template/101/item/new?grup=saving"`, `data-hapus-url="/planning/template/101"`} {
		if !strings.Contains(body, want) {
			t.Errorf("detail: tidak ada %q", want)
		}
	}
	if rec := do(h, http.MethodGet, "/planning/template/999", nil, withSession); rec.Code != http.StatusNotFound {
		t.Errorf("tidak ada: got %d", rec.Code)
	}
}

func TestCRUDTemplateHandler(t *testing.T) {
	t.Run("tambah: buka halaman detail", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		rec := do(h, http.MethodPost, "/planning/template", url.Values{"nama": {"Lebaran"}, "tipe": {"bulanan"}}, withSession, withHTMX)
		if rec.Code != http.StatusOK || rec.Header().Get("HX-Redirect") != "/planning/template/101" || pln.template.data[101].Nama != "Lebaran" {
			t.Errorf("got %d HX-Redirect=%q", rec.Code, rec.Header().Get("HX-Redirect"))
		}
	})

	for _, tt := range []struct{ name, nama, want string }{
		{"nama kosong", "", "Nama template wajib diisi."},
		{"nama duplikat", "normal", `Template &#34;normal&#34; sudah ada.`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h, pln := newPlanningRouter(t)
			isiTemplate(pln.template)
			rec := do(h, http.MethodPost, "/planning/template", url.Values{"nama": {tt.nama}}, withSession, withHTMX)
			if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#pesan-form" || !strings.Contains(rec.Body.String(), tt.want) {
				t.Errorf("got %d\n%s", rec.Code, rec.Body.String())
			}
		})
	}

	t.Run("rename (form tanpa input pemasukan)", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		isiTemplate(pln.template)
		body := do(h, http.MethodGet, "/planning/template/101/edit", nil, withSession, withHTMX).Body.String()
		if !strings.Contains(body, `hx-put="/planning/template/101"`) || !strings.Contains(body, `value="Normal"`) || strings.Contains(body, `name="pemasukan"`) {
			t.Errorf("form edit:\n%s", body)
		}
		rec := do(h, http.MethodPut, "/planning/template/101", url.Values{"nama": {"Normal 2027"}, "tipe": {"bulanan"}}, withSession, withHTMX)
		if rec.Header().Get("HX-Refresh") != "true" || pln.template.data[101].Nama != "Normal 2027" {
			t.Errorf("got %d refresh=%q data=%+v", rec.Code, rec.Header().Get("HX-Refresh"), pln.template.data[101])
		}
	})

	t.Run("hapus: kembali ke daftar", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		isiTemplate(pln.template)
		rec := do(h, http.MethodDelete, "/planning/template/101", nil, withSession, withHTMX)
		if rec.Header().Get("HX-Redirect") != "/planning/template" {
			t.Errorf("HX-Redirect = %q", rec.Header().Get("HX-Redirect"))
		}
		if _, ok := pln.template.data[101]; ok {
			t.Error("tidak terhapus")
		}
	})
}

func TestItemTemplateHandler(t *testing.T) {
	t.Run("form tambah memakai form item planning dengan URL template", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		isiTemplate(pln.template)
		body := do(h, http.MethodGet, "/planning/template/101/item/new?grup=playing", nil, withSession, withHTMX).Body.String()
		for _, want := range []string{`hx-post="/planning/template/101/item"`, `value="playing" checked`, `href="/planning/template/101"`, ">Makan<",
			`hx-post="/kategori/cepat"`, `name="kategori_jenis" value="pengeluaran"`} {
			if !strings.Contains(body, want) {
				t.Errorf("tidak ada %q", want)
			}
		}
		body = do(h, http.MethodGet, "/planning/template/item/102/edit", nil, withSession, withHTMX).Body.String()
		if !strings.Contains(body, `hx-put="/planning/template/item/102" hx-target="#template-item-102"`) || !strings.Contains(body, `value="Kontrakan"`) {
			t.Errorf("form edit:\n%s", body)
		}
	})

	t.Run("tambah masuk ke grupnya", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		isiTemplate(pln.template)
		rec := do(h, http.MethodPost, "/planning/template/101/item", formItem("saving", "transfer", "2", "1", "1000000"), withSession, withHTMX)
		if rec.Code != http.StatusOK || rec.Header().Get("HX-Retarget") != "#template-grup-saving" || !strings.Contains(rec.Body.String(), `id="template-item-109"`) {
			t.Errorf("got %d retarget=%q\n%s", rec.Code, rec.Header().Get("HX-Retarget"), rec.Body.String())
		}
		wantSuksesModal(t, rec, "Item template disimpan.")
		if pln.template.lastIn.RekeningTujuanID != 1 || pln.template.lastIn.KategoriID != 0 {
			t.Errorf("input = %+v", pln.template.lastIn)
		}
	})

	t.Run("nominal invalid", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		isiTemplate(pln.template)
		rec := do(h, http.MethodPost, "/planning/template/101/item", formItem("living", "pengeluaran", "2", "", "0"), withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Nominal rencana harus lebih dari 0.") {
			t.Errorf("got %d\n%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("edit & hapus", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		isiTemplate(pln.template)
		rec := do(h, http.MethodPut, "/planning/template/item/102", formItem("living", "pengeluaran", "2", "", "3500000"), withSession, withHTMX)
		if !strings.Contains(rec.Body.String(), "Rp 3.500.000") || pln.template.items[102].Nominal != 3_500_000 {
			t.Errorf("edit: got %d\n%s", rec.Code, rec.Body.String())
		}
		rec = do(h, http.MethodPut, "/planning/template/item/102", formItem("saving", "pengeluaran", "2", "", "1"), withSession, withHTMX)
		if rec.Header().Get("HX-Refresh") != "true" {
			t.Error("pindah grup tidak memuat ulang halaman")
		}
		rec = do(h, http.MethodDelete, "/planning/template/item/102", nil, withSession, withHTMX)
		wantSuksesModal(t, rec, "Item template dihapus.")
		if _, ok := pln.template.items[102]; ok {
			t.Error("tidak terhapus")
		}
	})
}

func TestTipeDefaultDuplikatTemplateHandler(t *testing.T) {
	t.Run("list & detail: badge tipe dan default", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		isiTemplate(pln.template)
		body := do(h, http.MethodGet, "/planning/template", nil, withSession).Body.String()
		for _, want := range []string{`<span class="chip chip-baru">Default</span>`, `<span class="chip chip-event">Event</span>`, `<span class="chip chip-bulanan">Bulanan</span>`} {
			if !strings.Contains(body, want) {
				t.Errorf("list: tidak ada %q", want)
			}
		}
		body = do(h, http.MethodGet, "/planning/template/103", nil, withSession).Body.String()
		if !strings.Contains(body, `hx-post="/planning/template/103/default"`) || !strings.Contains(body, `hx-post="/planning/template/103/duplikat"`) {
			t.Error("detail bulanan: tombol jadikan default / duplikat tidak ada")
		}
		body = do(h, http.MethodGet, "/planning/template/101", nil, withSession).Body.String()
		if strings.Contains(body, `/planning/template/101/default`) {
			t.Error("template yang sudah default masih punya tombol jadikan default")
		}
	})

	t.Run("detail template event: satu list tanpa grup", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		isiTemplate(pln.template)
		body := do(h, http.MethodGet, "/planning/template/104", nil, withSession).Body.String()
		if !strings.Contains(body, `id="template-item-list"`) || !strings.Contains(body, `id="template-item-105"`) ||
			strings.Contains(body, `id="template-grup-living"`) || strings.Contains(body, "/default") {
			t.Errorf("detail event salah")
		}
		form := do(h, http.MethodGet, "/planning/template/104/item/new", nil, withSession, withHTMX).Body.String()
		if strings.Contains(form, `name="grup"`) || !strings.Contains(form, `name="jenis" value="transfer" >`) || !strings.Contains(form, `name="rekening_tujuan_id"`) {
			t.Errorf("form item event:\n%s", form)
		}
		rec := do(h, http.MethodPost, "/planning/template/104/item", formItem("", "pengeluaran", "2", "", "500000"), withSession, withHTMX)
		if rec.Code != http.StatusOK || rec.Header().Get("HX-Retarget") != "#template-item-list" || pln.template.lastIn.Grup != "" {
			t.Errorf("tambah item event: got %d retarget=%q", rec.Code, rec.Header().Get("HX-Retarget"))
		}
		rec = do(h, http.MethodPost, "/planning/template/104/item", formItem("", "transfer", "2", "1", "500000"), withSession, withHTMX)
		if rec.Code != http.StatusOK || pln.template.lastIn.Grup != "" || pln.template.lastIn.Jenis != repository.PlanningItemJenisTransfer ||
			pln.template.lastIn.RekeningTujuanID != 1 || pln.template.lastIn.KategoriID != 0 {
			t.Errorf("tambah item event transfer: got %d input=%+v", rec.Code, pln.template.lastIn)
		}
		form = do(h, http.MethodGet, "/planning/template/item/105/edit", nil, withSession, withHTMX).Body.String()
		if strings.Contains(form, `name="grup"`) {
			t.Error("form edit item event punya grup")
		}
	})

	t.Run("buat template event", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		form := do(h, http.MethodGet, "/planning/template/new", nil, withSession, withHTMX).Body.String()
		if !strings.Contains(form, `name="tipe" value="bulanan" checked`) || !strings.Contains(form, `name="tipe" value="event" >`) {
			t.Errorf("form template:\n%s", form)
		}
		do(h, http.MethodPost, "/planning/template", url.Values{"nama": {"Lebaran"}, "tipe": {"event"}}, withSession, withHTMX)
		if pln.template.data[101].Tipe != repository.PlanningTemplateTipeEvent {
			t.Errorf("tipe = %q", pln.template.data[101].Tipe)
		}
	})

	t.Run("jadikan default", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		isiTemplate(pln.template)
		rec := do(h, http.MethodPost, "/planning/template/103/default", nil, withSession, withHTMX)
		if rec.Header().Get("HX-Redirect") != "/planning/template/103" || !pln.template.data[103].IsDefault || pln.template.data[101].IsDefault {
			t.Errorf("got %d HX-Redirect=%q data=%+v", rec.Code, rec.Header().Get("HX-Redirect"), pln.template.data)
		}
		rec = do(h, http.MethodPost, "/planning/template/104/default", nil, withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#pesan-template" ||
			!strings.Contains(rec.Body.String(), "Hanya template bulanan yang bisa jadi default.") {
			t.Errorf("event: got %d\n%s", rec.Code, rec.Body.String())
		}
		if rec := do(h, http.MethodPost, "/planning/template/999/default", nil, withSession, withHTMX); rec.Code != http.StatusNotFound {
			t.Errorf("tidak ada: got %d", rec.Code)
		}
	})

	t.Run("duplikat: buka template salinan", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		isiTemplate(pln.template)
		rec := do(h, http.MethodPost, "/planning/template/101/duplikat", nil, withSession, withHTMX)
		if rec.Header().Get("HX-Redirect") != "/planning/template/109" || pln.template.data[109].Nama != "Normal (salinan)" {
			t.Errorf("got %d HX-Redirect=%q", rec.Code, rec.Header().Get("HX-Redirect"))
		}
		rec = do(h, http.MethodPost, "/planning/template/101/duplikat", nil, withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "sudah ada.") {
			t.Errorf("duplikat kedua: got %d\n%s", rec.Code, rec.Body.String())
		}
		rec = do(h, http.MethodPost, "/planning/template/101/duplikat", nil, withSession)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "sudah ada.") {
			t.Errorf("duplikat tanpa JS: got %d", rec.Code)
		}
	})
}

func TestPemasukanTemplateHandler(t *testing.T) {
	h, pln := newPlanningRouter(t)
	isiTemplate(pln.template)

	body := do(h, http.MethodGet, "/planning/template/101/pemasukan/new", nil, withSession, withHTMX).Body.String()
	if !strings.Contains(body, `hx-post="/planning/template/101/pemasukan"`) || !strings.Contains(body, `hx-target="#template-pemasukan"`) {
		t.Errorf("form tambah:\n%s", body)
	}
	if !strings.Contains(do(h, http.MethodGet, "/planning/template/101/pemasukan/new", nil, withSession).Body.String(), `<dialog class="modal" open>`) {
		t.Error("tanpa htmx: bukan halaman dengan modal form")
	}

	rec := do(h, http.MethodPost, "/planning/template/101/pemasukan", url.Values{"nama": {"Freelance"}, "nominal": {"2000000"}}, withSession, withHTMX)
	body = rec.Body.String()
	wantTemplateRingkasanOOB(t, body, true)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("HX-Trigger"), "tutupModal") || !strings.Contains(body, `<div id="template-pemasukan">`) ||
		!strings.Contains(body, `id="template-pemasukan-109"`) || !strings.Contains(body, "Rp 14.000.000") {
		t.Errorf("tambah: got %d\n%s", rec.Code, body)
	}
	rec = do(h, http.MethodPost, "/planning/template/101/pemasukan", url.Values{"nama": {"X"}, "nominal": {"-1"}}, withSession, withHTMX)
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#pesan-form" || !strings.Contains(rec.Body.String(), "Nominal pemasukan harus lebih dari 0.") {
		t.Errorf("validasi: got %d\n%s", rec.Code, rec.Body.String())
	}

	body = do(h, http.MethodGet, "/planning/template/pemasukan/106/edit", nil, withSession, withHTMX).Body.String()
	if !strings.Contains(body, `hx-put="/planning/template/pemasukan/106"`) || !strings.Contains(body, `value="12000000"`) {
		t.Errorf("form edit:\n%s", body)
	}
	rec = do(h, http.MethodPut, "/planning/template/pemasukan/106", url.Values{"nama": {"Gaji"}, "nominal": {"13000000"}}, withSession, withHTMX)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Rp 15.000.000") {
		t.Errorf("edit: got %d\n%s", rec.Code, rec.Body.String())
	}
	rec = do(h, http.MethodDelete, "/planning/template/pemasukan/106", nil, withSession, withHTMX)
	if _, ada := pln.template.pemasukan[106]; ada || rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Rp 2.000.000") {
		t.Errorf("hapus: got %d\n%s", rec.Code, rec.Body.String())
	}
	if rec := do(h, http.MethodPost, "/planning/template/101/pemasukan", url.Values{"nama": {"X"}, "nominal": {"1"}}, withSession); rec.Code != http.StatusSeeOther {
		t.Errorf("tanpa htmx: got %d, mau 303", rec.Code)
	}

	for _, req := range []struct{ method, path string }{
		{http.MethodGet, "/planning/template/999/pemasukan/new"}, {http.MethodPost, "/planning/template/999/pemasukan"},
		{http.MethodGet, "/planning/template/pemasukan/999/edit"}, {http.MethodPut, "/planning/template/pemasukan/999"},
		{http.MethodDelete, "/planning/template/pemasukan/999"},
	} {
		if rec := do(h, req.method, req.path, url.Values{"nama": {"X"}, "nominal": {"1"}}, withSession, withHTMX); rec.Code != http.StatusNotFound {
			t.Errorf("%s %s: got %d, mau 404", req.method, req.path, rec.Code)
		}
	}
}

// wantTemplateRingkasanOOB: ringkasan & grafik template (F20) ikut di respons lewat hx-swap-oob.
func wantTemplateRingkasanOOB(t *testing.T, body string, donut bool) {
	t.Helper()
	if !strings.Contains(body, `id="template-ringkasan" class="card mt-6" hx-swap-oob="true"`) || !strings.Contains(body, `data-chart="bar"`) ||
		strings.Contains(body, `data-chart="donut"`) != donut {
		t.Errorf("ringkasan template OOB (donut %v) tidak sesuai:\n%s", donut, body)
	}
}

func TestGrafikTemplateHandler(t *testing.T) {
	h, pln := newPlanningRouter(t)
	isiTemplate(pln.template)

	// Bulanan: bar + donut (pemasukan 12jt, Kontrakan 3jt = 25%); event: bar saja.
	body := do(h, http.MethodGet, "/planning/template/101", nil, withSession).Body.String()
	for _, want := range []string{`id="template-ringkasan"`, `data-chart="bar"`, `data-chart="donut"`, "25,0%", "Living 25,0% · Rp 3.000.000", "Sisa 75,0% · Rp 9.000.000"} {
		if !strings.Contains(body, want) {
			t.Errorf("detail bulanan: tidak ada %q", want)
		}
	}
	body = do(h, http.MethodGet, "/planning/template/104", nil, withSession).Body.String()
	if !strings.Contains(body, `data-chart="bar"`) || strings.Contains(body, `data-chart="donut"`) {
		t.Error("detail event: mau bar tanpa donut")
	}

	rec := do(h, http.MethodPost, "/planning/template/101/item", formItem("saving", "transfer", "", "2", "1000000"), withSession, withHTMX)
	wantTemplateRingkasanOOB(t, rec.Body.String(), true)
	if !strings.Contains(rec.Body.String(), "Saving 8,3% · Rp 1.000.000") {
		t.Errorf("tambah item: donut tidak ter-update:\n%s", rec.Body.String())
	}
	rec = do(h, http.MethodDelete, "/planning/template/item/102", nil, withSession, withHTMX)
	wantTemplateRingkasanOOB(t, rec.Body.String(), true)
	if strings.Contains(rec.Body.String(), `id="template-item-102"`) || !strings.Contains(rec.Body.String(), "Living 0,0% · Rp 0") {
		t.Errorf("hapus item:\n%s", rec.Body.String())
	}
	rec = do(h, http.MethodPost, "/planning/template/104/item", formItem("", "pengeluaran", "2", "", "5000000"), withSession, withHTMX)
	wantTemplateRingkasanOOB(t, rec.Body.String(), false)
	if !strings.Contains(rec.Body.String(), "Rencana melebihi pemasukan Rp 3.000.000") {
		t.Errorf("event over:\n%s", rec.Body.String())
	}
}
