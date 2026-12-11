package service

import (
	"errors"
	"strings"
	"testing"

	"keuangan/internal/repository"
)

const (
	wajib    = repository.BelanjaItemPrioritasWajib
	opsional = repository.BelanjaItemPrioritasOpsional
)

type belanjaFixture struct {
	transaksiFixture
	b *Belanja
}

// newBelanjaFixture: plan belanja di DB dev dikosongkan di dalam tx tes (ikut di-rollback).
func newBelanjaFixture(t *testing.T) belanjaFixture {
	t.Helper()
	f := newTransaksiFixture(t)
	if _, err := f.tx.ExecContext(t.Context(), "DELETE FROM belanja_plan"); err != nil {
		t.Fatal(err)
	}
	return belanjaFixture{transaksiFixture: f, b: NewBelanja(f.q, savepointTx(f.tx))}
}

func (f belanjaFixture) mustPlan(t *testing.T, nama string, budget int64) PlanBelanja {
	t.Helper()
	p, err := f.b.Create(t.Context(), PlanBelanjaInput{Nama: nama, Budget: budget})
	if err != nil {
		t.Fatalf("Create plan: %v", err)
	}
	return p
}

func (f belanjaFixture) mustBarang(t *testing.T, planID int64, in BarangBelanjaInput) BarangBelanja {
	t.Helper()
	b, err := f.b.CreateItem(t.Context(), planID, in)
	if err != nil {
		t.Fatalf("CreateItem %q: %v", in.Nama, err)
	}
	return b
}

func barang(nama string, harga, jumlah int64, prioritas repository.BelanjaItemPrioritas) BarangBelanjaInput {
	return BarangBelanjaInput{Nama: nama, Harga: harga, Jumlah: jumlah, Prioritas: prioritas}
}

func (f belanjaFixture) ringkasan(t *testing.T, id int64) RingkasanBelanja {
	t.Helper()
	p, err := f.b.Get(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return p.Ringkasan
}

func TestHitungRingkasanBelanja(t *testing.T) {
	t.Run("normal", func(t *testing.T) {
		r := hitungRingkasanBelanja(repository.GetBelanjaPlanRow{Budget: 10_000_000, Total: 7_500_000, TotalWajib: 6_000_000,
			TotalDibeli: 2_000_000, JumlahBarang: 4, JumlahDibeli: 1})
		if r.Sisa != 2_500_000 || r.Over || r.Lebih != 0 || r.Info != "" || r.TotalOpsional != 1_500_000 ||
			r.TotalBelum != 5_500_000 || r.ProgresCSS != "25.0%" {
			t.Errorf("ringkasan = %+v", r)
		}
		cekSegmen(t, "bar", r.Bar,
			SegmenGrafik{Kunci: "budget", Nilai: 1000, Rupiah: 10_000_000},
			SegmenGrafik{Kunci: "belanja", Nilai: 750, Rupiah: 7_500_000})
	})
	t.Run("over budget, Wajib masih cukup: info sisa untuk Opsional", func(t *testing.T) {
		r := hitungRingkasanBelanja(repository.GetBelanjaPlanRow{Budget: 1_000_000, Total: 1_250_000, TotalWajib: 800_000})
		if !r.Over || r.Lebih != 250_000 || r.Sisa != -250_000 || r.Info != "Budget cukup untuk barang Wajib, sisa Rp 200.000 untuk Opsional" {
			t.Errorf("ringkasan = %+v", r)
		}
		cekSegmen(t, "bar", r.Bar,
			SegmenGrafik{Kunci: "budget", Nilai: 800, Rupiah: 1_000_000},
			SegmenGrafik{Kunci: "belanja", Nilai: 1000, Rupiah: 1_250_000})
	})
	t.Run("over budget, Wajib tepat sama budget: info sisa 0", func(t *testing.T) {
		r := hitungRingkasanBelanja(repository.GetBelanjaPlanRow{Budget: 1_000_000, Total: 1_100_000, TotalWajib: 1_000_000})
		if r.Info != "Budget cukup untuk barang Wajib, sisa Rp 0 untuk Opsional" {
			t.Errorf("info = %q", r.Info)
		}
	})
	t.Run("over budget, Wajib juga melebihi: tanpa info", func(t *testing.T) {
		r := hitungRingkasanBelanja(repository.GetBelanjaPlanRow{Budget: 1_000_000, Total: 1_500_000, TotalWajib: 1_200_000})
		if !r.Over || r.Info != "" {
			t.Errorf("ringkasan = %+v", r)
		}
	})
	t.Run("tepat budget bukan over", func(t *testing.T) {
		r := hitungRingkasanBelanja(repository.GetBelanjaPlanRow{Budget: 500, Total: 500, TotalWajib: 500})
		if r.Over || r.Sisa != 0 || r.Info != "" {
			t.Errorf("ringkasan = %+v", r)
		}
	})
	t.Run("plan kosong budget 0", func(t *testing.T) {
		r := hitungRingkasanBelanja(repository.GetBelanjaPlanRow{})
		if r.Over || r.ProgresCSS != "0.0%" {
			t.Errorf("ringkasan = %+v", r)
		}
		cekSegmen(t, "bar", r.Bar, SegmenGrafik{Kunci: "budget"}, SegmenGrafik{Kunci: "belanja"})
	})
}

func TestPlanBelanja(t *testing.T) {
	f := newBelanjaFixture(t)
	p := f.mustPlan(t, "  Rumah baru  ", 5_000_000)
	if p.Nama != "Rumah baru" || p.Diarsip || p.Ringkasan.Budget != 5_000_000 || p.Ringkasan.JumlahBarang != 0 {
		t.Errorf("plan = %+v", p)
	}

	for _, tt := range []struct {
		name string
		in   PlanBelanjaInput
		want string
	}{
		{"nama kosong", PlanBelanjaInput{Nama: " "}, "Nama plan wajib diisi."},
		{"nama > 100", PlanBelanjaInput{Nama: strings.Repeat("a", 101)}, "Nama plan maksimal 100 karakter."},
		{"budget negatif", PlanBelanjaInput{Nama: "X", Budget: -1}, "Budget tidak boleh negatif."},
		{"nama dipakai (beda huruf)", PlanBelanjaInput{Nama: "RUMAH BARU"}, `Plan belanja "RUMAH BARU" sudah ada.`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := f.b.Create(t.Context(), tt.in)
			wantValidasi(t, err, tt.want)
		})
	}
	if _, err := f.b.Create(t.Context(), PlanBelanjaInput{Nama: strings.Repeat("é", 100)}); err != nil {
		t.Errorf("nama 100 karakter ditolak: %v", err)
	}

	t.Run("ubah nama & budget", func(t *testing.T) {
		got, err := f.b.Update(t.Context(), p.ID, PlanBelanjaInput{Nama: "Rumah", Budget: 0})
		if err != nil || got.Nama != "Rumah" || got.Ringkasan.Budget != 0 {
			t.Errorf("Update = %+v, %v", got, err)
		}
		lain := f.mustPlan(t, "Kantor", 0)
		_, err = f.b.Update(t.Context(), lain.ID, PlanBelanjaInput{Nama: "rumah"})
		wantValidasi(t, err, `Plan belanja "rumah" sudah ada.`)
		if _, err := f.b.Update(t.Context(), 999_999_999, PlanBelanjaInput{Nama: "Y"}); !errors.Is(err, ErrPlanBelanjaTidakAda) {
			t.Errorf("update plan tidak ada: %v", err)
		}
	})
}

func TestBarangBelanja(t *testing.T) {
	f := newBelanjaFixture(t)
	p := f.mustPlan(t, "Rumah", 10_000_000)

	kulkas := barang("Kulkas", 3_500_000, 1, wajib)
	kulkas.URL = " https://www.tokopedia.com/toko/kulkas?varian=2 "
	kulkas.Catatan = " yang 2 pintu "
	k := f.mustBarang(t, p.ID, kulkas)
	if k.Url.String != "https://www.tokopedia.com/toko/kulkas?varian=2" || k.Domain() != "tokopedia.com" || k.Catatan.String != "yang 2 pintu" ||
		k.Subtotal != 3_500_000 || k.Dibeli || k.PlanID != p.ID {
		t.Errorf("barang = %+v domain %q", k, k.Domain())
	}
	kursi := f.mustBarang(t, p.ID, barang("Kursi", 250_000, 4, opsional))
	if kursi.Subtotal != 1_000_000 || kursi.Url.Valid || kursi.Domain() != "" {
		t.Errorf("subtotal harga × jumlah = %+v", kursi)
	}
	f.mustBarang(t, p.ID, barang("Kasur", 2_000_000, 1, wajib))
	lampuIn := barang("Lampu", 50_000, 9_999, opsional)
	lampuIn.URL = "http://shopee.co.id/lampu"
	lampu := f.mustBarang(t, p.ID, lampuIn)
	if lampu.Domain() != "shopee.co.id" || lampu.Subtotal != 499_950_000 {
		t.Errorf("lampu = %+v", lampu)
	}

	t.Run("urutan: Wajib dulu, dalam grup urut dibuat", func(t *testing.T) {
		items, err := f.b.Items(t.Context(), p.ID)
		if err != nil {
			t.Fatal(err)
		}
		var nama []string
		for _, b := range items {
			nama = append(nama, b.Nama)
		}
		if strings.Join(nama, ",") != "Kulkas,Kasur,Kursi,Lampu" {
			t.Errorf("urutan = %v", nama)
		}
	})

	t.Run("validasi", func(t *testing.T) {
		for _, tt := range []struct {
			name string
			ubah func(*BarangBelanjaInput)
			want string
		}{
			{"nama kosong", func(in *BarangBelanjaInput) { in.Nama = "  " }, "Nama barang wajib diisi."},
			{"nama > 150", func(in *BarangBelanjaInput) { in.Nama = strings.Repeat("a", 151) }, "Nama barang maksimal 150 karakter."},
			{"harga 0", func(in *BarangBelanjaInput) { in.Harga = 0 }, "Harga harus lebih dari 0."},
			{"harga > 1 triliun", func(in *BarangBelanjaInput) { in.Harga = 1_000_000_000_001 }, "Harga maksimal Rp 1.000.000.000.000."},
			{"jumlah 0", func(in *BarangBelanjaInput) { in.Jumlah = 0 }, "Jumlah harus 1 sampai 9.999."},
			{"jumlah 10.000", func(in *BarangBelanjaInput) { in.Jumlah = 10_000 }, "Jumlah harus 1 sampai 9.999."},
			{"prioritas lain", func(in *BarangBelanjaInput) { in.Prioritas = "penting" }, "Prioritas harus Wajib atau Opsional."},
			{"catatan > 255", func(in *BarangBelanjaInput) { in.Catatan = strings.Repeat("c", 256) }, "Catatan maksimal 255 karakter."},
			{"link javascript:", func(in *BarangBelanjaInput) { in.URL = "javascript:alert(1)" }, "Link harus diawali http:// atau https://"},
			{"link JavaScript: huruf besar", func(in *BarangBelanjaInput) { in.URL = "JavaScript://tokopedia.com/%0aalert(1)" }, "Link harus diawali http:// atau https://"},
			{"link ftp:", func(in *BarangBelanjaInput) { in.URL = "ftp://files.example.com/a" }, "Link harus diawali http:// atau https://"},
			{"link data:", func(in *BarangBelanjaInput) { in.URL = "data:text/html,<script>alert(1)</script>" }, "Link harus diawali http:// atau https://"},
			{"link tanpa host", func(in *BarangBelanjaInput) { in.URL = "https://" }, "Link harus diawali http:// atau https://"},
			{"link tanpa host (path saja)", func(in *BarangBelanjaInput) { in.URL = "https:///toko" }, "Link harus diawali http:// atau https://"},
			{"link tanpa scheme", func(in *BarangBelanjaInput) { in.URL = "tokopedia.com/kulkas" }, "Link harus diawali http:// atau https://"},
			{"link protocol-relative", func(in *BarangBelanjaInput) { in.URL = "//tokopedia.com/kulkas" }, "Link harus diawali http:// atau https://"},
			{"link > 2.048", func(in *BarangBelanjaInput) { in.URL = "https://a.com/" + strings.Repeat("x", 2_035) }, "Link maksimal 2.048 karakter."},
		} {
			t.Run(tt.name, func(t *testing.T) {
				in := barang("Meja", 100_000, 1, wajib)
				tt.ubah(&in)
				_, err := f.b.CreateItem(t.Context(), p.ID, in)
				wantValidasi(t, err, tt.want)
				_, err = f.b.UpdateItem(t.Context(), kursi.ID, in)
				wantValidasi(t, err, tt.want)
			})
		}
		panjang := barang("Meja", 1_000_000_000_000, 1, wajib)
		panjang.URL = "https://a.com/" + strings.Repeat("x", 2_034)
		if _, err := f.b.CreateItem(t.Context(), p.ID, panjang); err != nil {
			t.Errorf("batas atas (link 2.048, harga 1 triliun) ditolak: %v", err)
		}
	})

	t.Run("edit barang", func(t *testing.T) {
		in := barang("Kursi lipat", 200_000, 2, wajib)
		got, err := f.b.UpdateItem(t.Context(), kursi.ID, in)
		if err != nil || got.Nama != "Kursi lipat" || got.Subtotal != 400_000 || got.Prioritas != wajib || got.Url.Valid {
			t.Errorf("UpdateItem = %+v, %v", got, err)
		}
	})

	t.Run("tidak ada", func(t *testing.T) {
		if _, err := f.b.CreateItem(t.Context(), 999_999_999, barang("X", 1, 1, wajib)); !errors.Is(err, ErrPlanBelanjaTidakAda) {
			t.Errorf("tambah ke plan tidak ada: %v", err)
		}
		if _, err := f.b.UpdateItem(t.Context(), 999_999_999, barang("X", 1, 1, wajib)); !errors.Is(err, ErrBarangBelanjaTidakAda) {
			t.Errorf("edit barang tidak ada: %v", err)
		}
		if err := f.b.DeleteItem(t.Context(), 999_999_999); !errors.Is(err, ErrBarangBelanjaTidakAda) {
			t.Errorf("hapus barang tidak ada: %v", err)
		}
	})
}

// TestDibeliBelanja: tandai/batal dibeli hanya mengubah status & ringkasan, tanpa transaksi dan tanpa mengubah saldo.
func TestDibeliBelanja(t *testing.T) {
	f := newBelanjaFixture(t)
	p := f.mustPlan(t, "Rumah", 700_000)
	a := f.mustBarang(t, p.ID, barang("Kompor", 600_000, 1, wajib))
	f.mustBarang(t, p.ID, barang("Panci", 100_000, 2, opsional))
	n := f.jumlahTransaksi(t)

	got, err := f.b.SetDibeli(t.Context(), a.ID, true)
	if err != nil || !got.Dibeli {
		t.Fatalf("SetDibeli = %+v, %v", got, err)
	}
	r := f.ringkasan(t, p.ID)
	if r.TotalDibeli != 600_000 || r.TotalBelum != 200_000 || r.JumlahDibeli != 1 || r.JumlahBarang != 2 || r.ProgresCSS != "50.0%" {
		t.Errorf("ringkasan setelah dibeli = %+v", r)
	}
	if _, err := f.b.UpdateItem(t.Context(), a.ID, barang("Kompor gas", 650_000, 1, wajib)); err != nil {
		t.Errorf("barang dibeli tidak bisa diedit: %v", err)
	}
	if got, _ := f.b.GetItem(t.Context(), a.ID); !got.Dibeli {
		t.Error("edit menghapus status dibeli")
	}
	if _, err := f.b.SetDibeli(t.Context(), a.ID, false); err != nil {
		t.Fatal(err)
	}
	if r := f.ringkasan(t, p.ID); r.TotalDibeli != 0 || r.JumlahDibeli != 0 || r.TotalBelum != 850_000 {
		t.Errorf("ringkasan setelah batal = %+v", r)
	}
	if got := f.jumlahTransaksi(t); got != n {
		t.Errorf("jumlah transaksi berubah %d -> %d", n, got)
	}
	f.wantSaldo(t, f.bca, 100_000)
	f.wantSaldo(t, f.bni, 0)

	// Ringkasan dari DB: total 850.000 melebihi budget 700.000, Wajib (650.000) masih cukup.
	if r := f.ringkasan(t, p.ID); !r.Over || r.Lebih != 150_000 || r.TotalWajib != 650_000 || r.TotalOpsional != 200_000 ||
		r.Info != "Budget cukup untuk barang Wajib, sisa Rp 50.000 untuk Opsional" {
		t.Errorf("ringkasan = %+v", r)
	}
}

func TestPlanBelanjaArsip(t *testing.T) {
	f := newBelanjaFixture(t)
	p := f.mustPlan(t, "Rumah", 1_000_000)
	b := f.mustBarang(t, p.ID, barang("Sofa", 500_000, 1, wajib))
	aktif := f.mustPlan(t, "Kantor", 0)

	if err := f.b.SetArsip(t.Context(), p.ID, true); err != nil {
		t.Fatal(err)
	}
	if got, err := f.b.Get(t.Context(), p.ID); err != nil || !got.Diarsip || got.Ringkasan.Total != 500_000 {
		t.Errorf("plan arsip tetap bisa dibuka: %+v, %v", got, err)
	}
	list, _ := f.b.List(t.Context(), false)
	arsip, _ := f.b.List(t.Context(), true)
	if len(list) != 1 || list[0].ID != aktif.ID || len(arsip) != 1 || arsip[0].ID != p.ID {
		t.Errorf("list aktif %+v, arsip %+v", list, arsip)
	}

	const pesan = "Plan diarsip, kembalikan dulu untuk mengubah."
	_, err := f.b.CreateItem(t.Context(), p.ID, barang("Meja", 1, 1, wajib))
	wantValidasi(t, err, pesan)
	_, err = f.b.UpdateItem(t.Context(), b.ID, barang("Sofa", 1, 1, wajib))
	wantValidasi(t, err, pesan)
	_, err = f.b.SetDibeli(t.Context(), b.ID, true)
	wantValidasi(t, err, pesan)
	wantValidasi(t, f.b.DeleteItem(t.Context(), b.ID), pesan)
	_, err = f.b.Update(t.Context(), p.ID, PlanBelanjaInput{Nama: "Rumah", Budget: 1})
	wantValidasi(t, err, pesan)
	if got, _ := f.b.GetItem(t.Context(), b.ID); got.Nama != "Sofa" || got.Harga != 500_000 || got.Dibeli {
		t.Errorf("barang berubah padahal plan diarsip: %+v", got)
	}

	if err := f.b.SetArsip(t.Context(), p.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := f.b.SetDibeli(t.Context(), b.ID, true); err != nil {
		t.Errorf("setelah dikembalikan: %v", err)
	}
	if err := f.b.SetArsip(t.Context(), 999_999_999, true); !errors.Is(err, ErrPlanBelanjaTidakAda) {
		t.Errorf("arsip plan tidak ada: %v", err)
	}
}

func TestHapusPlanBelanja(t *testing.T) {
	f := newBelanjaFixture(t)
	p := f.mustPlan(t, "Rumah", 0)
	b := f.mustBarang(t, p.ID, barang("Sofa", 500_000, 1, wajib))
	lain := f.mustPlan(t, "Kantor", 0)
	bl := f.mustBarang(t, lain.ID, barang("Meja", 1, 1, wajib))

	if err := f.b.Delete(t.Context(), p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.b.Get(t.Context(), p.ID); !errors.Is(err, ErrPlanBelanjaTidakAda) {
		t.Errorf("plan masih ada: %v", err)
	}
	if _, err := f.b.GetItem(t.Context(), b.ID); !errors.Is(err, ErrBarangBelanjaTidakAda) {
		t.Errorf("barang ikut terhapus: %v", err)
	}
	if _, err := f.b.GetItem(t.Context(), bl.ID); err != nil {
		t.Errorf("barang plan lain ikut terhapus: %v", err)
	}
	if err := f.b.Delete(t.Context(), p.ID); !errors.Is(err, ErrPlanBelanjaTidakAda) {
		t.Errorf("hapus dua kali: %v", err)
	}
}

// TestUrutanListBelanja: list urut terakhir diubah; perubahan barang ikut menaikkan plan.
func TestUrutanListBelanja(t *testing.T) {
	f := newBelanjaFixture(t)
	lama := f.mustPlan(t, "Lama", 0)
	baru := f.mustPlan(t, "Baru", 0)
	if _, err := f.tx.ExecContext(t.Context(), "UPDATE belanja_plan SET updated_at = NOW() - INTERVAL 1 DAY WHERE id = ?", lama.ID); err != nil {
		t.Fatal(err)
	}
	urutan := func() []int64 {
		list, err := f.b.List(t.Context(), false)
		if err != nil {
			t.Fatal(err)
		}
		var ids []int64
		for _, p := range list {
			ids = append(ids, p.ID)
		}
		return ids
	}
	if got := urutan(); len(got) != 2 || got[0] != baru.ID {
		t.Fatalf("urutan awal = %v, mau Baru dulu", got)
	}
	if _, err := f.tx.ExecContext(t.Context(), "UPDATE belanja_plan SET updated_at = NOW() - INTERVAL 1 DAY WHERE id = ?", baru.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.tx.ExecContext(t.Context(), "UPDATE belanja_plan SET updated_at = NOW() - INTERVAL 2 DAY WHERE id = ?", lama.ID); err != nil {
		t.Fatal(err)
	}
	f.mustBarang(t, lama.ID, barang("Sapu", 20_000, 1, wajib))
	if got := urutan(); got[0] != lama.ID {
		t.Errorf("urutan setelah tambah barang = %v, mau Lama dulu", got)
	}
}
