package handler

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"keuangan/internal/backup"
	"keuangan/internal/middleware"
	"keuangan/internal/service"
	"keuangan/web"
)

// fakeBackup: Periksa menolak isi "rusak"; Restore membalas sesuai id ("ok", "gagal", lainnya kedaluwarsa).
type fakeBackup struct {
	diperiksa     []byte
	restoreID     string
	gagalDownload bool
}

func (f *fakeBackup) Download(_ context.Context, w io.Writer) error {
	_, _ = io.WriteString(w, "isi-backup")
	if f.gagalDownload {
		return errors.New("koneksi db putus")
	}
	return nil
}

func (f *fakeBackup) Periksa(_ context.Context, r io.Reader) (service.RingkasanBackup, error) {
	f.diperiksa, _ = io.ReadAll(r)
	if string(f.diperiksa) == "rusak" {
		return service.RingkasanBackup{}, service.ValidationError{Pesan: "File backup tidak lengkap (terpotong). Download ulang backup-nya."}
	}
	return service.RingkasanBackup{ID: "ok", Dibuat: time.Date(2026, 12, 1, 9, 30, 0, 0, time.Local), Rekening: 2, Transaksi: 3, Kategori: 4, Planning: 1, Belanja: 1}, nil
}

func (f *fakeBackup) Restore(_ context.Context, id string) (service.HasilRestore, error) {
	f.restoreID = id
	switch id {
	case "ok":
		return service.HasilRestore{Transaksi: 3, Rekening: 2}, nil
	case "gagal":
		return service.HasilRestore{}, errors.New("insert belanja_item: data truncated")
	}
	return service.HasilRestore{}, service.ErrRestoreTidakAda
}

func newBackupRouter(t *testing.T) (http.Handler, *fakeBackup) {
	t.Helper()
	render, err := web.NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	bak := &fakeBackup{}
	return NewRouter(Deps{DB: fakePinger{}, Auth: &fakeAuth{}, Backup: bak, Render: render, RateLimit: tanpaLimit(render)}), bak
}

func TestBackupHalaman(t *testing.T) {
	h, _ := newBackupRouter(t)
	rec := do(h, http.MethodGet, "/backup", nil, withSession)
	body := rec.Body.String()
	for _, want := range []string{`<a class="btn btn-primary mt-4" href="/backup/download">Download backup</a>`, `<div id="restore" class="mt-4">`, `hx-post="/backup/restore"`} {
		if rec.Code != http.StatusOK || !strings.Contains(body, want) {
			t.Errorf("got %d, tidak ada %s", rec.Code, want)
		}
	}
	for _, path := range []string{"/backup", "/backup/download"} {
		if rec := do(h, http.MethodGet, path, nil); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
			t.Errorf("%s tanpa login: got %d %s", path, rec.Code, rec.Header().Get("Location"))
		}
	}
}

func TestBackupDownload(t *testing.T) {
	h, bak := newBackupRouter(t)
	rec := do(h, http.MethodGet, "/backup/download", nil, withSession)
	if rec.Code != http.StatusOK || rec.Body.String() != "isi-backup" {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
	for k, want := range map[string]string{"Content-Type": `^application/gzip$`, "Cache-Control": `^no-store$`,
		"Content-Disposition": `^attachment; filename="keuangan-\d{8}-\d{6}\.sql\.gz"$`} {
		if got := rec.Header().Get(k); !regexp.MustCompile(want).MatchString(got) {
			t.Errorf("%s = %q, mau %s", k, got, want)
		}
	}

	// Gagal di tengah stream: koneksi diputus (http.ErrAbortHandler), bukan respons sukses berisi file terpotong.
	bak.gagalDownload = true
	defer func() {
		if p := recover(); p != http.ErrAbortHandler {
			t.Errorf("panic = %v, mau http.ErrAbortHandler", p)
		}
	}()
	do(h, http.MethodGet, "/backup/download", nil, withSession)
}

func TestBackupPeriksa(t *testing.T) {
	h, bak := newBackupRouter(t)
	rec := upload(h, "/backup/restore", "keuangan-20261201-093000.sql.gz", []byte("isi"), withHTMX)
	body := rec.Body.String()
	for _, want := range []string{`hx-post="/backup/restore/ok"`, `<td>Transaksi</td><td class="text-right tabular-nums">3</td>`, `data-cocokkan="RESTORE"`} {
		if rec.Code != http.StatusOK || !isFragment(body) || !strings.Contains(body, want) {
			t.Errorf("got %d, tidak ada %s", rec.Code, want)
		}
	}
	if string(bak.diperiksa) != "isi" {
		t.Errorf("isi ke service = %q", bak.diperiksa)
	}
	if rec := upload(h, "/backup/restore", "a.SQL.GZ", []byte("isi")); rec.Code != http.StatusOK || isFragment(rec.Body.String()) {
		t.Errorf("non-htmx: got %d, mau full page", rec.Code)
	}

	ditolak := []struct {
		name, file string
		isi        []byte
		want       string
	}{
		{"tanpa file", "", nil, "Pilih file backup .sql.gz dulu."},
		{"bukan .sql.gz", "keuangan.sql", []byte("INSERT"), "File bukan backup keuangan."},
		{"lebih dari 20 MB", "besar.sql.gz", make([]byte, backup.MaksUpload+1), "File backup maksimal 20 MB."},
		{"ditolak service", "rusak.sql.gz", []byte("rusak"), "File backup tidak lengkap (terpotong)."},
	}
	for _, tt := range ditolak {
		t.Run(tt.name, func(t *testing.T) {
			bak.diperiksa = nil
			rec := upload(h, "/backup/restore", tt.file, tt.isi, withHTMX)
			body := rec.Body.String()
			if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(body, tt.want) || !strings.Contains(body, `hx-post="/backup/restore"`) {
				t.Errorf("got %d\n%s", rec.Code, body)
			}
			if tt.name != "ditolak service" && bak.diperiksa != nil {
				t.Error("service Periksa dipanggil untuk upload yang ditolak")
			}
		})
	}

	if rec := upload(h, "/backup/restore", "besar.sql.gz", make([]byte, middleware.MaksBodyBackup)); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("body > batas: got %d, mau 413", rec.Code)
	}
}

func TestBackupRestore(t *testing.T) {
	h, bak := newBackupRouter(t)
	for _, k := range []string{"", "restore", "RESTORE ", "HAPUS"} {
		bak.restoreID = ""
		rec := do(h, http.MethodPost, "/backup/restore/ok", url.Values{"konfirmasi": {k}}, withSession, withHTMX)
		if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#pesan-restore" || !strings.Contains(rec.Body.String(), "Ketik RESTORE") {
			t.Errorf("konfirmasi %q: got %d %s", k, rec.Code, rec.Header().Get("HX-Retarget"))
		}
		if bak.restoreID != "" {
			t.Errorf("konfirmasi %q: service Restore tetap dipanggil", k)
		}
	}
	if rec := do(h, http.MethodPost, "/backup/restore/ok", url.Values{"konfirmasi": {"x"}}, withSession); rec.Code != http.StatusUnprocessableEntity || isFragment(rec.Body.String()) {
		t.Errorf("konfirmasi salah non-htmx: got %d, mau 422 full page", rec.Code)
	}

	tests := []struct {
		id   string
		code int
		want string
	}{
		{"ok", http.StatusOK, "Restore selesai: 3 transaksi, 2 rekening"},
		{"lama", http.StatusUnprocessableEntity, "Hasil periksa kedaluwarsa atau sudah dipakai. Upload ulang file backup."},
		{"gagal", http.StatusUnprocessableEntity, "Restore gagal, data lama tidak berubah."},
	}
	for _, tt := range tests {
		rec := do(h, http.MethodPost, "/backup/restore/"+tt.id, url.Values{"konfirmasi": {"RESTORE"}}, withSession, withHTMX)
		if rec.Code != tt.code || !isFragment(rec.Body.String()) || !strings.Contains(rec.Body.String(), tt.want) || bak.restoreID != tt.id {
			t.Errorf("%s: got %d restoreID=%q\n%s", tt.id, rec.Code, bak.restoreID, rec.Body.String())
		}
		// Sesi login tidak disentuh: tidak ada cookie yang di-set/dihapus.
		if c := rec.Header().Get("Set-Cookie"); c != "" {
			t.Errorf("%s: Set-Cookie = %q", tt.id, c)
		}
	}
}
