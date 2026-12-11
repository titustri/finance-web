package migrations

import (
	"database/sql"
	"os"
	"testing"

	_ "github.com/go-sql-driver/mysql"
	"github.com/pressly/goose/v3"
)

// migrasiDB: DB terpisah (TEST_MIGRASI_DSN) karena migration down/up menghapus tabel; dikosongkan lalu naik ke versi awal.
type migrasiDB struct {
	t  *testing.T
	db *sql.DB
	p  *goose.Provider
}

func bukaMigrasi(t *testing.T, versi int64) migrasiDB {
	t.Helper()
	dsn := os.Getenv("TEST_MIGRASI_DSN")
	if dsn == "" {
		t.Skip("TEST_MIGRASI_DSN kosong, test migration dilewati (pakai `make test`)")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	p, err := goose.NewProvider(goose.DialectMySQL, db, fsys)
	if err != nil {
		t.Fatal(err)
	}
	m := migrasiDB{t: t, db: db, p: p}
	m.downTo(0)
	m.upTo(versi)
	return m
}

func (m migrasiDB) upTo(versi int64) {
	m.t.Helper()
	if _, err := m.p.UpTo(m.t.Context(), versi); err != nil {
		m.t.Fatalf("up ke %d: %v", versi, err)
	}
}

func (m migrasiDB) downTo(versi int64) {
	m.t.Helper()
	if _, err := m.p.DownTo(m.t.Context(), versi); err != nil {
		m.t.Fatalf("down ke %d: %v", versi, err)
	}
}

func (m migrasiDB) exec(query string, args ...any) {
	m.t.Helper()
	if _, err := m.db.ExecContext(m.t.Context(), query, args...); err != nil {
		m.t.Fatalf("%s: %v", query, err)
	}
}

func (m migrasiDB) scan(query string, dest ...any) {
	m.t.Helper()
	if err := m.db.QueryRowContext(m.t.Context(), query).Scan(dest...); err != nil {
		m.t.Fatalf("%s: %v", query, err)
	}
}

// TestMigrasiPlanningSection (F17): data planning lama pindah ke section bulanan dan bisa di-rollback.
func TestMigrasiPlanningSection(t *testing.T) {
	m := bukaMigrasi(t, 3)
	ctx, db, exec, scan := t.Context(), m.db, m.exec, m.scan

	exec("INSERT INTO rekening (id, nama_bank, saldo_awal) VALUES (1, 'BCA', 0), (2, 'BNI', 0)")
	exec("INSERT INTO kategori (id, nama, jenis) VALUES (1, 'Makan', 'pengeluaran')")
	exec("INSERT INTO planning (id, bulan, pemasukan) VALUES (1, '2026-10-01', 5000000), (2, '2026-11-01', 0)")
	exec(`INSERT INTO planning_item (planning_id, nama, grup, jenis, kategori_id, rekening_tujuan_id, nominal) VALUES
		(1, 'Makan', 'living', 'pengeluaran', 1, NULL, 100),
		(1, 'Nabung', 'saving', 'transfer', NULL, 2, 200),
		(2, 'Jajan', 'playing', 'pengeluaran', 1, NULL, 50)`)
	exec("INSERT INTO planning_template (id, nama, pemasukan) VALUES (1, 'Normal', 9000000)")
	exec("INSERT INTO planning_template_item (template_id, nama, grup, jenis, kategori_id, nominal) VALUES (1, 'Makan', 'living', 'pengeluaran', 1, 100)")

	m.upTo(4)
	var section, bulanan int
	var pemasukan int64
	var nama string
	scan("SELECT COUNT(*), SUM(tipe = 'bulanan') FROM planning_section", &section, &bulanan)
	if section != 2 || bulanan != 2 {
		t.Errorf("section = %d (bulanan %d), mau 1 section bulanan per planning", section, bulanan)
	}
	scan("SELECT nama, pemasukan FROM planning_section WHERE planning_id = 1", &nama, &pemasukan)
	if nama != "Bulanan" || pemasukan != 5_000_000 {
		t.Errorf("section planning 1 = %q %d", nama, pemasukan)
	}
	var itemPindah int
	scan(`SELECT COUNT(*) FROM planning_item pi JOIN planning_section s ON s.id = pi.section_id
		WHERE (s.planning_id = 1 AND pi.nama IN ('Makan', 'Nabung')) OR (s.planning_id = 2 AND pi.nama = 'Jajan')`, &itemPindah)
	if itemPindah != 3 {
		t.Errorf("item yang pindah ke section yang benar = %d, mau 3", itemPindah)
	}
	var tipe string
	var isDefault bool
	scan("SELECT tipe, is_default FROM planning_template WHERE id = 1", &tipe, &isDefault)
	if tipe != "bulanan" || isDefault {
		t.Errorf("template lama = %s default %v, mau bulanan bukan default", tipe, isDefault)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO planning_section (planning_id, tipe, nama) VALUES (1, 'bulanan', 'Kedua')"); err == nil {
		t.Error("section bulanan kedua di planning yang sama berhasil dibuat")
	}

	// Data F17 yang tidak ada di skema lama: section event + item tanpa grup.
	exec("INSERT INTO planning_section (id, planning_id, tipe, nama, pemasukan) VALUES (10, 1, 'event', 'Lebaran', 2000000)")
	exec("INSERT INTO planning_item (section_id, nama, grup, jenis, kategori_id, nominal) VALUES (10, 'Baju', NULL, 'pengeluaran', 1, 300)")

	m.downTo(3)
	scan("SELECT pemasukan FROM planning WHERE id = 1", &pemasukan)
	if pemasukan != 7_000_000 {
		t.Errorf("pemasukan planning 1 setelah rollback = %d, mau 7jt (bulanan + event)", pemasukan)
	}
	var item1 int
	var grupBaju string
	scan("SELECT COUNT(*) FROM planning_item WHERE planning_id = 1", &item1)
	scan("SELECT grup FROM planning_item WHERE nama = 'Baju'", &grupBaju)
	if item1 != 3 || grupBaju != "living" {
		t.Errorf("rollback: %d item di planning 1, grup Baju %q; mau 3 item, living", item1, grupBaju)
	}

	// Up lagi setelah rollback tetap jalan.
	m.upTo(4)
}

// TestMigrasiPemasukan (F19): kolom pemasukan lama jadi baris "Pemasukan" dan bisa di-rollback.
func TestMigrasiPemasukan(t *testing.T) {
	m := bukaMigrasi(t, 4)
	exec, scan := m.exec, m.scan

	exec("INSERT INTO planning (id, bulan) VALUES (1, '2026-10-01')")
	exec("INSERT INTO planning_template (id, nama, pemasukan) VALUES (1, 'Normal', 9000000), (2, 'Kosong', 0)")
	exec(`INSERT INTO planning_section (id, planning_id, tipe, nama, pemasukan) VALUES
		(1, 1, 'bulanan', 'Bulanan', 5000000), (2, 1, 'event', 'Lebaran', 2000000), (3, 1, 'event', 'Servis', 0)`)
	exec("INSERT INTO planning_template_terapan (section_id, template_id, pemasukan_ditambahkan) VALUES (1, 1, 9000000)")

	m.upTo(5)
	var n int
	var total int64
	scan("SELECT COUNT(*), SUM(nominal) FROM planning_pemasukan WHERE nama = 'Pemasukan' AND template_id IS NULL", &n, &total)
	if n != 2 || total != 7_000_000 {
		t.Errorf("baris pemasukan section = %d (total %d), mau 2 baris manual 7jt (section 0 tanpa baris)", n, total)
	}
	var sectionID int64
	scan("SELECT section_id FROM planning_pemasukan WHERE nominal = 5000000", &sectionID)
	if sectionID != 1 {
		t.Errorf("baris 5jt di section %d, mau 1", sectionID)
	}
	scan("SELECT COUNT(*), SUM(nominal) FROM planning_template_pemasukan WHERE template_id = 1 AND nama = 'Pemasukan'", &n, &total)
	if n != 1 || total != 9_000_000 {
		t.Errorf("baris pemasukan template = %d (total %d)", n, total)
	}
	scan("SELECT COUNT(*) FROM planning_template_pemasukan WHERE template_id = 2", &n)
	if n != 0 {
		t.Errorf("template pemasukan 0 punya %d baris", n)
	}
	for _, q := range []string{
		"SELECT pemasukan FROM planning_section", "SELECT pemasukan FROM planning_template",
		"SELECT pemasukan_ditambahkan FROM planning_template_terapan",
	} {
		if _, err := m.db.ExecContext(t.Context(), q); err == nil {
			t.Errorf("kolom lama masih ada: %s", q)
		}
	}

	// Data F19: baris dari template yang diterapkan + baris manual tambahan.
	exec("INSERT INTO planning_pemasukan (section_id, nama, nominal, template_id) VALUES (1, 'Gaji', 9000000, 1), (1, 'Freelance', 1000000, NULL)")
	exec("INSERT INTO planning_template_pemasukan (template_id, nama, nominal) VALUES (2, 'Bonus', 300000)")

	m.downTo(4)
	var pemasukan, ditambahkan int64
	scan("SELECT pemasukan FROM planning_section WHERE id = 1", &pemasukan)
	scan("SELECT pemasukan_ditambahkan FROM planning_template_terapan WHERE section_id = 1", &ditambahkan)
	if pemasukan != 15_000_000 || ditambahkan != 9_000_000 {
		t.Errorf("rollback section 1: pemasukan %d, ditambahkan %d; mau 15jt, 9jt", pemasukan, ditambahkan)
	}
	var tpl1, tpl2, servis int64
	scan("SELECT pemasukan FROM planning_template WHERE id = 1", &tpl1)
	scan("SELECT pemasukan FROM planning_template WHERE id = 2", &tpl2)
	scan("SELECT pemasukan FROM planning_section WHERE id = 3", &servis)
	if tpl1 != 9_000_000 || tpl2 != 300_000 || servis != 0 {
		t.Errorf("rollback: template %d / %d, section tanpa baris %d", tpl1, tpl2, servis)
	}
	if _, err := m.db.ExecContext(t.Context(), "UPDATE planning_section SET pemasukan = -1 WHERE id = 3"); err == nil {
		t.Error("CHECK pemasukan >= 0 hilang setelah rollback")
	}

	m.upTo(5)
}

// TestMigrasiBelanja (F23): tabel baru, tidak menyentuh tabel planning; bisa di-rollback lalu naik lagi.
func TestMigrasiBelanja(t *testing.T) {
	m := bukaMigrasi(t, 5)
	m.exec("INSERT INTO planning (id, bulan) VALUES (1, '2026-10-01')")

	m.upTo(6)
	m.exec("INSERT INTO belanja_plan (id, nama, budget) VALUES (1, 'Rumah', 1000)")
	m.exec("INSERT INTO belanja_item (plan_id, nama, harga, jumlah) VALUES (1, 'Sofa', 500, 2)")
	for _, q := range []string{
		"INSERT INTO belanja_plan (nama, budget) VALUES ('rumah', 0)",
		"INSERT INTO belanja_plan (nama, budget) VALUES ('Minus', -1)",
		"INSERT INTO belanja_item (plan_id, nama, harga, jumlah) VALUES (1, 'Gratis', 0, 1)",
		"INSERT INTO belanja_item (plan_id, nama, harga, jumlah) VALUES (1, 'Banyak', 1, 10000)",
	} {
		if _, err := m.db.ExecContext(t.Context(), q); err == nil {
			t.Errorf("constraint tidak menolak: %s", q)
		}
	}
	m.exec("DELETE FROM belanja_plan WHERE id = 1")
	var n int
	m.scan("SELECT COUNT(*) FROM belanja_item", &n)
	if n != 0 {
		t.Errorf("barang tidak ikut terhapus bersama plan (%d)", n)
	}

	m.downTo(5)
	if _, err := m.db.ExecContext(t.Context(), "SELECT 1 FROM belanja_plan"); err == nil {
		t.Error("tabel belanja_plan masih ada setelah rollback")
	}
	m.scan("SELECT COUNT(*) FROM planning", &n)
	if n != 1 {
		t.Errorf("data planning berubah (%d baris)", n)
	}
	m.upTo(6)
}
