package handler

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"keuangan/internal/backup"
	"keuangan/internal/service"
	"keuangan/web"
)

// Download/restore bisa lebih lama dari ReadTimeout/WriteTimeout server (30s).
const batasWaktuBackup = 5 * time.Minute

type BackupService interface {
	Download(ctx context.Context, w io.Writer) error
	Periksa(ctx context.Context, r io.Reader) (service.RingkasanBackup, error)
	Restore(ctx context.Context, id string) (service.HasilRestore, error)
}

type backupHandler struct {
	svc    BackupService
	render *web.Renderer
}

// backupRestore: isi section #restore. Ringkasan = hasil periksa (langkah konfirmasi), Hasil = restore selesai.
type backupRestore struct {
	Error     string
	Ringkasan *service.RingkasanBackup
	Hasil     *service.HasilRestore
}

var uploadBackup = aturanUpload{".sql.gz", backup.MaksUpload, "Pilih file backup .sql.gz dulu.",
	"File bukan backup keuangan.", "File backup maksimal 20 MB."}

func (h *backupHandler) tampil(w http.ResponseWriter, r *http.Request, status int, data backupRestore) {
	var err error
	if isHTMX(r) {
		err = h.render.Partial(w, status, "backup_restore.html", data)
	} else {
		err = h.render.Page(w, status, "backup.html", data)
	}
	if err != nil {
		serverError(w, r, err)
	}
}

func (h *backupHandler) page(w http.ResponseWriter, r *http.Request) {
	h.tampil(w, r, http.StatusOK, backupRestore{})
}

func (h *backupHandler) download(w http.ResponseWriter, r *http.Request) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(batasWaktuBackup))
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", `attachment; filename="keuangan-`+time.Now().Format("20060102-150405")+`.sql.gz"`)
	w.Header().Set("Cache-Control", "no-store")
	if err := h.svc.Download(r.Context(), w); err != nil {
		slog.ErrorContext(r.Context(), "download backup gagal", "err", err)
		// Sebagian file mungkin sudah terkirim: putus koneksi supaya browser menandai download gagal,
		// bukan menyimpan file terpotong yang kelihatan utuh.
		panic(http.ErrAbortHandler)
	}
}

func (h *backupHandler) periksa(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(batasWaktuBackup))
	_ = rc.SetWriteDeadline(time.Now().Add(batasWaktuBackup))
	data, pesan := bacaUpload(r, uploadBackup)
	if pesan != "" {
		h.tampil(w, r, http.StatusUnprocessableEntity, backupRestore{Error: pesan})
		return
	}
	ring, err := h.svc.Periksa(r.Context(), bytes.NewReader(data))
	if msg, ok := pesanBisnis(err); ok {
		h.tampil(w, r, http.StatusUnprocessableEntity, backupRestore{Error: msg})
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	h.tampil(w, r, http.StatusOK, backupRestore{Ringkasan: &ring})
}

func (h *backupHandler) restore(w http.ResponseWriter, r *http.Request) {
	if r.FormValue("konfirmasi") != "RESTORE" {
		const pesan = `Ketik RESTORE (huruf besar) untuk konfirmasi.`
		if isHTMX(r) {
			pesanError(w, r, h.render, "#pesan-restore", pesan)
		} else {
			h.tampil(w, r, http.StatusUnprocessableEntity, backupRestore{Error: pesan + " Upload ulang file backup."})
		}
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(batasWaktuBackup))
	hasil, err := h.svc.Restore(r.Context(), r.PathValue("restore_id"))
	switch {
	case errors.Is(err, service.ErrRestoreTidakAda):
		h.tampil(w, r, http.StatusUnprocessableEntity, backupRestore{Error: "Hasil periksa kedaluwarsa atau sudah dipakai. Upload ulang file backup."})
	case err != nil:
		// 422 (bukan 500) supaya pesan tetap di-swap htmx; restore satu transaction jadi data lama pasti utuh.
		slog.ErrorContext(r.Context(), "restore gagal", "err", err)
		h.tampil(w, r, http.StatusUnprocessableEntity, backupRestore{Error: "Restore gagal, data lama tidak berubah. Upload ulang file backup lalu coba lagi."})
	default:
		h.tampil(w, r, http.StatusOK, backupRestore{Hasil: &hasil})
	}
}
