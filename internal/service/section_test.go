package service

import (
	"errors"
	"testing"
)

// templateNormal: template bulanan "Normal Tes" (pemasukan 10jt) berisi Kontrakan (living) + Tabungan (transfer).
func (f planningFixture) templateNormal(t *testing.T) Template {
	t.Helper()
	s := f.template()
	tp := mustTemplate(t, s, "Normal Tes", 10_000_000)
	mustTemplateItem(t, s, tp.ID, PlanningItemInput{Nama: "Kontrakan", Grup: living, Jenis: itemKeluar, KategoriID: f.makan, Nominal: 3_000_000, Catatan: "tgl 5"})
	mustTemplateItem(t, s, tp.ID, f.itemTransfer("Tabungan", 1_000_000))
	return tp
}

// templateLebaran: template event "Lebaran Tes" (pemasukan THR 5jt) berisi Baju + Mudik.
func (f planningFixture) templateLebaran(t *testing.T) Template {
	t.Helper()
	s := f.template()
	tp := mustTemplateTipe(t, s, "Lebaran Tes", tipeEvent, 5_000_000)
	mustTemplateItem(t, s, tp.ID, f.itemEvent("Baju", 1_500_000))
	mustTemplateItem(t, s, tp.ID, f.itemEvent("Mudik", 2_000_000))
	return tp
}

func (f planningFixture) mustEvent(t *testing.T, in EventInput) Section {
	t.Helper()
	id, err := f.p.TambahEvent(t.Context(), bulanTes, in)
	if err != nil {
		t.Fatalf("TambahEvent: %v", err)
	}
	for _, sec := range f.detail(t, bulanTes).Sections {
		if sec.ID == id {
			return sec
		}
	}
	t.Fatalf("section %d tidak ada di Detail", id)
	return Section{}
}

func TestBuatPlanningDariTemplate(t *testing.T) {
	t.Run("template default: item + pemasukan, belum tercentang", func(t *testing.T) {
		f := newPlanningFixture(t)
		tp := f.templateNormal(t)
		if err := f.template().SetDefault(t.Context(), tp.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := f.p.Create(t.Context(), bulanTes, SumberDefault, 0); err != nil {
			t.Fatalf("Create: %v", err)
		}
		sec := f.bulanan(t, bulanTes)
		if sec.Pemasukan != 10_000_000 || sec.NamaTemplate.String != "Normal Tes" || len(sec.Items) != 2 {
			t.Fatalf("section bulanan = %+v", sec)
		}
		k := sec.Items[0]
		if k.Nama != "Kontrakan" || k.Grup.PlanningItemGrup != living || k.KategoriID.Int64 != f.makan || k.Nominal != 3_000_000 ||
			k.Catatan.String != "tgl 5" || k.TransaksiID.Valid || k.TemplateID.Int64 != tp.ID {
			t.Errorf("item kontrakan = %+v", k)
		}
	})

	t.Run("template bulanan lain & template kosong", func(t *testing.T) {
		f := newPlanningFixture(t)
		tp := mustTemplate(t, f.template(), "Kosong Tes", 7_000_000)
		if _, err := f.p.Create(t.Context(), bulanTes, SumberTemplate, tp.ID); err != nil {
			t.Fatalf("Create: %v", err)
		}
		sec := f.bulanan(t, bulanTes)
		if sec.Pemasukan != 7_000_000 || len(sec.Items) != 0 {
			t.Errorf("template kosong hanya menambah pemasukan: %+v", sec)
		}
	})

	t.Run("gagal: planning tidak terbuat", func(t *testing.T) {
		f := newPlanningFixture(t)
		// DB dev bisa punya template default milik user; dilepas di dalam tx tes.
		if err := f.q.LepasTemplateDefault(t.Context()); err != nil {
			t.Fatal(err)
		}
		_, err := f.p.Create(t.Context(), bulanTes, SumberDefault, 0)
		wantValidasi(t, err, "Belum ada template default.")
		_, err = f.p.Create(t.Context(), bulanTes, SumberTemplate, 0)
		wantValidasi(t, err, "Pilih template bulanan.")
		_, err = f.p.Create(t.Context(), bulanTes, SumberTemplate, 999_999_999)
		wantValidasi(t, err, "Template tidak ditemukan.")
		ev := f.templateLebaran(t)
		_, err = f.p.Create(t.Context(), bulanTes, SumberTemplate, ev.ID)
		wantValidasi(t, err, `Template "Lebaran Tes" bukan template bulanan.`)
		if _, err := f.p.Get(t.Context(), bulanTes); !errors.Is(err, ErrPlanningTidakAda) {
			t.Errorf("planning terbuat padahal gagal: %v", err)
		}
	})
}

func TestDuplikatDariBulanLalu(t *testing.T) {
	f := newPlanningFixture(t)
	lalu := bulanTes.AddDate(0, -1, 0)
	tp := f.templateNormal(t)
	if _, err := f.p.Create(t.Context(), lalu, SumberTemplate, tp.ID); err != nil {
		t.Fatal(err)
	}
	secLalu := f.bulanan(t, lalu)
	f.mustPemasukan(t, secLalu.ID, "Freelance", 1_000_000)
	// Nominal yang sudah disesuaikan ikut tersalin; item tercentang tersalin sebagai belum tercentang.
	if _, err := f.p.UpdateItem(t.Context(), secLalu.Items[0].ID, PlanningItemInput{Nama: "Kontrakan", Grup: living, Jenis: itemKeluar, KategoriID: f.makan, Nominal: 3_200_000}); err != nil {
		t.Fatal(err)
	}
	f.mustItemDi(t, secLalu.ID, f.itemKeluar("Servis AC", 400_000))
	f.centangLangsung(t, secLalu.Items[1].ID)
	if _, err := f.p.TambahEvent(t.Context(), lalu, EventInput{Nama: "Servis motor"}); err != nil {
		t.Fatal(err)
	}

	if _, err := f.p.Create(t.Context(), bulanTes, SumberBulanLalu, 0); err != nil {
		t.Fatalf("Create bulan_lalu: %v", err)
	}
	d := f.detail(t, bulanTes)
	if len(d.Sections) != 1 {
		t.Fatalf("ada %d section, mau hanya section bulanan (event tidak ikut)", len(d.Sections))
	}
	sec := d.Sections[0]
	if sec.Pemasukan != 11_000_000 || len(sec.Items) != 3 || sec.NamaTemplate.String != "Normal Tes" {
		t.Fatalf("section bulanan = %+v", sec)
	}
	// Baris pemasukan ikut tersalin apa adanya (F19), termasuk jejak template-nya.
	if b := sec.BarisPemasukan; len(b) != 2 || b[0].Nama != "Gaji" || b[0].Nominal != 10_000_000 || b[1].Nama != "Freelance" {
		t.Errorf("baris pemasukan tersalin = %+v", b)
	}
	nominal := map[string]int64{}
	for _, it := range sec.Items {
		if it.TransaksiID.Valid {
			t.Errorf("item %q tersalin tercentang", it.Nama)
		}
		nominal[it.Nama] = it.Nominal
	}
	if nominal["Kontrakan"] != 3_200_000 || nominal["Tabungan"] != 1_000_000 || nominal["Servis AC"] != 400_000 {
		t.Errorf("nominal tersalin = %v", nominal)
	}

	// Jejak template ikut tersalin: lepas di bulan baru tetap hanya menghapus item dari template.
	if err := f.p.Lepas(t.Context(), bulanTes, tp.ID); err != nil {
		t.Fatalf("Lepas: %v", err)
	}
	sec = f.bulanan(t, bulanTes)
	if len(sec.Items) != 1 || sec.Items[0].Nama != "Servis AC" || sec.Pemasukan != 1_000_000 || len(sec.BarisPemasukan) != 1 || sec.BarisPemasukan[0].Nama != "Freelance" {
		t.Errorf("setelah lepas = %+v", sec)
	}

	t.Run("bulan sebelumnya tanpa planning", func(t *testing.T) {
		_, err := f.p.Create(t.Context(), bulanTes.AddDate(0, 2, 0), SumberBulanLalu, 0)
		wantValidasi(t, err, "Bulan sebelumnya belum punya planning.")
	})
}

func TestTerapkanTemplateBulanan(t *testing.T) {
	f := newPlanningFixture(t)
	f.mustPlanning(t, bulanTes, 2_000_000)
	manual := f.mustItem(t, f.itemKeluar("Air", 100_000))
	tp := f.templateNormal(t)

	if err := f.p.Terapkan(t.Context(), bulanTes, tp.ID); err != nil {
		t.Fatalf("Terapkan: %v", err)
	}
	sec := f.bulanan(t, bulanTes)
	if sec.Pemasukan != 12_000_000 || len(sec.Items) != 3 || sec.TerapanTemplateID.Int64 != tp.ID {
		t.Errorf("section setelah terapkan = %+v", sec)
	}

	t.Run("template bulanan kedua ditolak", func(t *testing.T) {
		lain := mustTemplate(t, f.template(), "Lain Tes", 1)
		wantValidasi(t, f.p.Terapkan(t.Context(), bulanTes, lain.ID), "Bulan ini sudah memakai template bulanan. Lepas template itu dulu untuk ganti.")
		wantValidasi(t, f.p.Terapkan(t.Context(), bulanTes, tp.ID), "Bulan ini sudah memakai template bulanan. Lepas template itu dulu untuk ganti.")
		if got := f.bulanan(t, bulanTes); got.Pemasukan != 12_000_000 || len(got.Items) != 3 {
			t.Errorf("section berubah: %+v", got)
		}
	})

	t.Run("lepas: item & baris pemasukan manual tetap, baris template terhapus", func(t *testing.T) {
		if err := f.p.Lepas(t.Context(), bulanTes, tp.ID); err != nil {
			t.Fatalf("Lepas: %v", err)
		}
		got := f.bulanan(t, bulanTes)
		if got.Pemasukan != 2_000_000 || len(got.Items) != 1 || got.Items[0].ID != manual.ID || got.TerapanTemplateID.Valid {
			t.Errorf("setelah lepas = %+v", got)
		}
		if len(got.BarisPemasukan) != 1 || got.BarisPemasukan[0].Nama != "Pemasukan" {
			t.Errorf("baris pemasukan setelah lepas = %+v", got.BarisPemasukan)
		}
		// Setelah dilepas, template lain bisa diterapkan.
		if err := f.p.Terapkan(t.Context(), bulanTes, tp.ID); err != nil {
			t.Errorf("terapkan ulang: %v", err)
		}
	})

	t.Run("baris template yang sudah diedit tetap ikut terhapus saat lepas", func(t *testing.T) {
		sec := f.bulanan(t, bulanTes)
		for _, b := range sec.BarisPemasukan {
			if b.Nama == "Gaji" {
				if err := f.p.UpdatePemasukan(t.Context(), b.ID, PemasukanInput{Nama: "Gaji naik", Nominal: 11_000_000}); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err := f.p.Lepas(t.Context(), bulanTes, tp.ID); err != nil {
			t.Fatal(err)
		}
		if got := f.bulanan(t, bulanTes); got.Pemasukan != 2_000_000 {
			t.Errorf("pemasukan = %d, mau 2jt (baris manual)", got.Pemasukan)
		}
	})

	t.Run("lepas ditolak kalau ada item template yang tercentang", func(t *testing.T) {
		if err := f.p.Terapkan(t.Context(), bulanTes, tp.ID); err != nil {
			t.Fatal(err)
		}
		sec := f.bulanan(t, bulanTes)
		for _, it := range sec.Items {
			if it.Nama == "Kontrakan" {
				f.centangLangsung(t, it.ID)
			}
		}
		err := f.p.Lepas(t.Context(), bulanTes, tp.ID)
		wantValidasi(t, err, "Template tidak bisa dilepas: ada item dari template ini yang sudah dicentang. Batalkan centangnya dulu.")
		if got := f.bulanan(t, bulanTes); got.Pemasukan != sec.Pemasukan || len(got.Items) != len(sec.Items) {
			t.Errorf("section berubah: %+v", got)
		}
	})

	t.Run("template yang tidak diterapkan", func(t *testing.T) {
		if err := f.p.Lepas(t.Context(), bulanTes, 999_999_999); !errors.Is(err, ErrTemplateTidakDiterapkan) {
			t.Errorf("err = %v", err)
		}
		if err := f.p.Terapkan(t.Context(), bulanTes.AddDate(0, 3, 0), tp.ID); !errors.Is(err, ErrPlanningTidakAda) {
			t.Errorf("terapkan tanpa planning: %v", err)
		}
	})
}

func TestTambahEvent(t *testing.T) {
	f := newPlanningFixture(t)
	f.mustPlanning(t, bulanTes, 10_000_000)
	lebaran := f.templateLebaran(t)

	ev := f.mustEvent(t, EventInput{TemplateID: lebaran.ID})
	if !ev.Event() || ev.Nama != "Lebaran Tes" || ev.Pemasukan != 5_000_000 || ev.TemplateID.Int64 != lebaran.ID || len(ev.Items) != 2 {
		t.Fatalf("section event = %+v", ev)
	}
	if len(ev.BarisPemasukan) != 1 || ev.BarisPemasukan[0].Nama != "Gaji" {
		t.Errorf("baris pemasukan event = %+v", ev.BarisPemasukan)
	}
	for _, it := range ev.Items {
		if it.Grup.Valid || it.Jenis != itemKeluar {
			t.Errorf("item event = %+v, mau tanpa grup & pengeluaran", it)
		}
	}

	t.Run("template event sama dua kali ditolak", func(t *testing.T) {
		_, err := f.p.TambahEvent(t.Context(), bulanTes, EventInput{TemplateID: lebaran.ID})
		wantValidasi(t, err, `Template "Lebaran Tes" sudah diterapkan di bulan ini.`)
	})
	t.Run("template bulanan bukan event", func(t *testing.T) {
		tp := mustTemplate(t, f.template(), "Normal Tes", 0)
		_, err := f.p.TambahEvent(t.Context(), bulanTes, EventInput{TemplateID: tp.ID})
		wantValidasi(t, err, `Template "Normal Tes" bukan template event.`)
	})
	t.Run("ad-hoc", func(t *testing.T) {
		servis := f.mustEvent(t, EventInput{Nama: " Servis motor "})
		if servis.Nama != "Servis motor" || servis.Pemasukan != 0 || servis.TemplateID.Valid || len(servis.Items) != 0 {
			t.Errorf("event ad-hoc = %+v", servis)
		}
		_, err := f.p.TambahEvent(t.Context(), bulanTes, EventInput{Nama: "servis motor"})
		wantValidasi(t, err, `"servis motor" sudah ada di planning bulan ini.`)
		_, err = f.p.TambahEvent(t.Context(), bulanTes, EventInput{Nama: "Bulanan"})
		wantValidasi(t, err, `"Bulanan" sudah ada di planning bulan ini.`)
		_, err = f.p.TambahEvent(t.Context(), bulanTes, EventInput{Nama: " "})
		wantValidasi(t, err, "Nama wajib diisi.")
	})
	t.Run("urutan: bulanan dulu, lalu event urut dibuat", func(t *testing.T) {
		d := f.detail(t, bulanTes)
		if len(d.Sections) != 3 || d.Sections[0].Event() || d.Sections[1].Nama != "Lebaran Tes" || d.Sections[2].Nama != "Servis motor" {
			t.Errorf("urutan section = %+v", d.Sections)
		}
	})
	t.Run("planning tidak ada", func(t *testing.T) {
		_, err := f.p.TambahEvent(t.Context(), bulanTes.AddDate(0, 4, 0), EventInput{Nama: "X"})
		if !errors.Is(err, ErrPlanningTidakAda) {
			t.Errorf("err = %v", err)
		}
	})
}

func TestItemEvent(t *testing.T) {
	f := newPlanningFixture(t)
	f.mustPlanning(t, bulanTes, 0)
	ev := f.mustEvent(t, EventInput{Nama: "Servis motor"})

	_, err := f.p.CreateItem(t.Context(), ev.ID, f.itemKeluar("Oli", 1))
	wantValidasi(t, err, "Item event tidak memakai grup.")
	_, err = f.p.CreateItem(t.Context(), ev.ID, f.itemTransfer("Bengkel", 1))
	wantValidasi(t, err, "Item event tidak memakai grup.")

	oli := f.mustItemDi(t, ev.ID, f.itemEvent("Oli", 60_000))
	if oli.Grup.Valid || oli.TipeSection != "event" {
		t.Errorf("item event = %+v", oli)
	}
	_, err = f.p.UpdateItem(t.Context(), oli.ID, f.itemKeluar("Oli", 1))
	wantValidasi(t, err, "Item event tidak memakai grup.")

	// Centang item event sama dengan F10: bikin pengeluaran dengan kategori item.
	got, err := f.p.Centang(t.Context(), oli.ID, CentangInput{RekeningID: f.bca, Jumlah: 65_000, Tanggal: hariIni})
	if err != nil || !got.TransaksiID.Valid || got.Realisasi.Int64 != 65_000 {
		t.Fatalf("Centang = %+v, %v", got, err)
	}
	trx := f.transaksiByCatatan(t, "Oli")
	if len(trx) != 1 || trx[0].Jenis != "pengeluaran" || trx[0].KategoriID.Int64 != f.makan {
		t.Errorf("transaksi = %+v", trx)
	}
	if _, err := f.p.Uncheck(t.Context(), oli.ID); err != nil {
		t.Errorf("Uncheck: %v", err)
	}
}

// TestItemEventTransfer: item event boleh jenis transfer (tanpa grup), aturan sama dengan item bulanan transfer.
func TestItemEventTransfer(t *testing.T) {
	f := newPlanningFixture(t)
	f.mustPlanning(t, bulanTes, 0)
	ev := f.mustEvent(t, EventInput{Nama: "THR Tes"})
	f.mustPemasukan(t, ev.ID, "THR", 1_000_000)

	tabung := f.mustItemDi(t, ev.ID, f.itemEventTransfer("Tabung THR", 30_000))
	if tabung.Grup.Valid || tabung.Jenis != "transfer" || tabung.RekeningTujuanID.Int64 != f.bni || tabung.KategoriID.Valid || tabung.TipeSection != "event" {
		t.Errorf("item event transfer = %+v", tabung)
	}
	kosong := f.itemEventTransfer("Tanpa tujuan", 1)
	kosong.RekeningTujuanID = 0
	_, err := f.p.CreateItem(t.Context(), ev.ID, kosong)
	wantValidasi(t, err, "Rekening tujuan wajib dipilih.")
	_, err = f.p.UpdateItem(t.Context(), tabung.ID, kosong)
	wantValidasi(t, err, "Rekening tujuan wajib dipilih.")

	// Edit pengeluaran -> transfer; ringkasan event menghitung semua item, termasuk transfer.
	oli := f.mustItemDi(t, ev.ID, f.itemEvent("Oli", 20_000))
	if _, err := f.p.UpdateItem(t.Context(), oli.ID, f.itemEventTransfer("Oli", 20_000)); err != nil {
		t.Fatalf("UpdateItem ke transfer: %v", err)
	}
	sec, err := f.p.GetSection(t.Context(), ev.ID)
	if err != nil {
		t.Fatal(err)
	}
	if r := sec.Ringkasan; r.Total != 50_000 || r.Sisa != 950_000 {
		t.Errorf("ringkasan event = %+v, mau total 50.000 sisa 950.000", r)
	}

	t.Run("centang ditolak kalau saldo tidak cukup", func(t *testing.T) {
		_, err := f.p.Centang(t.Context(), tabung.ID, CentangInput{RekeningID: f.bca, Jumlah: 100_001, Tanggal: hariIni})
		wantSaldoTidakCukup(t, err, "BCA", 100_000)
		if n := len(f.transaksiByCatatan(t, "Tabung THR")); n != 0 {
			t.Errorf("ada %d transaksi padahal ditolak", n)
		}
	})
	t.Run("centang bikin transfer, uncheck tunduk aturan saldo", func(t *testing.T) {
		if _, err := f.p.Centang(t.Context(), tabung.ID, CentangInput{RekeningID: f.bca, Jumlah: 30_000, BiayaAdmin: 2_500, Tanggal: hariIni}); err != nil {
			t.Fatalf("Centang: %v", err)
		}
		trx := f.transaksiByCatatan(t, "Tabung THR")
		if len(trx) != 1 || trx[0].Jenis != "transfer" || trx[0].RekeningTujuanID.Int64 != f.bni || trx[0].BiayaAdmin != 2_500 {
			t.Fatalf("transaksi = %+v", trx)
		}
		f.wantSaldo(t, f.bca, 100_000-30_000-2_500)
		f.wantSaldo(t, f.bni, 30_000)

		f.mustTransaksi(t, f.keluar(f.bni, 25_000)) // BNI tinggal 5.000
		_, err := f.p.Uncheck(t.Context(), tabung.ID)
		wantSaldoTidakCukup(t, err, "BNI", 5_000)
		if n := len(f.transaksiByCatatan(t, "Tabung THR")); n != 1 {
			t.Errorf("transaksi hilang padahal uncheck ditolak (%d)", n)
		}
	})
	t.Run("terapkan template event berisi transfer", func(t *testing.T) {
		s := f.template()
		tp := mustTemplateTipe(t, s, "Liburan Tes", tipeEvent, 0)
		mustTemplateItem(t, s, tp.ID, f.itemEventTransfer("Dana liburan", 400_000))
		sec := f.mustEvent(t, EventInput{TemplateID: tp.ID})
		if len(sec.Items) != 1 || sec.Items[0].Jenis != "transfer" || sec.Items[0].RekeningTujuanID.Int64 != f.bni || sec.Items[0].Grup.Valid ||
			sec.Ringkasan.Total != 400_000 {
			t.Errorf("event dari template = %+v", sec)
		}
	})
}

func TestHapusEvent(t *testing.T) {
	f := newPlanningFixture(t)
	f.mustPlanning(t, bulanTes, 0)
	lebaran := f.templateLebaran(t)
	ev := f.mustEvent(t, EventInput{TemplateID: lebaran.ID})
	adhoc := f.mustEvent(t, EventInput{Nama: "Servis motor"})
	oli := f.mustItemDi(t, adhoc.ID, f.itemEvent("Oli", 60_000))

	t.Run("ditolak kalau ada item tercentang", func(t *testing.T) {
		f.centangLangsung(t, ev.Items[0].ID)
		err := f.p.Lepas(t.Context(), bulanTes, lebaran.ID)
		wantValidasi(t, err, "Event tidak bisa dihapus: ada item yang sudah dicentang. Batalkan centangnya dulu.")
		wantValidasi(t, f.p.HapusSection(t.Context(), ev.ID), "Event tidak bisa dihapus: ada item yang sudah dicentang. Batalkan centangnya dulu.")
		if _, err := f.tx.ExecContext(t.Context(), "UPDATE planning_item SET transaksi_id = NULL WHERE id = ?", ev.Items[0].ID); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("lepas template event = hapus section-nya", func(t *testing.T) {
		if err := f.p.Lepas(t.Context(), bulanTes, lebaran.ID); err != nil {
			t.Fatalf("Lepas: %v", err)
		}
		if _, err := f.p.GetSection(t.Context(), ev.ID); !errors.Is(err, ErrSectionTidakAda) {
			t.Errorf("section event masih ada: %v", err)
		}
		// Setelah dilepas, template event yang sama bisa diterapkan lagi.
		f.mustEvent(t, EventInput{TemplateID: lebaran.ID})
	})
	t.Run("hapus event ad-hoc beserta itemnya", func(t *testing.T) {
		if err := f.p.HapusSection(t.Context(), adhoc.ID); err != nil {
			t.Fatalf("HapusSection: %v", err)
		}
		if _, err := f.p.GetItem(t.Context(), oli.ID); !errors.Is(err, ErrItemTidakAda) {
			t.Errorf("item event masih ada: %v", err)
		}
	})
	t.Run("section bulanan tidak bisa dihapus", func(t *testing.T) {
		wantValidasi(t, f.p.HapusSection(t.Context(), f.bulanan(t, bulanTes).ID), "Section bulanan tidak bisa dihapus.")
		if err := f.p.HapusSection(t.Context(), 999_999_999); !errors.Is(err, ErrSectionTidakAda) {
			t.Errorf("err = %v", err)
		}
	})
}

func TestRingkasanSectionDanBulan(t *testing.T) {
	f := newPlanningFixture(t)
	f.mustPlanning(t, bulanTes, 1_000_000)
	f.mustItem(t, f.itemKeluar("Listrik", 400_000))
	f.mustItem(t, f.itemTransfer("Tabungan", 100_000))
	lebaran := f.templateLebaran(t) // pemasukan 5jt, rencana 3,5jt
	f.mustEvent(t, EventInput{TemplateID: lebaran.ID})
	servis := f.mustEvent(t, EventInput{Nama: "Servis motor"})
	f.mustPemasukan(t, servis.ID, "Uang servis", 100_000)
	f.mustItemDi(t, servis.ID, f.itemEvent("Ganti ban", 250_000))

	d := f.detail(t, bulanTes)
	bulanan, ev, over := d.Sections[0].Ringkasan, d.Sections[1].Ringkasan, d.Sections[2].Ringkasan

	// Bulanan: persen grup hanya dari item & pemasukan section bulanan.
	if bulanan.Pemasukan != 1_000_000 || bulanan.Total != 500_000 || bulanan.Sisa != 500_000 || bulanan.Over {
		t.Errorf("ringkasan bulanan = %+v", bulanan)
	}
	if bulanan.Grup[0].Persen != "40,0%" || bulanan.Grup[2].Persen != "10,0%" {
		t.Errorf("persen grup = %+v", bulanan.Grup)
	}
	// Event: total, pemasukan, sisa; tanpa persen grup.
	if ev.Pemasukan != 5_000_000 || ev.Total != 3_500_000 || ev.Sisa != 1_500_000 || ev.Over || ev.Grup != nil {
		t.Errorf("ringkasan event = %+v", ev)
	}
	if !over.Over || over.Lebih != 150_000 || over.Sisa != -150_000 {
		t.Errorf("ringkasan event over = %+v", over)
	}
	// Bulan: gabungan semua section.
	if d.Ringkasan.Pemasukan != 6_100_000 || d.Ringkasan.Total != 4_250_000 || d.Ringkasan.Sisa != 1_850_000 || d.Ringkasan.Over {
		t.Errorf("ringkasan bulan = %+v", d.Ringkasan)
	}

	// Query ringkasan untuk respons htmx sama dengan hasil Detail.
	rb, err := f.p.RingkasanBulan(t.Context(), d.Planning.ID)
	if err != nil || rb.Pemasukan != d.Ringkasan.Pemasukan || rb.Total != d.Ringkasan.Total {
		t.Errorf("RingkasanBulan = %+v, %v", rb, err)
	}
	sec, err := f.p.GetSection(t.Context(), servis.ID)
	if err != nil || sec.Ringkasan.Total != over.Total || sec.Ringkasan.Pemasukan != over.Pemasukan || !sec.Ringkasan.Over {
		t.Errorf("GetSection ringkasan = %+v, %v", sec.Ringkasan, err)
	}

	t.Run("bulan over", func(t *testing.T) {
		if err := f.p.DeletePemasukan(t.Context(), d.Sections[1].BarisPemasukan[0].ID); err != nil {
			t.Fatal(err)
		}
		rb, err := f.p.RingkasanBulan(t.Context(), d.Planning.ID)
		if err != nil || !rb.Over || rb.Lebih != 3_150_000 {
			t.Errorf("RingkasanBulan = %+v, %v", rb, err)
		}
	})
}
