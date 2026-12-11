package service

import (
	"testing"

	"keuangan/internal/repository"
)

// grupTes: persen legenda (terhadap pemasukan) dan nilai segmen donut (permil).
type grupTes struct {
	persen string
	donut  int64
}

func cekRingkasan(t *testing.T, r RingkasanPlanning, want map[repository.PlanningItemGrup]grupTes) {
	t.Helper()
	for i, g := range r.Grup {
		w := want[g.Grup]
		var donut int64
		if r.Donut != nil {
			donut = r.Donut[i].Nilai
		}
		if g.Persen != w.persen || donut != w.donut {
			t.Errorf("%s: persen %q donut %d, mau %q %d", g.Grup, g.Persen, donut, w.persen, w.donut)
		}
	}
}

// cekSegmen: kunci & nilai (permil) segmen grafik berurutan.
func cekSegmen(t *testing.T, nama string, got []SegmenGrafik, want ...SegmenGrafik) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d segmen %+v, mau %d", nama, len(got), got, len(want))
	}
	for i := range want {
		if got[i].Kunci != want[i].Kunci || got[i].Nilai != want[i].Nilai || got[i].Rupiah != want[i].Rupiah || got[i].Persen != want[i].Persen {
			t.Errorf("%s[%d] = %+v, mau %+v", nama, i, got[i], want[i])
		}
	}
}

func TestHitungRingkasanNormal(t *testing.T) {
	r := hitungRingkasan(10_000_000, map[repository.PlanningItemGrup]int64{living: 4_500_000, playing: 2_000_000, saving: 1_000_000})
	if r.Total != 7_500_000 || r.Sisa != 2_500_000 || r.Over || r.Lebih != 0 {
		t.Errorf("ringkasan = %+v", r)
	}
	if len(r.Grup) != 3 || r.Grup[0].Grup != living || r.Grup[1].Grup != playing || r.Grup[2].Grup != saving ||
		r.Grup[0].Total != 4_500_000 || r.Grup[0].Judul != "Living" {
		t.Errorf("grup = %+v", r.Grup)
	}
	cekRingkasan(t, r, map[repository.PlanningItemGrup]grupTes{
		living: {"45,0%", 450}, playing: {"20,0%", 200}, saving: {"10,0%", 100},
	})
	// F20: donut L/P/S + Sisa (selalu terakhir) dari pemasukan; bar Pemasukan vs Rencana.
	cekSegmen(t, "donut", r.Donut,
		SegmenGrafik{Kunci: "living", Nilai: 450, Rupiah: 4_500_000, Persen: "45,0%"},
		SegmenGrafik{Kunci: "playing", Nilai: 200, Rupiah: 2_000_000, Persen: "20,0%"},
		SegmenGrafik{Kunci: "saving", Nilai: 100, Rupiah: 1_000_000, Persen: "10,0%"},
		SegmenGrafik{Kunci: "sisa", Nilai: 250, Rupiah: 2_500_000, Persen: "25,0%"})
	cekSegmen(t, "bar", r.Bar,
		SegmenGrafik{Kunci: "pemasukan", Nilai: 1000, Rupiah: 10_000_000},
		SegmenGrafik{Kunci: "rencana", Nilai: 750, Rupiah: 7_500_000})
	if r.Terpakai != "75,0%" {
		t.Errorf("terpakai = %q, mau 75,0%%", r.Terpakai)
	}
}

func TestHitungRingkasanPembulatan1Desimal(t *testing.T) {
	tests := []struct {
		name      string
		pemasukan int64
		total     int64
		want      string
	}{
		{"1/3 turun", 3, 1, "33,3%"},
		{"2/3 naik", 3, 2, "66,7%"},
		{"1/7", 7, 1, "14,3%"},
		{"tepat setengah naik (6,25%)", 16, 1, "6,3%"},
		{"tepat setengah naik (0,05%)", 2_000, 1, "0,1%"},
		{"di bawah setengah turun (0,04%)", 2_500, 1, "0,0%"},
		{"bulat", 4, 1, "25,0%"},
		{"100%", 5_000_000, 5_000_000, "100,0%"},
		{"nol", 1_000, 0, "0,0%"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := hitungRingkasan(tt.pemasukan, map[repository.PlanningItemGrup]int64{living: tt.total})
			if r.Grup[0].Persen != tt.want {
				t.Errorf("persen = %q, mau %q", r.Grup[0].Persen, tt.want)
			}
		})
	}
}

func TestHitungRingkasanOver(t *testing.T) {
	r := hitungRingkasan(1_000_000, map[repository.PlanningItemGrup]int64{living: 900_000, saving: 300_000})
	if !r.Over || r.Lebih != 200_000 || r.Sisa != -200_000 || r.Total != 1_200_000 {
		t.Errorf("ringkasan = %+v", r)
	}
	// Persen legenda tetap terhadap pemasukan; donut tanpa Sisa, segmen proporsional terhadap total rencana.
	cekRingkasan(t, r, map[repository.PlanningItemGrup]grupTes{
		living: {"90,0%", 750}, playing: {"0,0%", 0}, saving: {"30,0%", 250},
	})
	if len(r.Donut) != 3 || r.Terpakai != "120,0%" {
		t.Errorf("donut over = %+v, terpakai %q", r.Donut, r.Terpakai)
	}
	// Bar: rencana jadi batang terpanjang.
	cekSegmen(t, "bar", r.Bar,
		SegmenGrafik{Kunci: "pemasukan", Nilai: 833, Rupiah: 1_000_000},
		SegmenGrafik{Kunci: "rencana", Nilai: 1000, Rupiah: 1_200_000})

	t.Run("tepat sama dengan pemasukan bukan over", func(t *testing.T) {
		r := hitungRingkasan(1_000_000, map[repository.PlanningItemGrup]int64{living: 1_000_000})
		if r.Over || r.Sisa != 0 || r.Lebih != 0 {
			t.Errorf("ringkasan = %+v", r)
		}
	})
}

func TestHitungRingkasanPemasukan0(t *testing.T) {
	t.Run("tanpa item", func(t *testing.T) {
		r := hitungRingkasan(0, nil)
		if r.Over || r.Total != 0 || r.Sisa != 0 {
			t.Errorf("ringkasan = %+v", r)
		}
		cekRingkasan(t, r, map[repository.PlanningItemGrup]grupTes{
			living: {"-", 0}, playing: {"-", 0}, saving: {"-", 0},
		})
		// Donut diganti teks ajakan; bar dua batang 0.
		if r.Donut != nil || r.Terpakai != "-" {
			t.Errorf("donut = %+v, terpakai %q; mau nil, -", r.Donut, r.Terpakai)
		}
		cekSegmen(t, "bar", r.Bar, SegmenGrafik{Kunci: "pemasukan"}, SegmenGrafik{Kunci: "rencana"})
	})

	t.Run("pemasukan ada, belum ada item: donut penuh Sisa", func(t *testing.T) {
		r := hitungRingkasan(2_000_000, nil)
		cekSegmen(t, "donut", r.Donut,
			SegmenGrafik{Kunci: "living", Persen: "0,0%"}, SegmenGrafik{Kunci: "playing", Persen: "0,0%"},
			SegmenGrafik{Kunci: "saving", Persen: "0,0%"}, SegmenGrafik{Kunci: "sisa", Nilai: 1000, Rupiah: 2_000_000, Persen: "100,0%"})
	})

	t.Run("dengan item: persen '-', over sebesar total", func(t *testing.T) {
		r := hitungRingkasan(0, map[repository.PlanningItemGrup]int64{playing: 500_000})
		if !r.Over || r.Lebih != 500_000 || r.Sisa != -500_000 {
			t.Errorf("ringkasan = %+v", r)
		}
		cekRingkasan(t, r, map[repository.PlanningItemGrup]grupTes{
			living: {"-", 0}, playing: {"-", 1000}, saving: {"-", 0},
		})
		cekSegmen(t, "bar", r.Bar, SegmenGrafik{Kunci: "pemasukan"}, SegmenGrafik{Kunci: "rencana", Nilai: 1000, Rupiah: 500_000})
	})
}

func TestRingkasanDariDBPakaiNominalRencana(t *testing.T) {
	f := newPlanningFixture(t)
	f.mustPlanning(t, bulanTes, 1_000_000)
	a := f.mustItem(t, f.itemKeluar("Listrik", 40_000))
	f.mustItem(t, f.itemKeluar("Air", 10_000))
	f.mustItem(t, f.itemTransfer("Tabungan", 25_000))

	// Realisasi beda dari rencana tidak mengubah ringkasan.
	if _, err := f.p.Centang(t.Context(), a.ID, CentangInput{RekeningID: f.bca, Jumlah: 90_000, Tanggal: hariIni}); err != nil {
		t.Fatal(err)
	}
	sec, err := f.p.GetSection(t.Context(), f.bulanan(t, bulanTes).ID)
	if err != nil {
		t.Fatal(err)
	}
	r := sec.Ringkasan
	if r.Total != 75_000 || r.Sisa != 925_000 || r.Grup[0].Total != 50_000 || r.Grup[2].Total != 25_000 {
		t.Errorf("ringkasan = %+v", r)
	}
	cekRingkasan(t, r, map[repository.PlanningItemGrup]grupTes{
		living: {"5,0%", 50}, playing: {"0,0%", 0}, saving: {"2,5%", 25},
	})
}

func TestRingkasanEventTanpaDonut(t *testing.T) {
	r := ringkasanSection(true, 1_000_000, map[repository.PlanningItemGrup]int64{"": 400_000})
	if r.Donut != nil || r.Grup != nil || len(r.Bar) != 2 || r.Bar[1].Nilai != 400 {
		t.Errorf("ringkasan event = %+v", r)
	}
}

func TestRingkasanTemplate(t *testing.T) {
	bulanan := Template{Tipe: tipeBulanan, Pemasukan: 4_000_000}
	items := []TemplateItem{
		{Grup: repository.NullPlanningTemplateItemGrup{PlanningTemplateItemGrup: repository.PlanningTemplateItemGrupLiving, Valid: true}, Nominal: 1_000_000},
		{Grup: repository.NullPlanningTemplateItemGrup{PlanningTemplateItemGrup: repository.PlanningTemplateItemGrupSaving, Valid: true}, Nominal: 1_000_000},
	}
	r := RingkasanTemplate(bulanan, items)
	cekSegmen(t, "donut", r.Donut,
		SegmenGrafik{Kunci: "living", Nilai: 250, Rupiah: 1_000_000, Persen: "25,0%"},
		SegmenGrafik{Kunci: "playing", Persen: "0,0%"},
		SegmenGrafik{Kunci: "saving", Nilai: 250, Rupiah: 1_000_000, Persen: "25,0%"},
		SegmenGrafik{Kunci: "sisa", Nilai: 500, Rupiah: 2_000_000, Persen: "50,0%"})

	ev := RingkasanTemplate(Template{Tipe: tipeEvent, Pemasukan: 1_000_000}, []TemplateItem{{Nominal: 1_500_000}})
	if ev.Donut != nil || !ev.Over || ev.Bar[0].Nilai != 667 || ev.Bar[1].Nilai != 1000 {
		t.Errorf("template event = %+v", ev)
	}
}
