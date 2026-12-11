package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"keuangan/internal/importer"
	"keuangan/internal/money"
	"keuangan/internal/repository"
)

const ttlPreviewImport = 30 * time.Minute

// ErrPreviewTidakAda: import_id tidak dikenal, sudah dipakai, atau lewat 30 menit (hilang juga saat restart).
var ErrPreviewTidakAda = errors.New("preview import tidak ada atau kedaluwarsa")

// Import (F15): preview disimpan di memori (single instance), commit all-or-nothing.
type Import struct {
	q    *repository.Queries
	inTx TxFunc
	now  func() time.Time

	mu      sync.Mutex
	preview map[string]previewTersimpan
}

func NewImport(q *repository.Queries, inTx TxFunc) *Import {
	return &Import{q: q, inTx: inTx, now: time.Now, preview: map[string]previewTersimpan{}}
}

// BarisPreview: baris file + hasil pencocokan. Error = baris tidak bisa diimport; Peringatan tidak memblokir.
type BarisPreview struct {
	importer.BarisImport
	RekeningID   int64
	KategoriID   int64 // 0 kalau KategoriBaru
	KategoriBaru bool
	Peringatan   string
}

// SaldoPreview: rekening yang terdampak import, saldo sekarang -> setelah import.
type SaldoPreview struct {
	Rekening string
	Sekarang int64
	Setelah  int64
}

type PreviewImport struct {
	ID               string // kosong kalau ada error (tidak bisa diimport)
	Baris            []BarisPreview
	Saldo            []SaldoPreview
	KategoriBaru     []string // "Nama (jenis)"
	JumlahError      int
	JumlahPeringatan int
}

type HasilImport struct {
	Transaksi    int
	KategoriBaru int
}

type previewTersimpan struct {
	baris  []BarisPreview
	dibuat time.Time
}

type kunciKategori struct {
	jenis repository.TransaksiJenis
	nama  string // lowercase
}

// Preview memvalidasi baris hasil parse terhadap data sekarang (rekening, kategori, saldo, duplikat).
// Kalau 0 error, preview disimpan dan ID-nya dipakai Commit.
func (s *Import) Preview(ctx context.Context, baris []importer.BarisImport) (PreviewImport, error) {
	saldo, err := s.q.ListSaldoRekening(ctx)
	if err != nil {
		return PreviewImport{}, fmt.Errorf("list saldo rekening: %w", err)
	}
	// Label tidak unik (mis. dua rekening "BCA" tanpa nama) -> id -1, baris yang memakainya error.
	rekeningID := map[string]int64{}
	for _, r := range saldo {
		label := strings.ToLower(LabelRekening(repository.Rekening{NamaBank: r.NamaBank, NamaRekening: r.NamaRekening}))
		if _, ada := rekeningID[label]; ada {
			rekeningID[label] = -1
			continue
		}
		rekeningID[label] = r.ID
	}
	kategori := map[kunciKategori]int64{}
	for _, jenis := range []repository.KategoriJenis{repository.KategoriJenisPemasukan, repository.KategoriJenisPengeluaran} {
		list, err := s.q.ListKategoriByJenis(ctx, jenis)
		if err != nil {
			return PreviewImport{}, fmt.Errorf("list kategori %s: %w", jenis, err)
		}
		for _, k := range list {
			kategori[kunciKategori{repository.TransaksiJenis(jenis), strings.ToLower(k.Nama)}] = k.ID
		}
	}

	p := PreviewImport{Baris: make([]BarisPreview, len(baris))}
	baru := map[kunciKategori]bool{}
	for i, b := range baris {
		bp := BarisPreview{BarisImport: b}
		if b.Error == "" {
			switch id := rekeningID[strings.ToLower(b.Rekening)]; id {
			case 0:
				bp.Error = fmt.Sprintf("Rekening %q tidak ditemukan. Rekening tidak dibuat otomatis; tambah dulu di menu Rekening.", b.Rekening)
			case -1:
				bp.Error = fmt.Sprintf("Ada lebih dari satu rekening berlabel %q. Bedakan nama rekeningnya dulu di menu Rekening.", b.Rekening)
			default:
				bp.RekeningID = id
			}
			k := kunciKategori{repository.TransaksiJenis(b.Jenis), strings.ToLower(b.Kategori)}
			if bp.KategoriID = kategori[k]; bp.KategoriID == 0 {
				bp.KategoriBaru = true
				if !baru[k] {
					baru[k] = true
					p.KategoriBaru = append(p.KategoriBaru, fmt.Sprintf("%s (%s)", b.Kategori, b.Jenis))
				}
			}
		}
		p.Baris[i] = bp
	}

	s.cekSaldo(&p, saldo)
	if err := s.cekDuplikat(ctx, &p); err != nil {
		return PreviewImport{}, err
	}
	for _, b := range p.Baris {
		if b.Error != "" {
			p.JumlahError++
		}
		if b.Peringatan != "" {
			p.JumlahPeringatan++
		}
	}
	if p.JumlahError == 0 {
		raw := make([]byte, 16)
		if _, err := rand.Read(raw); err != nil {
			return PreviewImport{}, fmt.Errorf("generate import_id: %w", err)
		}
		p.ID = hex.EncodeToString(raw)
		s.mu.Lock()
		s.preview[p.ID] = previewTersimpan{baris: p.Baris, dibuat: s.now()}
		s.mu.Unlock()
	}
	return p, nil
}

// cekSaldo: saldo sekarang + delta baris valid; rekening yang saldo akhirnya < 0 -> semua baris pengeluaran
// rekening itu error (aturan saldo).
func (s *Import) cekSaldo(p *PreviewImport, saldo []repository.ListSaldoRekeningRow) {
	delta := map[int64]int64{}
	for _, b := range p.Baris {
		switch {
		case b.Error != "":
		case b.Jenis == "pemasukan":
			delta[b.RekeningID] += b.Jumlah
		default:
			delta[b.RekeningID] -= b.Jumlah
		}
	}
	minus := map[int64]SaldoPreview{}
	for _, r := range saldo {
		d, ada := delta[r.ID]
		if !ada {
			continue
		}
		sp := SaldoPreview{Rekening: LabelRekening(repository.Rekening{NamaBank: r.NamaBank, NamaRekening: r.NamaRekening}), Sekarang: r.Saldo, Setelah: r.Saldo + d}
		p.Saldo = append(p.Saldo, sp)
		if sp.Setelah < 0 {
			minus[r.ID] = sp
		}
	}
	for i, b := range p.Baris {
		if sp, ok := minus[b.RekeningID]; ok && b.Error == "" && b.Jenis == "pengeluaran" {
			p.Baris[i].Error = fmt.Sprintf("Saldo %s tidak cukup: setelah import jadi %s (saldo sekarang %s).",
				sp.Rekening, money.Format(sp.Setelah), money.Format(sp.Sekarang))
		}
	}
}

// cekDuplikat: satu query untuk rentang tanggal file, dicocokkan di Go. Kategori baru tidak mungkin duplikat.
func (s *Import) cekDuplikat(ctx context.Context, p *PreviewImport) error {
	var dari, sampai time.Time
	for _, b := range p.Baris {
		if b.Error != "" || b.KategoriBaru {
			continue
		}
		if dari.IsZero() || b.Tanggal.Before(dari) {
			dari = b.Tanggal
		}
		if b.Tanggal.After(sampai) {
			sampai = b.Tanggal
		}
	}
	if dari.IsZero() {
		return nil
	}
	ada, err := s.q.ListTransaksiUntukDuplikat(ctx, repository.ListTransaksiUntukDuplikatParams{Dari: dari, Sampai: sampai})
	if err != nil {
		return fmt.Errorf("cek duplikat: %w", err)
	}
	kunci := func(tanggal time.Time, jenis string, rekening, kategori, jumlah int64, catatan string) string {
		return fmt.Sprint(tanggal.Format(time.DateOnly), "|", jenis, "|", rekening, "|", kategori, "|", jumlah, "|", catatan)
	}
	sudahAda := make(map[string]bool, len(ada))
	for _, t := range ada {
		sudahAda[kunci(t.Tanggal, string(t.Jenis), t.RekeningID, t.KategoriID.Int64, t.Jumlah, t.Catatan.String)] = true
	}
	for i, b := range p.Baris {
		if b.Error == "" && !b.KategoriBaru && sudahAda[kunci(b.Tanggal, b.Jenis, b.RekeningID, b.KategoriID, b.Jumlah, b.Catatan)] {
			p.Baris[i].Peringatan = "Sama persis dengan transaksi yang sudah ada (tanggal, jenis, rekening, kategori, jumlah, catatan)."
		}
	}
	return nil
}

// Commit menyimpan semua baris preview dalam satu DB transaction lewat alur saldo (lock rekening FOR UPDATE,
// cek saldo akhir >= 0). Gagal apa pun -> rollback, tidak ada yang tersimpan. Preview langsung dihapus
// supaya klik ganda tidak mengimport dua kali; kalau gagal, user upload ulang.
func (s *Import) Commit(ctx context.Context, id string) (HasilImport, error) {
	s.mu.Lock()
	p, ada := s.preview[id]
	delete(s.preview, id)
	s.mu.Unlock()
	if !ada || s.now().Sub(p.dibuat) >= ttlPreviewImport {
		return HasilImport{}, ErrPreviewTidakAda
	}

	hasil := HasilImport{Transaksi: len(p.baris)}
	var rekening []int64
	for _, b := range p.baris {
		rekening = append(rekening, b.RekeningID)
	}
	err := s.inTx(ctx, func(q *repository.Queries) error {
		return ubahSaldoTransaksi(ctx, q, rekening, func() error {
			kategoriBaru := map[kunciKategori]int64{}
			kategoriDicek := map[int64]bool{}
			for _, b := range p.baris {
				in := TransaksiInput{Jenis: repository.TransaksiJenis(b.Jenis), RekeningID: b.RekeningID, KategoriID: b.KategoriID,
					Jumlah: b.Jumlah, Tanggal: b.Tanggal, Catatan: b.Catatan}
				if b.KategoriBaru {
					k := kunciKategori{in.Jenis, strings.ToLower(b.Kategori)}
					if in.KategoriID = kategoriBaru[k]; in.KategoriID == 0 {
						id, err := buatKategoriImport(ctx, q, b.Kategori, repository.KategoriJenis(b.Jenis))
						if err != nil {
							return err
						}
						kategoriBaru[k], in.KategoriID = id, id
					}
				} else if !kategoriDicek[in.KategoriID] {
					// Kategori bisa dihapus/diubah jenisnya sejak preview.
					if err := cekKategori(ctx, q, in); err != nil {
						return err
					}
					kategoriDicek[in.KategoriID] = true
				}
				in, err := in.normalisasi()
				if err != nil {
					return fmt.Errorf("baris %d: %w", b.Baris, err)
				}
				if _, err := q.CreateTransaksi(ctx, repository.CreateTransaksiParams{
					Jenis: in.Jenis, RekeningID: in.RekeningID, KategoriID: nullInt64(in.KategoriID),
					Jumlah: in.Jumlah, Tanggal: in.Tanggal, Catatan: nullString(in.Catatan),
				}); err != nil {
					return fmt.Errorf("import baris %d: %w", b.Baris, err)
				}
			}
			hasil.KategoriBaru = len(kategoriBaru)
			return nil
		})
	})
	if err != nil {
		return HasilImport{}, err
	}
	return hasil, nil
}

func buatKategoriImport(ctx context.Context, q *repository.Queries, nama string, jenis repository.KategoriJenis) (int64, error) {
	nama, err := normalisasiNamaKategori(nama)
	if err != nil {
		return 0, err
	}
	id, err := q.CreateKategori(ctx, repository.CreateKategoriParams{Nama: nama, Jenis: jenis})
	// Kategori dengan nama sama dibuat orang lain sejak preview.
	if dup := duplikatError(err, jenis, nama); dup != nil {
		return 0, dup
	}
	if err != nil {
		return 0, fmt.Errorf("buat kategori %q: %w", nama, err)
	}
	return id, nil
}

// CleanupPreview membuang preview yang lewat 30 menit; dipanggil background job.
func (s *Import) CleanupPreview() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for id, p := range s.preview {
		if s.now().Sub(p.dibuat) >= ttlPreviewImport {
			delete(s.preview, id)
			n++
		}
	}
	return n
}
