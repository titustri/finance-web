package handler

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"

	"keuangan/internal/importer"
	"keuangan/internal/service"
	"keuangan/web"
)

type ImportService interface {
	Preview(ctx context.Context, baris []importer.BarisImport) (service.PreviewImport, error)
	Commit(ctx context.Context, id string) (service.HasilImport, error)
}

type importHandler struct {
	svc      ImportService
	rekening RekeningService
	render   *web.Renderer
}

// importPage: Langkah 1 upload, 2 preview, 3 selesai (design.md Import).
type importPage struct {
	Langkah int
	Error   string
	Preview service.PreviewImport
	Hasil   service.HasilImport
}

func (h *importHandler) tampil(w http.ResponseWriter, r *http.Request, status int, data importPage) {
	var err error
	if isHTMX(r) {
		err = h.render.Partial(w, status, "import_isi.html", data)
	} else {
		err = h.render.Page(w, status, "transaksi_import.html", data)
	}
	if err != nil {
		serverError(w, r, err)
	}
}

func (h *importHandler) page(w http.ResponseWriter, r *http.Request) {
	h.tampil(w, r, http.StatusOK, importPage{Langkah: 1})
}

// template: dropdown Rekening berisi rekening yang ada saat diunduh.
func (h *importHandler) template(w http.ResponseWriter, r *http.Request) {
	list, err := h.rekening.List(r.Context())
	if err != nil {
		serverError(w, r, err)
		return
	}
	label := make([]string, len(list))
	for i, rek := range list {
		label[i] = service.LabelRekening(rek)
	}
	var buf bytes.Buffer
	if err := importer.Template(&buf, label); err != nil {
		serverError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="template-import-transaksi.xlsx"`)
	_, _ = w.Write(buf.Bytes())
}

func (h *importHandler) upload(w http.ResponseWriter, r *http.Request) {
	data, pesan := bacaUpload(r, uploadImport)
	if pesan != "" {
		h.tampil(w, r, http.StatusUnprocessableEntity, importPage{Langkah: 1, Error: pesan})
		return
	}
	baris, err := importer.Parse(data)
	var ef importer.ErrFile
	if errors.As(err, &ef) {
		h.tampil(w, r, http.StatusUnprocessableEntity, importPage{Langkah: 1, Error: ef.Pesan})
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	p, err := h.svc.Preview(r.Context(), baris)
	if err != nil {
		serverError(w, r, err)
		return
	}
	h.tampil(w, r, http.StatusOK, importPage{Langkah: 2, Preview: p})
}

// aturanUpload: akhiran nama file yang wajib, batas ukuran, dan pesan tolak per kasus.
type aturanUpload struct {
	ekstensi                            string
	maks                                int
	kosong, salahEkstensi, terlaluBesar string
}

var uploadImport = aturanUpload{".xlsx", importer.MaksUkuran, "Pilih file .xlsx dulu.",
	"File harus .xlsx (Excel). Pakai template dari tombol Download template.", "File maksimal 5 MB."}

// bacaUpload membaca part "file" ke memori (tidak ditulis ke disk, beda dengan ParseMultipartForm).
// Pesan tidak kosong = upload ditolak.
func bacaUpload(r *http.Request, a aturanUpload) ([]byte, string) {
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, a.kosong
	}
	var mbe *http.MaxBytesError
	for {
		part, err := mr.NextPart()
		if errors.As(err, &mbe) {
			return nil, a.terlaluBesar
		}
		if errors.Is(err, io.EOF) {
			return nil, a.kosong
		}
		if err != nil {
			return nil, "Upload gagal, coba lagi."
		}
		if part.FormName() != "file" {
			continue
		}
		if part.FileName() == "" {
			return nil, a.kosong
		}
		if !strings.HasSuffix(strings.ToLower(part.FileName()), a.ekstensi) {
			return nil, a.salahEkstensi
		}
		data, err := io.ReadAll(io.LimitReader(part, int64(a.maks)+1))
		switch {
		case errors.As(err, &mbe), len(data) > a.maks:
			return nil, a.terlaluBesar
		case err != nil:
			return nil, "Upload gagal, coba lagi."
		}
		return data, ""
	}
}

func (h *importHandler) commit(w http.ResponseWriter, r *http.Request) {
	hasil, err := h.svc.Commit(r.Context(), r.PathValue("import_id"))
	if err == nil {
		h.tampil(w, r, http.StatusOK, importPage{Langkah: 3, Hasil: hasil})
		return
	}
	if errors.Is(err, service.ErrPreviewTidakAda) {
		h.tampil(w, r, http.StatusUnprocessableEntity, importPage{Langkah: 1,
			Error: "Preview sudah kedaluwarsa (lebih dari 30 menit) atau sudah dipakai. Upload ulang file-nya."})
		return
	}
	msg, ok := pesanBisnis(err)
	if !ok {
		serverError(w, r, err)
		return
	}
	h.tampil(w, r, http.StatusUnprocessableEntity, importPage{Langkah: 1,
		Error: "Import dibatalkan, tidak ada transaksi yang disimpan: " + strings.TrimSuffix(msg, ".") + ". Data berubah sejak preview; upload ulang file untuk cek ulang."})
}
