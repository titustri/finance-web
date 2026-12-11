package service

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"keuangan/internal/importer"
	"keuangan/internal/repository"
)

type importFixture struct {
	s    *Import
	trx  *Transaksi
	q    *repository.Queries
	tx   *sql.Tx
	a, b int64 // rekening "Impor Tes · A" (saldo awal 100.000) dan "Impor Tes · B" (0)
	jam  *fakeClock
}

// newImportFixture: rekening & kategori bernama unik supaya tidak bentrok dengan data dev;
// transaksi 2096+ dibersihkan di dalam tx test (rollback) supaya cek duplikat deterministik.
func newImportFixture(t *testing.T) importFixture {
	t.Helper()
	tx, q := testTx(t)
	if _, err := tx.ExecContext(t.Context(), "DELETE FROM transaksi WHERE tanggal >= '2096-01-01'"); err != nil {
		t.Fatal(err)
	}
	rek := NewRekening(q, savepointTx(tx))
	kat := NewKategori(q, savepointTx(tx))
	mustKategori(t, kat, "Makan Impor Tes", pengeluaran)
	jam := &fakeClock{t: time.Now()}
	s := NewImport(q, savepointTx(tx))
	s.now = jam.now
	return importFixture{
		s:   s,
		trx: NewTransaksi(q, savepointTx(tx)),
		q:   q,
		tx:  tx,
		a:   mustCreate(t, rek, RekeningInput{NamaBank: "Impor Tes", NamaRekening: "A", SaldoAwal: 100_000}),
		b:   mustCreate(t, rek, RekeningInput{NamaBank: "Impor Tes", NamaRekening: "B"}),
		jam: jam,
	}
}

// preview: buat .xlsx dari baris (format template), parse, lalu Preview.
func (f importFixture) preview(t *testing.T, baris ...[]any) PreviewImport {
	t.Helper()
	x := excelize.NewFile()
	defer func() { _ = x.Close() }()
	_ = x.SetSheetName("Sheet1", importer.SheetTransaksi)
	_ = x.SetSheetRow(importer.SheetTransaksi, "A1", &importer.Kolom)
	for i, b := range baris {
		if err := x.SetSheetRow(importer.SheetTransaksi, fmt.Sprint("A", i+2), &b); err != nil {
			t.Fatal(err)
		}
	}
	buf, err := x.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := importer.Parse(buf.Bytes())
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	p, err := f.s.Preview(t.Context(), parsed)
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	return p
}

func (f importFixture) saldo(t *testing.T, id int64) int64 {
	t.Helper()
	s, err := f.q.GetSaldoRekening(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (f importFixture) jumlahKategori(t *testing.T, nama string) int {
	t.Helper()
	var n int
	if err := f.tx.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM kategori WHERE nama = ?", nama).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (f importFixture) transaksiImport(t *testing.T) []int64 {
	t.Helper()
	rows, err := f.tx.QueryContext(t.Context(), "SELECT id FROM transaksi WHERE rekening_id IN (?, ?) ORDER BY id", f.a, f.b)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	return ids
}

func TestImportPreviewDanCommit(t *testing.T) {
	f := newImportFixture(t)
	p := f.preview(t,
		[]any{hari(2097, 1, 5), "Pemasukan", "impor tes · a", "Gaji Impor Tes", 500_000},
		[]any{"06/01/2097", "Pengeluaran", "Impor Tes · A", "makan impor tes", "1.500", "siang"},
		[]any{"07/01/2097", "pemasukan", "Impor Tes · B", "GAJI IMPOR TES", 2_000},
	)
	if p.ID == "" || p.JumlahError != 0 || p.JumlahPeringatan != 0 {
		t.Fatalf("preview: ID=%q error=%d peringatan=%d\n%+v", p.ID, p.JumlahError, p.JumlahPeringatan, p.Baris)
	}
	if !slices.Equal(p.KategoriBaru, []string{"Gaji Impor Tes (pemasukan)"}) {
		t.Errorf("KategoriBaru = %v", p.KategoriBaru)
	}
	if b := p.Baris[0]; !b.KategoriBaru || b.RekeningID != f.a || !b.Tanggal.Equal(hari(2097, 1, 5)) || b.Jumlah != 500_000 {
		t.Errorf("baris 2 = %+v", b)
	}
	if b := p.Baris[1]; b.KategoriBaru || b.KategoriID == 0 || b.Jumlah != 1_500 || !b.Tanggal.Equal(hari(2097, 1, 6)) {
		t.Errorf("baris 3 (kategori ada, beda huruf besar/kecil) = %+v", b)
	}
	wantSaldo := []SaldoPreview{{"Impor Tes · A", 100_000, 598_500}, {"Impor Tes · B", 0, 2_000}}
	if !slices.Equal(p.Saldo, wantSaldo) {
		t.Errorf("Saldo = %+v, mau %+v", p.Saldo, wantSaldo)
	}
	if n := f.jumlahKategori(t, "Gaji Impor Tes"); n != 0 {
		t.Error("kategori baru sudah dibuat saat preview")
	}

	hasil, err := f.s.Commit(t.Context(), p.ID)
	if err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if hasil != (HasilImport{Transaksi: 3, KategoriBaru: 1}) {
		t.Errorf("hasil = %+v", hasil)
	}
	if n := f.jumlahKategori(t, "Gaji Impor Tes"); n != 1 {
		t.Errorf("kategori baru di DB: %d, mau 1", n)
	}
	if f.saldo(t, f.a) != 598_500 || f.saldo(t, f.b) != 2_000 {
		t.Errorf("saldo A=%d B=%d", f.saldo(t, f.a), f.saldo(t, f.b))
	}
	if _, err := f.s.Commit(t.Context(), p.ID); !errors.Is(err, ErrPreviewTidakAda) {
		t.Errorf("commit dua kali: err = %v, mau ErrPreviewTidakAda", err)
	}

	// Transaksi hasil import sama seperti transaksi manual: bisa dihapus lewat service transaksi (F7).
	ids := f.transaksiImport(t)
	if len(ids) != 3 {
		t.Fatalf("%d transaksi tersimpan, mau 3", len(ids))
	}
	if err := f.trx.Delete(t.Context(), ids[2]); err != nil {
		t.Errorf("hapus transaksi hasil import: %v", err)
	}
}

func TestImportPreviewError(t *testing.T) {
	f := newImportFixture(t)
	p := f.preview(t,
		[]any{"01/02/2097", "Pengeluaran", "Bank Tidak Ada", "Makan Impor Tes", 1_000},
		[]any{"01/02/2097", "Pemasukan", "Impor Tes · B", "Gaji Impor Tes", 5_000},
		[]any{"02/02/2097", "Pengeluaran", "Impor Tes · B", "Makan Impor Tes", 4_000},
		[]any{"03/02/2097", "Pengeluaran", "Impor Tes · B", "Bensin Impor Tes", 2_000},
		[]any{"tanggal", "Pengeluaran", "Impor Tes · A", "Makan Impor Tes", 1_000},
	)
	want := []string{
		`Rekening "Bank Tidak Ada" tidak ditemukan. Rekening tidak dibuat otomatis; tambah dulu di menu Rekening.`,
		"",
		"Saldo Impor Tes · B tidak cukup: setelah import jadi -Rp 1.000 (saldo sekarang Rp 0).",
		"Saldo Impor Tes · B tidak cukup: setelah import jadi -Rp 1.000 (saldo sekarang Rp 0).",
		"Tanggal harus sel tanggal atau teks DD/MM/YYYY.",
	}
	for i, b := range p.Baris {
		if b.Error != want[i] {
			t.Errorf("baris %d error = %q\nmau %q", b.Baris, b.Error, want[i])
		}
	}
	if p.ID != "" || p.JumlahError != 4 {
		t.Errorf("ID=%q JumlahError=%d, mau kosong & 4", p.ID, p.JumlahError)
	}
	if !slices.Equal(p.Saldo, []SaldoPreview{{"Impor Tes · B", 0, -1_000}}) {
		t.Errorf("Saldo = %+v", p.Saldo)
	}
	if _, err := f.s.Commit(t.Context(), ""); !errors.Is(err, ErrPreviewTidakAda) {
		t.Errorf("commit preview error: %v", err)
	}
}

func TestImportPeringatanDuplikat(t *testing.T) {
	f := newImportFixture(t)
	p0 := f.preview(t, []any{"10/02/2097", "Pengeluaran", "Impor Tes · A", "Makan Impor Tes", 20_000, "bakso"})
	if _, err := f.s.Commit(t.Context(), p0.ID); err != nil {
		t.Fatal(err)
	}

	p := f.preview(t,
		[]any{"10/02/2097", "Pengeluaran", "Impor Tes · A", "Makan Impor Tes", 20_000, "bakso"},
		[]any{"10/02/2097", "Pengeluaran", "Impor Tes · A", "Makan Impor Tes", 20_000, "soto"},
		[]any{"11/02/2097", "Pengeluaran", "Impor Tes · A", "Makan Impor Tes", 20_000, "bakso"},
	)
	if p.JumlahPeringatan != 1 || p.Baris[0].Peringatan == "" || p.JumlahError != 0 || p.ID == "" {
		t.Errorf("peringatan=%d error=%d ID=%q baris=%+v", p.JumlahPeringatan, p.JumlahError, p.ID, p.Baris)
	}
}

func TestImportPreviewKedaluwarsa(t *testing.T) {
	f := newImportFixture(t)
	baris := []any{"12/02/2097", "Pengeluaran", "Impor Tes · A", "Makan Impor Tes", 1_000}
	p1 := f.preview(t, baris)
	f.jam.add(29 * time.Minute)
	p2 := f.preview(t, baris)

	f.jam.add(time.Minute)
	if n := f.s.CleanupPreview(); n != 1 {
		t.Errorf("cleanup membuang %d, mau 1 (yang 30 menit)", n)
	}
	if _, err := f.s.Commit(t.Context(), p1.ID); !errors.Is(err, ErrPreviewTidakAda) {
		t.Errorf("preview 30 menit: err = %v, mau ErrPreviewTidakAda", err)
	}
	f.jam.add(29 * time.Minute)
	if _, err := f.s.Commit(t.Context(), p2.ID); !errors.Is(err, ErrPreviewTidakAda) {
		t.Errorf("preview kedua (30 menit, belum di-cleanup): err = %v, mau ErrPreviewTidakAda", err)
	}
	if ids := f.transaksiImport(t); len(ids) != 0 {
		t.Errorf("%d transaksi tersimpan dari preview kedaluwarsa", len(ids))
	}
}

func TestImportSaldoBerubahRollbackSemua(t *testing.T) {
	f := newImportFixture(t)
	p := f.preview(t,
		[]any{"13/02/2097", "Pemasukan", "Impor Tes · B", "Gaji Impor Tes", 10_000},
		[]any{"13/02/2097", "Pengeluaran", "Impor Tes · A", "Rollback Impor Tes", 80_000},
	)
	if p.ID == "" {
		t.Fatalf("preview error: %+v", p.Baris)
	}
	// Setelah preview, saldo A turun jadi 50.000: pengeluaran 80.000 tidak lagi cukup.
	keluar := TransaksiInput{Jenis: repository.TransaksiJenisPengeluaran, RekeningID: f.a,
		Jumlah: 50_000, Tanggal: hari(2097, 2, 13)}
	if keluar.KategoriID, _ = f.kategoriID(t, "Makan Impor Tes"); keluar.KategoriID == 0 {
		t.Fatal("kategori fixture tidak ada")
	}
	if _, err := f.trx.Create(t.Context(), keluar); err != nil {
		t.Fatal(err)
	}

	var stc ErrSaldoTidakCukup
	if _, err := f.s.Commit(t.Context(), p.ID); !errors.As(err, &stc) || stc.Rekening != "Impor Tes · A" || stc.Saldo != 50_000 {
		t.Fatalf("err = %v, mau ErrSaldoTidakCukup Impor Tes · A saldo 50.000", err)
	}
	if ids := f.transaksiImport(t); len(ids) != 1 {
		t.Errorf("%d transaksi, mau 1 (hanya pengeluaran manual)", len(ids))
	}
	if f.saldo(t, f.b) != 0 || f.jumlahKategori(t, "Gaji Impor Tes") != 0 || f.jumlahKategori(t, "Rollback Impor Tes") != 0 {
		t.Error("ada sisa import (saldo B / kategori baru) padahal di-rollback")
	}
}

func (f importFixture) kategoriID(t *testing.T, nama string) (int64, error) {
	t.Helper()
	var id int64
	err := f.tx.QueryRowContext(t.Context(), "SELECT id FROM kategori WHERE nama = ?", nama).Scan(&id)
	return id, err
}
