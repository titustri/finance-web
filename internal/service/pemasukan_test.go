package service

import (
	"errors"
	"strings"
	"testing"
)

func TestPemasukanPlanning(t *testing.T) {
	f := newPlanningFixture(t)
	f.mustPlanning(t, bulanTes, 0)
	sec := f.bulanan(t, bulanTes)
	if sec.Pemasukan != 0 || sec.Ringkasan.Pemasukan != 0 {
		t.Fatalf("tanpa baris pemasukan = %d, mau 0", sec.Pemasukan)
	}

	// Nama boleh sama dalam satu section; total = jumlah semua baris.
	f.mustPemasukan(t, sec.ID, " Gaji ", 8_000_000)
	f.mustPemasukan(t, sec.ID, "Freelance", 1_500_000)
	f.mustPemasukan(t, sec.ID, "Freelance", 500_000)
	sec, err := f.p.GetSection(t.Context(), sec.ID)
	if err != nil || sec.Pemasukan != 10_000_000 || sec.Ringkasan.Pemasukan != 10_000_000 || len(sec.BarisPemasukan) != 3 || sec.BarisPemasukan[0].Nama != "Gaji" {
		t.Fatalf("section = %+v, %v", sec, err)
	}
	ev := f.mustEvent(t, EventInput{Nama: "Lebaran"})
	f.mustPemasukan(t, ev.ID, "THR", 2_000_000)
	if d := f.detail(t, bulanTes); d.Ringkasan.Pemasukan != 12_000_000 || d.Sections[1].Pemasukan != 2_000_000 {
		t.Errorf("ringkasan bulan = %+v, event = %d", d.Ringkasan, d.Sections[1].Pemasukan)
	}

	t.Run("validasi", func(t *testing.T) {
		buat := func(nama string, nominal int64) error {
			return f.p.CreatePemasukan(t.Context(), sec.ID, PemasukanInput{Nama: nama, Nominal: nominal})
		}
		wantValidasi(t, buat(" ", 1), "Nama pemasukan wajib diisi.")
		wantValidasi(t, buat(strings.Repeat("a", 101), 1), "Nama pemasukan maksimal 100 karakter.")
		wantValidasi(t, buat("Gaji", 0), "Nominal pemasukan harus lebih dari 0.")
		wantValidasi(t, buat("Gaji", -1), "Nominal pemasukan harus lebih dari 0.")
		if err := f.p.CreatePemasukan(t.Context(), 999_999_999, PemasukanInput{Nama: "X", Nominal: 1}); !errors.Is(err, ErrSectionTidakAda) {
			t.Errorf("section tidak ada: %v", err)
		}
	})

	t.Run("tetap bisa diedit & dihapus saat ada item tercentang", func(t *testing.T) {
		it := f.mustItem(t, f.itemKeluar("Listrik", 400_000))
		f.centangLangsung(t, it.ID)
		gaji := sec.BarisPemasukan[0]
		if err := f.p.UpdatePemasukan(t.Context(), gaji.ID, PemasukanInput{Nama: "Gaji naik", Nominal: 9_000_000}); err != nil {
			t.Fatalf("UpdatePemasukan: %v", err)
		}
		if err := f.p.DeletePemasukan(t.Context(), sec.BarisPemasukan[2].ID); err != nil {
			t.Fatalf("DeletePemasukan: %v", err)
		}
		got, _ := f.p.GetSection(t.Context(), sec.ID)
		if got.Pemasukan != 10_500_000 || len(got.BarisPemasukan) != 2 || got.BarisPemasukan[0].Nama != "Gaji naik" {
			t.Errorf("section = %+v", got)
		}
		b, err := f.p.GetPemasukan(t.Context(), gaji.ID)
		if err != nil || b.SectionID != sec.ID || !b.Bulan.Equal(bulanTes) {
			t.Errorf("GetPemasukan = %+v, %v", b, err)
		}
		wantValidasi(t, f.p.UpdatePemasukan(t.Context(), gaji.ID, PemasukanInput{Nama: "Gaji", Nominal: 0}), "Nominal pemasukan harus lebih dari 0.")
	})

	t.Run("tidak ada", func(t *testing.T) {
		if err := f.p.UpdatePemasukan(t.Context(), 999_999_999, PemasukanInput{Nama: "X", Nominal: 1}); !errors.Is(err, ErrPemasukanTidakAda) {
			t.Errorf("update: %v", err)
		}
		if err := f.p.DeletePemasukan(t.Context(), 999_999_999); !errors.Is(err, ErrPemasukanTidakAda) {
			t.Errorf("delete: %v", err)
		}
	})

	t.Run("hanya rencana: tidak membuat transaksi", func(t *testing.T) {
		if trx := f.transaksiByCatatan(t, "Gaji naik"); len(trx) != 0 {
			t.Errorf("transaksi = %+v", trx)
		}
	})
}

func TestPemasukanTemplate(t *testing.T) {
	f := newPlanningFixture(t)
	s := f.template()
	tp := mustTemplate(t, s, "Normal Tes", 0)
	ev := mustTemplateTipe(t, s, "Lebaran Tes", tipeEvent, 0)
	if tp.Pemasukan != 0 {
		t.Fatalf("template tanpa baris = %d, mau 0", tp.Pemasukan)
	}

	for _, id := range []int64{tp.ID, ev.ID} {
		for _, in := range []PemasukanInput{{Nama: "Gaji", Nominal: 8_000_000}, {Nama: "Gaji", Nominal: 2_000_000}} {
			if err := s.CreatePemasukan(t.Context(), id, in); err != nil {
				t.Fatalf("CreatePemasukan: %v", err)
			}
		}
	}
	got, _ := s.Get(t.Context(), ev.ID)
	baris, _ := s.Pemasukan(t.Context(), tp.ID)
	if got.Pemasukan != 10_000_000 || len(baris) != 2 {
		t.Fatalf("template event = %+v, baris bulanan = %+v", got, baris)
	}

	if err := s.UpdatePemasukan(t.Context(), baris[1].ID, PemasukanInput{Nama: " Bonus ", Nominal: 3_000_000}); err != nil {
		t.Fatalf("UpdatePemasukan: %v", err)
	}
	if b, err := s.GetPemasukan(t.Context(), baris[1].ID); err != nil || b.Nama != "Bonus" || b.Nominal != 3_000_000 || b.TemplateID != tp.ID {
		t.Errorf("GetPemasukan = %+v, %v", b, err)
	}
	if err := s.DeletePemasukan(t.Context(), baris[0].ID); err != nil {
		t.Fatalf("DeletePemasukan: %v", err)
	}
	if got, _ := s.Get(t.Context(), tp.ID); got.Pemasukan != 3_000_000 {
		t.Errorf("pemasukan template = %d, mau 3jt", got.Pemasukan)
	}

	wantValidasi(t, s.CreatePemasukan(t.Context(), tp.ID, PemasukanInput{Nama: "", Nominal: 1}), "Nama pemasukan wajib diisi.")
	wantValidasi(t, s.UpdatePemasukan(t.Context(), baris[1].ID, PemasukanInput{Nama: "X", Nominal: 0}), "Nominal pemasukan harus lebih dari 0.")
	if err := s.CreatePemasukan(t.Context(), 999_999_999, PemasukanInput{Nama: "X", Nominal: 1}); !errors.Is(err, ErrTemplateTidakAda) {
		t.Errorf("template tidak ada: %v", err)
	}
	if err := s.DeletePemasukan(t.Context(), baris[0].ID); !errors.Is(err, ErrTemplatePemasukanTidakAda) {
		t.Errorf("hapus dua kali: %v", err)
	}

	// Terapkan menyalin baris dengan jejak template; hapus template -> baris planning tetap (jejak jadi NULL).
	if _, err := f.p.Create(t.Context(), bulanTes, SumberTemplate, tp.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(t.Context(), tp.ID); err != nil {
		t.Fatal(err)
	}
	if sec := f.bulanan(t, bulanTes); sec.Pemasukan != 3_000_000 || len(sec.BarisPemasukan) != 1 || sec.BarisPemasukan[0].Nama != "Bonus" {
		t.Errorf("section setelah template dihapus = %+v", sec)
	}
}
