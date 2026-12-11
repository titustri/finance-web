package service

import (
	"fmt"

	"keuangan/internal/repository"
)

// RingkasanGrup: total rencana satu grup. Persen = total / pemasukan rencana, 1 desimal ("45,0%"),
// "-" kalau pemasukan 0.
type RingkasanGrup struct {
	Grup   repository.PlanningItemGrup
	Judul  string
	Total  int64
	Persen string
}

// SegmenGrafik (F20): satu segmen donut atau satu batang bar. Nilai = ukuran segmen dalam permil, dihitung
// di Go (charts.js hanya render); Kunci menentukan warna (living/playing/saving/sisa, pemasukan/rencana).
type SegmenGrafik struct {
	Kunci  string `json:"kunci"`
	Label  string `json:"label"`
	Nilai  int64  `json:"nilai"`
	Rupiah int64  `json:"rupiah"`
	Persen string `json:"persen,omitempty"`
}

// RingkasanPlanning (F11, F17), dihitung dari nominal rencana (bukan realisasi). Dipakai untuk section
// bulanan (dengan Grup), section event, dan ringkasan bulan (tanpa Grup).
// Over: total rencana > pemasukan; Lebih = selisihnya. Sisa bisa negatif.
// Grafik F20: Bar (Pemasukan vs Rencana) selalu ada; Donut hanya untuk ringkasan dengan Grup, nil kalau
// pemasukan 0 dan belum ada item. Terpakai = total / pemasukan ("82,0%", "-" kalau pemasukan 0).
type RingkasanPlanning struct {
	Pemasukan int64
	Total     int64
	Sisa      int64
	Over      bool
	Lebih     int64
	Terpakai  string
	Grup      []RingkasanGrup
	Donut     []SegmenGrafik
	Bar       []SegmenGrafik
}

// ringkasanSection: totalGrup dari item section; item event memakai kunci grup kosong.
func ringkasanSection(event bool, pemasukan int64, totalGrup map[repository.PlanningItemGrup]int64) RingkasanPlanning {
	if !event {
		return hitungRingkasan(pemasukan, totalGrup)
	}
	var total int64
	for _, t := range totalGrup {
		total += t
	}
	return ringkasanTotal(pemasukan, total)
}

func ringkasanTotal(pemasukan, total int64) RingkasanPlanning {
	r := RingkasanPlanning{Pemasukan: pemasukan, Total: total, Sisa: pemasukan - total, Over: total > pemasukan, Terpakai: "-"}
	if r.Over {
		r.Lebih = total - pemasukan
	}
	if pemasukan > 0 {
		r.Terpakai = persenTeks(permil(total, pemasukan))
	}
	// Batang terpanjang = 1000 permil.
	penyebut := max(pemasukan, total)
	r.Bar = []SegmenGrafik{
		{Kunci: "pemasukan", Label: "Pemasukan", Nilai: permilAman(pemasukan, penyebut), Rupiah: pemasukan},
		{Kunci: "rencana", Label: "Rencana", Nilai: permilAman(total, penyebut), Rupiah: total},
	}
	return r
}

// permilAman: permil dengan penyebut 0 = 0.
func permilAman(a, b int64) int64 {
	if b == 0 {
		return 0
	}
	return permil(a, b)
}

func hitungRingkasan(pemasukan int64, totalGrup map[repository.PlanningItemGrup]int64) RingkasanPlanning {
	urutan := []struct {
		grup  repository.PlanningItemGrup
		judul string
	}{
		{repository.PlanningItemGrupLiving, "Living"},
		{repository.PlanningItemGrupPlaying, "Playing"},
		{repository.PlanningItemGrupSaving, "Saving"},
	}
	var total int64
	for _, u := range urutan {
		total += totalGrup[u.grup]
	}
	r := ringkasanTotal(pemasukan, total)

	// Donut: normal -> segmen grup + Sisa dari pemasukan; over -> tanpa Sisa, segmen grup proporsional
	// terhadap total rencana. Persen di legenda tetap terhadap pemasukan (sama dengan F11).
	penyebut := pemasukan
	if r.Over {
		penyebut = r.Total
	}
	for _, u := range urutan {
		g := RingkasanGrup{Grup: u.grup, Judul: u.judul, Total: totalGrup[u.grup], Persen: "-"}
		if pemasukan > 0 {
			g.Persen = persenTeks(permil(g.Total, pemasukan))
		}
		r.Grup = append(r.Grup, g)
		if penyebut > 0 {
			r.Donut = append(r.Donut, SegmenGrafik{Kunci: string(u.grup), Label: u.judul, Nilai: permil(g.Total, penyebut), Rupiah: g.Total, Persen: g.Persen})
		}
	}
	if penyebut > 0 && !r.Over {
		r.Donut = append(r.Donut, SegmenGrafik{Kunci: "sisa", Label: "Sisa", Nilai: permil(r.Sisa, pemasukan), Rupiah: r.Sisa, Persen: persenTeks(permil(r.Sisa, pemasukan))})
	}
	return r
}

// persenTeks: permil sebagai teks UI ("45,0%").
func persenTeks(p int64) string {
	return fmt.Sprintf("%d,%d%%", p/10, p%10)
}

// persenCSS: permil sebagai nilai CSS ("45.0%").
func persenCSS(p int64) string {
	return fmt.Sprintf("%d.%d%%", p/10, p%10)
}

// permil: a/b dalam persepuluhan persen (45,0% = 450), dibulatkan half-up dengan integer math.
func permil(a, b int64) int64 {
	return (2*a*1000 + b) / (2 * b)
}
