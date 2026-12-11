// Package importer membuat template .xlsx dan mem-parse file import transaksi (F15).
// Tidak menyentuh DB: validasi bisnis (rekening ada, kategori, saldo) ada di service import.
package importer

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
)

const (
	SheetTransaksi = "Transaksi"
	SheetPetunjuk  = "Petunjuk"
	MaksBaris      = 2_000
	MaksUkuran     = 5 << 20
	// Batas hasil unzip, menjaga dari zip bomb (file 5 MB yang mengembang jadi gigabyte).
	maksUnzip = 100 << 20
)

// Kolom template, urut sesuai sheet Transaksi.
var Kolom = []string{"Tanggal", "Jenis", "Rekening", "Kategori", "Jumlah", "Catatan"}

// ErrFile: file tidak bisa diproses sama sekali (bukan error per baris); Pesan siap tampil ke user.
type ErrFile struct{ Pesan string }

func (e ErrFile) Error() string { return e.Pesan }

// BarisImport: satu baris data. Error berisi alasan format tidak valid (kosong = valid secara format).
// TanggalTeks & JumlahTeks: isi sel apa adanya, untuk ditampilkan kalau tidak bisa di-parse.
type BarisImport struct {
	Baris       int // nomor baris Excel
	Tanggal     time.Time
	TanggalTeks string
	Jenis       string // "pemasukan" / "pengeluaran"
	Rekening    string
	Kategori    string
	Jumlah      int64
	JumlahTeks  string
	Catatan     string
	Error       string
}

// Template menulis .xlsx: sheet Transaksi (header + dropdown Jenis & Rekening) dan sheet Petunjuk.
// Daftar rekening ditaruh di sheet Petunjuk dan dirujuk dropdown, supaya label dengan koma aman
// dan tidak kena batas 255 karakter daftar langsung.
func Template(w io.Writer, rekening []string) error {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	if err := f.SetSheetName("Sheet1", SheetTransaksi); err != nil {
		return fmt.Errorf("sheet transaksi: %w", err)
	}
	if _, err := f.NewSheet(SheetPetunjuk); err != nil {
		return fmt.Errorf("sheet petunjuk: %w", err)
	}
	if err := f.SetSheetRow(SheetTransaksi, "A1", &Kolom); err != nil {
		return fmt.Errorf("header: %w", err)
	}
	tebal, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	if err != nil {
		return fmt.Errorf("style header: %w", err)
	}
	formatTanggal := "dd/mm/yyyy"
	gayaTanggal, err := f.NewStyle(&excelize.Style{CustomNumFmt: &formatTanggal})
	if err != nil {
		return fmt.Errorf("style tanggal: %w", err)
	}
	gayaJumlah, err := f.NewStyle(&excelize.Style{NumFmt: 3}) // #,##0
	if err != nil {
		return fmt.Errorf("style jumlah: %w", err)
	}
	akhir := strconv.Itoa(MaksBaris + 1)
	for _, s := range []struct {
		sel   string
		style int
	}{{"A1:F1", tebal}, {"A2:A" + akhir, gayaTanggal}, {"E2:E" + akhir, gayaJumlah}} {
		awal, ujung, _ := strings.Cut(s.sel, ":")
		if err := f.SetCellStyle(SheetTransaksi, awal, ujung, s.style); err != nil {
			return fmt.Errorf("style %s: %w", s.sel, err)
		}
	}
	for kol, lebar := range map[string]float64{"A": 14, "B": 14, "C": 28, "D": 22, "E": 16, "F": 36} {
		if err := f.SetColWidth(SheetTransaksi, kol, kol, lebar); err != nil {
			return fmt.Errorf("lebar kolom: %w", err)
		}
	}

	jenis := excelize.NewDataValidation(true)
	jenis.SetSqref("B2:B" + akhir)
	if err := jenis.SetDropList([]string{"Pemasukan", "Pengeluaran"}); err != nil {
		return fmt.Errorf("dropdown jenis: %w", err)
	}
	if err := f.AddDataValidation(SheetTransaksi, jenis); err != nil {
		return fmt.Errorf("dropdown jenis: %w", err)
	}

	petunjuk := []string{
		"Cara import transaksi",
		"1. Isi sheet Transaksi, satu baris = satu transaksi. Baris kosong diabaikan.",
		"2. Tanggal: sel tanggal atau teks DD/MM/YYYY.",
		"3. Jenis: Pemasukan atau Pengeluaran (transfer tidak bisa diimport).",
		"4. Rekening: pilih dari dropdown; harus sudah ada di aplikasi (lihat daftar di kolom D).",
		"5. Kategori: kategori yang belum ada dibuat otomatis saat import.",
		"6. Jumlah: bilangan bulat > 0 tanpa desimal, mis. 150000 atau 150.000.",
		"7. Catatan: opsional, maksimal 255 karakter.",
		fmt.Sprintf("Maksimal %d baris dan 5 MB per file.", MaksBaris),
	}
	for i, teks := range petunjuk {
		if err := f.SetCellValue(SheetPetunjuk, "A"+strconv.Itoa(i+1), teks); err != nil {
			return fmt.Errorf("petunjuk: %w", err)
		}
	}
	if err := f.SetCellValue(SheetPetunjuk, "D1", "Rekening"); err != nil {
		return fmt.Errorf("daftar rekening: %w", err)
	}
	for i, label := range rekening {
		if err := f.SetCellValue(SheetPetunjuk, "D"+strconv.Itoa(i+2), label); err != nil {
			return fmt.Errorf("daftar rekening: %w", err)
		}
	}
	if err := f.SetColWidth(SheetPetunjuk, "A", "A", 90); err != nil {
		return fmt.Errorf("lebar petunjuk: %w", err)
	}
	if err := f.SetColWidth(SheetPetunjuk, "D", "D", 28); err != nil {
		return fmt.Errorf("lebar petunjuk: %w", err)
	}
	if len(rekening) > 0 {
		dv := excelize.NewDataValidation(true)
		dv.SetSqref("C2:C" + akhir)
		dv.SetSqrefDropList(fmt.Sprintf("%s!$D$2:$D$%d", SheetPetunjuk, len(rekening)+1))
		if err := f.AddDataValidation(SheetTransaksi, dv); err != nil {
			return fmt.Errorf("dropdown rekening: %w", err)
		}
	}

	if _, err := f.WriteTo(w); err != nil {
		return fmt.Errorf("tulis template: %w", err)
	}
	return nil
}

// Parse membaca sheet Transaksi. Error ErrFile kalau file tidak bisa diproses; error format per baris
// ada di BarisImport.Error. Baris yang semua selnya kosong diabaikan.
func Parse(data []byte) ([]BarisImport, error) {
	if !bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		return nil, ErrFile{"File harus .xlsx (Excel). Pakai template dari tombol Download template."}
	}
	f, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{UnzipSizeLimit: maksUnzip, UnzipXMLSizeLimit: maksUnzip})
	if err != nil {
		return nil, ErrFile{"File .xlsx tidak bisa dibaca. Pastikan file disimpan sebagai Excel Workbook (.xlsx)."}
	}
	defer func() { _ = f.Close() }()

	// RawCellValue: sel tanggal dibaca sebagai nomor seri Excel, bukan teks hasil format tampilan.
	rows, err := f.GetRows(SheetTransaksi, excelize.Options{RawCellValue: true})
	if err != nil {
		return nil, ErrFile{fmt.Sprintf("Sheet %q tidak ditemukan. Pakai template dari tombol Download template.", SheetTransaksi)}
	}
	if len(rows) == 0 || !headerSesuai(rows[0]) {
		return nil, ErrFile{"Header sheet Transaksi tidak sesuai template: " + strings.Join(Kolom, ", ") + "."}
	}

	var hasil []BarisImport
	for i, row := range rows[1:] {
		sel := make([]string, len(Kolom))
		kosong := true
		for j := range sel {
			if j < len(row) {
				sel[j] = strings.TrimSpace(row[j])
			}
			kosong = kosong && sel[j] == ""
		}
		if kosong {
			continue
		}
		if len(hasil) == MaksBaris {
			return nil, ErrFile{"File berisi lebih dari 2.000 baris transaksi. Pecah jadi beberapa file."}
		}
		hasil = append(hasil, parseBaris(i+2, sel))
	}
	if len(hasil) == 0 {
		return nil, ErrFile{"Sheet Transaksi belum berisi transaksi."}
	}
	return hasil, nil
}

func headerSesuai(row []string) bool {
	if len(row) < len(Kolom) {
		return false
	}
	for i, k := range Kolom {
		if !strings.EqualFold(strings.TrimSpace(row[i]), k) {
			return false
		}
	}
	return true
}

func parseBaris(nomor int, sel []string) BarisImport {
	b := BarisImport{
		Baris:       nomor,
		TanggalTeks: sel[0],
		Jenis:       strings.ToLower(sel[1]),
		Rekening:    sel[2],
		Kategori:    sel[3],
		JumlahTeks:  sel[4],
		Catatan:     sel[5],
	}
	var masalah []string
	var pesan string
	if b.Tanggal, pesan = parseTanggal(sel[0]); pesan != "" {
		masalah = append(masalah, pesan)
	}
	if b.Jenis != "pemasukan" && b.Jenis != "pengeluaran" {
		masalah = append(masalah, "Jenis harus Pemasukan atau Pengeluaran.")
	}
	if b.Rekening == "" {
		masalah = append(masalah, "Rekening wajib diisi.")
	}
	switch {
	case b.Kategori == "":
		masalah = append(masalah, "Kategori wajib diisi.")
	case utf8.RuneCountInString(b.Kategori) > 100:
		masalah = append(masalah, "Nama kategori maksimal 100 karakter.")
	}
	if b.Jumlah, pesan = parseJumlah(sel[4]); pesan != "" {
		masalah = append(masalah, pesan)
	}
	if utf8.RuneCountInString(b.Catatan) > 255 {
		masalah = append(masalah, "Catatan maksimal 255 karakter.")
	}
	b.Error = strings.Join(masalah, " ")
	return b
}

// parseTanggal: nomor seri Excel (sel tanggal) atau teks DD/MM/YYYY. Pesan kosong = valid.
func parseTanggal(s string) (time.Time, string) {
	if s == "" {
		return time.Time{}, "Tanggal wajib diisi."
	}
	if seri, err := strconv.ParseFloat(s, 64); err == nil {
		t, err := excelize.ExcelDateToTime(seri, false)
		if err != nil || seri < 1 {
			return time.Time{}, "Tanggal tidak valid."
		}
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local), ""
	}
	t, err := time.ParseInLocation("2/1/2006", s, time.Local)
	if err != nil {
		return time.Time{}, "Tanggal harus sel tanggal atau teks DD/MM/YYYY."
	}
	return t, ""
}

// parseJumlah: teks dengan titik ribuan ("1.500.000") atau sel angka bulat. Pesan kosong = valid.
// Titik ribuan dicek dulu: "1.500" sebagai float terbaca 1,5.
func parseJumlah(s string) (int64, string) {
	var n int64
	switch f, errF := strconv.ParseFloat(s, 64); {
	case s == "":
		return 0, "Jumlah wajib diisi."
	case ribuanValid(s):
		n, _ = strconv.ParseInt(strings.ReplaceAll(s, ".", ""), 10, 64)
	case errF != nil:
		return 0, "Jumlah harus bilangan bulat, mis. 150000 atau 150.000."
	// Sel angka bisa tersimpan sebagai 1.5E+6; yang berdesimal ditolak (uang selalu bilangan bulat).
	case f != math.Trunc(f) || math.Abs(f) > 1e15:
		return 0, "Jumlah harus bilangan bulat Rupiah tanpa desimal."
	default:
		n = int64(f)
	}
	if n <= 0 {
		return 0, "Jumlah harus lebih dari 0."
	}
	return n, ""
}

// ribuanValid: "1.500.000" (grup pertama 1-3 digit, sisanya tepat 3 digit).
func ribuanValid(s string) bool {
	grup := strings.Split(s, ".")
	if len(grup) < 2 {
		return false
	}
	for i, g := range grup {
		if g == "" || len(g) > 3 || (i > 0 && len(g) != 3) || strings.Trim(g, "0123456789") != "" {
			return false
		}
	}
	return true
}
