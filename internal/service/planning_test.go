package service

import (
	"errors"
	"strings"
	"testing"
	"time"

	"keuangan/internal/repository"
)

const (
	living       = repository.PlanningItemGrupLiving
	playing      = repository.PlanningItemGrupPlaying
	saving       = repository.PlanningItemGrupSaving
	itemKeluar   = repository.PlanningItemJenisPengeluaran
	itemTransfer = repository.PlanningItemJenisTransfer
)

// Bulan jauh di depan supaya tidak bentrok dengan planning milik user di DB dev.
var bulanTes = time.Date(2099, 12, 1, 0, 0, 0, 0, time.Local)

type planningFixture struct {
	transaksiFixture
	p *Planning
}

func newPlanningFixture(t *testing.T) planningFixture {
	t.Helper()
	f := newTransaksiFixture(t)
	// DB dev bisa sudah punya planning di bulan tes; dikosongkan di dalam tx tes (ikut di-rollback).
	if _, err := f.tx.ExecContext(t.Context(), "DELETE FROM planning WHERE bulan >= ?", bulanTes.AddDate(-1, 0, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.tx.ExecContext(t.Context(), "DELETE FROM planning_template WHERE nama LIKE '% Tes' OR nama LIKE '% Tes %'"); err != nil {
		t.Fatal(err)
	}
	return planningFixture{transaksiFixture: f, p: NewPlanning(f.q, savepointTx(f.tx))}
}

func (f planningFixture) itemKeluar(nama string, nominal int64) PlanningItemInput {
	return PlanningItemInput{Nama: nama, Grup: living, Jenis: itemKeluar, KategoriID: f.makan, Nominal: nominal}
}

func (f planningFixture) itemTransfer(nama string, nominal int64) PlanningItemInput {
	return PlanningItemInput{Nama: nama, Grup: saving, Jenis: itemTransfer, RekeningTujuanID: f.bni, Nominal: nominal}
}

// mustPlanning: planning kosong dengan pemasukan section bulanan.
func (f planningFixture) mustPlanning(t *testing.T, bulan time.Time, pemasukan int64) repository.Planning {
	t.Helper()
	p, err := f.p.Create(t.Context(), bulan, SumberKosong, 0)
	if err != nil {
		t.Fatalf("Create planning: %v", err)
	}
	if pemasukan > 0 {
		f.mustPemasukan(t, f.bulanan(t, bulan).ID, "Pemasukan", pemasukan)
	}
	return p
}

func (f planningFixture) mustPemasukan(t *testing.T, sectionID int64, nama string, nominal int64) {
	t.Helper()
	if err := f.p.CreatePemasukan(t.Context(), sectionID, PemasukanInput{Nama: nama, Nominal: nominal}); err != nil {
		t.Fatalf("CreatePemasukan: %v", err)
	}
}

func (f planningFixture) detail(t *testing.T, bulan time.Time) PlanningDetail {
	t.Helper()
	d, err := f.p.Detail(t.Context(), bulan)
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	return d
}

// bulanan: section bulanan (selalu section pertama).
func (f planningFixture) bulanan(t *testing.T, bulan time.Time) Section {
	t.Helper()
	sec := f.detail(t, bulan).Sections[0]
	if sec.Event() {
		t.Fatalf("section pertama bukan bulanan: %+v", sec)
	}
	return sec
}

// mustItem: item di section bulanan bulanTes.
func (f planningFixture) mustItem(t *testing.T, in PlanningItemInput) PlanningItem {
	t.Helper()
	return f.mustItemDi(t, f.bulanan(t, bulanTes).ID, in)
}

func (f planningFixture) mustItemDi(t *testing.T, sectionID int64, in PlanningItemInput) PlanningItem {
	t.Helper()
	it, err := f.p.CreateItem(t.Context(), sectionID, in)
	if err != nil {
		t.Fatalf("CreateItem: %v", err)
	}
	return it
}

// centangLangsung: F10 belum ada, jadi item ditandai tercentang lewat DB (transaksi_id diisi).
func (f planningFixture) centangLangsung(t *testing.T, itemID int64) {
	t.Helper()
	trx := f.mustTransaksi(t, f.keluar(f.bca, 1_000))
	if _, err := f.tx.ExecContext(t.Context(), "UPDATE planning_item SET transaksi_id = ? WHERE id = ?", trx, itemID); err != nil {
		t.Fatal(err)
	}
}

func TestBuatPlanning(t *testing.T) {
	f := newPlanningFixture(t)

	p, err := f.p.Create(t.Context(), bulanTes.AddDate(0, 0, 14), SumberKosong, 0)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if !p.Bulan.Equal(bulanTes) {
		t.Errorf("planning = %+v, mau bulan %v (tanggal dinormalisasi ke tanggal 1)", p, bulanTes)
	}
	d := f.detail(t, bulanTes)
	if len(d.Sections) != 1 || d.Sections[0].Event() || d.Sections[0].Nama != "Bulanan" || d.Sections[0].Pemasukan != 0 || len(d.Sections[0].Items) != 0 {
		t.Errorf("planning kosong = %+v, mau 1 section bulanan kosong", d.Sections)
	}

	t.Run("satu planning per bulan", func(t *testing.T) {
		_, err := f.p.Create(t.Context(), bulanTes.AddDate(0, 0, 3), SumberKosong, 0)
		wantValidasi(t, err, "Planning bulan ini sudah ada.")
	})
	t.Run("sumber tidak dikenal", func(t *testing.T) {
		_, err := f.p.Create(t.Context(), bulanTes.AddDate(0, 1, 0), "salin", 0)
		wantValidasi(t, err, "Pilih sumber planning.")
	})
	t.Run("satu section bulanan per planning (constraint DB)", func(t *testing.T) {
		_, err := f.q.CreatePlanningSection(t.Context(), repository.CreatePlanningSectionParams{
			PlanningID: p.ID, Tipe: repository.PlanningSectionTipeBulanan, Nama: "Bulanan Kedua",
		})
		if err == nil {
			t.Error("section bulanan kedua berhasil dibuat")
		}
	})
}

func TestPlanningBulanManaPunBisaDilihatDanDiedit(t *testing.T) {
	f := newPlanningFixture(t)
	for _, bulan := range []time.Time{time.Now().AddDate(0, -1, 0), time.Now(), time.Now().AddDate(0, 1, 0)} {
		// Bulan nyata bisa sudah dipakai user di DB dev: hapus dulu di dalam tx tes (ikut di-rollback).
		if _, err := f.tx.ExecContext(t.Context(), "DELETE FROM planning WHERE bulan = ?", AwalBulan(bulan)); err != nil {
			t.Fatal(err)
		}
		f.mustPlanning(t, bulan, 1_000)
		id := f.bulanan(t, bulan).ID
		f.mustPemasukan(t, id, "Bonus", 1_000)
		sec, err := f.p.UpdateSection(t.Context(), id, "Rutin")
		if err != nil || sec.Nama != "Rutin" || sec.Pemasukan != 2_000 || sec.Ringkasan.Pemasukan != 2_000 {
			t.Errorf("%s: UpdateSection = %+v, %v", bulan.Format("2006-01"), sec, err)
		}
	}

	if _, err := f.p.UpdateSection(t.Context(), 999_999_999, "X"); !errors.Is(err, ErrSectionTidakAda) {
		t.Errorf("update section tidak ada: err = %v", err)
	}
	if _, err := f.p.Detail(t.Context(), bulanTes); !errors.Is(err, ErrPlanningTidakAda) {
		t.Errorf("Detail planning tidak ada: err = %v", err)
	}
	sec := f.bulanan(t, time.Now())
	_, err := f.p.UpdateSection(t.Context(), sec.ID, " ")
	wantValidasi(t, err, "Nama wajib diisi.")
}

func TestListBulanPlanning(t *testing.T) {
	f := newPlanningFixture(t)
	f.mustPlanning(t, bulanTes.AddDate(0, -2, 0), 0)
	f.mustPlanning(t, bulanTes, 0)
	bulan, err := f.p.ListBulan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(bulan) < 2 || !bulan[0].Equal(bulanTes) || !bulan[1].Equal(bulanTes.AddDate(0, -2, 0)) {
		t.Errorf("ListBulan = %v, mau terbaru dulu", bulan)
	}
}

func TestItemPlanning(t *testing.T) {
	f := newPlanningFixture(t)
	f.mustPlanning(t, bulanTes, 10_000_000)

	keluar := f.mustItem(t, PlanningItemInput{Nama: " Bayar kontrakan ", Grup: living, Jenis: itemKeluar, KategoriID: f.makan, Nominal: 2_500_000, Catatan: " tgl 5 "})
	if keluar.Nama != "Bayar kontrakan" || keluar.NamaKategori.String != "Makan Fixture" || keluar.Catatan.String != "tgl 5" ||
		keluar.RekeningTujuanID.Valid || keluar.TransaksiID.Valid {
		t.Errorf("item pengeluaran salah: %+v", keluar)
	}
	tabungan := f.mustItem(t, f.itemTransfer("Tabungan", 1_000_000))
	if tabungan.NamaBankTujuan.String != "BNI" || tabungan.KategoriID.Valid {
		t.Errorf("item transfer salah: %+v", tabungan)
	}
	main := f.mustItem(t, PlanningItemInput{Nama: "Nonton", Grup: playing, Jenis: itemKeluar, KategoriID: f.makan, Nominal: 100_000})

	items := f.bulanan(t, bulanTes).Items
	// Urut grup Living, Playing, Saving.
	if len(items) != 3 || items[0].ID != keluar.ID || items[1].ID != main.ID || items[2].ID != tabungan.ID {
		t.Errorf("urutan item = %+v", items)
	}

	t.Run("edit", func(t *testing.T) {
		in := f.itemTransfer("Tabungan darurat", 1_500_000)
		in.Grup = playing
		it, err := f.p.UpdateItem(t.Context(), tabungan.ID, in)
		if err != nil {
			t.Fatalf("UpdateItem: %v", err)
		}
		if it.Nama != "Tabungan darurat" || it.Nominal != 1_500_000 || it.Grup.PlanningItemGrup != playing {
			t.Errorf("item = %+v", it)
		}
		// Ganti jenis: transfer -> pengeluaran.
		it, err = f.p.UpdateItem(t.Context(), tabungan.ID, f.itemKeluar("Jajan", 50_000))
		if err != nil || it.Jenis != itemKeluar || it.RekeningTujuanID.Valid || !it.KategoriID.Valid {
			t.Errorf("ganti jenis: %+v, %v", it, err)
		}
	})

	t.Run("hapus", func(t *testing.T) {
		if err := f.p.DeleteItem(t.Context(), main.ID); err != nil {
			t.Fatalf("DeleteItem: %v", err)
		}
		if _, err := f.p.GetItem(t.Context(), main.ID); !errors.Is(err, ErrItemTidakAda) {
			t.Errorf("masih ada: %v", err)
		}
	})

	t.Run("tidak ada", func(t *testing.T) {
		if _, err := f.p.UpdateItem(t.Context(), 999_999_999, f.itemKeluar("X", 1)); !errors.Is(err, ErrItemTidakAda) {
			t.Errorf("UpdateItem: %v", err)
		}
		if err := f.p.DeleteItem(t.Context(), 999_999_999); !errors.Is(err, ErrItemTidakAda) {
			t.Errorf("DeleteItem: %v", err)
		}
		if _, err := f.p.CreateItem(t.Context(), 999_999_999, f.itemKeluar("X", 1)); !errors.Is(err, ErrSectionTidakAda) {
			t.Errorf("CreateItem tanpa section: %v", err)
		}
	})
}

func TestValidasiItemPlanning(t *testing.T) {
	f := newPlanningFixture(t)
	f.mustPlanning(t, bulanTes, 0)
	sectionID := f.bulanan(t, bulanTes).ID
	ubah := func(in PlanningItemInput, fn func(*PlanningItemInput)) PlanningItemInput { fn(&in); return in }
	keluar := f.itemKeluar("Listrik", 300_000)
	transfer := f.itemTransfer("Tabungan", 1)
	tests := []struct {
		name string
		in   PlanningItemInput
		want string
	}{
		{"nama kosong", ubah(keluar, func(in *PlanningItemInput) { in.Nama = "  " }), "Nama item wajib diisi."},
		{"nama kepanjangan", ubah(keluar, func(in *PlanningItemInput) { in.Nama = strings.Repeat("a", 101) }), "Nama item maksimal 100 karakter."},
		{"grup kosong", ubah(keluar, func(in *PlanningItemInput) { in.Grup = "" }), "Grup harus Living, Playing, atau Saving."},
		{"grup buatan user", ubah(keluar, func(in *PlanningItemInput) { in.Grup = "investasi" }), "Grup harus Living, Playing, atau Saving."},
		{"jenis kosong", ubah(keluar, func(in *PlanningItemInput) { in.Jenis = "" }), "Jenis item harus pengeluaran atau transfer."},
		{"jenis pemasukan", ubah(keluar, func(in *PlanningItemInput) { in.Jenis = "pemasukan" }), "Jenis item harus pengeluaran atau transfer."},
		{"nominal 0", ubah(keluar, func(in *PlanningItemInput) { in.Nominal = 0 }), "Nominal rencana harus lebih dari 0."},
		{"nominal negatif", ubah(keluar, func(in *PlanningItemInput) { in.Nominal = -1 }), "Nominal rencana harus lebih dari 0."},
		{"catatan kepanjangan", ubah(keluar, func(in *PlanningItemInput) { in.Catatan = strings.Repeat("a", 256) }), "Catatan maksimal 255 karakter."},
		{"pengeluaran tanpa kategori", ubah(keluar, func(in *PlanningItemInput) { in.KategoriID = 0 }), "Kategori wajib dipilih."},
		{"pengeluaran dengan rekening tujuan", ubah(keluar, func(in *PlanningItemInput) { in.RekeningTujuanID = f.bni }), "Rekening tujuan hanya untuk item transfer."},
		{"pengeluaran kategori pemasukan", ubah(keluar, func(in *PlanningItemInput) { in.KategoriID = f.gaji }), `Kategori "Gaji Fixture" bukan kategori pengeluaran.`},
		{"pengeluaran kategori tidak ada", ubah(keluar, func(in *PlanningItemInput) { in.KategoriID = 999_999_999 }), "Kategori tidak ditemukan."},
		{"transfer tanpa rekening tujuan", ubah(transfer, func(in *PlanningItemInput) { in.RekeningTujuanID = 0 }), "Rekening tujuan wajib dipilih."},
		{"transfer dengan kategori", ubah(transfer, func(in *PlanningItemInput) { in.KategoriID = f.makan }), "Item transfer tidak pakai kategori."},
		{"transfer rekening tidak ada", ubah(transfer, func(in *PlanningItemInput) { in.RekeningTujuanID = 999_999_999 }), "Rekening tujuan tidak ditemukan."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := f.p.CreateItem(t.Context(), sectionID, tt.in)
			wantValidasi(t, err, tt.want)
		})
	}

	t.Run("catatan opsional", func(t *testing.T) {
		if _, err := f.p.CreateItem(t.Context(), sectionID, keluar); err != nil {
			t.Errorf("CreateItem tanpa catatan: %v", err)
		}
	})
	t.Run("validasi berlaku juga saat edit", func(t *testing.T) {
		it := f.mustItem(t, keluar)
		_, err := f.p.UpdateItem(t.Context(), it.ID, ubah(keluar, func(in *PlanningItemInput) { in.KategoriID = f.gaji }))
		wantValidasi(t, err, `Kategori "Gaji Fixture" bukan kategori pengeluaran.`)
	})
}

func TestItemTercentangTidakBisaDieditDihapus(t *testing.T) {
	f := newPlanningFixture(t)
	f.mustPlanning(t, bulanTes, 0)
	it := f.mustItem(t, f.itemKeluar("Listrik", 300_000))
	f.centangLangsung(t, it.ID)

	if _, err := f.p.UpdateItem(t.Context(), it.ID, f.itemKeluar("Listrik baru", 1)); !errors.Is(err, ErrItemTercentang) {
		t.Errorf("UpdateItem: err = %v, mau ErrItemTercentang", err)
	}
	if err := f.p.DeleteItem(t.Context(), it.ID); !errors.Is(err, ErrItemTercentang) {
		t.Errorf("DeleteItem: err = %v, mau ErrItemTercentang", err)
	}
	got, err := f.p.GetItem(t.Context(), it.ID)
	if err != nil || got.Nama != "Listrik" || got.Nominal != 300_000 {
		t.Errorf("item berubah: %+v, %v", got, err)
	}
}

func TestHapusPlanning(t *testing.T) {
	t.Run("tanpa item tercentang: item ikut terhapus", func(t *testing.T) {
		f := newPlanningFixture(t)
		f.mustPlanning(t, bulanTes, 0)
		it := f.mustItem(t, f.itemKeluar("Listrik", 1))
		if err := f.p.Delete(t.Context(), bulanTes); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		if _, err := f.p.Get(t.Context(), bulanTes); !errors.Is(err, ErrPlanningTidakAda) {
			t.Errorf("planning masih ada: %v", err)
		}
		if _, err := f.p.GetItem(t.Context(), it.ID); !errors.Is(err, ErrItemTidakAda) {
			t.Errorf("item masih ada: %v", err)
		}
	})

	t.Run("ada item tercentang: ditolak", func(t *testing.T) {
		f := newPlanningFixture(t)
		f.mustPlanning(t, bulanTes, 0)
		f.mustItem(t, f.itemKeluar("Listrik", 1))
		it := f.mustItem(t, f.itemKeluar("Air", 1))
		f.centangLangsung(t, it.ID)
		if err := f.p.Delete(t.Context(), bulanTes); !errors.Is(err, ErrPlanningAdaCentang) {
			t.Errorf("err = %v, mau ErrPlanningAdaCentang", err)
		}
		if _, err := f.p.Get(t.Context(), bulanTes); err != nil {
			t.Errorf("planning ikut terhapus: %v", err)
		}
	})

	t.Run("tidak ada", func(t *testing.T) {
		f := newPlanningFixture(t)
		if err := f.p.Delete(t.Context(), bulanTes.AddDate(1, 0, 0)); !errors.Is(err, ErrPlanningTidakAda) {
			t.Errorf("err = %v", err)
		}
	})
}

func TestRekeningKategoriDipakaiPlanningTidakBisaDihapus(t *testing.T) {
	f := newPlanningFixture(t)
	f.mustPlanning(t, bulanTes, 0)
	rek := NewRekening(f.q, savepointTx(f.tx))
	kat := NewKategori(f.q, savepointTx(f.tx))
	tujuan := mustCreate(t, rek, RekeningInput{NamaBank: "Tujuan Planning"})
	kategori := mustKategori(t, kat, "Kategori Planning Tes", pengeluaran)
	f.mustItem(t, PlanningItemInput{Nama: "Tabungan", Grup: saving, Jenis: itemTransfer, RekeningTujuanID: tujuan, Nominal: 1})
	f.mustItem(t, PlanningItemInput{Nama: "Belanja", Grup: living, Jenis: itemKeluar, KategoriID: kategori.ID, Nominal: 1})

	if err := rek.Delete(t.Context(), tujuan); !errors.Is(err, ErrRekeningDipakaiPlanning) {
		t.Errorf("hapus rekening: err = %v, mau ErrRekeningDipakaiPlanning", err)
	}
	if err := kat.Delete(t.Context(), kategori.ID); !errors.Is(err, ErrKategoriDipakaiPlanning) {
		t.Errorf("hapus kategori: err = %v, mau ErrKategoriDipakaiPlanning", err)
	}
	if _, err := rek.Get(t.Context(), tujuan); err != nil {
		t.Errorf("rekening ikut terhapus: %v", err)
	}
	if _, err := kat.Get(t.Context(), kategori.ID); err != nil {
		t.Errorf("kategori ikut terhapus: %v", err)
	}
}
