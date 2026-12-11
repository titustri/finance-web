package importer

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

// buatXLSX: sheet Transaksi dengan header template + baris mulai baris 2 (nil = baris kosong).
func buatXLSX(t *testing.T, baris ...[]any) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	if err := f.SetSheetName("Sheet1", SheetTransaksi); err != nil {
		t.Fatal(err)
	}
	if err := f.SetSheetRow(SheetTransaksi, "A1", &Kolom); err != nil {
		t.Fatal(err)
	}
	for i, b := range baris {
		if b == nil {
			continue
		}
		if err := f.SetSheetRow(SheetTransaksi, fmt.Sprint("A", i+2), &b); err != nil {
			t.Fatal(err)
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func tgl(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.Local) }

func TestTemplate(t *testing.T) {
	var buf bytes.Buffer
	if err := Template(&buf, []string{"BCA · Tabungan", "Jago, Kantong"}); err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(&buf)
	if err != nil {
		t.Fatalf("template tidak bisa dibuka: %v", err)
	}
	defer func() { _ = f.Close() }()

	if got := f.GetSheetList(); !slices.Equal(got, []string{SheetTransaksi, SheetPetunjuk}) {
		t.Errorf("sheet = %v", got)
	}
	header, err := f.GetRows(SheetTransaksi)
	if err != nil || len(header) != 1 || !slices.Equal(header[0], Kolom) {
		t.Errorf("header = %v (%v)", header, err)
	}
	dvs, err := f.GetDataValidations(SheetTransaksi)
	if err != nil {
		t.Fatal(err)
	}
	dropdown := map[string]string{}
	for _, dv := range dvs {
		dropdown[dv.Sqref] = dv.Formula1
	}
	if got := dropdown["B2:B2001"]; got != `"Pemasukan,Pengeluaran"` {
		t.Errorf("dropdown Jenis = %q", got)
	}
	if got := dropdown["C2:C2001"]; got != "Petunjuk!$D$2:$D$3" {
		t.Errorf("dropdown Rekening = %q", got)
	}
	for sel, want := range map[string]string{"D2": "BCA · Tabungan", "D3": "Jago, Kantong"} {
		if got, _ := f.GetCellValue(SheetPetunjuk, sel); got != want {
			t.Errorf("Petunjuk!%s = %q, mau %q", sel, got, want)
		}
	}

	// Belum ada rekening: tetap bisa dibuat, tanpa dropdown rekening.
	buf.Reset()
	if err := Template(&buf, nil); err != nil {
		t.Fatal(err)
	}
	f2, err := excelize.OpenReader(&buf)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f2.Close() }()
	if dvs, _ := f2.GetDataValidations(SheetTransaksi); len(dvs) != 1 {
		t.Errorf("%d data validation, mau 1 (Jenis saja)", len(dvs))
	}
}

// Template yang diisi lalu di-parse balik menghasilkan baris yang sama.
func TestTemplateDiisiBisaDiParse(t *testing.T) {
	var buf bytes.Buffer
	if err := Template(&buf, []string{"BCA"}); err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(&buf)
	if err != nil {
		t.Fatal(err)
	}
	row := []any{tgl(2026, 11, 28), "Pengeluaran", "BCA", "Makan", 25000, "siang"}
	if err := f.SetSheetRow(SheetTransaksi, "A2", &row); err != nil {
		t.Fatal(err)
	}
	isi, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse(isi.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	want := BarisImport{Baris: 2, Tanggal: tgl(2026, 11, 28), TanggalTeks: got[0].TanggalTeks, Jenis: "pengeluaran", Rekening: "BCA",
		Kategori: "Makan", Jumlah: 25000, JumlahTeks: "25000", Catatan: "siang"}
	if len(got) != 1 || got[0] != want {
		t.Errorf("got %+v\nmau %+v", got, want)
	}
}

func TestParseTanggal(t *testing.T) {
	tests := []struct {
		name  string
		sel   any
		want  time.Time
		error string
	}{
		{"sel tanggal Excel", tgl(2026, 11, 28), tgl(2026, 11, 28), ""},
		{"teks DD/MM/YYYY", "28/11/2026", tgl(2026, 11, 28), ""},
		{"teks tanpa nol depan", "1/2/2026", tgl(2026, 2, 1), ""},
		{"teks format lain", "2026-11-28", time.Time{}, "Tanggal harus sel tanggal atau teks DD/MM/YYYY."},
		{"tanggal tidak ada", "31/02/2026", time.Time{}, "Tanggal harus sel tanggal atau teks DD/MM/YYYY."},
		{"kosong", "", time.Time{}, "Tanggal wajib diisi."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(buatXLSX(t, []any{tt.sel, "Pemasukan", "BCA", "Gaji", 1000}))
			if err != nil {
				t.Fatal(err)
			}
			if !got[0].Tanggal.Equal(tt.want) || got[0].Error != tt.error {
				t.Errorf("Tanggal=%v Error=%q, mau %v %q", got[0].Tanggal, got[0].Error, tt.want, tt.error)
			}
		})
	}
}

func TestParseJumlah(t *testing.T) {
	tests := []struct {
		name  string
		sel   any
		want  int64
		error string
	}{
		{"sel angka", 1_500_000, 1_500_000, ""},
		{"sel angka besar", 2_500_000_000, 2_500_000_000, ""},
		{"teks bertitik", "1.500.000", 1_500_000, ""},
		{"teks bertitik satu grup", "1.500", 1_500, ""},
		{"teks angka polos", "75000", 75_000, ""},
		{"sel berdesimal", 1500.5, 0, "Jumlah harus bilangan bulat Rupiah tanpa desimal."},
		{"teks koma desimal", "1500,5", 0, "Jumlah harus bilangan bulat, mis. 150000 atau 150.000."},
		{"titik salah grup", "1.50", 0, "Jumlah harus bilangan bulat Rupiah tanpa desimal."},
		{"teks Rp", "Rp 150.000", 0, "Jumlah harus bilangan bulat, mis. 150000 atau 150.000."},
		{"nol", 0, 0, "Jumlah harus lebih dari 0."},
		{"negatif", -5000, 0, "Jumlah harus lebih dari 0."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(buatXLSX(t, []any{"28/11/2026", "Pengeluaran", "BCA", "Makan", tt.sel}))
			if err != nil {
				t.Fatal(err)
			}
			if got[0].Jumlah != tt.want || got[0].Error != tt.error {
				t.Errorf("Jumlah=%d Error=%q, mau %d %q", got[0].Jumlah, got[0].Error, tt.want, tt.error)
			}
		})
	}
}

func TestParseBaris(t *testing.T) {
	got, err := Parse(buatXLSX(t,
		[]any{"28/11/2026", "PEMASUKAN", " BCA ", "Gaji", 1000},
		nil, // baris kosong diabaikan
		[]any{"", "", "", "", "", ""},
		[]any{"29/11/2026", "Transfer", "", "", 1000, strings.Repeat("x", 256)},
	))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Baris != 2 || got[1].Baris != 5 {
		t.Fatalf("got %+v, mau baris Excel 2 dan 5", got)
	}
	if got[0].Jenis != "pemasukan" || got[0].Rekening != "BCA" || got[0].Error != "" {
		t.Errorf("baris 2 = %+v", got[0])
	}
	want := "Jenis harus Pemasukan atau Pengeluaran. Rekening wajib diisi. Kategori wajib diisi. Catatan maksimal 255 karakter."
	if got[1].Error != want {
		t.Errorf("baris 5 error = %q\nmau %q", got[1].Error, want)
	}
}

func TestParseMaksBaris(t *testing.T) {
	baris := make([][]any, MaksBaris, MaksBaris+1)
	for i := range baris {
		baris[i] = []any{"28/11/2026", "Pengeluaran", "BCA", "Makan", 1000}
	}
	if got, err := Parse(buatXLSX(t, baris...)); err != nil || len(got) != MaksBaris {
		t.Fatalf("tepat 2.000 baris: %d baris, err %v", len(got), err)
	}
	baris = append(baris, baris[0])
	var ef ErrFile
	if _, err := Parse(buatXLSX(t, baris...)); !errors.As(err, &ef) || !strings.Contains(ef.Pesan, "lebih dari 2.000 baris") {
		t.Errorf("2.001 baris: err = %v", err)
	}
}

func TestParseFileDitolak(t *testing.T) {
	var zipBukanXLSX bytes.Buffer
	zw := zip.NewWriter(&zipBukanXLSX)
	if w, err := zw.Create("isi.txt"); err == nil {
		_, _ = w.Write([]byte("bukan excel"))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	tanpaSheet := excelize.NewFile()
	salahSheet, err := tanpaSheet.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}

	headerLain := excelize.NewFile()
	_ = headerLain.SetSheetName("Sheet1", SheetTransaksi)
	_ = headerLain.SetSheetRow(SheetTransaksi, "A1", &[]string{"Tgl", "Jenis"})
	salahHeader, err := headerLain.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		data []byte
		want string
	}{
		{"CSV", []byte("Tanggal,Jenis\n28/11/2026,Pemasukan\n"), "File harus .xlsx"},
		{"xls lama (OLE)", []byte("\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1"), "File harus .xlsx"},
		{"zip bukan xlsx", zipBukanXLSX.Bytes(), "tidak bisa dibaca"},
		{"tanpa sheet Transaksi", salahSheet.Bytes(), `Sheet "Transaksi" tidak ditemukan`},
		{"header beda", salahHeader.Bytes(), "Header sheet Transaksi tidak sesuai template"},
		{"hanya header", buatXLSX(t), "belum berisi transaksi"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var ef ErrFile
			if _, err := Parse(tt.data); !errors.As(err, &ef) || !strings.Contains(ef.Pesan, tt.want) {
				t.Errorf("err = %v, mau ErrFile berisi %q", err, tt.want)
			}
		})
	}
}
