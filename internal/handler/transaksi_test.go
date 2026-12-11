package handler

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"keuangan/internal/repository"
	"keuangan/internal/service"
	"keuangan/web"
)

// fakeTransaksi: simpan di memori, validasi jumlah > 0; error aturan saldo bisa dipaksa.
type fakeTransaksi struct {
	data       map[int64]repository.Transaksi
	nextID     int64
	saldoErr   error
	lastIn     service.TransaksiInput
	lastFilter service.FilterTransaksi
	lastPage   int
	riwayat    *service.HalamanTransaksi // kalau di-set, dikembalikan Riwayat apa adanya
	riwayatErr error
	// Hapus massal: jumlah per filter (key "YYYY-MM|rekening", bulan kosong = semua waktu);
	// hapusFilter mencatat filter yang benar-benar dihapus, hapusErr memaksa error.
	jumlahMassal map[string]int64
	hapusFilter  []service.FilterHapusMassal
	hapusErr     error
	sesuaikan    []sesuaikanCall // panggilan SesuaikanSaldo; saldoErr memaksa error
}

type sesuaikanCall struct {
	rekeningID, saldo int64
	catatan           string
}

func (f *fakeTransaksi) SesuaikanSaldo(_ context.Context, rekeningID, saldo int64, catatan string) (service.TransaksiItem, error) {
	f.sesuaikan = append(f.sesuaikan, sesuaikanCall{rekeningID, saldo, catatan})
	return service.TransaksiItem{}, f.saldoErr
}

func kunciMassal(f service.FilterHapusMassal) string {
	bulan := ""
	if !f.Bulan.IsZero() {
		bulan = f.Bulan.Format("2006-01")
	}
	return fmt.Sprintf("%s|%d", bulan, f.RekeningID)
}

func (f *fakeTransaksi) ListBulan(context.Context) ([]time.Time, error) {
	return []time.Time{time.Date(2026, 11, 1, 0, 0, 0, 0, time.Local), time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local)}, nil
}

func (f *fakeTransaksi) HitungHapusMassal(_ context.Context, filter service.FilterHapusMassal) (int64, error) {
	return f.jumlahMassal[kunciMassal(filter)], nil
}

func (f *fakeTransaksi) HapusMassal(_ context.Context, filter service.FilterHapusMassal) (int64, error) {
	if f.hapusErr != nil {
		return 0, f.hapusErr
	}
	f.hapusFilter = append(f.hapusFilter, filter)
	return f.jumlahMassal[kunciMassal(filter)], nil
}

func (f *fakeTransaksi) Get(_ context.Context, id int64) (repository.Transaksi, error) {
	t, ok := f.data[id]
	if !ok {
		return t, service.ErrTransaksiTidakAda
	}
	return t, nil
}

func (f *fakeTransaksi) item(t repository.Transaksi) service.TransaksiItem {
	item := service.TransaksiItem{ID: t.ID, Jenis: t.Jenis, Tanggal: t.Tanggal, Jumlah: t.Jumlah, BiayaAdmin: t.BiayaAdmin, Catatan: t.Catatan, NamaBank: "BCA"}
	if t.RekeningTujuanID.Valid {
		item.NamaBankTujuan = sql.NullString{String: "BNI", Valid: true}
	}
	return item
}

func (f *fakeTransaksi) ListTerbaru(context.Context, int32) ([]service.TransaksiItem, error) {
	var items []service.TransaksiItem
	for _, t := range f.data {
		items = append(items, f.item(t))
	}
	return items, nil
}

// Riwayat: semua data (tanpa menyaring), filter & page dicatat untuk dicek test.
func (f *fakeTransaksi) Riwayat(ctx context.Context, filter service.FilterTransaksi, page int) (service.HalamanTransaksi, error) {
	f.lastFilter, f.lastPage = filter, page
	if f.riwayatErr != nil {
		return service.HalamanTransaksi{}, f.riwayatErr
	}
	if f.riwayat != nil {
		return *f.riwayat, nil
	}
	items, _ := f.ListTerbaru(ctx, 0)
	return service.HalamanTransaksi{Items: items, Total: int64(len(items)), Page: 1, TotalPage: 1}, nil
}

func (f *fakeTransaksi) simpan(id int64, in service.TransaksiInput) (service.TransaksiItem, error) {
	f.lastIn = in
	if in.Jumlah <= 0 {
		return service.TransaksiItem{}, service.ValidationError{Pesan: "Jumlah harus lebih dari 0."}
	}
	if f.saldoErr != nil {
		return service.TransaksiItem{}, f.saldoErr
	}
	t := repository.Transaksi{
		ID: id, Jenis: in.Jenis, RekeningID: in.RekeningID,
		RekeningTujuanID: sql.NullInt64{Int64: in.RekeningTujuanID, Valid: in.RekeningTujuanID != 0},
		KategoriID:       sql.NullInt64{Int64: in.KategoriID, Valid: in.KategoriID != 0},
		Jumlah:           in.Jumlah, BiayaAdmin: in.BiayaAdmin, Tanggal: in.Tanggal,
		Catatan: sql.NullString{String: in.Catatan, Valid: in.Catatan != ""},
	}
	f.data[id] = t
	return f.item(t), nil
}

func (f *fakeTransaksi) Create(_ context.Context, in service.TransaksiInput) (service.TransaksiItem, error) {
	item, err := f.simpan(f.nextID, in)
	if err == nil {
		f.nextID++
	}
	return item, err
}

func (f *fakeTransaksi) Update(ctx context.Context, id int64, in service.TransaksiInput) (service.TransaksiItem, error) {
	lama, err := f.Get(ctx, id)
	if err != nil {
		return service.TransaksiItem{}, err
	}
	in.Jenis = lama.Jenis
	return f.simpan(id, in)
}

func (f *fakeTransaksi) Delete(ctx context.Context, id int64) error {
	if _, err := f.Get(ctx, id); err != nil {
		return err
	}
	if f.saldoErr != nil {
		return f.saldoErr
	}
	delete(f.data, id)
	return nil
}

var tanggalContoh = time.Date(2026, 11, 20, 0, 0, 0, 0, time.Local)

func newTransaksiRouter(t *testing.T) (http.Handler, *fakeTransaksi) {
	t.Helper()
	render, err := web.NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	rek := newFakeRekening()
	rek.data[1] = repository.Rekening{ID: 1, NamaBank: "BCA"}
	rek.data[2] = repository.Rekening{ID: 2, NamaBank: "BNI"}
	kat := newFakeKategori()
	kat.data[1] = repository.Kategori{ID: 1, Nama: "Gaji", Jenis: repository.KategoriJenisPemasukan}
	kat.data[2] = repository.Kategori{ID: 2, Nama: "Makan", Jenis: repository.KategoriJenisPengeluaran}
	trx := &fakeTransaksi{data: map[int64]repository.Transaksi{
		1: {ID: 1, Jenis: repository.TransaksiJenisPemasukan, RekeningID: 2, KategoriID: sql.NullInt64{Int64: 1, Valid: true},
			Jumlah: 5_000_000, Tanggal: tanggalContoh, Catatan: sql.NullString{String: "Gaji Nov", Valid: true}},
		2: {ID: 2, Jenis: repository.TransaksiJenisTransfer, RekeningID: 1, RekeningTujuanID: sql.NullInt64{Int64: 2, Valid: true},
			Jumlah: 300_000, BiayaAdmin: 6_500, Tanggal: tanggalContoh},
	}, nextID: 3}
	return NewRouter(Deps{DB: fakePinger{}, Auth: &fakeAuth{}, Rekening: rek, Kategori: kat, Transaksi: trx, Render: render, RateLimit: tanpaLimit(render)}), trx
}

func formTransaksi(jenis, rekening, kategori, jumlah, tanggal string) url.Values {
	return url.Values{"jenis": {jenis}, "rekening_id": {rekening}, "kategori_id": {kategori},
		"jumlah": {jumlah}, "tanggal": {tanggal}, "catatan": {"tes"}}
}

func TestListTransaksi(t *testing.T) {
	h, _ := newTransaksiRouter(t)
	rec := do(h, http.MethodGet, "/transaksi", nil, withSession)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || isFragment(body) || !strings.Contains(body, "+Rp 5.000.000") || !strings.Contains(body, "20 Nov 2026") {
		t.Errorf("got %d\n%s", rec.Code, body)
	}
}

func TestFormTransaksiBaru(t *testing.T) {
	h, _ := newTransaksiRouter(t)
	hariIni := `value="` + time.Now().Format(time.DateOnly) + `"`
	tests := []struct {
		jenis, label, ada, bukan string
	}{
		{"pemasukan", "Rekening tujuan", "Gaji", "Makan"},
		{"pengeluaran", "Rekening sumber", "Makan", "Gaji"},
	}
	for _, tt := range tests {
		t.Run(tt.jenis, func(t *testing.T) {
			rec := do(h, http.MethodGet, "/transaksi/new?jenis="+tt.jenis, nil, withSession, withHTMX)
			body := rec.Body.String()
			if rec.Code != http.StatusOK || !isFragment(body) {
				t.Fatalf("got %d\n%s", rec.Code, body)
			}
			for _, want := range []string{tt.label, ">" + tt.ada + "<", hariIni, `name="jenis" value="` + tt.jenis + `"`, ">BCA<", ">BNI<",
				`hx-post="/kategori/cepat"`, `name="kategori_jenis" value="` + tt.jenis + `"`} {
				if !strings.Contains(body, want) {
					t.Errorf("tidak ada %q", want)
				}
			}
			if strings.Contains(body, ">"+tt.bukan+"<") {
				t.Errorf("form %s menampilkan kategori %s", tt.jenis, tt.bukan)
			}
		})
	}

	for _, q := range []string{"", "?jenis=ngasal"} {
		if rec := do(h, http.MethodGet, "/transaksi/new"+q, nil, withSession, withHTMX); rec.Code != http.StatusNotFound {
			t.Errorf("jenis %q: got %d, mau 404", q, rec.Code)
		}
	}
	if rec := do(h, http.MethodGet, "/transaksi/new?jenis=pemasukan", nil, withSession); rec.Code != http.StatusOK || isFragment(rec.Body.String()) {
		t.Errorf("full page: got %d", rec.Code)
	}
}

// F24: shortcut bubble memakai form & route yang sama, ditandai asal=alat.
func TestShortcutTransaksiAlat(t *testing.T) {
	t.Run("form", func(t *testing.T) {
		h, _ := newTransaksiRouter(t)
		body := do(h, http.MethodGet, "/transaksi/new?jenis=pengeluaran&asal=alat", nil, withSession, withHTMX).Body.String()
		if !strings.Contains(body, `<input type="hidden" name="asal" value="alat">`) || !strings.Contains(body, `hx-post="/transaksi" hx-swap="none"`) ||
			strings.Contains(body, "#transaksi-list") || !strings.Contains(body, `hx-post="/kategori/cepat"`) {
			t.Errorf("form alat:\n%s", body)
		}
		// Alur lama (halaman Transaksi) tidak berubah.
		body = do(h, http.MethodGet, "/transaksi/new?jenis=pengeluaran", nil, withSession, withHTMX).Body.String()
		if !strings.Contains(body, `hx-target="#transaksi-list" hx-swap="afterbegin"`) || strings.Contains(body, `name="asal"`) {
			t.Errorf("form biasa:\n%s", body)
		}
	})

	alat := func(v url.Values) url.Values {
		v.Set("asal", "alat")
		return v
	}
	for _, tt := range []struct {
		halaman string
		refresh bool
	}{
		{"http://localhost:8080/", true},
		{"http://localhost:8080/transaksi?page=2", true},
		{"http://192.168.1.5:8080/rekening", true},
		{"http://localhost:8080/kategori", true},
		{"http://localhost:8080/planning/2026-12", false},
		{"http://localhost:8080/belanja/4", false},
		{"http://localhost:8080/rekening/7/edit", false},
		{"", false},
	} {
		t.Run("sukses dari "+tt.halaman, func(t *testing.T) {
			h, trx := newTransaksiRouter(t)
			dari := func(r *http.Request) { r.Header.Set("HX-Current-URL", tt.halaman) }
			rec := do(h, http.MethodPost, "/transaksi", alat(formTransaksi("pengeluaran", "1", "2", "150000", "2026-12-11")), withSession, withHTMX, dari)
			wantSuksesModal(t, rec, "Transaksi disimpan.")
			if rec.Code != http.StatusOK || rec.Body.Len() != 0 || (rec.Header().Get("HX-Refresh") == "true") != tt.refresh {
				t.Errorf("got %d HX-Refresh=%q\n%s", rec.Code, rec.Header().Get("HX-Refresh"), rec.Body.String())
			}
			if len(trx.data) != 3 {
				t.Error("tidak tersimpan")
			}
		})
	}

	t.Run("422 tetap di form", func(t *testing.T) {
		h, trx := newTransaksiRouter(t)
		trx.saldoErr = service.ErrSaldoTidakCukup{Rekening: "BCA", Saldo: 150_000}
		dari := func(r *http.Request) { r.Header.Set("HX-Current-URL", "http://localhost:8080/") }
		rec := do(h, http.MethodPost, "/transaksi", alat(formTransaksi("pengeluaran", "1", "2", "200000", "2026-12-11")), withSession, withHTMX, dari)
		if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#pesan-form" || rec.Header().Get("HX-Refresh") != "" ||
			rec.Header().Get("HX-Trigger") != "" || !strings.Contains(rec.Body.String(), "Saldo BCA tidak cukup") {
			t.Errorf("got %d\n%s", rec.Code, rec.Body.String())
		}
	})
}

func TestFormEditTransaksi(t *testing.T) {
	h, _ := newTransaksiRouter(t)
	rec := do(h, http.MethodGet, "/transaksi/1/edit", nil, withSession, withHTMX)
	body := rec.Body.String()
	for _, want := range []string{`hx-put="/transaksi/1"`, `value="5000000"`, `value="2026-11-20"`, `value="Gaji Nov"`,
		`<option value="2" selected>BNI</option>`, `<option value="1" selected>Gaji</option>`} {
		if !strings.Contains(body, want) {
			t.Errorf("tidak ada %q\n%s", want, body)
		}
	}
	if rec := do(h, http.MethodGet, "/transaksi/99/edit", nil, withSession, withHTMX); rec.Code != http.StatusNotFound {
		t.Errorf("tidak ada: got %d, mau 404", rec.Code)
	}
}

func TestCreateTransaksiHandler(t *testing.T) {
	t.Run("htmx sukses", func(t *testing.T) {
		h, trx := newTransaksiRouter(t)
		rec := do(h, http.MethodPost, "/transaksi", formTransaksi("pengeluaran", "1", "2", "150000", "2026-11-27"), withSession, withHTMX)
		body := rec.Body.String()
		if rec.Code != http.StatusOK || !strings.Contains(body, `<tr id="transaksi-3">`) || !strings.Contains(body, "−Rp 150.000") {
			t.Errorf("got %d\n%s", rec.Code, body)
		}
		wantSuksesModal(t, rec, "Transaksi disimpan.")
		want := service.TransaksiInput{Jenis: repository.TransaksiJenisPengeluaran, RekeningID: 1, KategoriID: 2, Jumlah: 150_000,
			Tanggal: time.Date(2026, 11, 27, 0, 0, 0, 0, time.Local), Catatan: "tes"}
		if trx.lastIn != want {
			t.Errorf("input ke service = %+v, mau %+v", trx.lastIn, want)
		}
	})

	t.Run("form biasa redirect", func(t *testing.T) {
		h, _ := newTransaksiRouter(t)
		rec := do(h, http.MethodPost, "/transaksi", formTransaksi("pemasukan", "1", "1", "1", "2026-11-27"), withSession)
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/transaksi" {
			t.Errorf("got %d Location=%q", rec.Code, rec.Header().Get("Location"))
		}
	})

	invalid := []struct {
		name, jumlah, tanggal, want string
	}{
		{"jumlah kosong", "", "2026-11-27", "Jumlah wajib diisi."},
		{"jumlah desimal", "1500.50", "2026-11-27", "Jumlah harus bilangan bulat Rupiah tanpa desimal."},
		{"jumlah 0", "0", "2026-11-27", "Jumlah harus lebih dari 0."},
		{"tanggal kosong", "1000", "", "Tanggal wajib diisi."},
		{"tanggal salah", "1000", "27-11-2026", "Tanggal tidak valid."},
	}
	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			h, trx := newTransaksiRouter(t)
			rec := do(h, http.MethodPost, "/transaksi", formTransaksi("pengeluaran", "1", "2", tt.jumlah, tt.tanggal), withSession, withHTMX)
			if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#pesan-form" || !strings.Contains(rec.Body.String(), tt.want) {
				t.Errorf("got %d retarget=%q\n%s", rec.Code, rec.Header().Get("HX-Retarget"), rec.Body.String())
			}
			if len(trx.data) != 2 {
				t.Error("tersimpan padahal invalid")
			}
		})
	}

	t.Run("saldo tidak cukup", func(t *testing.T) {
		h, trx := newTransaksiRouter(t)
		trx.saldoErr = service.ErrSaldoTidakCukup{Rekening: "BCA", Saldo: 150_000}
		rec := do(h, http.MethodPost, "/transaksi", formTransaksi("pengeluaran", "1", "2", "200000", "2026-11-27"), withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#pesan-form" ||
			!strings.Contains(rec.Body.String(), "Saldo BCA tidak cukup (saldo: Rp 150.000)") {
			t.Errorf("got %d\n%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("form biasa error full page dengan isian lama", func(t *testing.T) {
		h, _ := newTransaksiRouter(t)
		rec := do(h, http.MethodPost, "/transaksi", formTransaksi("pengeluaran", "1", "2", "", "2026-11-27"), withSession)
		body := rec.Body.String()
		if rec.Code != http.StatusUnprocessableEntity || isFragment(body) || !strings.Contains(body, "Jumlah wajib diisi.") ||
			!strings.Contains(body, `<option value="1" selected>BCA</option>`) || !strings.Contains(body, ">Makan<") {
			t.Errorf("got %d\n%s", rec.Code, body)
		}
	})
}

func TestUpdateTransaksiHandler(t *testing.T) {
	t.Run("sukses", func(t *testing.T) {
		h, trx := newTransaksiRouter(t)
		rec := do(h, http.MethodPut, "/transaksi/1", formTransaksi("", "1", "1", "4000000", "2026-11-21"), withSession, withHTMX)
		if body := rec.Body.String(); rec.Code != http.StatusOK || !strings.Contains(body, `<tr id="transaksi-1">`) || !strings.Contains(body, "+Rp 4.000.000") {
			t.Errorf("got %d\n%s", rec.Code, body)
		}
		if trx.data[1].Jumlah != 4_000_000 || trx.data[1].RekeningID != 1 {
			t.Errorf("tidak ter-update: %+v", trx.data[1])
		}
	})

	t.Run("saldo tidak cukup", func(t *testing.T) {
		h, trx := newTransaksiRouter(t)
		trx.saldoErr = service.ErrSaldoTidakCukup{Rekening: "BNI", Saldo: 20_000}
		rec := do(h, http.MethodPut, "/transaksi/1", formTransaksi("", "2", "1", "1000", "2026-11-21"), withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Saldo BNI tidak cukup (saldo: Rp 20.000)") {
			t.Errorf("got %d\n%s", rec.Code, rec.Body.String())
		}
		if trx.data[1].Jumlah != 5_000_000 {
			t.Error("data berubah")
		}
	})

	t.Run("tidak ada", func(t *testing.T) {
		h, _ := newTransaksiRouter(t)
		if rec := do(h, http.MethodPut, "/transaksi/99", formTransaksi("", "1", "1", "1", "2026-11-21"), withSession, withHTMX); rec.Code != http.StatusNotFound {
			t.Errorf("got %d, mau 404", rec.Code)
		}
	})
}

func TestDeleteTransaksiHandler(t *testing.T) {
	t.Run("sukses", func(t *testing.T) {
		h, trx := newTransaksiRouter(t)
		rec := do(h, http.MethodDelete, "/transaksi/1", nil, withSession, withHTMX)
		if rec.Code != http.StatusOK || rec.Body.Len() != 0 {
			t.Errorf("got %d %q", rec.Code, rec.Body.String())
		}
		wantSuksesModal(t, rec, "Transaksi dihapus.")
		if _, ok := trx.data[1]; ok {
			t.Error("tidak terhapus")
		}
	})

	t.Run("hapus pemasukan bikin saldo minus", func(t *testing.T) {
		h, trx := newTransaksiRouter(t)
		trx.saldoErr = service.ErrSaldoTidakCukup{Rekening: "BNI", Saldo: 20_000}
		rec := do(h, http.MethodDelete, "/transaksi/1", nil, withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#pesan-konfirmasi" ||
			!strings.Contains(rec.Body.String(), "Saldo BNI tidak cukup (saldo: Rp 20.000)") {
			t.Errorf("got %d retarget=%q\n%s", rec.Code, rec.Header().Get("HX-Retarget"), rec.Body.String())
		}
		if _, ok := trx.data[1]; !ok {
			t.Error("ikut terhapus")
		}
	})

	t.Run("tidak ada", func(t *testing.T) {
		h, _ := newTransaksiRouter(t)
		if rec := do(h, http.MethodDelete, "/transaksi/99", nil, withSession, withHTMX); rec.Code != http.StatusNotFound {
			t.Errorf("got %d, mau 404", rec.Code)
		}
	})
}

func TestTransferHandler(t *testing.T) {
	t.Run("form baru", func(t *testing.T) {
		h, _ := newTransaksiRouter(t)
		rec := do(h, http.MethodGet, "/transaksi/new?jenis=transfer", nil, withSession, withHTMX)
		body := rec.Body.String()
		for _, want := range []string{"Rekening asal", `name="rekening_tujuan_id"`, `name="biaya_admin" value="0"`, `name="jenis" value="transfer"`} {
			if !strings.Contains(body, want) {
				t.Errorf("tidak ada %q", want)
			}
		}
		if strings.Contains(body, `name="kategori_id"`) {
			t.Error("form transfer menampilkan kategori")
		}
	})

	t.Run("form edit", func(t *testing.T) {
		h, _ := newTransaksiRouter(t)
		body := do(h, http.MethodGet, "/transaksi/2/edit", nil, withSession, withHTMX).Body.String()
		for _, want := range []string{`hx-put="/transaksi/2"`, `value="300000"`, `name="biaya_admin" value="6500"`} {
			if !strings.Contains(body, want) {
				t.Errorf("tidak ada %q\n%s", want, body)
			}
		}
		tujuan := body[strings.Index(body, `name="rekening_tujuan_id"`):]
		if !strings.Contains(tujuan, `<option value="2" selected>BNI</option>`) {
			t.Errorf("rekening tujuan tidak terpilih\n%s", tujuan)
		}
	})

	form := func(biaya string) url.Values {
		return url.Values{"jenis": {"transfer"}, "rekening_id": {"1"}, "rekening_tujuan_id": {"2"},
			"jumlah": {"500000"}, "biaya_admin": {biaya}, "tanggal": {"2026-11-27"}}
	}

	t.Run("create sukses", func(t *testing.T) {
		h, trx := newTransaksiRouter(t)
		rec := do(h, http.MethodPost, "/transaksi", form("6500"), withSession, withHTMX)
		body := rec.Body.String()
		if rec.Code != http.StatusOK || !strings.Contains(body, "BCA → BNI") || !strings.Contains(body, "<span>Rp 500.000</span>") ||
			!strings.Contains(body, "+ admin Rp 6.500") {
			t.Errorf("got %d\n%s", rec.Code, body)
		}
		in := trx.lastIn
		if in.Jenis != repository.TransaksiJenisTransfer || in.RekeningID != 1 || in.RekeningTujuanID != 2 ||
			in.KategoriID != 0 || in.Jumlah != 500_000 || in.BiayaAdmin != 6_500 {
			t.Errorf("input ke service = %+v", in)
		}
	})

	t.Run("biaya admin kosong jadi 0", func(t *testing.T) {
		h, trx := newTransaksiRouter(t)
		if rec := do(h, http.MethodPost, "/transaksi", form(""), withSession, withHTMX); rec.Code != http.StatusOK {
			t.Fatalf("got %d %s", rec.Code, rec.Body.String())
		}
		if trx.lastIn.BiayaAdmin != 0 {
			t.Errorf("biaya admin = %d", trx.lastIn.BiayaAdmin)
		}
	})

	t.Run("biaya admin desimal", func(t *testing.T) {
		h, _ := newTransaksiRouter(t)
		rec := do(h, http.MethodPost, "/transaksi", form("2500.5"), withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Biaya admin harus bilangan bulat Rupiah tanpa desimal.") {
			t.Errorf("got %d\n%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("saldo asal tidak cukup", func(t *testing.T) {
		h, trx := newTransaksiRouter(t)
		trx.saldoErr = service.ErrSaldoTidakCukup{Rekening: "BCA", Saldo: 150_000}
		rec := do(h, http.MethodPost, "/transaksi", form("6500"), withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Saldo BCA tidak cukup (saldo: Rp 150.000)") {
			t.Errorf("got %d\n%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("hapus bikin tujuan minus", func(t *testing.T) {
		h, trx := newTransaksiRouter(t)
		trx.saldoErr = service.ErrSaldoTidakCukup{Rekening: "BNI", Saldo: 40_000}
		rec := do(h, http.MethodDelete, "/transaksi/2", nil, withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#pesan-konfirmasi" ||
			!strings.Contains(rec.Body.String(), "Saldo BNI tidak cukup (saldo: Rp 40.000)") {
			t.Errorf("got %d\n%s", rec.Code, rec.Body.String())
		}
	})
}

// limitSpy mencatat limit yang diminta ke ListTerbaru.
type limitSpy struct {
	*fakeTransaksi
	limit int32
}

func (s *limitSpy) ListTerbaru(ctx context.Context, limit int32) ([]service.TransaksiItem, error) {
	s.limit = limit
	return s.fakeTransaksi.ListTerbaru(ctx, limit)
}
