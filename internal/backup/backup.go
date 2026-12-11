// Package backup menulis dump .sql (F25) dan membaca balik file itu untuk restore di aplikasi.
// Restore tidak pernah mengeksekusi SQL dari file: hanya INSERT dengan bentuk persis hasil Dump yang
// diterima, nilainya di-lexer sendiri lalu dimasukkan sebagai parameter.
package backup

import (
	"bufio"
	"compress/gzip"
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	Format      = 2 // 2: + struktur tabel Dikecualikan (F28)
	MaksUpload  = 20 << 20
	MaksEkstrak = 200 << 20 // anti gzip bomb
	batch       = 500
)

// Tabel aplikasi dalam urutan dump (struktur + data). TestTabelLengkap memastikan Tabel + Dikecualikan = semua tabel di DB
// (tabel baru wajib ditambah ke salah satunya).
var Tabel = []string{
	"rekening", "kategori", "transaksi",
	"planning", "planning_section", "planning_item", "planning_pemasukan",
	"planning_template", "planning_template_item", "planning_template_pemasukan", "planning_template_terapan",
	"belanja_plan", "belanja_item",
	TabelMigrasi,
}

// Dikecualikan: data tidak di-dump dan tidak disentuh restore (restore tidak me-logout user dan tidak mengubah
// username/password). Strukturnya tetap ditulis sebagai CREATE TABLE IF NOT EXISTS (tanpa DROP) supaya restore manual
// ke DB kosong punya tabelnya: goose_db_version di dump sudah menandai migration-nya terpasang.
var Dikecualikan = []string{"sessions", "akun"}

// TabelMigrasi ikut di-dump (restore manual lewat mysql butuh versi migration), tapi tidak ditulis restore
// aplikasi: versi sudah dipastikan sama, dan isi tabel goose tidak boleh ditentukan file upload.
const TabelMigrasi = "goose_db_version"

// ErrFile: file ditolak; Pesan ditampilkan ke user.
type ErrFile struct{ Pesan string }

func (e ErrFile) Error() string { return e.Pesan }

var (
	errBukanBackup   = ErrFile{"File bukan backup keuangan."}
	errVersiBerbeda  = ErrFile{"Backup dari versi aplikasi berbeda, restore manual lewat mysql (lihat README)."}
	errTerpotong     = ErrFile{"File backup tidak lengkap (terpotong). Download ulang backup-nya."}
	errTerlaluBesar  = ErrFile{"Isi backup maksimal 200 MB setelah diekstrak."}
	errBatasTerlewat = errors.New("batas ekstrak terlewat")
)

func errBaris(n int) ErrFile {
	return ErrFile{fmt.Sprintf("File backup berisi perintah atau data yang tidak dikenal (baris %d).", n)}
}

type kolom struct {
	nama string
	tipe string // DATA_TYPE information_schema
}

// Skema: versi migration + kolom non-generated tiap tabel (urut ORDINAL_POSITION) di DB sekarang.
type Skema struct {
	Versi        int64
	Tabel        []string
	Dikecualikan []string
	Kolom        map[string][]kolom
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func BacaSkema(ctx context.Context, q queryer) (Skema, error) {
	s := Skema{Tabel: Tabel, Dikecualikan: Dikecualikan, Kolom: map[string][]kolom{}}
	if err := q.QueryRowContext(ctx, "SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version WHERE is_applied").Scan(&s.Versi); err != nil {
		return s, fmt.Errorf("baca versi migration: %w", err)
	}
	rows, err := q.QueryContext(ctx, `SELECT TABLE_NAME, COLUMN_NAME, DATA_TYPE FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA = DATABASE() AND GENERATION_EXPRESSION = '' ORDER BY TABLE_NAME, ORDINAL_POSITION`)
	if err != nil {
		return s, fmt.Errorf("baca kolom: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var t string
		var k kolom
		if err := rows.Scan(&t, &k.nama, &k.tipe); err != nil {
			return s, fmt.Errorf("scan kolom: %w", err)
		}
		s.Kolom[t] = append(s.Kolom[t], k)
	}
	if err := rows.Err(); err != nil {
		return s, fmt.Errorf("baca kolom: %w", err)
	}
	for _, t := range append(slices.Clone(s.Tabel), s.Dikecualikan...) {
		if len(s.Kolom[t]) == 0 {
			return s, fmt.Errorf("tabel %s tidak ada di DB", t)
		}
	}
	return s, nil
}

func header(versi int64, dibuat time.Time) string {
	return fmt.Sprintf("-- keuangan-backup format=%d schema=%d dibuat=%s", Format, versi, dibuat.Format(time.RFC3339))
}

var reHeader = regexp.MustCompile(`^-- keuangan-backup format=(\d+) schema=(\d+) dibuat=(\S+)$`)

const (
	setAwal1  = "SET NAMES utf8mb4;"
	setAwal2  = "SET FOREIGN_KEY_CHECKS=0;"
	setAkhir  = "SET FOREIGN_KEY_CHECKS=1;"
	awalPenut = "-- keuangan-backup selesai baris="
)

// awalInsert: bagian depan INSERT untuk tabel t; restore hanya menerima baris yang diawali persis ini.
func awalInsert(t string, kol []kolom) string {
	nama := make([]string, len(kol))
	for i, k := range kol {
		nama[i] = "`" + k.nama + "`"
	}
	return "INSERT INTO `" + t + "` (" + strings.Join(nama, ",") + ") VALUES "
}

// Dump menulis semua tabel aplikasi (struktur + data) dari satu snapshot (REPEATABLE READ, read only).
func Dump(ctx context.Context, db *sql.DB, w io.Writer, dibuat time.Time) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return fmt.Errorf("mulai snapshot: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	s, err := BacaSkema(ctx, tx)
	if err != nil {
		return err
	}
	// Error tulis bufio.Writer lengket: semua tulisan di bawah diabaikan errornya dan dicek sekali di Flush.
	bw := bufio.NewWriter(w)
	_, _ = fmt.Fprintf(bw, "%s\n%s\n%s\n", header(s.Versi, dibuat), setAwal1, setAwal2)
	total := 0
	for _, t := range s.Tabel {
		create, err := showCreate(ctx, tx, t)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(bw, "DROP TABLE IF EXISTS `%s`;\n%s;\n", t, create)
		n, err := dumpData(ctx, tx, bw, t, s.Kolom[t])
		if err != nil {
			return err
		}
		total += n
	}
	for _, t := range s.Dikecualikan {
		create, err := showCreate(ctx, tx, t)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(bw, "%s;\n", strings.Replace(create, "CREATE TABLE ", "CREATE TABLE IF NOT EXISTS ", 1))
	}
	_, _ = fmt.Fprintf(bw, "%s\n%s%d\n", setAkhir, awalPenut, total)
	if err := bw.Flush(); err != nil {
		return fmt.Errorf("tulis backup: %w", err)
	}
	return nil
}

func showCreate(ctx context.Context, tx *sql.Tx, t string) (string, error) {
	var nama, create string
	if err := tx.QueryRowContext(ctx, "SHOW CREATE TABLE `"+t+"`").Scan(&nama, &create); err != nil {
		return "", fmt.Errorf("show create table %s: %w", t, err)
	}
	return create, nil
}

func dumpData(ctx context.Context, tx *sql.Tx, w *bufio.Writer, t string, kol []kolom) (int, error) {
	nama := make([]string, len(kol))
	for i, k := range kol {
		nama[i] = "`" + k.nama + "`"
	}
	rows, err := tx.QueryContext(ctx, "SELECT "+strings.Join(nama, ",")+" FROM `"+t+"` ORDER BY 1")
	if err != nil {
		return 0, fmt.Errorf("select %s: %w", t, err)
	}
	defer func() { _ = rows.Close() }()
	nilai := make([]any, len(kol))
	ptr := make([]any, len(kol))
	for i := range nilai {
		ptr[i] = &nilai[i]
	}
	n := 0
	for rows.Next() {
		if err := rows.Scan(ptr...); err != nil {
			return n, fmt.Errorf("scan %s: %w", t, err)
		}
		if n%batch == 0 {
			if n > 0 {
				_, _ = w.WriteString(";\n")
			}
			_, _ = w.WriteString(awalInsert(t, kol))
		} else {
			_ = w.WriteByte(',')
		}
		_ = w.WriteByte('(')
		for i, v := range nilai {
			if i > 0 {
				_ = w.WriteByte(',')
			}
			if err := tulisNilai(w, v, kol[i].tipe); err != nil {
				return n, fmt.Errorf("%s.%s: %w", t, kol[i].nama, err)
			}
		}
		_ = w.WriteByte(')')
		n++
	}
	if err := rows.Err(); err != nil {
		return n, fmt.Errorf("select %s: %w", t, err)
	}
	if n > 0 {
		_, _ = w.WriteString(";\n")
	}
	return n, nil
}

func angka(tipe string) bool {
	switch tipe {
	case "tinyint", "smallint", "mediumint", "int", "bigint":
		return true
	}
	return false
}

func tulisNilai(w *bufio.Writer, v any, tipe string) error {
	switch x := v.(type) {
	case nil:
		_, _ = w.WriteString("NULL")
	case int64:
		_, _ = w.WriteString(strconv.FormatInt(x, 10))
	case uint64:
		_, _ = w.WriteString(strconv.FormatUint(x, 10))
	case []byte:
		if angka(tipe) {
			_, _ = w.Write(x)
		} else {
			tulisString(w, string(x))
		}
	case string:
		tulisString(w, x)
	case time.Time:
		if tipe == "date" {
			tulisString(w, x.Format(time.DateOnly))
		} else {
			tulisString(w, x.Format(time.DateTime))
		}
	default:
		return fmt.Errorf("tipe nilai %T tidak didukung", v)
	}
	return nil
}

var escape = strings.NewReplacer(`\`, `\\`, `'`, `\'`, "\n", `\n`, "\r", `\r`, "\x00", `\0`, "\x1a", `\Z`)

func tulisString(w *bufio.Writer, s string) {
	_ = w.WriteByte('\'')
	_, _ = escape.WriteString(w, s)
	_ = w.WriteByte('\'')
}

// Data: isi backup hasil Parse, siap di-restore.
type Data struct {
	Dibuat time.Time
	skema  Skema
	Baris  map[string][][]any // nilai: nil (NULL) atau string
}

// batasReader: error errBatasTerlewat setelah lebih dari sisa byte dibaca.
type batasReader struct {
	r    io.Reader
	sisa int64
}

func (b *batasReader) Read(p []byte) (int, error) {
	if b.sisa < 0 {
		return 0, errBatasTerlewat
	}
	if int64(len(p)) > b.sisa+1 {
		p = p[:b.sisa+1]
	}
	n, err := b.r.Read(p)
	b.sisa -= int64(n)
	if b.sisa < 0 {
		return n, errBatasTerlewat
	}
	return n, err
}

// Parse membaca file .sql.gz hasil Dump dan memvalidasinya terhadap skema DB sekarang. Struktur yang
// diterima persis urutan Dump: header, SET awal, per tabel (DROP, CREATE dilewati, INSERT*), SET akhir,
// penutup berisi jumlah baris (deteksi file terpotong). Selain itu file ditolak.
func Parse(r io.Reader, s Skema) (*Data, error) {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return nil, errBukanBackup
	}
	p := parser{
		br:   bufio.NewReader(&batasReader{r: gz, sisa: MaksEkstrak}),
		s:    s,
		data: &Data{skema: s, Baris: map[string][][]any{}},
	}
	if err := p.jalan(); err != nil {
		return nil, err
	}
	return p.data, nil
}

type parser struct {
	br   *bufio.Reader
	s    Skema
	data *Data
	no   int
}

// baris berikutnya tanpa "\n"; eof true kalau file habis.
func (p *parser) baris() (string, bool, error) {
	line, err := p.br.ReadString('\n')
	p.no++
	switch {
	case errors.Is(err, errBatasTerlewat):
		return "", false, errTerlaluBesar
	case errors.Is(err, io.EOF) && line == "":
		return "", true, nil
	case errors.Is(err, io.EOF):
		return "", false, errTerpotong // baris terakhir tanpa newline
	case errors.Is(err, io.ErrUnexpectedEOF):
		return "", false, errTerpotong
	case err != nil:
		return "", false, errBukanBackup // gzip rusak / checksum salah
	}
	return strings.TrimSuffix(line, "\n"), false, nil
}

// perlu: baris berikutnya wajib sama dengan want.
func (p *parser) perlu(want string) error {
	line, eof, err := p.baris()
	switch {
	case err != nil:
		return err
	case eof:
		return errTerpotong
	case line != want:
		return errBaris(p.no)
	}
	return nil
}

func (p *parser) jalan() error {
	line, eof, err := p.baris()
	if err != nil {
		if errors.Is(err, errTerpotong) {
			return errBukanBackup
		}
		return err
	}
	m := reHeader.FindStringSubmatch(line)
	if eof || m == nil {
		return errBukanBackup
	}
	if m[1] != strconv.Itoa(Format) || m[2] != strconv.FormatInt(p.s.Versi, 10) {
		return errVersiBerbeda
	}
	if p.data.Dibuat, err = time.Parse(time.RFC3339, m[3]); err != nil {
		return errBukanBackup
	}
	for _, want := range []string{setAwal1, setAwal2} {
		if err := p.perlu(want); err != nil {
			return err
		}
	}

	total := 0
	line, eof, err = p.baris()
	for _, t := range p.s.Tabel {
		if err != nil {
			return err
		}
		if eof {
			return errTerpotong
		}
		if line != "DROP TABLE IF EXISTS `"+t+"`;" {
			return errBaris(p.no)
		}
		if err := p.perlu("CREATE TABLE `" + t + "` ("); err != nil {
			return err
		}
		if err := p.lewatiCreate(); err != nil {
			return err
		}
		awal := awalInsert(t, p.s.Kolom[t])
		for {
			if line, eof, err = p.baris(); err != nil || eof || !strings.HasPrefix(line, "INSERT INTO ") {
				break
			}
			if !strings.HasPrefix(line, awal) {
				return errBaris(p.no) // tabel bukan yang sedang dibaca, atau kolom beda dengan skema sekarang
			}
			n, err := p.insert(t, line[len(awal):])
			if err != nil {
				return err
			}
			total += n
		}
	}
	for _, t := range p.s.Dikecualikan {
		if err != nil {
			return err
		}
		if eof {
			return errTerpotong
		}
		if line != "CREATE TABLE IF NOT EXISTS `"+t+"` (" {
			return errBaris(p.no)
		}
		if err := p.lewatiCreate(); err != nil {
			return err
		}
		line, eof, err = p.baris()
	}
	if err != nil {
		return err
	}
	if eof {
		return errTerpotong
	}
	if line != setAkhir {
		return errBaris(p.no)
	}
	line, eof, err = p.baris()
	if err != nil {
		return err
	}
	if eof || !strings.HasPrefix(line, awalPenut) {
		return errTerpotong
	}
	if line != awalPenut+strconv.Itoa(total) {
		return errTerpotong
	}
	if _, eof, err = p.baris(); err != nil {
		return err
	}
	if !eof {
		return errBaris(p.no)
	}
	return nil
}

// lewatiCreate: isi CREATE dilewati (tidak pernah dijalankan), tapi bentuknya tetap harus seperti SHOW CREATE TABLE:
// definisi kolom/key menjorok 2 spasi tanpa ";", berakhir di baris ") ENGINE=...;". Statement yang diselipkan di sini ditolak.
func (p *parser) lewatiCreate() error {
	for {
		line, eof, err := p.baris()
		if err != nil {
			return err
		}
		if eof {
			return errTerpotong
		}
		if strings.HasPrefix(line, ")") && strings.HasSuffix(line, ";") {
			return nil
		}
		if !strings.HasPrefix(line, "  ") || strings.Contains(line, ";") {
			return errBaris(p.no)
		}
	}
}

// insert mem-parse "(v,...),(v,...);" untuk tabel t.
func (p *parser) insert(t, s string) (int, error) {
	nKolom := len(p.s.Kolom[t])
	n := 0
	for {
		if !strings.HasPrefix(s, "(") {
			return n, errBaris(p.no)
		}
		s = s[1:]
		row := make([]any, 0, nKolom)
		for {
			v, sisa, ok := nilai(s)
			if !ok {
				return n, errBaris(p.no)
			}
			row = append(row, v)
			s = sisa
			if strings.HasPrefix(s, ",") {
				s = s[1:]
				continue
			}
			break
		}
		if len(row) != nKolom || !strings.HasPrefix(s, ")") {
			return n, errBaris(p.no)
		}
		p.data.Baris[t] = append(p.data.Baris[t], row)
		n++
		switch s = s[1:]; s {
		case ";":
			return n, nil
		case "":
			return n, errBaris(p.no)
		}
		if s[0] != ',' {
			return n, errBaris(p.no)
		}
		s = s[1:]
	}
}

// nilai: satu token NULL, bilangan bulat, atau string '...' dengan escape yang ditulis Dump.
func nilai(s string) (any, string, bool) {
	switch {
	case strings.HasPrefix(s, "NULL"):
		return nil, s[4:], true
	case strings.HasPrefix(s, "'"):
		var b strings.Builder
		for i := 1; i < len(s); i++ {
			switch c := s[i]; c {
			case '\'':
				return b.String(), s[i+1:], true
			case '\\':
				if i+1 == len(s) {
					return nil, "", false
				}
				i++
				switch s[i] {
				case '\\', '\'':
					b.WriteByte(s[i])
				case 'n':
					b.WriteByte('\n')
				case 'r':
					b.WriteByte('\r')
				case '0':
					b.WriteByte(0)
				case 'Z':
					b.WriteByte(0x1a)
				default:
					return nil, "", false
				}
			default:
				b.WriteByte(c)
			}
		}
		return nil, "", false
	}
	i := 0
	if strings.HasPrefix(s, "-") {
		i = 1
	}
	j := i
	for j < len(s) && s[j] >= '0' && s[j] <= '9' {
		j++
	}
	if j == i {
		return nil, "", false
	}
	return s[:j], s[j:], true
}

// Jumlah baris tabel t di backup.
func (d *Data) Jumlah(t string) int { return len(d.Baris[t]) }

// Restore mengganti isi semua tabel aplikasi (kecuali TabelMigrasi dan sessions) dengan isi d dalam satu
// DB transaction: gagal di tengah -> rollback, data lama utuh. Tanpa DDL karena DDL MySQL auto-commit.
func Restore(ctx context.Context, db *sql.DB, d *Data) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("ambil koneksi: %w", err)
	}
	defer func() { _ = conn.Close() }()
	// Data di-DELETE/INSERT tanpa urutan FK; cek FK dimatikan hanya di koneksi ini dan selalu dinyalakan
	// lagi sebelum koneksi kembali ke pool.
	if _, err := conn.ExecContext(ctx, "SET FOREIGN_KEY_CHECKS=0"); err != nil {
		return fmt.Errorf("matikan cek FK: %w", err)
	}
	defer func() {
		if _, err := conn.ExecContext(context.WithoutCancel(ctx), "SET FOREIGN_KEY_CHECKS=1"); err != nil {
			// Koneksi dengan cek FK mati tidak boleh dipakai ulang: tandai rusak supaya dibuang dari pool.
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
	}()

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mulai transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, t := range d.skema.Tabel {
		if t == TabelMigrasi {
			continue
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM `"+t+"`"); err != nil {
			return fmt.Errorf("kosongkan %s: %w", t, err)
		}
	}
	for _, t := range d.skema.Tabel {
		if t == TabelMigrasi {
			continue
		}
		if err := insertTabel(ctx, tx, t, d.skema.Kolom[t], d.Baris[t]); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit restore: %w", err)
	}
	return nil
}

func insertTabel(ctx context.Context, tx *sql.Tx, t string, kol []kolom, rows [][]any) error {
	tanda := "(" + strings.TrimSuffix(strings.Repeat("?,", len(kol)), ",") + ")"
	for awal := 0; awal < len(rows); awal += batch {
		bagian := rows[awal:min(awal+batch, len(rows))]
		args := make([]any, 0, len(bagian)*len(kol))
		for _, r := range bagian {
			args = append(args, r...)
		}
		q := awalInsert(t, kol) + strings.TrimSuffix(strings.Repeat(tanda+",", len(bagian)), ",")
		if _, err := tx.ExecContext(ctx, q, args...); err != nil {
			return fmt.Errorf("insert %s: %w", t, err)
		}
	}
	return nil
}
