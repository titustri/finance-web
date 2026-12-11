package service

import (
	"errors"
	"testing"
	"time"

	"keuangan/internal/repository"
)

// F26. Kategori "Penyesuaian saldo" yang mungkin sudah ada di DB dev diganti nama dulu (di-rollback setelah test),
// supaya pembuatan otomatis ikut teruji.
func TestSesuaikanSaldo(t *testing.T) {
	f := newTransaksiFixture(t)
	if _, err := f.tx.ExecContext(t.Context(), "UPDATE kategori SET nama = CONCAT('lama ', id) WHERE nama = 'Penyesuaian saldo'"); err != nil {
		t.Fatal(err)
	}
	kategori := func(jenis repository.KategoriJenis) []repository.Kategori {
		var out []repository.Kategori
		list, err := f.q.ListKategoriByJenis(t.Context(), jenis)
		if err != nil {
			t.Fatal(err)
		}
		for _, k := range list {
			if k.Nama == "Penyesuaian saldo" {
				out = append(out, k)
			}
		}
		return out
	}
	now := time.Now()
	hari := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)

	// BCA 100.000 -> 125.000: pemasukan 25.000, kategori pemasukan dibuat.
	item, err := f.s.SesuaikanSaldo(t.Context(), f.bca, 125_000, "Penyesuaian saldo")
	if err != nil {
		t.Fatalf("SesuaikanSaldo: %v", err)
	}
	katMasuk := kategori(pemasukan)
	if item.Jenis != jenisMasuk || item.Jumlah != 25_000 || !item.Tanggal.Equal(hari) || item.Catatan.String != "Penyesuaian saldo" ||
		len(katMasuk) != 1 || item.NamaKategori.String != "Penyesuaian saldo" {
		t.Errorf("selisih positif: %+v, kategori %v", item, katMasuk)
	}
	if s := f.saldo(t, f.bca); s != 125_000 {
		t.Errorf("saldo = %d, mau 125.000", s)
	}

	// 125.000 -> 0: pengeluaran 125.000 (nilai absolut), kategori pengeluaran dibuat terpisah.
	item, err = f.s.SesuaikanSaldo(t.Context(), f.bca, 0, "Cek m-banking")
	if err != nil {
		t.Fatalf("SesuaikanSaldo: %v", err)
	}
	if item.Jenis != jenisKeluar || item.Jumlah != 125_000 || item.Catatan.String != "Cek m-banking" || len(kategori(pengeluaran)) != 1 {
		t.Errorf("selisih negatif: %+v", item)
	}
	if s := f.saldo(t, f.bca); s != 0 {
		t.Errorf("saldo = %d, mau 0", s)
	}

	// Kategori dipakai ulang, tidak dibuat lagi.
	if _, err := f.s.SesuaikanSaldo(t.Context(), f.bca, 10_000, ""); err != nil {
		t.Fatal(err)
	}
	if k := kategori(pemasukan); len(k) != 1 || k[0].ID != katMasuk[0].ID {
		t.Errorf("kategori pemasukan = %v, mau dipakai ulang %v", k, katMasuk)
	}

	t.Run("selisih 0 ditolak", func(t *testing.T) {
		_, err := f.s.SesuaikanSaldo(t.Context(), f.bca, 10_000, "")
		wantValidasi(t, err, "Saldo sudah sesuai.")
	})
	t.Run("saldo sebenarnya < 0 ditolak", func(t *testing.T) {
		_, err := f.s.SesuaikanSaldo(t.Context(), f.bca, -1, "")
		wantValidasi(t, err, "Saldo sebenarnya tidak boleh negatif.")
		if s := f.saldo(t, f.bca); s != 10_000 {
			t.Errorf("saldo berubah jadi %d", s)
		}
	})
	t.Run("rekening tidak ada", func(t *testing.T) {
		if _, err := f.s.SesuaikanSaldo(t.Context(), 999_999_999, 1, ""); !errors.Is(err, ErrRekeningTidakAda) {
			t.Errorf("err = %v", err)
		}
	})

	t.Run("selisih dihitung ulang di server", func(t *testing.T) {
		rek := NewRekening(f.q, savepointTx(f.tx))
		preview, err := rek.Saldo(t.Context(), f.bni)
		if err != nil || preview != 0 {
			t.Fatalf("preview = %d, %v", preview, err)
		}
		// Saldo berubah setelah preview (mis. transaksi dari tab lain): 0 -> 30.000.
		f.mustTransaksi(t, f.masuk(f.bni, 30_000))
		item, err := f.s.SesuaikanSaldo(t.Context(), f.bni, 50_000, "")
		if err != nil {
			t.Fatal(err)
		}
		if item.Jenis != jenisMasuk || item.Jumlah != 20_000 || f.saldo(t, f.bni) != 50_000 {
			t.Errorf("item %s %d, saldo %d; mau pemasukan 20.000, saldo 50.000", item.Jenis, item.Jumlah, f.saldo(t, f.bni))
		}
		if _, err := rek.Saldo(t.Context(), 999_999_999); !errors.Is(err, ErrRekeningTidakAda) {
			t.Errorf("Saldo rekening tidak ada: %v", err)
		}
	})
}
