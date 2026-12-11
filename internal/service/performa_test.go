package service

import (
	"fmt"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"keuangan/internal/importer"
	"keuangan/internal/repository"
)

// NFR PRD: halaman < 500ms untuk data sampai 10.000 transaksi. Diukur per halaman
// = semua query service yang dipanggil handler halaman itu.
const (
	jumlahTransaksiPerforma = 10_000
	batasHalaman            = 500 * time.Millisecond
	// NFR terpisah untuk aksi massal: commit import 2.000 baris.
	batasCommitImport = 3 * time.Second
)

func TestPerforma10kTransaksi(t *testing.T) {
	f := newPlanningFixture(t)
	ctx := t.Context()
	rek := NewRekening(f.q, savepointTx(f.tx))
	mandiri := mustCreate(t, rek, RekeningInput{NamaBank: "Mandiri", NamaRekening: "Performa", SaldoAwal: 1_000_000_000})
	jago := mustCreate(t, rek, RekeningInput{NamaBank: "Jago", SaldoAwal: 1_000_000_000})

	mulai := time.Now()
	if _, err := f.tx.ExecContext(ctx, "SET SESSION cte_max_recursion_depth = 20000"); err != nil {
		t.Fatal(err)
	}
	// Campuran pemasukan/pengeluaran/transfer di 2 rekening, tersebar ~3 tahun.
	_, err := f.tx.ExecContext(ctx, `
		INSERT INTO transaksi (jenis, rekening_id, rekening_tujuan_id, kategori_id, jumlah, biaya_admin, tanggal)
		WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?)
		SELECT CASE i % 3 WHEN 0 THEN 'pemasukan' WHEN 1 THEN 'pengeluaran' ELSE 'transfer' END,
		       IF(i % 2 = 0, ?, ?),
		       IF(i % 3 = 2, IF(i % 2 = 0, ?, ?), NULL),
		       CASE i % 3 WHEN 0 THEN ? WHEN 1 THEN ? ELSE NULL END,
		       1000 + i, IF(i % 3 = 2, 2500, 0),
		       DATE_SUB('2026-11-27', INTERVAL i % 1000 DAY)
		FROM n`,
		jumlahTransaksiPerforma, mandiri, jago, jago, mandiri, f.gaji, f.makan)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	t.Logf("seed %d transaksi: %v", jumlahTransaksiPerforma, time.Since(mulai))

	ukurBatas := func(nama string, batas time.Duration, fn func() error) {
		t.Helper()
		mulai := time.Now()
		if err := fn(); err != nil {
			t.Fatalf("%s: %v", nama, err)
		}
		d := time.Since(mulai)
		t.Logf("%-45s %v", nama, d)
		if d > batas {
			t.Errorf("%s: %v > %v", nama, d, batas)
		}
	}
	ukur := func(nama string, fn func() error) {
		t.Helper()
		ukurBatas(nama, batasHalaman, fn)
	}

	analitik := NewAnalitik(f.q)
	kat := NewKategori(f.q, savepointTx(f.tx))
	ukur("dashboard (saldo, terbaru, analitik, heatmap)", func() error {
		if _, err := rek.Ringkasan(ctx); err != nil {
			return err
		}
		if _, err := f.s.ListTerbaru(ctx, 10); err != nil {
			return err
		}
		if _, err := analitik.Bulan(ctx, tgl(1)); err != nil {
			return err
		}
		if _, err := analitik.Surplus(ctx, tgl(1)); err != nil {
			return err
		}
		if _, err := kat.ListByJenis(ctx, repository.KategoriJenisPengeluaran); err != nil {
			return err
		}
		if _, err := analitik.Tren(ctx, tgl(1), f.makan); err != nil {
			return err
		}
		_, err := analitik.Tahunan(ctx, 2026)
		return err
	})
	filters := map[string]FilterTransaksi{
		"riwayat tanpa filter":           {},
		"riwayat filter rekening":        {RekeningID: mandiri},
		"riwayat rekening+jenis+rentang": {RekeningID: jago, Jenis: repository.TransaksiJenisTransfer, Dari: tgl(1).AddDate(-1, 0, 0), Sampai: tgl(27)},
		"riwayat rentang tanggal saja":   {Dari: tgl(1), Sampai: tgl(27)},
		"cari kata (F27)":                {Q: "makan"},
		"cari kata tanpa hasil (F27)":    {Q: "tidak ada"},
	}
	for nama, filter := range filters {
		for _, page := range []int{1, 200} {
			ukur(nama+" hal "+map[int]string{1: "1", 200: "200"}[page], func() error {
				_, err := f.s.Riwayat(ctx, filter, page)
				return err
			})
		}
	}
	var id int64
	ukur("tambah pengeluaran (aturan saldo)", func() error {
		item, err := f.s.Create(ctx, f.keluar(mandiri, 1000))
		id = item.ID
		return err
	})
	ukur("edit transfer ganti rekening (4 rekening)", func() error {
		_, err := f.s.Create(ctx, f.transfer(mandiri, jago, 1000, 0))
		if err != nil {
			return err
		}
		_, err = f.s.Update(ctx, id, f.keluar(jago, 2000))
		return err
	})
	ukur("hapus transaksi", func() error { return f.s.Delete(ctx, id) })

	// Planning (F9/F10): 60 item, 30 dicentang jadi transaksi.
	f.mustPlanning(t, bulanTes, 10_000_000)
	tmpl := NewPlanningTemplate(f.q, savepointTx(f.tx))
	var item PlanningItem
	for i := range 60 {
		item = f.mustItem(t, f.itemKeluar(fmt.Sprint("Item ", i), 10_000))
		if i%2 == 0 {
			if _, err := f.p.Centang(ctx, item.ID, CentangInput{RekeningID: mandiri, Jumlah: 10_000, Tanggal: hariIni}); err != nil {
				t.Fatal(err)
			}
		}
	}
	ukur("halaman planning", func() error {
		if _, err := f.p.ListBulan(ctx); err != nil {
			return err
		}
		if _, err := tmpl.List(ctx); err != nil {
			return err
		}
		_, err := f.p.Detail(ctx, bulanTes)
		return err
	})
	ukur("centang item planning", func() error {
		_, err := f.p.Centang(ctx, item.ID, CentangInput{RekeningID: mandiri, Jumlah: 10_000, Tanggal: hariIni})
		return err
	})

	// Import (F15) ukuran maksimal: 2.000 baris.
	x := excelize.NewFile()
	defer func() { _ = x.Close() }()
	_ = x.SetSheetName("Sheet1", importer.SheetTransaksi)
	_ = x.SetSheetRow(importer.SheetTransaksi, "A1", &importer.Kolom)
	for i := range importer.MaksBaris {
		baris := []any{tgl(1 + i%27), "Pengeluaran", "Mandiri · Performa", "Makan Fixture", 20_000 + i, "impor"}
		if err := x.SetSheetRow(importer.SheetTransaksi, fmt.Sprint("A", i+2), &baris); err != nil {
			t.Fatal(err)
		}
	}
	buf, err := x.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	imp := NewImport(f.q, savepointTx(f.tx))
	var preview PreviewImport
	ukur("import upload & cek (2.000 baris)", func() error {
		baris, err := importer.Parse(buf.Bytes())
		if err != nil {
			return err
		}
		preview, err = imp.Preview(ctx, baris)
		return err
	})
	if preview.JumlahError != 0 {
		t.Fatalf("preview import: %d error", preview.JumlahError)
	}
	ukurBatas("import commit (2.000 baris)", batasCommitImport, func() error {
		_, err := imp.Commit(ctx, preview.ID)
		return err
	})

	// Hapus massal (F18): satu bulan satu rekening (~170 transaksi).
	massal := FilterHapusMassal{Bulan: time.Date(2025, 10, 1, 0, 0, 0, 0, time.Local), RekeningID: mandiri}
	ukur("halaman hapus massal (bulan + hitung)", func() error {
		if _, err := f.s.ListBulan(ctx); err != nil {
			return err
		}
		_, err := f.s.HitungHapusMassal(ctx, massal)
		return err
	})
	ukur("hapus massal", func() error {
		n, err := f.s.HapusMassal(ctx, massal)
		if err == nil && n == 0 {
			err = fmt.Errorf("tidak ada transaksi terhapus")
		}
		return err
	})
}
