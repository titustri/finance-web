package backup

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

var skemaUji = Skema{
	Versi:        6,
	Tabel:        []string{"rekening", "transaksi", TabelMigrasi},
	Dikecualikan: []string{"sessions"},
	Kolom: map[string][]kolom{
		"rekening":   {{"id", "bigint"}, {"nama_bank", "varchar"}, {"nama_rekening", "varchar"}},
		"transaksi":  {{"id", "bigint"}, {"rekening_id", "bigint"}, {"catatan", "varchar"}},
		TabelMigrasi: {{"id", "bigint"}, {"version_id", "bigint"}},
	},
}

// strukturSesi: baris 23–26 isiUji, tabel Dikecualikan (struktur saja).
const strukturSesi = "CREATE TABLE IF NOT EXISTS `sessions` (\n  `token_hash` char(64) NOT NULL,\n  PRIMARY KEY (`token_hash`)\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;\n"

var dibuatUji = time.Date(2026, 12, 12, 10, 30, 0, 0, time.FixedZone("WIB", 7*3600))

// isiUji: file backup valid sesuai skemaUji (bentuk sama dengan hasil Dump).
func isiUji() string {
	var buf bytes.Buffer
	w := bufio.NewWriter(&buf)
	insert := func(t string, rows ...[]any) {
		_, _ = w.WriteString(awalInsert(t, skemaUji.Kolom[t]))
		for i, r := range rows {
			if i > 0 {
				_ = w.WriteByte(',')
			}
			_ = w.WriteByte('(')
			for j, v := range r {
				if j > 0 {
					_ = w.WriteByte(',')
				}
				if err := tulisNilai(w, v, skemaUji.Kolom[t][j].tipe); err != nil {
					panic(err)
				}
			}
			_ = w.WriteByte(')')
		}
		_, _ = w.WriteString(";\n")
	}
	tabel := func(t string) {
		_, _ = w.WriteString("DROP TABLE IF EXISTS `" + t + "`;\nCREATE TABLE `" + t + "` (\n  `id` bigint NOT NULL,\n  PRIMARY KEY (`id`)\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;\n")
	}
	_, _ = w.WriteString(header(6, dibuatUji) + "\n" + setAwal1 + "\n" + setAwal2 + "\n")
	tabel("rekening")
	insert("rekening", []any{int64(1), "BCA", nil}, []any{[]byte("2"), []byte("Bank 'Jago' \\ \"x\"\n\r\x00\x1a 🎉"), "Tabungan"})
	tabel("transaksi")
	insert("transaksi", []any{int64(7), int64(2), "Kopi; DROP TABLE x;--"})
	insert("transaksi", []any{int64(8), int64(-1), ""})
	tabel(TabelMigrasi)
	insert(TabelMigrasi, []any{int64(1), int64(6)})
	_, _ = w.WriteString(strukturSesi + setAkhir + "\n" + awalPenut + "5\n")
	_ = w.Flush()
	return buf.String()
}

func gz(t *testing.T, s string) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	if _, err := z.Write([]byte(s)); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestParseValid(t *testing.T) {
	d, err := Parse(bytes.NewReader(gz(t, isiUji())), skemaUji)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := map[string][][]any{
		"rekening":   {{"1", "BCA", nil}, {"2", "Bank 'Jago' \\ \"x\"\n\r\x00\x1a 🎉", "Tabungan"}},
		"transaksi":  {{"7", "2", "Kopi; DROP TABLE x;--"}, {"8", "-1", ""}},
		TabelMigrasi: {{"1", "6"}},
	}
	if !reflect.DeepEqual(d.Baris, want) {
		t.Errorf("Baris = %#v\nmau %#v", d.Baris, want)
	}
	if !d.Dibuat.Equal(dibuatUji) || d.Jumlah("transaksi") != 2 {
		t.Errorf("Dibuat = %v, jumlah transaksi %d", d.Dibuat, d.Jumlah("transaksi"))
	}
}

func TestParseDitolak(t *testing.T) {
	valid := isiUji()
	ganti := func(lama, baru string) []byte {
		if !strings.Contains(valid, lama) {
			t.Fatalf("isi uji tidak memuat %q", lama)
		}
		return gz(t, strings.Replace(valid, lama, baru, 1))
	}
	compressed := gz(t, valid)
	tests := []struct {
		name string
		file []byte
		want error
	}{
		{"bukan gzip", []byte("INSERT INTO rekening VALUES (1);"), errBukanBackup},
		{"gzip tapi bukan backup", gz(t, "-- MySQL dump 10.13\nDROP DATABASE keuangan;\n"), errBukanBackup},
		{"kosong", gz(t, ""), errBukanBackup},
		{"schema beda", ganti("schema=6", "schema=5"), errVersiBerbeda},
		{"format lama (sebelum struktur tabel dikecualikan)", ganti("format=2", "format=1"), errVersiBerbeda},
		{"gzip terpotong", compressed[:len(compressed)/2], errTerpotong},
		{"tanpa penutup", gz(t, strings.TrimSuffix(valid, awalPenut+"5\n")), errTerpotong},
		{"tanpa SET akhir & penutup", gz(t, valid[:strings.Index(valid, setAkhir)]), errTerpotong},
		{"jumlah baris penutup beda", ganti(awalPenut+"5", awalPenut+"6"), errTerpotong},
		{"baris terakhir tanpa newline", gz(t, strings.TrimSuffix(valid, "\n")), errTerpotong},
		{"tabel terakhir hilang", gz(t, valid[:strings.Index(valid, "DROP TABLE IF EXISTS `goose")]+setAkhir+"\n"+awalPenut+"4\n"), errBaris(17)},
		{"UPDATE di tengah", ganti("INSERT INTO `transaksi`", "UPDATE `rekening` SET nama_bank='x';\nINSERT INTO `transaksi`"), errBaris(15)},
		{"DROP di dalam CREATE", ganti("  `id` bigint NOT NULL,\n", "  `id` bigint NOT NULL,\nDROP TABLE `kategori`;\n"), errBaris(7)},
		{"statement menjorok di dalam CREATE", ganti("  `id` bigint NOT NULL,\n", "  `id` bigint NOT NULL); DELETE FROM kategori; --\n"), errBaris(6)},
		{"DROP di tengah", ganti("INSERT INTO `transaksi`", "DROP TABLE `rekening`;\nINSERT INTO `transaksi`"), errBaris(15)},
		{"DELETE setelah penutup", gz(t, valid+"DELETE FROM rekening;\n"), errBaris(29)},
		{"struktur tabel dikecualikan hilang", ganti(strukturSesi, ""), errBaris(23)},
		{"CREATE tabel dikecualikan tanpa IF NOT EXISTS", ganti("CREATE TABLE IF NOT EXISTS `sessions`", "CREATE TABLE `sessions`"), errBaris(23)},
		{"DROP tabel dikecualikan", ganti(strukturSesi, "DROP TABLE IF EXISTS `sessions`;\n"+strukturSesi), errBaris(23)},
		{"data tabel dikecualikan", ganti(strukturSesi, strukturSesi+"INSERT INTO `sessions` (`token_hash`) VALUES ('x');\n"), errBaris(27)},
		{"perintah lain setelah INSERT di baris sama", ganti("(1,6);", "(1,6); DROP TABLE rekening;"), errBaris(22)},
		{"INSERT tabel tak dikenal", ganti("INSERT INTO `transaksi` (`id`,`rekening_id`,`catatan`) VALUES (7", "INSERT INTO `sessions` (`token_hash`) VALUES ('x');\nINSERT INTO `transaksi` (`id`,`rekening_id`,`catatan`) VALUES (7"), errBaris(15)},
		{"INSERT tabel lain di bagian tabel ini", ganti("INSERT INTO `transaksi` (`id`,`rekening_id`,`catatan`) VALUES (7", "INSERT INTO `rekening` (`id`,`nama_bank`,`nama_rekening`) VALUES (9,'x',NULL);\nINSERT INTO `transaksi` (`id`,`rekening_id`,`catatan`) VALUES (7"), errBaris(15)},
		{"kolom tak dikenal", ganti("`rekening_id`,`catatan`) VALUES (7", "`rekening_id`,`catatan`,`hapus`) VALUES (7"), errBaris(15)},
		{"jumlah nilai beda", ganti("(7,2,", "(7,2,3,"), errBaris(15)},
		{"escape tak dikenal", ganti("'Kopi;", "'\\xKopi;"), errBaris(15)},
		{"string tidak ditutup", ganti("'Kopi; DROP TABLE x;--')", "'Kopi"), errBaris(15)},
		{"nilai ekspresi", ganti("(7,2,", "(7,SLEEP(5),"), errBaris(15)},
		{"DROP tabel tak dikenal", ganti("DROP TABLE IF EXISTS `transaksi`;", "DROP TABLE IF EXISTS `sessions`;"), errBaris(10)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(bytes.NewReader(tt.file), skemaUji)
			if !errors.Is(err, tt.want) {
				t.Errorf("err = %v, mau %v", err, tt.want)
			}
		})
	}
}

// Gzip bomb: file kecil yang mengembang > 200 MB ditolak tanpa membaca semuanya ke memori.
func TestParseGzipBomb(t *testing.T) {
	var buf bytes.Buffer
	z, _ := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
	_, _ = z.Write([]byte(header(6, dibuatUji) + "\n" + setAwal1 + "\n" + setAwal2 + "\nDROP TABLE IF EXISTS `rekening`;\nCREATE TABLE `rekening` (\n"))
	baris := []byte("  " + strings.Repeat("x", 1<<20) + "\n")
	for range 201 {
		_, _ = z.Write(baris)
	}
	_ = z.Close()
	if buf.Len() > 1<<20 {
		t.Fatalf("file uji %d byte, mau kecil", buf.Len())
	}
	if _, err := Parse(bytes.NewReader(buf.Bytes()), skemaUji); !errors.Is(err, errTerlaluBesar) {
		t.Errorf("err = %v, mau %v", err, errTerlaluBesar)
	}
}
