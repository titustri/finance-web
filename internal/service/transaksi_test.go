package service

import (
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"keuangan/internal/repository"
)

const (
	jenisMasuk  = repository.TransaksiJenisPemasukan
	jenisKeluar = repository.TransaksiJenisPengeluaran
)

type transaksiFixture struct {
	s           *Transaksi
	q           *repository.Queries
	tx          *sql.Tx
	bca, bni    int64
	gaji, makan int64
}

// newTransaksiFixture: BCA saldo awal 100.000, BNI saldo awal 0, kategori Gaji (pemasukan)
// dan Makan (pengeluaran).
func newTransaksiFixture(t *testing.T) transaksiFixture {
	t.Helper()
	tx, q := testTx(t)
	rek := NewRekening(q, savepointTx(tx))
	kat := NewKategori(q, savepointTx(tx))
	return transaksiFixture{
		s:     NewTransaksi(q, savepointTx(tx)),
		q:     q,
		tx:    tx,
		bca:   mustCreate(t, rek, RekeningInput{NamaBank: "BCA", SaldoAwal: 100_000}),
		bni:   mustCreate(t, rek, RekeningInput{NamaBank: "BNI"}),
		gaji:  mustKategori(t, kat, "Gaji Fixture", pemasukan).ID,
		makan: mustKategori(t, kat, "Makan Fixture", pengeluaran).ID,
	}
}

var hariIni = time.Date(2026, 11, 27, 0, 0, 0, 0, time.Local)

func (f transaksiFixture) masuk(rekening, jumlah int64) TransaksiInput {
	return TransaksiInput{Jenis: jenisMasuk, RekeningID: rekening, KategoriID: f.gaji, Jumlah: jumlah, Tanggal: hariIni}
}

func (f transaksiFixture) keluar(rekening, jumlah int64) TransaksiInput {
	return TransaksiInput{Jenis: jenisKeluar, RekeningID: rekening, KategoriID: f.makan, Jumlah: jumlah, Tanggal: hariIni}
}

func (f transaksiFixture) mustTransaksi(t *testing.T, in TransaksiInput) int64 {
	t.Helper()
	item, err := f.s.Create(t.Context(), in)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return item.ID
}

func (f transaksiFixture) saldo(t *testing.T, rekening int64) int64 {
	t.Helper()
	s, err := f.q.GetSaldoRekening(t.Context(), rekening)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (f transaksiFixture) wantSaldo(t *testing.T, rekening, want int64) {
	t.Helper()
	if got := f.saldo(t, rekening); got != want {
		t.Errorf("saldo rekening %d = %d, mau %d", rekening, got, want)
	}
}

func (f transaksiFixture) jumlahTransaksi(t *testing.T) int {
	t.Helper()
	var n int
	err := f.tx.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM transaksi WHERE rekening_id IN (?, ?)", f.bca, f.bni).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func wantSaldoTidakCukup(t *testing.T, err error, rekening string, saldo int64) {
	t.Helper()
	var e ErrSaldoTidakCukup
	if !errors.As(err, &e) {
		t.Fatalf("err = %v, mau ErrSaldoTidakCukup", err)
	}
	if e.Rekening != rekening || e.Saldo != saldo {
		t.Errorf("ErrSaldoTidakCukup = %+v, mau %s saldo %d", e, rekening, saldo)
	}
}

func TestCreatePemasukanPengeluaran(t *testing.T) {
	f := newTransaksiFixture(t)

	item, err := f.s.Create(t.Context(), TransaksiInput{
		Jenis: jenisMasuk, RekeningID: f.bni, KategoriID: f.gaji, Jumlah: 5_000_000, Tanggal: hariIni, Catatan: " November ",
	})
	if err != nil {
		t.Fatalf("Create pemasukan: %v", err)
	}
	if item.Jenis != jenisMasuk || item.NamaBank != "BNI" || item.NamaKategori.String != "Gaji Fixture" ||
		item.Jumlah != 5_000_000 || item.Catatan.String != "November" || !item.Tanggal.Equal(hariIni) {
		t.Errorf("item salah: %+v", item)
	}
	f.wantSaldo(t, f.bni, 5_000_000)

	f.mustTransaksi(t, f.keluar(f.bca, 30_000))
	f.wantSaldo(t, f.bca, 70_000)
}

func TestPengeluaranMelebihiSaldoDitolak(t *testing.T) {
	f := newTransaksiFixture(t)

	_, err := f.s.Create(t.Context(), f.keluar(f.bca, 100_001))
	wantSaldoTidakCukup(t, err, "BCA", 100_000)
	if n := f.jumlahTransaksi(t); n != 0 {
		t.Errorf("transaksi tersimpan padahal ditolak (%d)", n)
	}
	f.wantSaldo(t, f.bca, 100_000)

	f.mustTransaksi(t, f.keluar(f.bca, 100_000))
	f.wantSaldo(t, f.bca, 0)
}

func TestEditPengeluaran(t *testing.T) {
	t.Run("naik melebihi saldo ditolak", func(t *testing.T) {
		f := newTransaksiFixture(t)
		id := f.mustTransaksi(t, f.keluar(f.bca, 40_000))

		_, err := f.s.Update(t.Context(), id, f.keluar(f.bca, 100_001))
		wantSaldoTidakCukup(t, err, "BCA", 60_000)
		if tr, _ := f.s.Get(t.Context(), id); tr.Jumlah != 40_000 {
			t.Errorf("jumlah berubah padahal ditolak: %d", tr.Jumlah)
		}
		f.wantSaldo(t, f.bca, 60_000)

		if _, err := f.s.Update(t.Context(), id, f.keluar(f.bca, 100_000)); err != nil {
			t.Errorf("naik sampai saldo pas 0 harus boleh: %v", err)
		}
		f.wantSaldo(t, f.bca, 0)
	})

	t.Run("pindah ke rekening yang saldonya kurang ditolak", func(t *testing.T) {
		f := newTransaksiFixture(t)
		id := f.mustTransaksi(t, f.keluar(f.bca, 40_000))

		_, err := f.s.Update(t.Context(), id, f.keluar(f.bni, 40_000))
		wantSaldoTidakCukup(t, err, "BNI", 0)
		f.wantSaldo(t, f.bca, 60_000)
		f.wantSaldo(t, f.bni, 0)
	})

	t.Run("pindah rekening sukses", func(t *testing.T) {
		f := newTransaksiFixture(t)
		f.mustTransaksi(t, f.masuk(f.bni, 50_000))
		id := f.mustTransaksi(t, f.keluar(f.bca, 40_000))

		item, err := f.s.Update(t.Context(), id, f.keluar(f.bni, 30_000))
		if err != nil {
			t.Fatalf("Update: %v", err)
		}
		if item.NamaBank != "BNI" || item.Jumlah != 30_000 || item.Jenis != jenisKeluar {
			t.Errorf("item salah: %+v", item)
		}
		f.wantSaldo(t, f.bca, 100_000)
		f.wantSaldo(t, f.bni, 20_000)
	})
}

func TestEditPemasukan(t *testing.T) {
	t.Run("turunkan jumlah sampai saldo minus ditolak", func(t *testing.T) {
		f := newTransaksiFixture(t)
		id := f.mustTransaksi(t, f.masuk(f.bni, 50_000))
		f.mustTransaksi(t, f.keluar(f.bni, 45_000)) // saldo BNI 5.000

		_, err := f.s.Update(t.Context(), id, f.masuk(f.bni, 40_000))
		wantSaldoTidakCukup(t, err, "BNI", 5_000)
		if tr, _ := f.s.Get(t.Context(), id); tr.Jumlah != 50_000 {
			t.Errorf("jumlah berubah padahal ditolak: %d", tr.Jumlah)
		}

		if _, err := f.s.Update(t.Context(), id, f.masuk(f.bni, 45_000)); err != nil {
			t.Errorf("turun sampai saldo pas 0 harus boleh: %v", err)
		}
		f.wantSaldo(t, f.bni, 0)
	})

	t.Run("pindah rekening bikin rekening lama minus ditolak", func(t *testing.T) {
		f := newTransaksiFixture(t)
		id := f.mustTransaksi(t, f.masuk(f.bni, 50_000))
		f.mustTransaksi(t, f.keluar(f.bni, 10_000)) // saldo BNI 40.000

		_, err := f.s.Update(t.Context(), id, f.masuk(f.bca, 50_000))
		wantSaldoTidakCukup(t, err, "BNI", 40_000)
		f.wantSaldo(t, f.bni, 40_000)
		f.wantSaldo(t, f.bca, 100_000)
	})

	t.Run("jenis tidak berubah walau input beda", func(t *testing.T) {
		f := newTransaksiFixture(t)
		id := f.mustTransaksi(t, f.masuk(f.bni, 50_000))
		in := f.masuk(f.bni, 60_000)
		in.Jenis = jenisKeluar
		item, err := f.s.Update(t.Context(), id, in)
		if err != nil {
			t.Fatal(err)
		}
		if item.Jenis != jenisMasuk {
			t.Errorf("jenis berubah jadi %s", item.Jenis)
		}
	})
}

func TestHapusTransaksi(t *testing.T) {
	t.Run("hapus pemasukan yang bikin saldo minus ditolak", func(t *testing.T) {
		f := newTransaksiFixture(t)
		id := f.mustTransaksi(t, f.masuk(f.bni, 50_000))
		f.mustTransaksi(t, f.keluar(f.bni, 30_000)) // saldo BNI 20.000

		err := f.s.Delete(t.Context(), id)
		wantSaldoTidakCukup(t, err, "BNI", 20_000)
		if _, err := f.s.Get(t.Context(), id); err != nil {
			t.Errorf("pemasukan ikut terhapus: %v", err)
		}
		f.wantSaldo(t, f.bni, 20_000)
	})

	t.Run("hapus pemasukan yang tidak bikin minus", func(t *testing.T) {
		f := newTransaksiFixture(t)
		id := f.mustTransaksi(t, f.masuk(f.bca, 50_000))
		if err := f.s.Delete(t.Context(), id); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		f.wantSaldo(t, f.bca, 100_000)
	})

	t.Run("hapus pengeluaran mengembalikan saldo", func(t *testing.T) {
		f := newTransaksiFixture(t)
		id := f.mustTransaksi(t, f.keluar(f.bca, 100_000))
		if err := f.s.Delete(t.Context(), id); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		f.wantSaldo(t, f.bca, 100_000)
		if _, err := f.s.Get(t.Context(), id); !errors.Is(err, ErrTransaksiTidakAda) {
			t.Errorf("masih ada: err = %v", err)
		}
	})

	t.Run("tidak ada", func(t *testing.T) {
		f := newTransaksiFixture(t)
		if err := f.s.Delete(t.Context(), 999_999_999); !errors.Is(err, ErrTransaksiTidakAda) {
			t.Errorf("err = %v", err)
		}
		if _, err := f.s.Update(t.Context(), 999_999_999, f.masuk(f.bca, 1)); !errors.Is(err, ErrTransaksiTidakAda) {
			t.Errorf("Update: err = %v", err)
		}
	})
}

func TestValidasiTransaksi(t *testing.T) {
	f := newTransaksiFixture(t)
	ubah := func(in TransaksiInput, fn func(*TransaksiInput)) TransaksiInput { fn(&in); return in }
	tests := []struct {
		name string
		in   TransaksiInput
		want string
	}{
		{"jumlah 0", f.keluar(f.bca, 0), "Jumlah harus lebih dari 0."},
		{"jumlah negatif", f.masuk(f.bca, -1), "Jumlah harus lebih dari 0."},
		{"rekening kosong", f.keluar(0, 1), "Rekening wajib dipilih."},
		{"rekening tidak ada", f.keluar(999_999_999, 1), "Rekening tidak ditemukan."},
		{"kategori kosong", ubah(f.keluar(f.bca, 1), func(in *TransaksiInput) { in.KategoriID = 0 }), "Kategori wajib dipilih."},
		{"kategori tidak ada", ubah(f.keluar(f.bca, 1), func(in *TransaksiInput) { in.KategoriID = 999_999_999 }), "Kategori tidak ditemukan."},
		{"kategori pemasukan untuk pengeluaran", ubah(f.keluar(f.bca, 1), func(in *TransaksiInput) { in.KategoriID = f.gaji }), `Kategori "Gaji Fixture" bukan kategori pengeluaran.`},
		{"kategori pengeluaran untuk pemasukan", ubah(f.masuk(f.bca, 1), func(in *TransaksiInput) { in.KategoriID = f.makan }), `Kategori "Makan Fixture" bukan kategori pemasukan.`},
		{"tanggal kosong", ubah(f.keluar(f.bca, 1), func(in *TransaksiInput) { in.Tanggal = time.Time{} }), "Tanggal wajib diisi."},
		{"catatan kepanjangan", ubah(f.keluar(f.bca, 1), func(in *TransaksiInput) { in.Catatan = strings.Repeat("a", 256) }), "Catatan maksimal 255 karakter."},
		{"jenis ngasal", ubah(f.keluar(f.bca, 1), func(in *TransaksiInput) { in.Jenis = "ngasal" }), "Jenis transaksi tidak valid."},
		{"pengeluaran pakai rekening tujuan", ubah(f.keluar(f.bca, 1), func(in *TransaksiInput) { in.RekeningTujuanID = f.bni }), "Rekening tujuan dan biaya admin hanya untuk transfer."},
		{"pemasukan pakai biaya admin", ubah(f.masuk(f.bca, 1), func(in *TransaksiInput) { in.BiayaAdmin = 1 }), "Rekening tujuan dan biaya admin hanya untuk transfer."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := f.s.Create(t.Context(), tt.in)
			wantValidasi(t, err, tt.want)
		})
	}
	if n := f.jumlahTransaksi(t); n != 0 {
		t.Errorf("ada %d transaksi tersimpan padahal semua invalid", n)
	}

	t.Run("edit pakai kategori jenis lain", func(t *testing.T) {
		id := f.mustTransaksi(t, f.masuk(f.bca, 1))
		_, err := f.s.Update(t.Context(), id, ubah(f.masuk(f.bca, 1), func(in *TransaksiInput) { in.KategoriID = f.makan }))
		wantValidasi(t, err, `Kategori "Makan Fixture" bukan kategori pemasukan.`)
	})
}

func TestListTransaksiTerbaru(t *testing.T) {
	f := newTransaksiFixture(t)
	lama := f.masuk(f.bca, 1)
	lama.Tanggal = hariIni.AddDate(0, 0, -1)
	idLama := f.mustTransaksi(t, lama)
	idA := f.mustTransaksi(t, f.masuk(f.bca, 2))
	idB := f.mustTransaksi(t, f.keluar(f.bca, 3))

	items, err := f.s.ListTerbaru(t.Context(), 1000)
	if err != nil {
		t.Fatal(err)
	}
	var urut []int64
	for _, it := range items {
		if it.ID == idLama || it.ID == idA || it.ID == idB {
			urut = append(urut, it.ID)
		}
	}
	// Tanggal terbaru dulu; tanggal sama -> yang dicatat belakangan dulu.
	if len(urut) != 3 || urut[0] != idB || urut[1] != idA || urut[2] != idLama {
		t.Errorf("urutan = %v, mau [%d %d %d]", urut, idB, idA, idLama)
	}
}

func TestPesanSaldoMenyebutNamaRekening(t *testing.T) {
	f := newTransaksiFixture(t)
	rek := NewRekening(f.q, savepointTx(f.tx))
	tabungan := mustCreate(t, rek, RekeningInput{NamaBank: "BCA", NamaRekening: "Tabungan 123", SaldoAwal: 5_000})

	_, err := f.s.Create(t.Context(), f.keluar(tabungan, 5_001))
	wantSaldoTidakCukup(t, err, "BCA · Tabungan 123", 5_000)
}
