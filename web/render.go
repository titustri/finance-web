package web

import (
	"bytes"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"path"
	"time"

	"keuangan/internal/money"
)

var funcs = template.FuncMap{
	"rupiah":       money.Format,
	"ringkas":      money.Ringkas,
	"tanggal":      tanggal,
	"bulan":        bulanTahun,
	"bulanSingkat": bulanSingkat,
	"selisih":      selisihRencana,
	"bertanda":     bertanda,
}

// Renderer menyimpan template yang sudah di-parse: satu set per page
// (layout + partials + page) dan satu set khusus partials untuk respons htmx.
type Renderer struct {
	pages    map[string]*template.Template
	partials *template.Template
}

func NewRenderer() (*Renderer, error) {
	partials, err := template.New("").Funcs(funcs).ParseFS(FS, "templates/partials/*.html")
	if err != nil {
		return nil, fmt.Errorf("parse partials: %w", err)
	}
	files, err := fs.Glob(FS, "templates/pages/*.html")
	if err != nil {
		return nil, fmt.Errorf("glob pages: %w", err)
	}
	r := &Renderer{pages: make(map[string]*template.Template), partials: partials}
	for _, f := range files {
		t, err := template.New("").Funcs(funcs).ParseFS(FS, "templates/layout.html", "templates/partials/*.html", f)
		if err != nil {
			return nil, fmt.Errorf("parse page %s: %w", f, err)
		}
		r.pages[path.Base(f)] = t
	}
	return r, nil
}

// Page merender page lengkap dengan layout. Hasil di-buffer dulu supaya error
// template tidak menghasilkan respons setengah jadi.
func (r *Renderer) Page(w http.ResponseWriter, status int, name string, data any) error {
	t, ok := r.pages[name]
	if !ok {
		return fmt.Errorf("page %s tidak ada", name)
	}
	return write(w, status, t, "layout.html", data)
}

// Partial merender satu fragment dari templates/partials.
func (r *Renderer) Partial(w http.ResponseWriter, status int, name string, data any) error {
	return write(w, status, r.partials, name, data)
}

func write(w http.ResponseWriter, status int, t *template.Template, name string, data any) error {
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, name, data); err != nil {
		return fmt.Errorf("render %s: %w", name, err)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, err := buf.WriteTo(w)
	return err
}

var namaBulan = [...]string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}

// tanggal: format design.md "27 Nov 2026" dengan nama bulan Indonesia.
func tanggal(t time.Time) string {
	return fmt.Sprintf("%d %s %d", t.Day(), namaBulan[t.Month()-1], t.Year())
}

var namaBulanPanjang = [...]string{"Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli",
	"Agustus", "September", "Oktober", "November", "Desember"}

// bulanTahun: "Desember 2026" (pemilih bulan planning).
func bulanTahun(t time.Time) string {
	return fmt.Sprintf("%s %d", namaBulanPanjang[t.Month()-1], t.Year())
}

// bulanSingkat: "Mar 2026" (tooltip heatmap F16).
func bulanSingkat(t time.Time) string {
	return fmt.Sprintf("%s %d", namaBulan[t.Month()-1], t.Year())
}

// selisihRencana: "−Rp 50.000 dari rencana" / "+Rp 10.000 dari rencana"; kosong kalau sama.
func selisihRencana(realisasi, rencana int64) string {
	if realisasi == rencana {
		return ""
	}
	return bertanda(realisasi-rencana) + " dari rencana"
}

// bertanda: "+Rp 10.000" / "−Rp 50.000" (minus U+2212) / "Rp 0".
func bertanda(v int64) string {
	switch {
	case v < 0:
		return "−" + money.Format(-v)
	case v > 0:
		return "+" + money.Format(v)
	}
	return money.Format(0)
}
