package service

import (
	"bytes"
	"compress/gzip"
	"database/sql"
	"errors"
	"io"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"keuangan/internal/backup"
	"keuangan/internal/repository"
	"keuangan/migrations"
)

// backupDB: restore mengosongkan semua tabel, jadi test F25 pakai DB terpisah (keuangan_backup), bukan
// transaction yang di-rollback seperti test lain. MaxOpenConns 1 supaya bisa cek FOREIGN_KEY_CHECKS koneksi yang dipakai ulang.
func backupDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_BACKUP_DSN")
	if dsn == "" {
		t.Skip("TEST_BACKUP_DSN kosong, integration test dilewati (pakai `make test`)")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("buka db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	if err := migrations.Up(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	kosongkan(t, db)
	return db
}

func kosongkan(t *testing.T, db *sql.DB) {
	t.Helper()
	conn, err := db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	q := []string{"SET FOREIGN_KEY_CHECKS=0"}
	for _, tb := range append(slices.Clone(backup.Tabel), backup.Dikecualikan...) {
		if tb != backup.TabelMigrasi {
			q = append(q, "DELETE FROM `"+tb+"`")
		}
	}
	for _, s := range append(q, "SET FOREIGN_KEY_CHECKS=1") {
		if _, err := conn.ExecContext(t.Context(), s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
}

const (
	stringSulit = "Bank 'Jago' \\ \"x\"\nbaris2\r\ttab \x00\x1a 🎉"
	tokenSesi   = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	hashAkunUji = "$2a$10$hashAkunUjiYangTidakBolehMasukFileBackup0123456789abc"
)

// seedBackup mengisi semua tabel backup (termasuk kolom generated) + akun & satu sesi login (dikecualikan dari backup).
func seedBackup(t *testing.T, db *sql.DB) {
	t.Helper()
	seed := []struct {
		q    string
		args []any
	}{
		{"INSERT INTO rekening (id, nama_bank, nama_rekening, saldo_awal) VALUES (1, 'BCA', NULL, 1000000), (2, ?, 'Tabungan 😀', 0)", []any{stringSulit}},
		{"INSERT INTO kategori (id, nama, jenis) VALUES (1, 'Gaji', 'pemasukan'), (2, 'Makan', 'pengeluaran')", nil},
		{"INSERT INTO transaksi (id, jenis, rekening_id, rekening_tujuan_id, kategori_id, jumlah, biaya_admin, tanggal, catatan) VALUES " +
			"(1, 'pemasukan', 1, NULL, 1, 500000, 0, '2026-01-05', NULL), (2, 'pengeluaran', 1, NULL, 2, 25000, 0, '2026-01-06', ?), " +
			"(3, 'transfer', 1, 2, NULL, 100000, 2500, '2026-01-07', 'Kopi; DROP TABLE x;--')", []any{stringSulit}},
		{"INSERT INTO planning (id, bulan) VALUES (1, '2026-01-01')", nil},
		{"INSERT INTO planning_template (id, nama, tipe, is_default) VALUES (1, 'Default', 'bulanan', 1)", nil},
		{"INSERT INTO planning_section (id, planning_id, tipe, nama, template_id) VALUES (1, 1, 'bulanan', 'Januari', 1), (2, 1, 'event', 'Liburan', NULL)", nil},
		{"INSERT INTO planning_template_item (id, template_id, nama, grup, jenis, kategori_id, nominal) VALUES (1, 1, 'Makan', 'living', 'pengeluaran', 2, 1000000)", nil},
		{"INSERT INTO planning_template_pemasukan (id, template_id, nama, nominal) VALUES (1, 1, 'Gaji', 5000000)", nil},
		{"INSERT INTO planning_item (id, section_id, nama, grup, template_id, jenis, kategori_id, nominal, catatan, transaksi_id) VALUES " +
			"(1, 1, 'Makan', 'living', 1, 'pengeluaran', 2, 1000000, ?, 2)", []any{stringSulit}},
		{"INSERT INTO planning_pemasukan (id, section_id, nama, nominal) VALUES (1, 1, 'Gaji', 5000000)", nil},
		{"INSERT INTO planning_template_terapan (section_id, template_id) VALUES (1, 1)", nil},
		{"INSERT INTO belanja_plan (id, nama, budget) VALUES (1, 'Laptop', 15000000)", nil},
		{"INSERT INTO belanja_item (id, plan_id, nama, harga, url, prioritas) VALUES (1, 1, 'Laptop X', 14000000, 'https://x.com/a?b=1&c=2', 'wajib')", nil},
		{"INSERT INTO sessions (token_hash, expires_at) VALUES (?, '2099-01-01 00:00:00')", []any{tokenSesi}},
		{"INSERT INTO akun (id, username, password_hash) VALUES (1, 'pemilik', ?)", []any{hashAkunUji}},
	}
	for _, s := range seed {
		if _, err := db.ExecContext(t.Context(), s.q, s.args...); err != nil {
			t.Fatalf("%s: %v", s.q, err)
		}
	}
}

// isiDB: semua baris semua tabel (termasuk kolom generated, akun & sessions) sebagai teks, NULL dibedakan dari string.
func isiDB(t *testing.T, db *sql.DB) map[string][]string {
	t.Helper()
	hasil := map[string][]string{}
	for _, tb := range append(slices.Clone(backup.Tabel), backup.Dikecualikan...) {
		rows, err := db.QueryContext(t.Context(), "SELECT * FROM `"+tb+"` ORDER BY 1")
		if err != nil {
			t.Fatal(err)
		}
		cols, _ := rows.Columns()
		for rows.Next() {
			v := make([]sql.RawBytes, len(cols))
			ptr := make([]any, len(cols))
			for i := range v {
				ptr[i] = &v[i]
			}
			if err := rows.Scan(ptr...); err != nil {
				t.Fatal(err)
			}
			baris := make([]string, len(v))
			for i, b := range v {
				baris[i] = "NULL"
				if b != nil {
					baris[i] = strconv.Quote(string(b))
				}
			}
			hasil[tb] = append(hasil[tb], strings.Join(baris, ","))
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		_ = rows.Close()
	}
	return hasil
}

func gunzip(t *testing.T, file []byte) string {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	isi, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return string(isi)
}

func downloadBackup(t *testing.T, s *Backup) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := s.Download(t.Context(), &buf); err != nil {
		t.Fatalf("download: %v", err)
	}
	return buf.Bytes()
}

func TestTabelLengkap(t *testing.T) {
	db := backupDB(t)
	rows, err := db.QueryContext(t.Context(), "SHOW TABLES")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var ada []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		ada = append(ada, n)
	}
	want := slices.Sorted(slices.Values(append(slices.Clone(backup.Tabel), backup.Dikecualikan...)))
	if slices.Sort(ada); !reflect.DeepEqual(ada, want) {
		t.Fatalf("tabel DB = %v, backup.Tabel + Dikecualikan = %v (tabel baru wajib ditambah ke salah satunya)", ada, want)
	}
}

func TestBackupRoundTrip(t *testing.T) {
	db := backupDB(t)
	seedBackup(t, db)
	sebelum := isiDB(t, db)
	s := NewBackup(db)
	file := downloadBackup(t, s)

	// Data akun & sesi tidak ikut file; strukturnya ditulis CREATE TABLE IF NOT EXISTS tanpa DROP.
	isi := gunzip(t, file)
	for _, dilarang := range []string{"INSERT INTO `akun`", "INSERT INTO `sessions`", "DROP TABLE IF EXISTS `akun`", "DROP TABLE IF EXISTS `sessions`", hashAkunUji, tokenSesi, "pemilik"} {
		if strings.Contains(isi, dilarang) {
			t.Errorf("file backup memuat %q", dilarang)
		}
	}
	for _, wajib := range []string{"\nCREATE TABLE IF NOT EXISTS `sessions` (\n", "\nCREATE TABLE IF NOT EXISTS `akun` (\n", "format=2 "} {
		if !strings.Contains(isi, wajib) {
			t.Errorf("file backup tidak memuat %q", wajib)
		}
	}

	// Kosongkan data, ganti akun & tambah sesi (harus tetap setelah restore), tambah data yang harus hilang.
	conn, _ := db.Conn(t.Context())
	for _, q := range []string{"SET FOREIGN_KEY_CHECKS=0", "DELETE FROM belanja_item", "DELETE FROM planning_item", "DELETE FROM transaksi",
		"DELETE FROM rekening", "SET FOREIGN_KEY_CHECKS=1", "INSERT INTO rekening (id, nama_bank) VALUES (99, 'Sesudah backup')",
		"UPDATE akun SET username = 'diganti-setelah-backup', password_hash = 'hash-setelah-backup'",
		"INSERT INTO sessions (token_hash, expires_at) VALUES ('" + strings.Repeat("b", 64) + "', '2099-01-01 00:00:00')"} {
		if _, err := conn.ExecContext(t.Context(), q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	_ = conn.Close()
	sekarang := isiDB(t, db)
	sebelum["akun"], sebelum["sessions"] = sekarang["akun"], sekarang["sessions"]

	ring, err := s.Periksa(t.Context(), bytes.NewReader(file))
	if err != nil {
		t.Fatalf("periksa: %v", err)
	}
	want := RingkasanBackup{ID: ring.ID, Dibuat: ring.Dibuat, Rekening: 2, Transaksi: 3, Kategori: 2, Planning: 1, Belanja: 1}
	if ring != want || ring.ID == "" || time.Since(ring.Dibuat) > time.Minute {
		t.Fatalf("ringkasan = %+v", ring)
	}
	if got := isiDB(t, db)["rekening"]; len(got) != 1 {
		t.Fatalf("periksa mengubah data: rekening = %v", got)
	}

	hasil, err := s.Restore(t.Context(), ring.ID)
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if hasil != (HasilRestore{Transaksi: 3, Rekening: 2}) {
		t.Fatalf("hasil = %+v", hasil)
	}
	if sesudah := isiDB(t, db); !reflect.DeepEqual(sebelum, sesudah) {
		for tb := range sebelum {
			if !reflect.DeepEqual(sebelum[tb], sesudah[tb]) {
				t.Errorf("%s:\nsebelum %v\nsesudah %v", tb, sebelum[tb], sesudah[tb])
			}
		}
		t.FailNow()
	}
	var fk int
	if err := db.QueryRowContext(t.Context(), "SELECT @@FOREIGN_KEY_CHECKS").Scan(&fk); err != nil || fk != 1 {
		t.Fatalf("FOREIGN_KEY_CHECKS koneksi = %d, %v", fk, err)
	}
	if _, err := s.Restore(t.Context(), ring.ID); !errors.Is(err, ErrRestoreTidakAda) {
		t.Fatalf("restore kedua err = %v, mau ErrRestoreTidakAda", err)
	}
}

// File lolos parser tapi INSERT tabel terakhir ditolak MySQL (enum tak valid) -> semua DELETE/INSERT sebelumnya di-rollback.
func TestRestoreGagalDiTengah(t *testing.T) {
	db := backupDB(t)
	seedBackup(t, db)
	s := NewBackup(db)
	rusak := strings.Replace(gunzip(t, downloadBackup(t, s)), "'wajib',NULL", "'bukan-enum',NULL", 1)
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	_, _ = zw.Write([]byte(rusak))
	_ = zw.Close()

	ring, err := s.Periksa(t.Context(), &buf)
	if err != nil {
		t.Fatalf("periksa: %v", err)
	}
	if _, err := db.ExecContext(t.Context(), "INSERT INTO rekening (id, nama_bank) VALUES (99, 'Sesudah backup')"); err != nil {
		t.Fatal(err)
	}
	sebelum := isiDB(t, db)
	if _, err := s.Restore(t.Context(), ring.ID); err == nil {
		t.Fatal("restore enum rusak harus gagal")
	}
	if sesudah := isiDB(t, db); !reflect.DeepEqual(sebelum, sesudah) {
		t.Fatalf("data berubah setelah restore gagal:\nsebelum %v\nsesudah %v", sebelum, sesudah)
	}
	var fk int
	if err := db.QueryRowContext(t.Context(), "SELECT @@FOREIGN_KEY_CHECKS").Scan(&fk); err != nil || fk != 1 {
		t.Fatalf("FOREIGN_KEY_CHECKS koneksi = %d, %v", fk, err)
	}
}

func TestRestoreKedaluwarsa(t *testing.T) {
	db := backupDB(t)
	seedBackup(t, db)
	s := NewBackup(db)
	file := downloadBackup(t, s)
	sekarang := time.Now()
	s.now = func() time.Time { return sekarang }

	ring, err := s.Periksa(t.Context(), bytes.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Restore(t.Context(), "id-lain"); !errors.Is(err, ErrRestoreTidakAda) {
		t.Fatalf("id tak dikenal err = %v", err)
	}
	if n := s.CleanupPeriksa(); n != 0 {
		t.Fatalf("cleanup sebelum 30 menit = %d", n)
	}
	sekarang = sekarang.Add(30 * time.Minute)
	if _, err := s.Restore(t.Context(), ring.ID); !errors.Is(err, ErrRestoreTidakAda) {
		t.Fatalf("kedaluwarsa err = %v", err)
	}

	ring, _ = s.Periksa(t.Context(), bytes.NewReader(file))
	sekarang = sekarang.Add(30 * time.Minute)
	if n := s.CleanupPeriksa(); n != 1 {
		t.Fatalf("cleanup = %d, mau 1", n)
	}
	if _, err := s.Restore(t.Context(), ring.ID); !errors.Is(err, ErrRestoreTidakAda) {
		t.Fatalf("setelah cleanup err = %v", err)
	}
}

func TestPeriksaFileDitolak(t *testing.T) {
	db := backupDB(t)
	s := NewBackup(db)
	var ve ValidationError
	if _, err := s.Periksa(t.Context(), strings.NewReader("bukan gzip")); !errors.As(err, &ve) || ve.Pesan != "File bukan backup keuangan." {
		t.Fatalf("err = %v", err)
	}
}

// Restore manual (cara README: file dijalankan apa adanya oleh MySQL) ke DB tanpa tabel, lalu alur start app:
// migration (sudah tercatat di goose_db_version dari file) -> akun di-seed dari env -> bisa login.
func TestRestoreManualKeDBKosong(t *testing.T) {
	db := backupDB(t)
	seedBackup(t, db)
	sebelum := isiDB(t, db)
	sql1 := gunzip(t, downloadBackup(t, NewBackup(db)))

	conn, err := db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	rows, err := conn.QueryContext(t.Context(), "SHOW TABLES")
	if err != nil {
		t.Fatal(err)
	}
	q := []string{"SET FOREIGN_KEY_CHECKS=0"}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		q = append(q, "DROP TABLE `"+n+"`")
	}
	_ = rows.Close()
	for _, s := range append(q, "SET FOREIGN_KEY_CHECKS=1") {
		if _, err := conn.ExecContext(t.Context(), s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	_ = conn.Close()

	multi, err := sql.Open("mysql", os.Getenv("TEST_BACKUP_DSN")+"&multiStatements=true")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = multi.Close() }()
	if _, err := multi.ExecContext(t.Context(), sql1); err != nil {
		t.Fatalf("jalankan file backup: %v", err)
	}

	if err := migrations.Up(t.Context(), db); err != nil {
		t.Fatalf("migration setelah restore manual: %v", err)
	}
	sesudah := isiDB(t, db)
	if len(sesudah["akun"]) != 0 || len(sesudah["sessions"]) != 0 {
		t.Fatalf("akun/sesi harus kosong (tidak ikut backup): %v %v", sesudah["akun"], sesudah["sessions"])
	}
	for _, tb := range backup.Tabel {
		if !reflect.DeepEqual(sebelum[tb], sesudah[tb]) {
			t.Errorf("%s:\nsebelum %v\nsesudah %v", tb, sebelum[tb], sesudah[tb])
		}
	}

	hash, _ := bcrypt.GenerateFromPassword([]byte("password-dari-env"), bcrypt.MinCost)
	a := NewAuth(repository.New(db), NewTxFunc(db), time.Hour)
	if err := a.SiapkanAkun(t.Context(), "dari-env", string(hash)); err != nil {
		t.Fatalf("seed akun dari env: %v", err)
	}
	if _, err := a.Login(t.Context(), ipA, "dari-env", "password-dari-env"); err != nil {
		t.Fatalf("login setelah restore manual: %v", err)
	}
}
