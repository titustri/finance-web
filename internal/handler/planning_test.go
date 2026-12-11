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
	"time"

	"keuangan/internal/repository"
	"keuangan/internal/service"
	"keuangan/web"
)

// fakePlanning: planning per bulan, section, baris pemasukan, dan item di memori; item dengan TransaksiID dianggap tercentang.
// Pemasukan section = jumlah baris pemasukannya (F19).
// aksiErr dipaksa sebagai hasil Terapkan/Lepas/TambahEvent/HapusSection (aturannya dites di service).
type fakePlanning struct {
	planning    map[string]repository.Planning
	sections    map[int64]service.Section
	items       map[int64]service.PlanningItem
	pemasukan   map[int64]service.PemasukanPlanning
	nextID      int64
	template    *fakeTemplate
	lastSumber  service.SumberPlanning
	lastTplID   int64
	lastEvent   service.EventInput
	aksiErr     error
	lastIn      service.PlanningItemInput
	lastCentang service.CentangInput
	centangErr  error
}

func kode(t time.Time) string { return t.Format("2006-01") }

func (f *fakePlanning) get(bulan time.Time) (repository.Planning, error) {
	p, ok := f.planning[kode(bulan)]
	if !ok {
		return p, service.ErrPlanningTidakAda
	}
	return p, nil
}

func (f *fakePlanning) ListBulan(context.Context) ([]time.Time, error) {
	var out []time.Time
	for _, p := range f.planning {
		out = append(out, p.Bulan)
	}
	return out, nil
}

// ringkasan: total per grup dari item; persen & ukuran segmen grafik tidak dihitung (dites di service).
func (f *fakePlanning) ringkasan(sec service.Section) service.RingkasanPlanning {
	r := service.RingkasanPlanning{Pemasukan: sec.Pemasukan}
	total := map[repository.PlanningItemGrup]int64{}
	for _, it := range f.items {
		if it.SectionID == sec.ID {
			total[it.Grup.PlanningItemGrup] += it.Nominal
			r.Total += it.Nominal
		}
	}
	if !sec.Event() {
		for _, g := range []repository.PlanningItemGrup{repository.PlanningItemGrupLiving, repository.PlanningItemGrupPlaying, repository.PlanningItemGrupSaving} {
			r.Grup = append(r.Grup, service.RingkasanGrup{Grup: g, Judul: string(g), Total: total[g], Persen: "-"})
			r.Donut = append(r.Donut, service.SegmenGrafik{Kunci: string(g), Label: string(g), Rupiah: total[g], Persen: "-"})
		}
	}
	r.Sisa = r.Pemasukan - r.Total
	r.Over = r.Total > r.Pemasukan
	if r.Over {
		r.Lebih = r.Total - r.Pemasukan
	} else if r.Donut != nil {
		r.Donut = append(r.Donut, service.SegmenGrafik{Kunci: "sisa", Label: "Sisa", Rupiah: r.Sisa, Persen: "-"})
	}
	r.Bar = []service.SegmenGrafik{{Kunci: "pemasukan", Label: "Pemasukan", Rupiah: r.Pemasukan}, {Kunci: "rencana", Label: "Rencana", Rupiah: r.Total}}
	return r
}

// isiSection: pemasukan & baris pemasukan section dari f.pemasukan, lalu ringkasan.
func (f *fakePlanning) isiSection(sec service.Section) service.Section {
	sec.Pemasukan, sec.BarisPemasukan = 0, nil
	for _, id := range slices.Sorted(maps.Keys(f.pemasukan)) {
		if b := f.pemasukan[id]; b.SectionID == sec.ID {
			sec.Pemasukan += b.Nominal
			sec.BarisPemasukan = append(sec.BarisPemasukan, service.BarisPemasukan{ID: b.ID, SectionID: b.SectionID, Nama: b.Nama, Nominal: b.Nominal})
		}
	}
	sec.Ringkasan = f.ringkasan(sec)
	return sec
}

func (f *fakePlanning) Detail(_ context.Context, bulan time.Time) (service.PlanningDetail, error) {
	p, err := f.get(bulan)
	if err != nil {
		return service.PlanningDetail{}, err
	}
	d := service.PlanningDetail{Planning: p}
	for id := int64(1); id <= f.nextID; id++ {
		sec, ok := f.sections[id]
		if !ok || sec.PlanningID != p.ID {
			continue
		}
		sec = f.isiSection(sec)
		for iid := int64(1); iid <= f.nextID; iid++ {
			if it, ok := f.items[iid]; ok && it.SectionID == id {
				sec.Items = append(sec.Items, it)
			}
		}
		d.Ringkasan.Pemasukan += sec.Pemasukan
		d.Ringkasan.Total += sec.Ringkasan.Total
		d.Sections = append(d.Sections, sec)
	}
	slices.SortStableFunc(d.Sections, func(a, b service.Section) int { return strings.Compare(string(a.Tipe), string(b.Tipe)) })
	d.Ringkasan.Sisa = d.Ringkasan.Pemasukan - d.Ringkasan.Total
	return d, nil
}

func (f *fakePlanning) GetSection(_ context.Context, id int64) (service.Section, error) {
	sec, ok := f.sections[id]
	if !ok {
		return sec, service.ErrSectionTidakAda
	}
	return f.isiSection(sec), nil
}

func (f *fakePlanning) RingkasanBulan(_ context.Context, planningID int64) (service.RingkasanPlanning, error) {
	var r service.RingkasanPlanning
	for _, sec := range f.sections {
		if sec.PlanningID == planningID {
			sec = f.isiSection(sec)
			r.Pemasukan += sec.Pemasukan
			r.Total += sec.Ringkasan.Total
		}
	}
	r.Sisa = r.Pemasukan - r.Total
	r.Over = r.Total > r.Pemasukan
	if r.Over {
		r.Lebih = r.Total - r.Pemasukan
	}
	return r, nil
}

func (f *fakePlanning) tambahSection(p repository.Planning, tipe repository.PlanningSectionTipe, nama string) int64 {
	f.nextID++
	f.sections[f.nextID] = service.Section{GetPlanningSectionRow: repository.GetPlanningSectionRow{
		ID: f.nextID, PlanningID: p.ID, Tipe: tipe, Nama: nama, Bulan: p.Bulan,
	}}
	return f.nextID
}

func (f *fakePlanning) Create(_ context.Context, bulan time.Time, sumber service.SumberPlanning, templateID int64) (repository.Planning, error) {
	f.lastSumber, f.lastTplID = sumber, templateID
	switch {
	case !slices.Contains([]service.SumberPlanning{service.SumberDefault, service.SumberTemplate, service.SumberBulanLalu, service.SumberKosong}, sumber):
		return repository.Planning{}, service.ValidationError{Pesan: "Pilih sumber planning."}
	case sumber == service.SumberTemplate && templateID == 0:
		return repository.Planning{}, service.ValidationError{Pesan: "Pilih template bulanan."}
	}
	if _, ok := f.planning[kode(bulan)]; ok {
		return repository.Planning{}, service.ValidationError{Pesan: "Planning bulan ini sudah ada."}
	}
	f.nextID++
	p := repository.Planning{ID: f.nextID, Bulan: service.AwalBulan(bulan)}
	f.planning[kode(bulan)] = p
	f.tambahSection(p, repository.PlanningSectionTipeBulanan, "Bulanan")
	return p, nil
}

func (f *fakePlanning) Delete(_ context.Context, bulan time.Time) error {
	p, err := f.get(bulan)
	if err != nil {
		return err
	}
	for _, it := range f.items {
		if f.sections[it.SectionID].PlanningID == p.ID && it.TransaksiID.Valid {
			return service.ErrPlanningAdaCentang
		}
	}
	delete(f.planning, kode(bulan))
	return nil
}

func (f *fakePlanning) UpdateSection(ctx context.Context, id int64, nama string) (service.Section, error) {
	sec, ok := f.sections[id]
	if !ok {
		return sec, service.ErrSectionTidakAda
	}
	if strings.TrimSpace(nama) == "" {
		return sec, service.ValidationError{Pesan: "Nama wajib diisi."}
	}
	sec.Nama = nama
	f.sections[id] = sec
	return f.GetSection(ctx, id)
}

func (f *fakePlanning) TambahEvent(_ context.Context, bulan time.Time, in service.EventInput) (int64, error) {
	f.lastEvent = in
	p, err := f.get(bulan)
	if err != nil {
		return 0, err
	}
	if f.aksiErr != nil {
		return 0, f.aksiErr
	}
	return f.tambahSection(p, repository.PlanningSectionTipeEvent, in.Nama), nil
}

func (f *fakePlanning) GetPemasukan(_ context.Context, id int64) (service.PemasukanPlanning, error) {
	b, ok := f.pemasukan[id]
	if !ok {
		return b, service.ErrPemasukanTidakAda
	}
	return b, nil
}

func validasiPemasukan(in service.PemasukanInput) error {
	if strings.TrimSpace(in.Nama) == "" {
		return service.ValidationError{Pesan: "Nama pemasukan wajib diisi."}
	}
	if in.Nominal <= 0 {
		return service.ValidationError{Pesan: "Nominal pemasukan harus lebih dari 0."}
	}
	return nil
}

func (f *fakePlanning) CreatePemasukan(_ context.Context, sectionID int64, in service.PemasukanInput) error {
	sec, ok := f.sections[sectionID]
	if !ok {
		return service.ErrSectionTidakAda
	}
	if err := validasiPemasukan(in); err != nil {
		return err
	}
	f.nextID++
	f.pemasukan[f.nextID] = service.PemasukanPlanning{ID: f.nextID, SectionID: sectionID, Nama: in.Nama, Nominal: in.Nominal, Bulan: sec.Bulan}
	return nil
}

func (f *fakePlanning) UpdatePemasukan(ctx context.Context, id int64, in service.PemasukanInput) error {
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

func (f *fakePlanning) DeletePemasukan(ctx context.Context, id int64) error {
	if _, err := f.GetPemasukan(ctx, id); err != nil {
		return err
	}
	delete(f.pemasukan, id)
	return nil
}

func (f *fakePlanning) Terapkan(_ context.Context, bulan time.Time, templateID int64) error {
	f.lastTplID = templateID
	if _, err := f.get(bulan); err != nil {
		return err
	}
	return f.aksiErr
}

func (f *fakePlanning) Lepas(_ context.Context, bulan time.Time, templateID int64) error {
	f.lastTplID = templateID
	if _, err := f.get(bulan); err != nil {
		return err
	}
	return f.aksiErr
}

func (f *fakePlanning) HapusSection(_ context.Context, id int64) error {
	sec, ok := f.sections[id]
	switch {
	case !ok:
		return service.ErrSectionTidakAda
	case !sec.Event():
		return service.ValidationError{Pesan: "Section bulanan tidak bisa dihapus."}
	case f.aksiErr != nil:
		return f.aksiErr
	}
	delete(f.sections, id)
	return nil
}

func (f *fakePlanning) GetItem(_ context.Context, id int64) (service.PlanningItem, error) {
	it, ok := f.items[id]
	if !ok {
		return it, service.ErrItemTidakAda
	}
	return it, nil
}

func (f *fakePlanning) simpan(it service.PlanningItem, in service.PlanningItemInput) (service.PlanningItem, error) {
	f.lastIn = in
	if in.Nominal <= 0 {
		return it, service.ValidationError{Pesan: "Nominal rencana harus lebih dari 0."}
	}
	it.Nama, it.Jenis, it.Nominal = in.Nama, in.Jenis, in.Nominal
	it.Grup = repository.NullPlanningItemGrup{PlanningItemGrup: in.Grup, Valid: in.Grup != ""}
	it.KategoriID = sql.NullInt64{Int64: in.KategoriID, Valid: in.KategoriID != 0}
	it.RekeningTujuanID = sql.NullInt64{Int64: in.RekeningTujuanID, Valid: in.RekeningTujuanID != 0}
	f.items[it.ID] = it
	return it, nil
}

func (f *fakePlanning) CreateItem(ctx context.Context, sectionID int64, in service.PlanningItemInput) (service.PlanningItem, error) {
	sec, err := f.GetSection(ctx, sectionID)
	if err != nil {
		return service.PlanningItem{}, err
	}
	f.nextID++
	return f.simpan(service.PlanningItem{ID: f.nextID, SectionID: sec.ID, TipeSection: sec.Tipe, Bulan: sec.Bulan}, in)
}

func (f *fakePlanning) UpdateItem(ctx context.Context, id int64, in service.PlanningItemInput) (service.PlanningItem, error) {
	it, err := f.GetItem(ctx, id)
	if err != nil {
		return it, err
	}
	if it.TransaksiID.Valid {
		return it, service.ErrItemTercentang
	}
	return f.simpan(it, in)
}

func (f *fakePlanning) DeleteItem(ctx context.Context, id int64) error {
	it, err := f.GetItem(ctx, id)
	if err != nil {
		return err
	}
	if it.TransaksiID.Valid {
		return service.ErrItemTercentang
	}
	delete(f.items, id)
	return nil
}

// Centang: tolak transfer ke rekening yang sama & saldo kurang (dipaksa lewat centangErr).
func (f *fakePlanning) Centang(ctx context.Context, itemID int64, in service.CentangInput) (service.PlanningItem, error) {
	f.lastCentang = in
	it, err := f.GetItem(ctx, itemID)
	if err != nil {
		return it, err
	}
	if it.TransaksiID.Valid {
		return it, service.ErrItemTercentang
	}
	if in.RekeningID == it.RekeningTujuanID.Int64 {
		return it, service.ValidationError{Pesan: "Rekening asal dan tujuan tidak boleh sama."}
	}
	if f.centangErr != nil {
		return it, f.centangErr
	}
	it.TransaksiID = sql.NullInt64{Int64: 500, Valid: true}
	it.Realisasi = sql.NullInt64{Int64: in.Jumlah, Valid: true}
	f.items[itemID] = it
	return it, nil
}

func (f *fakePlanning) Uncheck(ctx context.Context, itemID int64) (service.PlanningItem, error) {
	it, err := f.GetItem(ctx, itemID)
	if err != nil {
		return it, err
	}
	if !it.TransaksiID.Valid {
		return it, service.ErrItemBelumTercentang
	}
	if f.centangErr != nil {
		return it, f.centangErr
	}
	it.TransaksiID, it.Realisasi = sql.NullInt64{}, sql.NullInt64{}
	f.items[itemID] = it
	return it, nil
}

// wantRingkasanOOB: respons berisi kartu ringkasan bulan & ringkasan section OOB dan total grup terbaru.
func wantRingkasanOOB(t *testing.T, body, section, grup, total string) {
	t.Helper()
	for _, want := range []string{
		`id="planning-ringkasan" class="card mt-6" hx-swap-oob="true"`,
		`id="section-` + section + `-ringkasan" class="mt-4" hx-swap-oob="true"`,
		`<span hx-swap-oob="innerHTML:#section-` + section + `-total-` + grup + `">` + total + `</span>`,
		// Grafik F20 ikut terkirim di elemen OOB: bar bulan + donut section bulanan.
		`data-chart="bar"`, `data-chart="donut"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("OOB %q tidak ada:\n%s", want, body)
		}
	}
}

var desember = time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)

func grup(g repository.PlanningItemGrup) repository.NullPlanningItemGrup {
	return repository.NullPlanningItemGrup{PlanningItemGrup: g, Valid: true}
}

// newPlanningRouter: planning Desember 2026 (id 1) dengan section bulanan 10 (baris pemasukan 30 "Gaji" 10jt;
// item 2 living pengeluaran, item 3 saving transfer sudah tercentang) dan section event 11 "Lebaran" (baris
// pemasukan 31 "THR" 5jt, dari template 7, item 5 "Baju").
func newPlanningRouter(t *testing.T) (http.Handler, *fakePlanning) {
	t.Helper()
	render, err := web.NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	bulanan := repository.PlanningSectionTipeBulanan
	event := repository.PlanningSectionTipeEvent
	pln := &fakePlanning{
		planning: map[string]repository.Planning{"2026-12": {ID: 1, Bulan: desember}},
		sections: map[int64]service.Section{
			10: {GetPlanningSectionRow: repository.GetPlanningSectionRow{ID: 10, PlanningID: 1, Tipe: bulanan, Nama: "Bulanan", Bulan: desember}},
			11: {GetPlanningSectionRow: repository.GetPlanningSectionRow{ID: 11, PlanningID: 1, Tipe: event, Nama: "Lebaran", Bulan: desember,
				TemplateID: sql.NullInt64{Int64: 7, Valid: true}, NamaTemplate: sql.NullString{String: "Lebaran", Valid: true}}},
		},
		items: map[int64]service.PlanningItem{
			2: {ID: 2, SectionID: 10, TipeSection: bulanan, Nama: "Bayar kontrakan", Grup: grup(repository.PlanningItemGrupLiving), Jenis: repository.PlanningItemJenisPengeluaran,
				KategoriID: sql.NullInt64{Int64: 2, Valid: true}, Nominal: 2_500_000, NamaKategori: sql.NullString{String: "Makan", Valid: true}, Bulan: desember},
			3: {ID: 3, SectionID: 10, TipeSection: bulanan, Nama: "Tabungan", Grup: grup(repository.PlanningItemGrupSaving), Jenis: repository.PlanningItemJenisTransfer,
				RekeningTujuanID: sql.NullInt64{Int64: 2, Valid: true}, Nominal: 1_000_000, NamaBankTujuan: sql.NullString{String: "BNI", Valid: true},
				TransaksiID: sql.NullInt64{Int64: 77, Valid: true}, Bulan: desember},
			5: {ID: 5, SectionID: 11, TipeSection: event, Nama: "Baju", Jenis: repository.PlanningItemJenisPengeluaran,
				KategoriID: sql.NullInt64{Int64: 2, Valid: true}, Nominal: 1_500_000, NamaKategori: sql.NullString{String: "Makan", Valid: true}, Bulan: desember},
		},
		pemasukan: map[int64]service.PemasukanPlanning{
			30: {ID: 30, SectionID: 10, Nama: "Gaji", Nominal: 10_000_000, Bulan: desember},
			31: {ID: 31, SectionID: 11, Nama: "THR", Nominal: 5_000_000, Bulan: desember},
		},
		nextID:   20,
		template: newFakeTemplate(),
	}
	rek := newFakeRekening()
	rek.data[1] = repository.Rekening{ID: 1, NamaBank: "BCA"}
	rek.data[2] = repository.Rekening{ID: 2, NamaBank: "BNI"}
	kat := newFakeKategori()
	kat.data[1] = repository.Kategori{ID: 1, Nama: "Gaji", Jenis: repository.KategoriJenisPemasukan}
	kat.data[2] = repository.Kategori{ID: 2, Nama: "Makan", Jenis: repository.KategoriJenisPengeluaran}
	return NewRouter(Deps{DB: fakePinger{}, Auth: &fakeAuth{}, Rekening: rek, Kategori: kat,
		Transaksi: &fakeTransaksi{data: map[int64]repository.Transaksi{}}, Planning: pln, Template: pln.template, Render: render, RateLimit: tanpaLimit(render)}), pln
}

func TestPlanningDefaultBulanDepan(t *testing.T) {
	h, _ := newPlanningRouter(t)
	rec := do(h, http.MethodGet, "/planning", nil, withSession)
	want := "/planning/" + service.AwalBulan(time.Now()).AddDate(0, 1, 0).Format("2006-01")
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != want {
		t.Errorf("got %d Location=%q, mau 303 %s", rec.Code, rec.Header().Get("Location"), want)
	}
}

func TestPlanningBulanTidakValid(t *testing.T) {
	h, _ := newPlanningRouter(t)
	for _, p := range []string{"/planning/desember", "/planning/2026-13", "/planning/2026-1", "/planning/2026-12-01"} {
		if rec := do(h, http.MethodGet, p, nil, withSession); rec.Code != http.StatusNotFound {
			t.Errorf("%s: got %d, mau 404", p, rec.Code)
		}
	}
}

func TestHalamanPlanning(t *testing.T) {
	h, _ := newPlanningRouter(t)

	t.Run("section bulanan per grup, lalu section event", func(t *testing.T) {
		body := do(h, http.MethodGet, "/planning/2026-12", nil, withSession).Body.String()
		for _, want := range []string{
			`href="/planning" class="nav-item aktif"`, "Desember 2026", `href="/planning/2026-11"`, `href="/planning/2027-01"`,
			`<a class="nav-item aktif" href="/planning/2026-12">Desember 2026</a>`,
			`id="section-10"`, `<span class="chip chip-bulanan">Bulanan</span>`, `id="section-10-grup-living"`, `id="section-10-grup-playing"`, `id="section-10-grup-saving"`,
			`id="section-11"`, `<span class="chip chip-event">Event</span>`, `id="section-11-item"`, "Template: Lebaran",
			"Bayar kontrakan", "Transfer ke BNI", "Baju",
			`hx-get="/planning/section/10/item/new"`, `hx-get="/planning/section/11/item/new"`, `hx-put="/planning/section/10"`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("tidak ada %q", want)
			}
		}
		bulanan := body[strings.Index(body, `id="section-10"`):strings.Index(body, `id="section-11"`)]
		living := bulanan[strings.Index(bulanan, `id="section-10-grup-living"`):strings.Index(bulanan, `id="section-10-grup-playing"`)]
		if !strings.Contains(living, "Bayar kontrakan") || strings.Contains(living, "Tabungan") || strings.Contains(bulanan, "Baju") {
			t.Error("item tidak di section/grupnya")
		}
		event := body[strings.Index(body, `id="section-11"`):]
		if strings.Contains(event, "chip-living") || strings.Contains(event, `id="section-11-grup-`) {
			t.Error("section event menampilkan grup")
		}
	})

	t.Run("item tercentang tanpa tombol edit/hapus", func(t *testing.T) {
		body := do(h, http.MethodGet, "/planning/2026-12", nil, withSession).Body.String()
		if !strings.Contains(body, `hx-get="/planning/item/2/edit"`) || strings.Contains(body, `hx-get="/planning/item/3/edit"`) ||
			strings.Contains(body, `data-hapus-url="/planning/item/3"`) {
			t.Error("tombol edit/hapus item tercentang masih tampil (atau item biasa tidak)")
		}
	})

	t.Run("bulan lalu/sekarang/depan tanpa planning: form buat", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		clear(pln.planning)
		for _, b := range []time.Time{time.Now().AddDate(0, -1, 0), time.Now(), time.Now().AddDate(0, 1, 0)} {
			body := do(h, http.MethodGet, "/planning/"+b.Format("2006-01"), nil, withSession).Body.String()
			if !strings.Contains(body, `hx-post="/planning/`+b.Format("2006-01")+`"`) {
				t.Errorf("%s: form buat planning tidak ada", b.Format("2006-01"))
			}
		}
	})
}

func TestBuatPlanningHandler(t *testing.T) {
	t.Run("pilihan sumber: default terpilih, bulan lalu hanya kalau ada planning", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		isiTemplate(pln.template)
		body := do(h, http.MethodGet, "/planning/2027-01", nil, withSession).Body.String()
		for _, want := range []string{`name="sumber" value="default" checked>Template default: Normal`, `name="sumber" value="template" >Template bulanan lain`,
			`name="sumber" value="bulan_lalu" >Duplikat dari Desember 2026`, `name="sumber" value="kosong" >Kosong`,
			`<option value="101">Normal · Rp 12.000.000 · 1 item</option>`} {
			if !strings.Contains(body, want) {
				t.Errorf("tidak ada %q", want)
			}
		}
		if strings.Contains(body, "Lebaran Template") {
			t.Error("template event muncul di pilihan template bulanan")
		}
		body = do(h, http.MethodGet, "/planning/2027-03", nil, withSession).Body.String()
		if strings.Contains(body, `value="bulan_lalu"`) {
			t.Error("opsi duplikat bulan lalu tampil padahal bulan lalu tidak punya planning")
		}
	})

	t.Run("tanpa template: hanya kosong (terpilih)", func(t *testing.T) {
		h, _ := newPlanningRouter(t)
		body := do(h, http.MethodGet, "/planning/2030-01", nil, withSession).Body.String()
		if !strings.Contains(body, `name="sumber" value="kosong" checked>Kosong`) || strings.Contains(body, `value="default"`) || strings.Contains(body, `name="template_id"`) {
			t.Error("pilihan sumber salah tanpa template")
		}
	})

	t.Run("htmx sukses", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		rec := do(h, http.MethodPost, "/planning/2027-01", url.Values{"sumber": {"template"}, "template_id": {"101"}}, withSession, withHTMX)
		if rec.Code != http.StatusOK || rec.Header().Get("HX-Redirect") != "/planning/2027-01" {
			t.Errorf("got %d HX-Redirect=%q", rec.Code, rec.Header().Get("HX-Redirect"))
		}
		if pln.lastSumber != service.SumberTemplate || pln.lastTplID != 101 {
			t.Errorf("sumber=%q template=%d", pln.lastSumber, pln.lastTplID)
		}
	})

	t.Run("form biasa redirect", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		rec := do(h, http.MethodPost, "/planning/2027-01", url.Values{"sumber": {"bulan_lalu"}}, withSession)
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/planning/2027-01" || pln.lastSumber != service.SumberBulanLalu {
			t.Errorf("got %d Location=%q sumber=%q", rec.Code, rec.Header().Get("Location"), pln.lastSumber)
		}
	})

	for _, tt := range []struct{ name, bulan, sumber, want string }{
		{"sumber kosong", "2027-01", "", "Pilih sumber planning."},
		{"template tanpa pilihan", "2027-01", "template", "Pilih template bulanan."},
		{"sudah ada", "2026-12", "kosong", "Planning bulan ini sudah ada."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h, _ := newPlanningRouter(t)
			rec := do(h, http.MethodPost, "/planning/"+tt.bulan, url.Values{"sumber": {tt.sumber}}, withSession, withHTMX)
			if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#pesan-buat" || !strings.Contains(rec.Body.String(), tt.want) {
				t.Errorf("got %d retarget=%q\n%s", rec.Code, rec.Header().Get("HX-Retarget"), rec.Body.String())
			}
		})
	}

	t.Run("gagal tanpa JS: halaman dengan pesan & pilihan tetap", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		isiTemplate(pln.template)
		rec := do(h, http.MethodPost, "/planning/2027-01", url.Values{"sumber": {"template"}}, withSession)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Pilih template bulanan.") ||
			!strings.Contains(rec.Body.String(), `value="template" checked`) {
			t.Errorf("got %d", rec.Code)
		}
	})
}

func TestUbahSectionHandler(t *testing.T) {
	h, pln := newPlanningRouter(t)
	// Form Atur section hanya nama (F19): pemasukan lewat baris pemasukan.
	body := do(h, http.MethodGet, "/planning/2026-12", nil, withSession).Body.String()
	if !strings.Contains(body, `id="section-10-nama"`) || strings.Contains(body, `name="pemasukan"`) {
		t.Error("form section masih punya input pemasukan")
	}
	rec := do(h, http.MethodPut, "/planning/section/10", url.Values{"nama": {"Rutin"}}, withSession, withHTMX)
	if rec.Code != http.StatusOK || rec.Header().Get("HX-Redirect") != "/planning/2026-12" || pln.sections[10].Nama != "Rutin" {
		t.Errorf("got %d HX-Redirect=%q", rec.Code, rec.Header().Get("HX-Redirect"))
	}

	rec = do(h, http.MethodPut, "/planning/section/11", url.Values{"nama": {" "}}, withSession, withHTMX)
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#pesan-section-11" || !strings.Contains(rec.Body.String(), "Nama wajib diisi.") {
		t.Errorf("nama kosong: got %d retarget=%q\n%s", rec.Code, rec.Header().Get("HX-Retarget"), rec.Body.String())
	}
	if rec := do(h, http.MethodPut, "/planning/section/99", url.Values{"nama": {"X"}}, withSession, withHTMX); rec.Code != http.StatusNotFound {
		t.Errorf("tidak ada: got %d, mau 404", rec.Code)
	}
}

func TestTambahEventHandler(t *testing.T) {
	t.Run("form: pilihan template event + event baru", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		isiTemplate(pln.template)
		body := do(h, http.MethodGet, "/planning/2026-12", nil, withSession).Body.String()
		for _, want := range []string{`hx-post="/planning/2026-12/event"`, `name="template_id" value="104">Lebaran Template`, `name="template_id" value="" checked>Event baru`} {
			if !strings.Contains(body, want) {
				t.Errorf("tidak ada %q", want)
			}
		}
		if strings.Contains(body, `id="event-pemasukan"`) {
			t.Error("form event ad-hoc masih punya input pemasukan")
		}
	})

	t.Run("dari template event", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		rec := do(h, http.MethodPost, "/planning/2026-12/event", url.Values{"template_id": {"104"}, "nama": {""}}, withSession, withHTMX)
		if rec.Header().Get("HX-Redirect") != "/planning/2026-12" || pln.lastEvent != (service.EventInput{TemplateID: 104}) {
			t.Errorf("got %d HX-Redirect=%q event=%+v", rec.Code, rec.Header().Get("HX-Redirect"), pln.lastEvent)
		}
	})

	t.Run("ad-hoc", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		rec := do(h, http.MethodPost, "/planning/2026-12/event", url.Values{"template_id": {""}, "nama": {"Servis motor"}}, withSession, withHTMX)
		if rec.Header().Get("HX-Redirect") != "/planning/2026-12" || pln.lastEvent != (service.EventInput{Nama: "Servis motor"}) {
			t.Errorf("got %d event=%+v", rec.Code, pln.lastEvent)
		}
	})

	t.Run("ditolak", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		pln.aksiErr = service.ValidationError{Pesan: `Template "Lebaran" sudah diterapkan di bulan ini.`}
		rec := do(h, http.MethodPost, "/planning/2026-12/event", url.Values{"template_id": {"7"}}, withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#pesan-event" || !strings.Contains(rec.Body.String(), "sudah diterapkan di bulan ini.") {
			t.Errorf("got %d\n%s", rec.Code, rec.Body.String())
		}
		if rec := do(h, http.MethodPost, "/planning/2030-01/event", url.Values{"nama": {"X"}}, withSession, withHTMX); rec.Code != http.StatusNotFound {
			t.Errorf("planning tidak ada: got %d", rec.Code)
		}
	})
}

func TestTerapkanLepasTemplateHandler(t *testing.T) {
	t.Run("terapkan template bulanan", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		isiTemplate(pln.template)
		body := do(h, http.MethodGet, "/planning/2026-12", nil, withSession).Body.String()
		if !strings.Contains(body, `hx-post="/planning/2026-12/template"`) {
			t.Error("form terapkan template tidak tampil di section bulanan tanpa template")
		}
		rec := do(h, http.MethodPost, "/planning/2026-12/template", url.Values{"template_id": {"101"}}, withSession, withHTMX)
		if rec.Header().Get("HX-Redirect") != "/planning/2026-12" || pln.lastTplID != 101 {
			t.Errorf("got %d HX-Redirect=%q", rec.Code, rec.Header().Get("HX-Redirect"))
		}
		pln.aksiErr = service.ValidationError{Pesan: "Bulan ini sudah memakai template bulanan. Lepas template itu dulu untuk ganti."}
		rec = do(h, http.MethodPost, "/planning/2026-12/template", url.Values{"template_id": {"103"}}, withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#pesan-terapkan" {
			t.Errorf("ditolak: got %d retarget=%q", rec.Code, rec.Header().Get("HX-Retarget"))
		}
	})

	t.Run("tombol lepas: bulanan bertemplate & event bertemplate; hapus event ad-hoc", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		sec := pln.sections[10]
		sec.TerapanTemplateID = sql.NullInt64{Int64: 101, Valid: true}
		sec.NamaTemplate = sql.NullString{String: "Normal", Valid: true}
		pln.sections[10] = sec
		pln.sections[12] = service.Section{GetPlanningSectionRow: repository.GetPlanningSectionRow{ID: 12, PlanningID: 1, Tipe: repository.PlanningSectionTipeEvent, Nama: "Servis", Bulan: desember}}
		body := do(h, http.MethodGet, "/planning/2026-12", nil, withSession).Body.String()
		for _, want := range []string{`data-hapus-url="/planning/section/10/template"`, `data-hapus-url="/planning/section/11/template"`, `data-hapus-url="/planning/section/12"`, "Hapus event"} {
			if !strings.Contains(body, want) {
				t.Errorf("tidak ada %q", want)
			}
		}
		if strings.Contains(body, `hx-post="/planning/2026-12/template"`) || strings.Contains(body, `data-hapus-url="/planning/section/12/template"`) {
			t.Error("form terapkan tampil padahal section bulanan sudah memakai template / event ad-hoc punya tombol lepas")
		}
	})

	t.Run("lepas", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		// Event: template asal section.
		rec := do(h, http.MethodDelete, "/planning/section/11/template", nil, withSession, withHTMX)
		if rec.Header().Get("HX-Redirect") != "/planning/2026-12" || pln.lastTplID != 7 {
			t.Errorf("got %d HX-Redirect=%q", rec.Code, rec.Header().Get("HX-Redirect"))
		}
		// Bulanan: template yang diterapkan.
		sec := pln.sections[10]
		sec.TerapanTemplateID = sql.NullInt64{Int64: 101, Valid: true}
		pln.sections[10] = sec
		do(h, http.MethodDelete, "/planning/section/10/template", nil, withSession, withHTMX)
		if pln.lastTplID != 101 {
			t.Errorf("lepas bulanan: template = %d, mau 101", pln.lastTplID)
		}
		pln.aksiErr = service.ValidationError{Pesan: "Template tidak bisa dilepas: ada item dari template ini yang sudah dicentang. Batalkan centangnya dulu."}
		rec = do(h, http.MethodDelete, "/planning/section/11/template", nil, withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#pesan-konfirmasi" || !strings.Contains(rec.Body.String(), "sudah dicentang") {
			t.Errorf("ditolak: got %d\n%s", rec.Code, rec.Body.String())
		}
		pln.aksiErr = nil
		pln.sections[12] = service.Section{GetPlanningSectionRow: repository.GetPlanningSectionRow{ID: 12, PlanningID: 1, Tipe: repository.PlanningSectionTipeEvent, Nama: "Servis", Bulan: desember}}
		if rec := do(h, http.MethodDelete, "/planning/section/12/template", nil, withSession, withHTMX); rec.Code != http.StatusNotFound {
			t.Errorf("section tanpa template: got %d, mau 404", rec.Code)
		}
		if rec := do(h, http.MethodDelete, "/planning/section/99/template", nil, withSession, withHTMX); rec.Code != http.StatusNotFound {
			t.Errorf("section tidak ada: got %d, mau 404", rec.Code)
		}
	})

	t.Run("hapus event", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		rec := do(h, http.MethodDelete, "/planning/section/11", nil, withSession, withHTMX)
		if rec.Header().Get("HX-Redirect") != "/planning/2026-12" {
			t.Errorf("got %d HX-Redirect=%q", rec.Code, rec.Header().Get("HX-Redirect"))
		}
		if _, ok := pln.sections[11]; ok {
			t.Error("tidak terhapus")
		}
		rec = do(h, http.MethodDelete, "/planning/section/10", nil, withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Section bulanan tidak bisa dihapus.") {
			t.Errorf("bulanan: got %d\n%s", rec.Code, rec.Body.String())
		}
	})
}

func TestHapusPlanningHandler(t *testing.T) {
	t.Run("ada item tercentang", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		rec := do(h, http.MethodDelete, "/planning/2026-12", nil, withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#pesan-konfirmasi" ||
			!strings.Contains(rec.Body.String(), "Planning punya item yang sudah tercentang, tidak bisa dihapus.") {
			t.Errorf("got %d\n%s", rec.Code, rec.Body.String())
		}
		if _, ok := pln.planning["2026-12"]; !ok {
			t.Error("ikut terhapus")
		}
	})

	t.Run("tanpa item tercentang", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		delete(pln.items, 3)
		rec := do(h, http.MethodDelete, "/planning/2026-12", nil, withSession, withHTMX)
		if rec.Code != http.StatusOK || rec.Header().Get("HX-Redirect") != "/planning/2026-12" {
			t.Errorf("got %d HX-Redirect=%q", rec.Code, rec.Header().Get("HX-Redirect"))
		}
		if _, ok := pln.planning["2026-12"]; ok {
			t.Error("tidak terhapus")
		}
	})
}

func TestFormItemPlanning(t *testing.T) {
	h, _ := newPlanningRouter(t)

	body := do(h, http.MethodGet, "/planning/section/10/item/new?grup=saving", nil, withSession, withHTMX).Body.String()
	for _, want := range []string{`hx-post="/planning/section/10/item"`, `value="saving" checked`, `value="pengeluaran" checked`, ">Makan<", ">BCA<", ">BNI<",
		`hx-post="/kategori/cepat"`, `name="kategori_jenis" value="pengeluaran"`} {
		if !strings.Contains(body, want) {
			t.Errorf("form baru: tidak ada %q", want)
		}
	}
	if strings.Contains(body, ">Gaji<") || !isFragment(body) {
		t.Error("form baru menampilkan kategori pemasukan / bukan fragment")
	}

	t.Run("form item event: tanpa grup, pilihan jenis pengeluaran/transfer", func(t *testing.T) {
		body := do(h, http.MethodGet, "/planning/section/11/item/new?grup=living", nil, withSession, withHTMX).Body.String()
		if !strings.Contains(body, `hx-post="/planning/section/11/item"`) || !strings.Contains(body, `name="jenis" value="pengeluaran" checked`) ||
			!strings.Contains(body, `name="jenis" value="transfer" >`) || strings.Contains(body, `name="grup"`) || !strings.Contains(body, `name="rekening_tujuan_id"`) {
			t.Errorf("form event:\n%s", body)
		}
		body = do(h, http.MethodGet, "/planning/item/5/edit", nil, withSession, withHTMX).Body.String()
		if !strings.Contains(body, `hx-put="/planning/item/5"`) || strings.Contains(body, `name="grup"`) {
			t.Errorf("form edit event:\n%s", body)
		}
	})

	body = do(h, http.MethodGet, "/planning/item/2/edit", nil, withSession, withHTMX).Body.String()
	for _, want := range []string{`hx-put="/planning/item/2"`, `value="Bayar kontrakan"`, `value="2500000"`, `value="living" checked`, `<option value="2" selected>Makan</option>`} {
		if !strings.Contains(body, want) {
			t.Errorf("form edit: tidak ada %q", want)
		}
	}
	if rec := do(h, http.MethodGet, "/planning/item/99/edit", nil, withSession, withHTMX); rec.Code != http.StatusNotFound {
		t.Errorf("edit tidak ada: got %d", rec.Code)
	}
	if rec := do(h, http.MethodGet, "/planning/section/99/item/new", nil, withSession, withHTMX); rec.Code != http.StatusNotFound {
		t.Errorf("section tidak ada: got %d", rec.Code)
	}
	if rec := do(h, http.MethodGet, "/planning/section/10/item/new", nil, withSession); rec.Code != http.StatusOK || isFragment(rec.Body.String()) {
		t.Errorf("form tanpa JS: got %d", rec.Code)
	}
}

func formItem(grup, jenis, kategori, rekening, nominal string) url.Values {
	return url.Values{"nama": {"Listrik"}, "grup": {grup}, "jenis": {jenis}, "kategori_id": {kategori},
		"rekening_tujuan_id": {rekening}, "nominal": {nominal}, "catatan": {""}}
}

func TestTambahItemPlanningHandler(t *testing.T) {
	t.Run("pengeluaran masuk ke grupnya", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		rec := do(h, http.MethodPost, "/planning/section/10/item", formItem("playing", "pengeluaran", "2", "1", "300000"), withSession, withHTMX)
		if rec.Code != http.StatusOK || rec.Header().Get("HX-Retarget") != "#section-10-grup-playing" || rec.Header().Get("HX-Reswap") != "beforeend" ||
			!strings.Contains(rec.Body.String(), `id="planning-item-21"`) {
			t.Errorf("got %d retarget=%q\n%s", rec.Code, rec.Header().Get("HX-Retarget"), rec.Body.String())
		}
		wantSuksesModal(t, rec, "Item planning disimpan.")
		// Rekening tujuan dari form diabaikan untuk jenis pengeluaran.
		if pln.lastIn.KategoriID != 2 || pln.lastIn.RekeningTujuanID != 0 || pln.lastIn.Nominal != 300_000 {
			t.Errorf("input = %+v", pln.lastIn)
		}
	})

	t.Run("item event masuk ke list section", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		in := formItem("", "pengeluaran", "2", "", "200000")
		rec := do(h, http.MethodPost, "/planning/section/11/item", in, withSession, withHTMX)
		if rec.Code != http.StatusOK || rec.Header().Get("HX-Retarget") != "#section-11-item" || pln.lastIn.Grup != "" {
			t.Errorf("got %d retarget=%q input=%+v", rec.Code, rec.Header().Get("HX-Retarget"), pln.lastIn)
		}
		if !strings.Contains(rec.Body.String(), `id="section-11-ringkasan" class="mt-4" hx-swap-oob="true"`) ||
			!strings.Contains(rec.Body.String(), `<p hx-swap-oob="innerHTML:#section-11-total">Rp 1.700.000</p>`) {
			t.Errorf("ringkasan event OOB tidak ada:\n%s", rec.Body.String())
		}
	})

	t.Run("item event transfer", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		rec := do(h, http.MethodPost, "/planning/section/11/item", formItem("", "transfer", "2", "1", "500000"), withSession, withHTMX)
		if rec.Code != http.StatusOK || rec.Header().Get("HX-Retarget") != "#section-11-item" || pln.lastIn.Grup != "" ||
			pln.lastIn.Jenis != repository.PlanningItemJenisTransfer || pln.lastIn.RekeningTujuanID != 1 || pln.lastIn.KategoriID != 0 {
			t.Errorf("got %d retarget=%q input=%+v", rec.Code, rec.Header().Get("HX-Retarget"), pln.lastIn)
		}
	})

	t.Run("transfer: kategori dari form diabaikan", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		do(h, http.MethodPost, "/planning/section/10/item", formItem("saving", "transfer", "2", "1", "1000000"), withSession, withHTMX)
		if pln.lastIn.Jenis != repository.PlanningItemJenisTransfer || pln.lastIn.RekeningTujuanID != 1 || pln.lastIn.KategoriID != 0 {
			t.Errorf("input = %+v", pln.lastIn)
		}
	})

	for _, tt := range []struct{ name, nominal, want string }{
		{"nominal kosong", "", "Nominal rencana wajib diisi."},
		{"nominal desimal", "1.5", "Nominal rencana harus bilangan bulat Rupiah tanpa desimal."},
		{"nominal 0", "0", "Nominal rencana harus lebih dari 0."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h, pln := newPlanningRouter(t)
			rec := do(h, http.MethodPost, "/planning/section/10/item", formItem("living", "pengeluaran", "2", "", tt.nominal), withSession, withHTMX)
			if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#pesan-form" || !strings.Contains(rec.Body.String(), tt.want) {
				t.Errorf("got %d\n%s", rec.Code, rec.Body.String())
			}
			if len(pln.items) != 3 {
				t.Error("tersimpan padahal invalid")
			}
		})
	}

	t.Run("section tidak ada", func(t *testing.T) {
		h, _ := newPlanningRouter(t)
		if rec := do(h, http.MethodPost, "/planning/section/99/item", formItem("living", "pengeluaran", "2", "", "1"), withSession, withHTMX); rec.Code != http.StatusNotFound {
			t.Errorf("got %d, mau 404", rec.Code)
		}
	})
}

func TestEditHapusItemPlanningHandler(t *testing.T) {
	t.Run("edit grup sama: baris di-swap", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		rec := do(h, http.MethodPut, "/planning/item/2", formItem("living", "pengeluaran", "2", "", "2600000"), withSession, withHTMX)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Rp 2.600.000") || rec.Header().Get("HX-Refresh") != "" {
			t.Errorf("got %d\n%s", rec.Code, rec.Body.String())
		}
		wantSuksesModal(t, rec, "Item planning disimpan.")
		if pln.items[2].Nominal != 2_600_000 {
			t.Error("tidak tersimpan")
		}
	})

	t.Run("edit pindah grup: halaman dimuat ulang", func(t *testing.T) {
		h, _ := newPlanningRouter(t)
		rec := do(h, http.MethodPut, "/planning/item/2", formItem("playing", "pengeluaran", "2", "", "1"), withSession, withHTMX)
		if rec.Header().Get("HX-Refresh") != "true" {
			t.Errorf("HX-Refresh = %q", rec.Header().Get("HX-Refresh"))
		}
	})

	t.Run("edit item tercentang ditolak", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		rec := do(h, http.MethodPut, "/planning/item/3", formItem("saving", "transfer", "", "2", "5"), withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Item sudah tercentang, tidak bisa diedit atau dihapus.") {
			t.Errorf("got %d\n%s", rec.Code, rec.Body.String())
		}
		if pln.items[3].Nominal != 1_000_000 {
			t.Error("item tercentang berubah")
		}
	})

	t.Run("hapus", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		rec := do(h, http.MethodDelete, "/planning/item/2", nil, withSession, withHTMX)
		// Body hanya ringkasan OOB: baris item diganti kosong.
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `id="planning-item-2"`) {
			t.Errorf("got %d %q", rec.Code, rec.Body.String())
		}
		wantRingkasanOOB(t, rec.Body.String(), "10", "living", "Rp 0")
		wantSuksesModal(t, rec, "Item planning dihapus.")
		if _, ok := pln.items[2]; ok {
			t.Error("tidak terhapus")
		}
	})

	t.Run("hapus item tercentang ditolak", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		rec := do(h, http.MethodDelete, "/planning/item/3", nil, withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#pesan-konfirmasi" {
			t.Errorf("got %d retarget=%q", rec.Code, rec.Header().Get("HX-Retarget"))
		}
		if _, ok := pln.items[3]; !ok {
			t.Error("ikut terhapus")
		}
	})
}

func TestHapusRekeningKategoriDipakaiPlanning(t *testing.T) {
	hr, rek := newRekeningRouter(t)
	rek.deleteErr = service.ErrRekeningDipakaiPlanning
	rec := do(hr, http.MethodDelete, "/rekening/1", nil, withSession, withHTMX)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Rekening masih dipakai di planning atau template planning, tidak bisa dihapus.") {
		t.Errorf("rekening: got %d\n%s", rec.Code, rec.Body.String())
	}

	hk, kat := newKategoriRouter(t)
	kat.deleteErr = service.ErrKategoriDipakaiPlanning
	rec = do(hk, http.MethodDelete, "/kategori/1", nil, withSession, withHTMX)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Kategori masih dipakai di planning atau template planning, tidak bisa dihapus.") {
		t.Errorf("kategori: got %d\n%s", rec.Code, rec.Body.String())
	}
}

func TestRingkasanPlanningHandler(t *testing.T) {
	t.Run("halaman: ringkasan bulan, section bulanan per grup, section event", func(t *testing.T) {
		h, _ := newPlanningRouter(t)
		body := do(h, http.MethodGet, "/planning/2026-12", nil, withSession).Body.String()
		bulan := body[strings.Index(body, `id="planning-ringkasan"`):strings.Index(body, `id="section-10"`)]
		// Bulan: pemasukan 10jt + 5jt, rencana 3,5jt + 1,5jt.
		for _, want := range []string{"Pemasukan bulan ini", "Rp 15.000.000", "Rp 5.000.000", "Rp 10.000.000"} {
			if !strings.Contains(bulan, want) {
				t.Errorf("ringkasan bulan: tidak ada %q", want)
			}
		}
		for _, want := range []string{`id="section-10-total-living" class="text-body-sm font-semibold tabular-nums">Rp 2.500.000</span>`,
			`id="section-10-total-saving" class="text-body-sm font-semibold tabular-nums">Rp 1.000.000</span>`, `id="section-10-total" class="text-body-sm font-semibold tabular-nums">Rp 3.500.000</p>`,
			`id="section-10-ringkasan"`, `data-chart="donut"`, `<span class="dot dot-living"></span>living - · Rp 2.500.000`, `<span class="dot dot-sisa"></span>Sisa - · Rp 6.500.000`,
			`id="section-11-ringkasan"`, "Pemasukan Rp 5.000.000 · Rencana Rp 1.500.000 · Sisa <span class=\"\">Rp 3.500.000</span>"} {
			if !strings.Contains(body, want) {
				t.Errorf("tidak ada %q", want)
			}
		}
		if !strings.Contains(bulan, `data-chart="bar"`) {
			t.Error("ringkasan bulan tanpa bar Pemasukan vs Rencana")
		}
		event := body[strings.Index(body, `id="section-11-ringkasan"`):]
		if strings.Contains(event[:strings.Index(event, "</div>")], `data-chart="donut"`) {
			t.Error("section event punya donut")
		}
		if strings.Contains(body, "Rencana melebihi pemasukan") {
			t.Error("peringatan over tampil padahal tidak over")
		}
	})

	t.Run("tambah item: ringkasan & total grup lewat OOB, peringatan saat over", func(t *testing.T) {
		h, _ := newPlanningRouter(t)
		rec := do(h, http.MethodPost, "/planning/section/10/item", formItem("playing", "pengeluaran", "2", "", "7000000"), withSession, withHTMX)
		body := rec.Body.String()
		wantRingkasanOOB(t, body, "10", "playing", "Rp 7.000.000")
		if !strings.Contains(body, `id="planning-item-21"`) || !strings.Contains(body, "Rencana melebihi pemasukan Rp 500.000") {
			t.Errorf("respons:\n%s", body)
		}
	})

	t.Run("event over", func(t *testing.T) {
		h, _ := newPlanningRouter(t)
		rec := do(h, http.MethodPost, "/planning/section/11/item", formItem("", "pengeluaran", "2", "", "4000000"), withSession, withHTMX)
		if !strings.Contains(rec.Body.String(), `Sisa <span class="text-error">−Rp 500.000</span>`) || !strings.Contains(rec.Body.String(), "Rencana melebihi pemasukan Rp 500.000") {
			t.Errorf("respons:\n%s", rec.Body.String())
		}
	})

	t.Run("edit item", func(t *testing.T) {
		h, _ := newPlanningRouter(t)
		rec := do(h, http.MethodPut, "/planning/item/2", formItem("living", "pengeluaran", "2", "", "3000000"), withSession, withHTMX)
		wantRingkasanOOB(t, rec.Body.String(), "10", "living", "Rp 3.000.000")
	})

	t.Run("centang & uncheck", func(t *testing.T) {
		h, _ := newPlanningRouter(t)
		rec := do(h, http.MethodPost, "/planning/item/2/centang", formCentang("1", "100", "", "2026-12-05"), withSession, withHTMX)
		wantRingkasanOOB(t, rec.Body.String(), "10", "living", "Rp 2.500.000")
		rec = do(h, http.MethodDelete, "/planning/item/3/centang", nil, withSession, withHTMX)
		wantRingkasanOOB(t, rec.Body.String(), "10", "saving", "Rp 1.000.000")
	})
}

func TestPemasukanPlanningHandler(t *testing.T) {
	t.Run("halaman: daftar pemasukan per section", func(t *testing.T) {
		h, _ := newPlanningRouter(t)
		body := do(h, http.MethodGet, "/planning/2026-12", nil, withSession).Body.String()
		for _, want := range []string{`id="section-10-pemasukan"`, `id="section-10-pemasukan-30"`, "Gaji", `id="section-11-pemasukan-31"`, "THR",
			`hx-get="/planning/section/10/pemasukan/new"`, `hx-get="/planning/pemasukan/30/edit"`, `data-hapus-url="/planning/pemasukan/31"`} {
			if !strings.Contains(body, want) {
				t.Errorf("tidak ada %q", want)
			}
		}
	})

	t.Run("form tambah", func(t *testing.T) {
		h, _ := newPlanningRouter(t)
		body := do(h, http.MethodGet, "/planning/section/10/pemasukan/new", nil, withSession, withHTMX).Body.String()
		if !strings.Contains(body, `hx-post="/planning/section/10/pemasukan"`) || !strings.Contains(body, `hx-target="#section-10-pemasukan"`) || strings.Contains(body, "<html") {
			t.Errorf("form htmx:\n%s", body)
		}
		body = do(h, http.MethodGet, "/planning/section/10/pemasukan/new", nil, withSession).Body.String()
		if !strings.Contains(body, `<dialog class="modal" open>`) || !strings.Contains(body, `action="/planning/section/10/pemasukan"`) {
			t.Error("tanpa htmx: bukan halaman dengan modal form")
		}
		if rec := do(h, http.MethodGet, "/planning/section/99/pemasukan/new", nil, withSession, withHTMX); rec.Code != http.StatusNotFound {
			t.Errorf("section tidak ada: got %d", rec.Code)
		}
	})

	t.Run("tambah: blok pemasukan + ringkasan bulan & section", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		rec := do(h, http.MethodPost, "/planning/section/10/pemasukan", url.Values{"nama": {"Freelance"}, "nominal": {"1000000"}}, withSession, withHTMX)
		body := rec.Body.String()
		if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("HX-Trigger"), "tutupModal") || pln.pemasukan[21].Nama != "Freelance" {
			t.Fatalf("got %d trigger=%q\n%s", rec.Code, rec.Header().Get("HX-Trigger"), body)
		}
		for _, want := range []string{`<div id="section-10-pemasukan">`, `id="section-10-pemasukan-21"`, "Rp 11.000.000",
			`id="planning-ringkasan" class="card mt-6" hx-swap-oob="true"`, "Rp 16.000.000",
			`id="section-10-ringkasan" class="mt-4" hx-swap-oob="true"`, "Pemasukan Rp 11.000.000", `data-chart="donut"`, `data-chart="bar"`} {
			if !strings.Contains(body, want) {
				t.Errorf("respons tidak ada %q", want)
			}
		}
		if rec := do(h, http.MethodPost, "/planning/section/10/pemasukan", url.Values{"nama": {"X"}, "nominal": {"1"}}, withSession); rec.Code != http.StatusSeeOther {
			t.Errorf("tanpa htmx: got %d, mau 303", rec.Code)
		}
	})

	for _, tt := range []struct{ name, nama, nominal, want string }{
		{"nama kosong", " ", "1", "Nama pemasukan wajib diisi."},
		{"nominal kosong", "Gaji", "", "Nominal pemasukan wajib diisi."},
		{"nominal desimal", "Gaji", "1.5", "Nominal pemasukan harus bilangan bulat Rupiah tanpa desimal."},
		{"nominal 0", "Gaji", "0", "Nominal pemasukan harus lebih dari 0."},
	} {
		t.Run("validasi "+tt.name, func(t *testing.T) {
			h, _ := newPlanningRouter(t)
			rec := do(h, http.MethodPost, "/planning/section/11/pemasukan", url.Values{"nama": {tt.nama}, "nominal": {tt.nominal}}, withSession, withHTMX)
			if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#pesan-form" || !strings.Contains(rec.Body.String(), tt.want) {
				t.Errorf("got %d retarget=%q\n%s", rec.Code, rec.Header().Get("HX-Retarget"), rec.Body.String())
			}
		})
	}

	t.Run("validasi tanpa htmx: halaman dengan form & pesan", func(t *testing.T) {
		h, _ := newPlanningRouter(t)
		rec := do(h, http.MethodPost, "/planning/section/10/pemasukan", url.Values{"nama": {""}, "nominal": {"1"}}, withSession)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `<dialog class="modal" open>`) || !strings.Contains(rec.Body.String(), "Nama pemasukan wajib diisi.") {
			t.Errorf("got %d", rec.Code)
		}
	})

	// Section 10 punya item tercentang (item 3): pemasukan tetap bisa diedit & dihapus.
	t.Run("edit & hapus", func(t *testing.T) {
		h, pln := newPlanningRouter(t)
		body := do(h, http.MethodGet, "/planning/pemasukan/30/edit", nil, withSession, withHTMX).Body.String()
		if !strings.Contains(body, `hx-put="/planning/pemasukan/30"`) || !strings.Contains(body, `value="Gaji"`) || !strings.Contains(body, `value="10000000"`) {
			t.Errorf("form edit:\n%s", body)
		}
		rec := do(h, http.MethodPut, "/planning/pemasukan/30", url.Values{"nama": {"Gaji naik"}, "nominal": {"11000000"}}, withSession, withHTMX)
		if rec.Code != http.StatusOK || pln.pemasukan[30].Nominal != 11_000_000 || !strings.Contains(rec.Body.String(), "Gaji naik") || !strings.Contains(rec.Body.String(), "Rp 16.000.000") {
			t.Errorf("edit: got %d\n%s", rec.Code, rec.Body.String())
		}
		rec = do(h, http.MethodDelete, "/planning/pemasukan/31", nil, withSession, withHTMX)
		body = rec.Body.String()
		if _, ada := pln.pemasukan[31]; ada || rec.Code != http.StatusOK || !strings.Contains(body, `<div id="section-11-pemasukan">`) ||
			strings.Contains(body, `id="section-11-pemasukan-31"`) || !strings.Contains(body, "Pemasukan Rp 0 · Rencana Rp 1.500.000") {
			t.Errorf("hapus: got %d\n%s", rec.Code, body)
		}
		for _, method := range []string{http.MethodPut, http.MethodDelete} {
			if rec := do(h, method, "/planning/pemasukan/999", url.Values{"nama": {"X"}, "nominal": {"1"}}, withSession, withHTMX); rec.Code != http.StatusNotFound {
				t.Errorf("%s tidak ada: got %d", method, rec.Code)
			}
		}
		if rec := do(h, http.MethodGet, "/planning/pemasukan/999/edit", nil, withSession, withHTMX); rec.Code != http.StatusNotFound {
			t.Errorf("edit tidak ada: got %d", rec.Code)
		}
	})
}
