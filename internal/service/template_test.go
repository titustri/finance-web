package service

import (
	"errors"
	"strings"
	"testing"

	"keuangan/internal/repository"
)

func (f planningFixture) template() *PlanningTemplate {
	return NewPlanningTemplate(f.q, savepointTx(f.tx))
}

const (
	tipeBulanan = repository.PlanningTemplateTipeBulanan
	tipeEvent   = repository.PlanningTemplateTipeEvent
)

func mustTemplate(t *testing.T, s *PlanningTemplate, nama string, pemasukan int64) Template {
	t.Helper()
	return mustTemplateTipe(t, s, nama, tipeBulanan, pemasukan)
}

func mustTemplateTipe(t *testing.T, s *PlanningTemplate, nama string, tipe repository.PlanningTemplateTipe, pemasukan int64) Template {
	t.Helper()
	tp, err := s.Create(t.Context(), TemplateInput{Nama: nama, Tipe: tipe})
	if err != nil {
		t.Fatalf("Create template: %v", err)
	}
	if pemasukan > 0 {
		if err := s.CreatePemasukan(t.Context(), tp.ID, PemasukanInput{Nama: "Gaji", Nominal: pemasukan}); err != nil {
			t.Fatalf("CreatePemasukan template: %v", err)
		}
		if tp, err = s.Get(t.Context(), tp.ID); err != nil {
			t.Fatal(err)
		}
	}
	return tp
}

// itemEvent: item event tanpa grup, jenis pengeluaran.
func (f planningFixture) itemEvent(nama string, nominal int64) PlanningItemInput {
	return PlanningItemInput{Nama: nama, Jenis: itemKeluar, KategoriID: f.makan, Nominal: nominal}
}

// itemEventTransfer: item event tanpa grup, transfer ke BNI.
func (f planningFixture) itemEventTransfer(nama string, nominal int64) PlanningItemInput {
	in := f.itemTransfer(nama, nominal)
	in.Grup = ""
	return in
}

func mustTemplateItem(t *testing.T, s *PlanningTemplate, templateID int64, in PlanningItemInput) TemplateItem {
	t.Helper()
	it, err := s.CreateItem(t.Context(), templateID, in)
	if err != nil {
		t.Fatalf("CreateItem template: %v", err)
	}
	return it
}

func TestCRUDTemplate(t *testing.T) {
	f := newPlanningFixture(t)
	s := f.template()

	normal := mustTemplate(t, s, " Normal Tes ", 10_000_000)
	lebaran := mustTemplateTipe(t, s, "Lebaran Tes", tipeEvent, 0)
	if normal.Nama != "Normal Tes" || normal.Pemasukan != 10_000_000 || normal.Tipe != tipeBulanan || normal.IsDefault ||
		lebaran.Pemasukan != 0 || lebaran.Tipe != tipeEvent {
		t.Errorf("template = %+v / %+v", normal, lebaran)
	}

	list, err := s.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	ada := 0
	for _, tp := range list {
		if tp.ID == normal.ID || tp.ID == lebaran.ID {
			ada++
		}
	}
	if ada != 2 {
		t.Errorf("list memuat %d dari 2 template tes", ada)
	}

	t.Run("validasi", func(t *testing.T) {
		buat := func(nama string, tipe repository.PlanningTemplateTipe) error {
			_, err := s.Create(t.Context(), TemplateInput{Nama: nama, Tipe: tipe})
			return err
		}
		wantValidasi(t, buat("  ", tipeBulanan), "Nama template wajib diisi.")
		wantValidasi(t, buat(strings.Repeat("a", 101), tipeBulanan), "Nama template maksimal 100 karakter.")
		wantValidasi(t, buat("Tipe Tes", "tahunan"), "Tipe template harus Bulanan atau Event.")
		wantValidasi(t, buat("normal tes", tipeEvent), `Template "normal tes" sudah ada.`)
	})

	t.Run("rename", func(t *testing.T) {
		tp, err := s.Update(t.Context(), normal.ID, TemplateInput{Nama: "Normal 2027 Tes", Tipe: tipeBulanan})
		if err != nil || tp.Nama != "Normal 2027 Tes" || tp.Pemasukan != 10_000_000 {
			t.Errorf("Update = %+v, %v", tp, err)
		}
		_, err = s.Update(t.Context(), lebaran.ID, TemplateInput{Nama: "Normal 2027 Tes", Tipe: tipeEvent})
		wantValidasi(t, err, `Template "Normal 2027 Tes" sudah ada.`)
		if _, err := s.Update(t.Context(), 999_999_999, TemplateInput{Nama: "X", Tipe: tipeBulanan}); !errors.Is(err, ErrTemplateTidakAda) {
			t.Errorf("tidak ada: %v", err)
		}
	})

	t.Run("hapus beserta item", func(t *testing.T) {
		it := mustTemplateItem(t, s, normal.ID, f.itemKeluar("Listrik", 1))
		if err := s.Delete(t.Context(), normal.ID); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		if _, err := s.Get(t.Context(), normal.ID); !errors.Is(err, ErrTemplateTidakAda) {
			t.Errorf("template masih ada: %v", err)
		}
		if _, err := s.GetItem(t.Context(), it.ID); !errors.Is(err, ErrTemplateItemTidakAda) {
			t.Errorf("item template masih ada: %v", err)
		}
	})
}

func TestItemTemplate(t *testing.T) {
	f := newPlanningFixture(t)
	s := f.template()
	tp := mustTemplate(t, s, "Item Tes", 0)

	keluar := mustTemplateItem(t, s, tp.ID, f.itemKeluar("Bayar kontrakan", 2_500_000))
	transfer := mustTemplateItem(t, s, tp.ID, f.itemTransfer("Tabungan", 1_000_000))
	if keluar.NamaKategori.String != "Makan Fixture" || transfer.NamaBankTujuan.String != "BNI" {
		t.Errorf("item = %+v / %+v", keluar, transfer)
	}

	// Validasi sama dengan item planning.
	_, err := s.CreateItem(t.Context(), tp.ID, PlanningItemInput{Nama: "X", Grup: "bonus", Jenis: itemKeluar, KategoriID: f.makan, Nominal: 1})
	wantValidasi(t, err, "Grup harus Living, Playing, atau Saving.")
	_, err = s.CreateItem(t.Context(), tp.ID, PlanningItemInput{Nama: "X", Grup: living, Jenis: itemKeluar, KategoriID: f.gaji, Nominal: 1})
	wantValidasi(t, err, `Kategori "Gaji Fixture" bukan kategori pengeluaran.`)
	_, err = s.CreateItem(t.Context(), tp.ID, PlanningItemInput{Nama: "X", Grup: saving, Jenis: itemTransfer, RekeningTujuanID: f.bni, KategoriID: f.makan, Nominal: 1})
	wantValidasi(t, err, "Item transfer tidak pakai kategori.")
	if _, err := s.CreateItem(t.Context(), 999_999_999, f.itemKeluar("X", 1)); !errors.Is(err, ErrTemplateTidakAda) {
		t.Errorf("template tidak ada: %v", err)
	}

	it, err := s.UpdateItem(t.Context(), keluar.ID, f.itemTransfer("Kontrakan via transfer", 2_600_000))
	if err != nil || it.Jenis != repository.PlanningTemplateItemJenisTransfer || it.Nominal != 2_600_000 || it.KategoriID.Valid {
		t.Errorf("UpdateItem = %+v, %v", it, err)
	}
	if err := s.DeleteItem(t.Context(), transfer.ID); err != nil {
		t.Errorf("DeleteItem: %v", err)
	}
	items, _ := s.Items(t.Context(), tp.ID)
	if len(items) != 1 || items[0].ID != keluar.ID {
		t.Errorf("items = %+v", items)
	}
}

func TestHasilSalinIndependen(t *testing.T) {
	f := newPlanningFixture(t)
	s := f.template()
	tp := mustTemplate(t, s, "Normal Tes", 10_000_000)
	tItem := mustTemplateItem(t, s, tp.ID, f.itemKeluar("Listrik", 300_000))
	if _, err := f.p.Create(t.Context(), bulanTes, SumberTemplate, tp.ID); err != nil {
		t.Fatal(err)
	}
	pItem := f.bulanan(t, bulanTes).Items[0]

	// Ubah template -> planning tetap.
	if _, err := s.Update(t.Context(), tp.ID, TemplateInput{Nama: "Normal Baru Tes", Tipe: tipeBulanan}); err != nil {
		t.Fatal(err)
	}
	tPemasukan, _ := s.Pemasukan(t.Context(), tp.ID)
	if err := s.UpdatePemasukan(t.Context(), tPemasukan[0].ID, PemasukanInput{Nama: "Gaji naik", Nominal: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateItem(t.Context(), tItem.ID, f.itemKeluar("Listrik naik", 500_000)); err != nil {
		t.Fatal(err)
	}
	got, _ := f.p.GetItem(t.Context(), pItem.ID)
	gotP := f.bulanan(t, bulanTes)
	if got.Nama != "Listrik" || got.Nominal != 300_000 || gotP.Pemasukan != 10_000_000 || gotP.BarisPemasukan[0].Nama != "Gaji" {
		t.Errorf("planning ikut berubah: item %+v, pemasukan %d", got, gotP.Pemasukan)
	}

	// Ubah planning -> template tetap.
	if _, err := f.p.UpdateItem(t.Context(), pItem.ID, f.itemKeluar("Listrik planning", 1)); err != nil {
		t.Fatal(err)
	}
	gotT, _ := s.GetItem(t.Context(), tItem.ID)
	if gotT.Nama != "Listrik naik" || gotT.Nominal != 500_000 {
		t.Errorf("template ikut berubah: %+v", gotT)
	}

	// Hapus template -> planning tetap utuh.
	if err := s.Delete(t.Context(), tp.ID); err != nil {
		t.Fatal(err)
	}
	sec := f.bulanan(t, bulanTes)
	if len(sec.Items) != 1 || sec.Items[0].Nama != "Listrik planning" || sec.Pemasukan != 10_000_000 {
		t.Errorf("planning hilang/berubah setelah template dihapus: %+v", sec)
	}

	// Jejak template yang sudah dihapus tidak mengunci section: template bulanan lain tetap bisa diterapkan.
	lain := mustTemplate(t, s, "Lain Tes", 1_000)
	if err := f.p.Terapkan(t.Context(), bulanTes, lain.ID); err != nil {
		t.Errorf("Terapkan setelah template lama dihapus: %v", err)
	}
}

func TestTipeTemplate(t *testing.T) {
	f := newPlanningFixture(t)
	s := f.template()

	t.Run("item template event: tanpa grup, pengeluaran atau transfer", func(t *testing.T) {
		ev := mustTemplateTipe(t, s, "Lebaran Tes", tipeEvent, 0)
		it := mustTemplateItem(t, s, ev.ID, f.itemEvent("Baju", 500_000))
		if it.Grup.Valid {
			t.Errorf("item event punya grup: %+v", it)
		}
		_, err := s.CreateItem(t.Context(), ev.ID, f.itemKeluar("Baju", 1))
		wantValidasi(t, err, "Item event tidak memakai grup.")
		in := f.itemTransfer("THR", 1)
		_, err = s.CreateItem(t.Context(), ev.ID, in)
		wantValidasi(t, err, "Item event tidak memakai grup.")
		in = f.itemEventTransfer("THR", 1)
		thr := mustTemplateItem(t, s, ev.ID, in)
		if thr.Grup.Valid || thr.Jenis != "transfer" || thr.RekeningTujuanID.Int64 != f.bni || thr.KategoriID.Valid {
			t.Errorf("item template event transfer = %+v", thr)
		}
		in.RekeningTujuanID = 0
		_, err = s.CreateItem(t.Context(), ev.ID, in)
		wantValidasi(t, err, "Rekening tujuan wajib dipilih.")
		_, err = s.UpdateItem(t.Context(), thr.ID, in)
		wantValidasi(t, err, "Rekening tujuan wajib dipilih.")

		// Edit item event pengeluaran -> transfer.
		got, err := s.UpdateItem(t.Context(), it.ID, f.itemEventTransfer("Baju", 500_000))
		if err != nil || got.Jenis != "transfer" || got.RekeningTujuanID.Int64 != f.bni || got.KategoriID.Valid {
			t.Errorf("UpdateItem ke transfer = %+v, %v", got, err)
		}
	})

	t.Run("tipe tidak bisa diganti setelah punya item", func(t *testing.T) {
		tp := mustTemplate(t, s, "Ganti Tipe Tes", 0)
		ganti := TemplateInput{Nama: tp.Nama, Tipe: tipeEvent}
		if got, err := s.Update(t.Context(), tp.ID, ganti); err != nil || got.Tipe != tipeEvent {
			t.Fatalf("ganti tipe template kosong = %+v, %v", got, err)
		}
		mustTemplateItem(t, s, tp.ID, f.itemEvent("Tiket", 1))
		ganti.Tipe = tipeBulanan
		_, err := s.Update(t.Context(), tp.ID, ganti)
		wantValidasi(t, err, "Tipe template tidak bisa diganti karena sudah punya item.")
	})
}

func TestTemplateDefault(t *testing.T) {
	f := newPlanningFixture(t)
	s := f.template()
	a := mustTemplate(t, s, "Default A Tes", 0)
	b := mustTemplate(t, s, "Default B Tes", 0)
	ev := mustTemplateTipe(t, s, "Event Tes", tipeEvent, 0)

	if err := s.SetDefault(t.Context(), a.ID); err != nil {
		t.Fatal(err)
	}
	// Menandai yang lain otomatis melepas default sebelumnya.
	if err := s.SetDefault(t.Context(), b.ID); err != nil {
		t.Fatal(err)
	}
	list, err := s.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var defaults []int64
	for _, tp := range list {
		if tp.IsDefault {
			defaults = append(defaults, tp.ID)
		}
	}
	if len(defaults) != 1 || defaults[0] != b.ID {
		t.Errorf("default = %v, mau hanya %d", defaults, b.ID)
	}

	wantValidasi(t, s.SetDefault(t.Context(), ev.ID), "Hanya template bulanan yang bisa jadi default.")
	_, err = s.Update(t.Context(), b.ID, TemplateInput{Nama: b.Nama, Tipe: tipeEvent})
	wantValidasi(t, err, "Template default harus bertipe bulanan.")
	if err := s.SetDefault(t.Context(), 999_999_999); !errors.Is(err, ErrTemplateTidakAda) {
		t.Errorf("SetDefault tidak ada: %v", err)
	}
}

func TestDuplikatTemplate(t *testing.T) {
	f := newPlanningFixture(t)
	s := f.template()
	tp := mustTemplate(t, s, "Normal Tes", 9_000_000)
	if err := s.CreatePemasukan(t.Context(), tp.ID, PemasukanInput{Nama: "Freelance", Nominal: 500_000}); err != nil {
		t.Fatal(err)
	}
	mustTemplateItem(t, s, tp.ID, f.itemKeluar("Listrik", 300_000))
	mustTemplateItem(t, s, tp.ID, f.itemTransfer("Tabungan", 1_000_000))
	if err := s.SetDefault(t.Context(), tp.ID); err != nil {
		t.Fatal(err)
	}

	salinan, err := s.Duplikat(t.Context(), tp.ID)
	if err != nil {
		t.Fatalf("Duplikat: %v", err)
	}
	if salinan.Nama != "Normal Tes (salinan)" || salinan.Tipe != tipeBulanan || salinan.Pemasukan != 9_500_000 || salinan.IsDefault {
		t.Errorf("salinan = %+v", salinan)
	}
	baris, _ := s.Pemasukan(t.Context(), salinan.ID)
	if len(baris) != 2 || baris[0].Nama != "Gaji" || baris[0].Nominal != 9_000_000 || baris[1].Nama != "Freelance" {
		t.Errorf("baris pemasukan salinan = %+v", baris)
	}
	items, _ := s.Items(t.Context(), salinan.ID)
	if len(items) != 2 || items[0].Nama != "Listrik" || items[0].Grup.PlanningTemplateItemGrup != repository.PlanningTemplateItemGrupLiving ||
		items[1].Nama != "Tabungan" || items[1].RekeningTujuanID.Int64 != f.bni {
		t.Errorf("item salinan = %+v", items)
	}

	ev := mustTemplateTipe(t, s, "Lebaran Tes", tipeEvent, 2_000_000)
	evSalinan, err := s.Duplikat(t.Context(), ev.ID)
	if err != nil || evSalinan.Tipe != tipeEvent || evSalinan.Pemasukan != 2_000_000 {
		t.Errorf("duplikat event = %+v, %v", evSalinan, err)
	}

	_, err = s.Duplikat(t.Context(), tp.ID)
	wantValidasi(t, err, `Template "Normal Tes (salinan)" sudah ada.`)
	if _, err := s.Duplikat(t.Context(), 999_999_999); !errors.Is(err, ErrTemplateTidakAda) {
		t.Errorf("duplikat tidak ada: %v", err)
	}
}

func TestRekeningKategoriDipakaiTemplateTidakBisaDihapus(t *testing.T) {
	f := newPlanningFixture(t)
	rek := NewRekening(f.q, savepointTx(f.tx))
	kat := NewKategori(f.q, savepointTx(f.tx))
	tujuan := mustCreate(t, rek, RekeningInput{NamaBank: "Tujuan Template"})
	kategori := mustKategori(t, kat, "Kategori Template Tes", pengeluaran)
	s := f.template()
	tp := mustTemplate(t, s, "Dipakai Tes", 0)
	mustTemplateItem(t, s, tp.ID, PlanningItemInput{Nama: "A", Grup: saving, Jenis: itemTransfer, RekeningTujuanID: tujuan, Nominal: 1})
	mustTemplateItem(t, s, tp.ID, PlanningItemInput{Nama: "B", Grup: living, Jenis: itemKeluar, KategoriID: kategori.ID, Nominal: 1})

	if err := rek.Delete(t.Context(), tujuan); !errors.Is(err, ErrRekeningDipakaiPlanning) {
		t.Errorf("hapus rekening: err = %v", err)
	}
	if err := kat.Delete(t.Context(), kategori.ID); !errors.Is(err, ErrKategoriDipakaiPlanning) {
		t.Errorf("hapus kategori: err = %v", err)
	}
}
