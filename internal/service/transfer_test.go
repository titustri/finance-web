package service

import (
	"testing"

	"keuangan/internal/repository"
)

// transfer dari asal ke tujuan. Fixture: BCA saldo 100.000, BNI saldo 0.
func (f transaksiFixture) transfer(asal, tujuan, jumlah, biaya int64) TransaksiInput {
	return TransaksiInput{
		Jenis: repository.TransaksiJenisTransfer, RekeningID: asal, RekeningTujuanID: tujuan,
		Jumlah: jumlah, BiayaAdmin: biaya, Tanggal: hariIni,
	}
}

// rekeningKetiga: Mandiri saldo awal 0.
func (f transaksiFixture) rekeningKetiga(t *testing.T) int64 {
	t.Helper()
	return mustCreate(t, NewRekening(f.q, savepointTx(f.tx)), RekeningInput{NamaBank: "Mandiri"})
}

func TestCreateTransfer(t *testing.T) {
	f := newTransaksiFixture(t)

	item, err := f.s.Create(t.Context(), f.transfer(f.bca, f.bni, 40_000, 6_500))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if item.Jenis != repository.TransaksiJenisTransfer || item.NamaBank != "BCA" || item.NamaBankTujuan.String != "BNI" ||
		item.Jumlah != 40_000 || item.BiayaAdmin != 6_500 || item.NamaKategori.Valid {
		t.Errorf("item salah: %+v", item)
	}
	tr, _ := f.s.Get(t.Context(), item.ID)
	if tr.KategoriID.Valid {
		t.Error("transfer tersimpan dengan kategori")
	}
	// Asal berkurang jumlah + biaya admin, tujuan bertambah jumlah.
	f.wantSaldo(t, f.bca, 100_000-40_000-6_500)
	f.wantSaldo(t, f.bni, 40_000)
}

func TestTransferBiayaAdminDefault0(t *testing.T) {
	f := newTransaksiFixture(t)
	f.mustTransaksi(t, f.transfer(f.bca, f.bni, 100_000, 0))
	f.wantSaldo(t, f.bca, 0)
	f.wantSaldo(t, f.bni, 100_000)
}

func TestTransferMelebihiSaldoDitolak(t *testing.T) {
	t.Run("jumlah melebihi saldo", func(t *testing.T) {
		f := newTransaksiFixture(t)
		_, err := f.s.Create(t.Context(), f.transfer(f.bca, f.bni, 100_001, 0))
		wantSaldoTidakCukup(t, err, "BCA", 100_000)
		if n := f.jumlahTransaksi(t); n != 0 {
			t.Errorf("transaksi tersimpan (%d)", n)
		}
		f.wantSaldo(t, f.bca, 100_000)
		f.wantSaldo(t, f.bni, 0)
	})

	t.Run("jumlah cukup tapi plus biaya admin tidak", func(t *testing.T) {
		f := newTransaksiFixture(t)
		_, err := f.s.Create(t.Context(), f.transfer(f.bca, f.bni, 95_000, 6_500))
		wantSaldoTidakCukup(t, err, "BCA", 100_000)
		f.wantSaldo(t, f.bni, 0)
	})

	t.Run("jumlah plus biaya admin pas saldo", func(t *testing.T) {
		f := newTransaksiFixture(t)
		f.mustTransaksi(t, f.transfer(f.bca, f.bni, 93_500, 6_500))
		f.wantSaldo(t, f.bca, 0)
	})
}

func TestEditTransfer(t *testing.T) {
	t.Run("jumlah naik melebihi saldo asal ditolak", func(t *testing.T) {
		f := newTransaksiFixture(t)
		id := f.mustTransaksi(t, f.transfer(f.bca, f.bni, 50_000, 0))

		_, err := f.s.Update(t.Context(), id, f.transfer(f.bca, f.bni, 100_001, 0))
		wantSaldoTidakCukup(t, err, "BCA", 50_000)
		if tr, _ := f.s.Get(t.Context(), id); tr.Jumlah != 50_000 {
			t.Errorf("data berubah padahal ditolak: %+v", tr)
		}
		f.wantSaldo(t, f.bca, 50_000)
		f.wantSaldo(t, f.bni, 50_000)
	})

	t.Run("biaya admin naik melebihi saldo asal ditolak", func(t *testing.T) {
		f := newTransaksiFixture(t)
		id := f.mustTransaksi(t, f.transfer(f.bca, f.bni, 90_000, 0))
		_, err := f.s.Update(t.Context(), id, f.transfer(f.bca, f.bni, 90_000, 10_001))
		wantSaldoTidakCukup(t, err, "BCA", 10_000)
	})

	t.Run("jumlah turun bikin tujuan minus ditolak", func(t *testing.T) {
		f := newTransaksiFixture(t)
		id := f.mustTransaksi(t, f.transfer(f.bca, f.bni, 50_000, 0))
		f.mustTransaksi(t, f.keluar(f.bni, 45_000)) // BNI tinggal 5.000

		_, err := f.s.Update(t.Context(), id, f.transfer(f.bca, f.bni, 40_000, 0))
		wantSaldoTidakCukup(t, err, "BNI", 5_000)
		f.wantSaldo(t, f.bca, 50_000)
		f.wantSaldo(t, f.bni, 5_000)
	})

	t.Run("ganti rekening asal ke yang saldonya kurang ditolak", func(t *testing.T) {
		f := newTransaksiFixture(t)
		mandiri := f.rekeningKetiga(t)
		id := f.mustTransaksi(t, f.transfer(f.bca, f.bni, 50_000, 2_500))

		_, err := f.s.Update(t.Context(), id, f.transfer(mandiri, f.bni, 50_000, 2_500))
		wantSaldoTidakCukup(t, err, "Mandiri", 0)
		f.wantSaldo(t, f.bca, 47_500)
		f.wantSaldo(t, f.bni, 50_000)
		f.wantSaldo(t, mandiri, 0)
	})

	t.Run("ganti rekening asal sukses: asal lama dapat kembali jumlah + biaya admin", func(t *testing.T) {
		f := newTransaksiFixture(t)
		mandiri := f.rekeningKetiga(t)
		f.mustTransaksi(t, f.masuk(mandiri, 80_000))
		id := f.mustTransaksi(t, f.transfer(f.bca, f.bni, 50_000, 2_500))

		item, err := f.s.Update(t.Context(), id, f.transfer(mandiri, f.bni, 50_000, 2_500))
		if err != nil {
			t.Fatalf("Update: %v", err)
		}
		if item.NamaBank != "Mandiri" || item.NamaBankTujuan.String != "BNI" {
			t.Errorf("item salah: %+v", item)
		}
		f.wantSaldo(t, f.bca, 100_000)
		f.wantSaldo(t, mandiri, 80_000-52_500)
		f.wantSaldo(t, f.bni, 50_000)
	})

	t.Run("ganti rekening tujuan yang uangnya sudah terpakai ditolak", func(t *testing.T) {
		f := newTransaksiFixture(t)
		mandiri := f.rekeningKetiga(t)
		id := f.mustTransaksi(t, f.transfer(f.bca, f.bni, 50_000, 0))
		f.mustTransaksi(t, f.keluar(f.bni, 30_000)) // BNI tinggal 20.000

		_, err := f.s.Update(t.Context(), id, f.transfer(f.bca, mandiri, 50_000, 0))
		wantSaldoTidakCukup(t, err, "BNI", 20_000)
		f.wantSaldo(t, f.bni, 20_000)
		f.wantSaldo(t, mandiri, 0)
	})

	t.Run("ganti rekening tujuan sukses", func(t *testing.T) {
		f := newTransaksiFixture(t)
		mandiri := f.rekeningKetiga(t)
		id := f.mustTransaksi(t, f.transfer(f.bca, f.bni, 50_000, 0))

		if _, err := f.s.Update(t.Context(), id, f.transfer(f.bca, mandiri, 50_000, 0)); err != nil {
			t.Fatalf("Update: %v", err)
		}
		f.wantSaldo(t, f.bca, 50_000)
		f.wantSaldo(t, f.bni, 0)
		f.wantSaldo(t, mandiri, 50_000)
	})

	t.Run("tukar asal dan tujuan", func(t *testing.T) {
		f := newTransaksiFixture(t)
		f.mustTransaksi(t, f.masuk(f.bni, 30_000))
		id := f.mustTransaksi(t, f.transfer(f.bca, f.bni, 20_000, 0)) // BCA 80.000, BNI 50.000

		if _, err := f.s.Update(t.Context(), id, f.transfer(f.bni, f.bca, 20_000, 0)); err != nil {
			t.Fatalf("Update: %v", err)
		}
		f.wantSaldo(t, f.bca, 120_000)
		f.wantSaldo(t, f.bni, 10_000)

		// Tukar balik dengan jumlah yang bikin BCA (asal baru) minus.
		_, err := f.s.Update(t.Context(), id, f.transfer(f.bca, f.bni, 120_001, 0))
		wantSaldoTidakCukup(t, err, "BCA", 120_000)
	})

	t.Run("edit asal sama dengan tujuan ditolak", func(t *testing.T) {
		f := newTransaksiFixture(t)
		id := f.mustTransaksi(t, f.transfer(f.bca, f.bni, 1, 0))
		_, err := f.s.Update(t.Context(), id, f.transfer(f.bni, f.bni, 1, 0))
		wantValidasi(t, err, "Rekening asal dan tujuan tidak boleh sama.")
	})
}

func TestHapusTransfer(t *testing.T) {
	t.Run("tujuan sudah memakai uangnya ditolak", func(t *testing.T) {
		f := newTransaksiFixture(t)
		id := f.mustTransaksi(t, f.transfer(f.bca, f.bni, 50_000, 2_500))
		f.mustTransaksi(t, f.keluar(f.bni, 10_000)) // BNI tinggal 40.000

		err := f.s.Delete(t.Context(), id)
		wantSaldoTidakCukup(t, err, "BNI", 40_000)
		if _, err := f.s.Get(t.Context(), id); err != nil {
			t.Errorf("transfer ikut terhapus: %v", err)
		}
		f.wantSaldo(t, f.bca, 47_500)
	})

	t.Run("sukses: asal dapat kembali jumlah + biaya admin", func(t *testing.T) {
		f := newTransaksiFixture(t)
		id := f.mustTransaksi(t, f.transfer(f.bca, f.bni, 50_000, 2_500))
		if err := f.s.Delete(t.Context(), id); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		f.wantSaldo(t, f.bca, 100_000)
		f.wantSaldo(t, f.bni, 0)
	})
}

func TestValidasiTransfer(t *testing.T) {
	f := newTransaksiFixture(t)
	ubah := func(fn func(*TransaksiInput)) TransaksiInput {
		in := f.transfer(f.bca, f.bni, 1_000, 0)
		fn(&in)
		return in
	}
	tests := []struct {
		name string
		in   TransaksiInput
		want string
	}{
		{"asal sama dengan tujuan", ubah(func(in *TransaksiInput) { in.RekeningTujuanID = f.bca }), "Rekening asal dan tujuan tidak boleh sama."},
		{"tujuan kosong", ubah(func(in *TransaksiInput) { in.RekeningTujuanID = 0 }), "Rekening tujuan wajib dipilih."},
		{"asal kosong", ubah(func(in *TransaksiInput) { in.RekeningID = 0 }), "Rekening asal wajib dipilih."},
		{"tujuan tidak ada", ubah(func(in *TransaksiInput) { in.RekeningTujuanID = 999_999_999 }), "Rekening tidak ditemukan."},
		{"pakai kategori", ubah(func(in *TransaksiInput) { in.KategoriID = f.makan }), "Transfer tidak pakai kategori."},
		{"biaya admin negatif", ubah(func(in *TransaksiInput) { in.BiayaAdmin = -1 }), "Biaya admin tidak boleh negatif."},
		{"jumlah 0", ubah(func(in *TransaksiInput) { in.Jumlah = 0 }), "Jumlah harus lebih dari 0."},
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
}
