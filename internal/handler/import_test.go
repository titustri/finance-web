package handler

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"keuangan/internal/importer"
	"keuangan/internal/middleware"
	"keuangan/internal/repository"
	"keuangan/internal/service"
	"keuangan/web"
)

// fakeImport: Preview mencatat baris hasil parse; Commit membalas sesuai id ("ok", "lama", "saldo").
type fakeImport struct {
	baris []importer.BarisImport
}

func (f *fakeImport) Preview(_ context.Context, baris []importer.BarisImport) (service.PreviewImport, error) {
	f.baris = baris
	p := service.PreviewImport{ID: "ok"}
	for _, b := range baris {
		p.Baris = append(p.Baris, service.BarisPreview{BarisImport: b})
	}
	return p, nil
}

func (f *fakeImport) Commit(_ context.Context, id string) (service.HasilImport, error) {
	switch id {
	case "ok":
		return service.HasilImport{Transaksi: 3, KategoriBaru: 1}, nil
	case "saldo":
		return service.HasilImport{}, service.ErrSaldoTidakCukup{Rekening: "BCA · Tabungan", Saldo: 50_000}
	}
	return service.HasilImport{}, service.ErrPreviewTidakAda
}

func newImportRouter(t *testing.T) (http.Handler, *fakeImport) {
	t.Helper()
	render, err := web.NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	rek := newFakeRekening()
	rek.data[7] = repository.Rekening{ID: 7, NamaBank: "BCA", NamaRekening: sql.NullString{String: "Tabungan", Valid: true}}
	rek.data[8] = repository.Rekening{ID: 8, NamaBank: "BNI"}
	imp := &fakeImport{}
	return NewRouter(Deps{DB: fakePinger{}, Auth: &fakeAuth{}, Rekening: rek, Kategori: newFakeKategori(),
		Transaksi: &fakeTransaksi{data: map[int64]repository.Transaksi{}}, Import: imp, Render: render, RateLimit: tanpaLimit(render)}), imp
}

// xlsxTes: file berformat template dengan baris data mulai baris 2.
func xlsxTes(t *testing.T, baris ...[]any) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	_ = f.SetSheetName("Sheet1", importer.SheetTransaksi)
	_ = f.SetSheetRow(importer.SheetTransaksi, "A1", &importer.Kolom)
	for i, b := range baris {
		if err := f.SetSheetRow(importer.SheetTransaksi, fmt.Sprint("A", i+2), &b); err != nil {
			t.Fatal(err)
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func upload(h http.Handler, path, namaFile string, isi []byte, opts ...reqOpt) *httptest.ResponseRecorder {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if namaFile != "" {
		w, _ := mw.CreateFormFile("file", namaFile)
		_, _ = w.Write(isi)
	}
	_ = mw.Close()
	r := httptest.NewRequest(http.MethodPost, path, &body)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	for _, o := range append([]reqOpt{withSession}, opts...) {
		o(r)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func TestImportDownloadTemplate(t *testing.T) {
	h, _ := newImportRouter(t)
	rec := do(h, http.MethodGet, "/transaksi/import/template", nil, withSession)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" ||
		!strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment;") {
		t.Fatalf("got %d %v", rec.Code, rec.Header())
	}
	f, err := excelize.OpenReader(rec.Body)
	if err != nil {
		t.Fatalf("template tidak bisa dibuka: %v", err)
	}
	defer func() { _ = f.Close() }()
	if got := f.GetSheetList(); !slices.Equal(got, []string{"Transaksi", "Petunjuk"}) {
		t.Errorf("sheet = %v", got)
	}
	dvs, err := f.GetDataValidations("Transaksi")
	if err != nil {
		t.Fatal(err)
	}
	var formula []string
	for _, dv := range dvs {
		formula = append(formula, dv.Formula1)
	}
	if !slices.Contains(formula, `"Pemasukan,Pengeluaran"`) || !slices.Contains(formula, "Petunjuk!$D$2:$D$3") {
		t.Errorf("dropdown = %v", formula)
	}
	// Isi dropdown rekening = rekening yang ada, dengan label sama seperti form.
	var rekening []string
	for _, sel := range []string{"D2", "D3"} {
		v, _ := f.GetCellValue("Petunjuk", sel)
		rekening = append(rekening, v)
	}
	slices.Sort(rekening)
	if !slices.Equal(rekening, []string{"BCA · Tabungan", "BNI"}) {
		t.Errorf("rekening di dropdown = %v", rekening)
	}
}

func TestImportHalaman(t *testing.T) {
	h, _ := newImportRouter(t)
	if body := do(h, http.MethodGet, "/transaksi", nil, withSession).Body.String(); !strings.Contains(body, `<a href="/transaksi/import" class="btn btn-secondary">Import</a>`) {
		t.Error("tombol Import tidak ada di halaman Transaksi")
	}
	body := do(h, http.MethodGet, "/transaksi/import", nil, withSession).Body.String()
	for _, want := range []string{"<html", `href="/transaksi/import/template"`, "Pilih file .xlsx (maks 5 MB)", `aria-current="step">1 Upload`} {
		if !strings.Contains(body, want) {
			t.Errorf("tidak ada %q", want)
		}
	}
}

func TestImportUpload(t *testing.T) {
	h, imp := newImportRouter(t)
	file := xlsxTes(t, []any{"28/11/2026", "Pengeluaran", "BCA · Tabungan", "Makan", "25.000"})

	rec := upload(h, "/transaksi/import", "mutasi.XLSX", file, withHTMX)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !isFragment(body) || !strings.Contains(body, `aria-current="step">2 Preview`) || !strings.Contains(body, `hx-post="/transaksi/import/ok"`) {
		t.Fatalf("got %d\n%s", rec.Code, body)
	}
	if len(imp.baris) != 1 || imp.baris[0].Jumlah != 25_000 || imp.baris[0].Rekening != "BCA · Tabungan" {
		t.Errorf("baris ke service = %+v", imp.baris)
	}
	if rec := upload(h, "/transaksi/import", "mutasi.xlsx", file); rec.Code != http.StatusOK || isFragment(rec.Body.String()) {
		t.Errorf("non-htmx: got %d, mau full page", rec.Code)
	}

	banyak := make([][]any, importer.MaksBaris+1)
	for i := range banyak {
		banyak[i] = []any{"28/11/2026", "Pengeluaran", "BCA", "Makan", 1000}
	}
	ditolak := []struct {
		name, file string
		isi        []byte
		want       string
	}{
		{"tanpa file", "", nil, "Pilih file .xlsx dulu."},
		{"ekstensi csv", "mutasi.csv", []byte("Tanggal,Jenis\n"), "File harus .xlsx"},
		{"isi bukan xlsx", "mutasi.xlsx", []byte("Tanggal,Jenis\n28/11/2026,Pemasukan\n"), "File harus .xlsx"},
		{"lebih dari 2.000 baris", "besar.xlsx", xlsxTes(t, banyak...), "lebih dari 2.000 baris"},
		{"lebih dari 5 MB", "besar.xlsx", append([]byte("PK\x03\x04"), make([]byte, importer.MaksUkuran)...), "File maksimal 5 MB."},
	}
	for _, tt := range ditolak {
		t.Run(tt.name, func(t *testing.T) {
			imp.baris = nil
			rec := upload(h, "/transaksi/import", tt.file, tt.isi, withHTMX)
			body := rec.Body.String()
			if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(body, tt.want) || !strings.Contains(body, `aria-current="step">1 Upload`) {
				t.Errorf("got %d\n%s", rec.Code, body)
			}
			if imp.baris != nil {
				t.Error("service Preview dipanggil untuk file yang ditolak")
			}
		})
	}

	// Body melebihi batas middleware (5 MB + kelonggaran multipart) -> 413 sebelum dibaca.
	if rec := upload(h, "/transaksi/import", "besar.xlsx", make([]byte, middleware.MaksBodyImport)); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("body > batas: got %d, mau 413", rec.Code)
	}
}

func TestImportCommit(t *testing.T) {
	h, _ := newImportRouter(t)
	tests := []struct {
		id   string
		code int
		want string
	}{
		{"ok", http.StatusOK, "3 transaksi berhasil diimport, 1 kategori baru dibuat."},
		{"lama", http.StatusUnprocessableEntity, "Preview sudah kedaluwarsa (lebih dari 30 menit) atau sudah dipakai. Upload ulang file-nya."},
		{"saldo", http.StatusUnprocessableEntity, "Import dibatalkan, tidak ada transaksi yang disimpan: Saldo BCA · Tabungan tidak cukup (saldo: Rp 50.000)."},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			rec := do(h, http.MethodPost, "/transaksi/import/"+tt.id, nil, withSession, withHTMX)
			if body := rec.Body.String(); rec.Code != tt.code || !strings.Contains(body, tt.want) || !isFragment(body) {
				t.Errorf("got %d\n%s", rec.Code, body)
			}
		})
	}
	if body := do(h, http.MethodPost, "/transaksi/import/saldo", nil, withSession).Body.String(); !strings.Contains(body, "<html") || !strings.Contains(body, "Upload file") {
		t.Error("non-htmx gagal commit: mau full page kembali ke langkah upload")
	}
}
