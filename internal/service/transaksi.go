package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"keuangan/internal/repository"
)

var ErrTransaksiTidakAda = errors.New("transaksi tidak ada")

// TransaksiItem: transaksi plus nama rekening & kategori untuk ditampilkan.
type TransaksiItem = repository.GetTransaksiItemRow

// TransaksiInput untuk semua jenis. RekeningID: rekening tujuan untuk pemasukan,
// rekening sumber untuk pengeluaran, rekening asal untuk transfer.
// RekeningTujuanID & BiayaAdmin hanya untuk transfer; KategoriID hanya untuk pemasukan/pengeluaran.
type TransaksiInput struct {
	Jenis            repository.TransaksiJenis
	RekeningID       int64
	RekeningTujuanID int64
	KategoriID       int64
	Jumlah           int64
	BiayaAdmin       int64
	Tanggal          time.Time
	Catatan          string
}

func (in TransaksiInput) normalisasi() (TransaksiInput, error) {
	in.Catatan = strings.TrimSpace(in.Catatan)
	transfer := in.Jenis == repository.TransaksiJenisTransfer

	switch in.Jenis {
	case repository.TransaksiJenisPemasukan, repository.TransaksiJenisPengeluaran, repository.TransaksiJenisTransfer:
	default:
		return in, ValidationError{"Jenis transaksi tidak valid."}
	}
	switch {
	case in.RekeningID <= 0 && transfer:
		return in, ValidationError{"Rekening asal wajib dipilih."}
	case in.RekeningID <= 0:
		return in, ValidationError{"Rekening wajib dipilih."}
	case in.Jumlah <= 0:
		return in, ValidationError{"Jumlah harus lebih dari 0."}
	case in.Tanggal.IsZero():
		return in, ValidationError{"Tanggal wajib diisi."}
	case utf8.RuneCountInString(in.Catatan) > 255:
		return in, ValidationError{"Catatan maksimal 255 karakter."}
	}

	if transfer {
		switch {
		case in.RekeningTujuanID <= 0:
			return in, ValidationError{"Rekening tujuan wajib dipilih."}
		case in.RekeningTujuanID == in.RekeningID:
			return in, ValidationError{"Rekening asal dan tujuan tidak boleh sama."}
		case in.KategoriID != 0:
			return in, ValidationError{"Transfer tidak pakai kategori."}
		case in.BiayaAdmin < 0:
			return in, ValidationError{"Biaya admin tidak boleh negatif."}
		}
		return in, nil
	}
	switch {
	case in.KategoriID <= 0:
		return in, ValidationError{"Kategori wajib dipilih."}
	case in.RekeningTujuanID != 0 || in.BiayaAdmin != 0:
		return in, ValidationError{"Rekening tujuan dan biaya admin hanya untuk transfer."}
	}
	return in, nil
}

type Transaksi struct {
	q    *repository.Queries
	inTx TxFunc
}

func NewTransaksi(q *repository.Queries, inTx TxFunc) *Transaksi {
	return &Transaksi{q: q, inTx: inTx}
}

func (s *Transaksi) Get(ctx context.Context, id int64) (repository.Transaksi, error) {
	t, err := s.q.GetTransaksi(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrTransaksiTidakAda
	}
	if err != nil {
		return t, fmt.Errorf("get transaksi %d: %w", id, err)
	}
	return t, nil
}

func (s *Transaksi) GetItem(ctx context.Context, id int64) (TransaksiItem, error) {
	t, err := s.q.GetTransaksiItem(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrTransaksiTidakAda
	}
	if err != nil {
		return t, fmt.Errorf("get transaksi item %d: %w", id, err)
	}
	return t, nil
}

const ItemPerHalaman = 20

// FilterTransaksi: field kosong (0 / "" / zero time) berarti tidak difilter. Semua bisa dikombinasikan.
// RekeningID mencocokkan rekening asal maupun tujuan (transfer masuk ikut).
// KategoriID terisi otomatis tidak menampilkan transfer (transfer tidak punya kategori).
// Q (F27): kata dicari di catatan, cocok sebagian, tidak case-sensitive (collation tabel); spasi tepi diabaikan.
type FilterTransaksi struct {
	RekeningID int64
	Jenis      repository.TransaksiJenis
	KategoriID int64
	Dari       time.Time
	Sampai     time.Time
	Q          string
}

var escapeLike = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// pola LIKE untuk Q: wildcard user (% _) di-escape supaya dicari sebagai huruf biasa.
func (f FilterTransaksi) pola() sql.NullString {
	q := strings.TrimSpace(f.Q)
	if q == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: "%" + escapeLike.Replace(q) + "%", Valid: true}
}

func (f FilterTransaksi) validasi() error {
	switch f.Jenis {
	case "", repository.TransaksiJenisPemasukan, repository.TransaksiJenisPengeluaran, repository.TransaksiJenisTransfer:
	default:
		return ValidationError{"Jenis transaksi tidak valid."}
	}
	if !f.Dari.IsZero() && !f.Sampai.IsZero() && f.Dari.After(f.Sampai) {
		return ValidationError{"Tanggal awal tidak boleh setelah tanggal akhir."}
	}
	if utf8.RuneCountInString(strings.TrimSpace(f.Q)) > 100 {
		return ValidationError{"Kata cari maksimal 100 karakter."}
	}
	return nil
}

type HalamanTransaksi struct {
	Items     []TransaksiItem
	Total     int64
	Page      int
	TotalPage int
}

// Riwayat: transaksi sesuai filter, urut tanggal terbaru (tanggal sama: yang dicatat
// belakangan dulu), ItemPerHalaman per halaman. page < 1 dianggap 1.
func (s *Transaksi) Riwayat(ctx context.Context, f FilterTransaksi, page int) (HalamanTransaksi, error) {
	if err := f.validasi(); err != nil {
		return HalamanTransaksi{}, err
	}
	page = max(page, 1)

	total, err := s.q.CountTransaksi(ctx, repository.CountTransaksiParams{
		RekeningID: nullInt64(f.RekeningID),
		Jenis:      nullJenis(f.Jenis),
		KategoriID: nullInt64(f.KategoriID),
		Dari:       nullTime(f.Dari),
		Sampai:     nullTime(f.Sampai),
		Q:          f.pola(),
	})
	if err != nil {
		return HalamanTransaksi{}, fmt.Errorf("hitung transaksi: %w", err)
	}
	h := HalamanTransaksi{Total: total, Page: page, TotalPage: int((total + ItemPerHalaman - 1) / ItemPerHalaman)}
	// Halaman di luar jangkauan: kosong tanpa query (juga mencegah offset int32 overflow).
	if page > h.TotalPage {
		return h, nil
	}
	if h.Items, err = s.list(ctx, f, ItemPerHalaman, (page-1)*ItemPerHalaman); err != nil {
		return HalamanTransaksi{}, err
	}
	return h, nil
}

func (s *Transaksi) ListTerbaru(ctx context.Context, limit int32) ([]TransaksiItem, error) {
	return s.list(ctx, FilterTransaksi{}, int(limit), 0)
}

func (s *Transaksi) list(ctx context.Context, f FilterTransaksi, limit, offset int) ([]TransaksiItem, error) {
	rows, err := s.q.ListTransaksi(ctx, repository.ListTransaksiParams{
		RekeningID: nullInt64(f.RekeningID),
		Jenis:      nullJenis(f.Jenis),
		KategoriID: nullInt64(f.KategoriID),
		Dari:       nullTime(f.Dari),
		Sampai:     nullTime(f.Sampai),
		Q:          f.pola(),
		Limit:      int32(limit),
		Offset:     int32(offset),
	})
	if err != nil {
		return nil, fmt.Errorf("list transaksi: %w", err)
	}
	items := make([]TransaksiItem, len(rows))
	for i, r := range rows {
		items[i] = TransaksiItem(r)
	}
	return items, nil
}

func (s *Transaksi) Create(ctx context.Context, in TransaksiInput) (TransaksiItem, error) {
	var id int64
	err := s.inTx(ctx, func(q *repository.Queries) error {
		var err error
		id, err = buatTransaksi(ctx, q, in)
		return err
	})
	if err != nil {
		return TransaksiItem{}, err
	}
	return s.GetItem(ctx, id)
}

// buatTransaksi: isi Create, dijalankan dengan q yang terikat ke DB transaction pemanggil
// (Transaksi.Create atau centang planning F10). Error -> pemanggil me-rollback.
func buatTransaksi(ctx context.Context, q *repository.Queries, in TransaksiInput) (int64, error) {
	in, err := in.normalisasi()
	if err != nil {
		return 0, err
	}
	if err := cekKategori(ctx, q, in); err != nil {
		return 0, err
	}
	var id int64
	err = ubahSaldoTransaksi(ctx, q, idsTerdampak(in.RekeningID, in.RekeningTujuanID), func() error {
		id, err = q.CreateTransaksi(ctx, repository.CreateTransaksiParams{
			Jenis:            in.Jenis,
			RekeningID:       in.RekeningID,
			RekeningTujuanID: nullInt64(in.RekeningTujuanID),
			KategoriID:       nullInt64(in.KategoriID),
			Jumlah:           in.Jumlah,
			BiayaAdmin:       in.BiayaAdmin,
			Tanggal:          in.Tanggal,
			Catatan:          nullString(in.Catatan),
		})
		if err != nil {
			return fmt.Errorf("buat transaksi: %w", err)
		}
		return nil
	})
	return id, err
}

// SesuaikanSaldo (F26): mencatat selisih saldoSebenarnya - saldo aplikasi sebagai pemasukan (selisih > 0) atau
// pengeluaran (< 0) kategori "Penyesuaian saldo", tanggal hari ini. Selisih dihitung dari saldo rekening yang
// sudah dikunci, bukan angka dari browser, jadi saldo akhir selalu = saldoSebenarnya.
func (s *Transaksi) SesuaikanSaldo(ctx context.Context, rekeningID, saldoSebenarnya int64, catatan string) (TransaksiItem, error) {
	if saldoSebenarnya < 0 {
		return TransaksiItem{}, ValidationError{"Saldo sebenarnya tidak boleh negatif."}
	}
	var id int64
	err := s.inTx(ctx, func(q *repository.Queries) error {
		rek, err := q.LockRekening(ctx, []int64{rekeningID})
		if err != nil {
			return fmt.Errorf("lock rekening: %w", err)
		}
		if len(rek) == 0 {
			return ErrRekeningTidakAda
		}
		saldo, err := q.GetSaldoRekening(ctx, rekeningID)
		if err != nil {
			return fmt.Errorf("hitung saldo rekening %d: %w", rekeningID, err)
		}
		selisih := saldoSebenarnya - saldo
		if selisih == 0 {
			return ValidationError{"Saldo sudah sesuai."}
		}
		now := time.Now()
		in := TransaksiInput{
			Jenis: repository.TransaksiJenisPemasukan, RekeningID: rekeningID, Jumlah: selisih,
			Tanggal: time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local), Catatan: catatan,
		}
		if selisih < 0 {
			in.Jenis, in.Jumlah = repository.TransaksiJenisPengeluaran, -selisih
		}
		kat, err := q.GetKategoriByNamaForShare(ctx, repository.GetKategoriByNamaForShareParams{
			Jenis: repository.KategoriJenis(in.Jenis), Nama: "Penyesuaian saldo",
		})
		switch {
		case err == nil:
			in.KategoriID = kat.ID
		case errors.Is(err, sql.ErrNoRows):
			in.KategoriID, err = q.CreateKategori(ctx, repository.CreateKategoriParams{Nama: "Penyesuaian saldo", Jenis: repository.KategoriJenis(in.Jenis)})
			if err != nil {
				return fmt.Errorf("buat kategori penyesuaian: %w", err)
			}
		default:
			return fmt.Errorf("cari kategori penyesuaian: %w", err)
		}
		id, err = buatTransaksi(ctx, q, in)
		return err
	})
	if err != nil {
		return TransaksiItem{}, err
	}
	return s.GetItem(ctx, id)
}

// Update tidak mengubah jenis: in.Jenis diabaikan, dipakai jenis transaksi lama.
func (s *Transaksi) Update(ctx context.Context, id int64, in TransaksiInput) (TransaksiItem, error) {
	err := s.inTx(ctx, func(q *repository.Queries) error {
		lama, err := lockTransaksi(ctx, q, id)
		if err != nil {
			return err
		}
		in.Jenis = lama.Jenis
		if in, err = in.normalisasi(); err != nil {
			return err
		}
		if err := cekKategori(ctx, q, in); err != nil {
			return err
		}
		// Rekening lama ikut dikunci & dicek: memindah pemasukan atau tujuan transfer
		// bisa bikin rekening lama minus.
		ids := idsTerdampak(lama.RekeningID, lama.RekeningTujuanID.Int64, in.RekeningID, in.RekeningTujuanID)
		return ubahSaldoTransaksi(ctx, q, ids, func() error {
			err := q.UpdateTransaksi(ctx, repository.UpdateTransaksiParams{
				ID:               id,
				RekeningID:       in.RekeningID,
				RekeningTujuanID: nullInt64(in.RekeningTujuanID),
				KategoriID:       nullInt64(in.KategoriID),
				Jumlah:           in.Jumlah,
				BiayaAdmin:       in.BiayaAdmin,
				Tanggal:          in.Tanggal,
				Catatan:          nullString(in.Catatan),
			})
			if err != nil {
				return fmt.Errorf("update transaksi %d: %w", id, err)
			}
			return nil
		})
	})
	if err != nil {
		return TransaksiItem{}, err
	}
	return s.GetItem(ctx, id)
}

func (s *Transaksi) Delete(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(q *repository.Queries) error {
		return hapusTransaksi(ctx, q, id)
	})
}

// hapusTransaksi: isi Delete, dijalankan dengan q yang terikat ke DB transaction pemanggil
// (Transaksi.Delete atau uncheck planning F10).
func hapusTransaksi(ctx context.Context, q *repository.Queries, id int64) error {
	t, err := lockTransaksi(ctx, q, id)
	if err != nil {
		return err
	}
	return ubahSaldoTransaksi(ctx, q, idsTerdampak(t.RekeningID, t.RekeningTujuanID.Int64), func() error {
		if err := q.DeleteTransaksi(ctx, id); err != nil {
			return fmt.Errorf("hapus transaksi %d: %w", id, err)
		}
		return nil
	})
}

func lockTransaksi(ctx context.Context, q *repository.Queries, id int64) (repository.Transaksi, error) {
	t, err := q.LockTransaksi(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrTransaksiTidakAda
	}
	if err != nil {
		return t, fmt.Errorf("lock transaksi %d: %w", id, err)
	}
	return t, nil
}

func cekKategori(ctx context.Context, q *repository.Queries, in TransaksiInput) error {
	if in.Jenis == repository.TransaksiJenisTransfer {
		return nil
	}
	k, err := q.GetKategoriForShare(ctx, in.KategoriID)
	if errors.Is(err, sql.ErrNoRows) {
		return ValidationError{"Kategori tidak ditemukan."}
	}
	if err != nil {
		return fmt.Errorf("get kategori %d: %w", in.KategoriID, err)
	}
	if string(k.Jenis) != string(in.Jenis) {
		return ValidationError{fmt.Sprintf("Kategori %q bukan kategori %s.", k.Nama, in.Jenis)}
	}
	return nil
}

// ubahSaldoTransaksi: rekening yang dipilih user tidak ada adalah error validasi, bukan 404.
func ubahSaldoTransaksi(ctx context.Context, q *repository.Queries, ids []int64, tulis func() error) error {
	err := ubahSaldo(ctx, q, ids, tulis)
	if errors.Is(err, ErrRekeningTidakAda) {
		return ValidationError{"Rekening tidak ditemukan."}
	}
	return err
}

// idsTerdampak membuang id 0 (rekening tujuan kosong untuk non-transfer).
// Urutan & duplikat diurus ubahSaldo.
func idsTerdampak(ids ...int64) []int64 {
	var out []int64
	for _, id := range ids {
		if id != 0 {
			out = append(out, id)
		}
	}
	return out
}

func nullInt64(v int64) sql.NullInt64 {
	return sql.NullInt64{Int64: v, Valid: v != 0}
}

func nullJenis(j repository.TransaksiJenis) repository.NullTransaksiJenis {
	return repository.NullTransaksiJenis{TransaksiJenis: j, Valid: j != ""}
}

func nullTime(t time.Time) sql.NullTime {
	return sql.NullTime{Time: t, Valid: !t.IsZero()}
}

// FilterHapusMassal (F18): Bulan zero = semua waktu; RekeningID 0 = semua rekening
// (rekening lain mencocokkan asal maupun tujuan transfer, sama dengan filter riwayat).
type FilterHapusMassal struct {
	Bulan      time.Time
	RekeningID int64
}

func (f FilterHapusMassal) params() repository.CountTransaksiMassalParams {
	p := repository.CountTransaksiMassalParams{RekeningID: nullInt64(f.RekeningID)}
	if !f.Bulan.IsZero() {
		dari := AwalBulan(f.Bulan)
		p.Dari, p.Sampai = nullTime(dari), nullTime(dari.AddDate(0, 1, 0))
	}
	return p
}

// ListBulan: awal bulan yang punya transaksi, terbaru dulu (pilihan di modal hapus massal).
func (s *Transaksi) ListBulan(ctx context.Context) ([]time.Time, error) {
	rows, err := s.q.ListBulanTransaksi(ctx)
	if err != nil {
		return nil, fmt.Errorf("list bulan transaksi: %w", err)
	}
	hasil := make([]time.Time, len(rows))
	for i, b := range rows {
		hasil[i] = time.Date(int(b/100), time.Month(b%100), 1, 0, 0, 0, 0, time.Local)
	}
	return hasil, nil
}

func (s *Transaksi) HitungHapusMassal(ctx context.Context, f FilterHapusMassal) (int64, error) {
	n, err := s.q.CountTransaksiMassal(ctx, f.params())
	if err != nil {
		return 0, fmt.Errorf("hitung hapus massal: %w", err)
	}
	return n, nil
}

// HapusMassal menghapus semua transaksi sesuai filter dalam satu DB transaction lewat alur saldo.
// Semua rekening dikunci (bukan cuma yang terdampak): daftar rekening terdampak baru pasti setelah lock,
// dan transfer ikut mengubah saldo rekening pasangannya. Saldo < 0 -> ErrSaldoTidakCukup, tidak ada yang terhapus.
// Item planning yang transaksinya terhapus kembali belum tercentang lewat FK ON DELETE SET NULL.
func (s *Transaksi) HapusMassal(ctx context.Context, f FilterHapusMassal) (int64, error) {
	var n int64
	err := s.inTx(ctx, func(q *repository.Queries) error {
		rekening, err := q.ListRekening(ctx)
		if err != nil {
			return fmt.Errorf("list rekening: %w", err)
		}
		if len(rekening) == 0 {
			return nil
		}
		ids := make([]int64, len(rekening))
		for i, r := range rekening {
			ids[i] = r.ID
		}
		return ubahSaldo(ctx, q, ids, func() error {
			n, err = q.DeleteTransaksiMassal(ctx, repository.DeleteTransaksiMassalParams(f.params()))
			if err != nil {
				return fmt.Errorf("hapus massal: %w", err)
			}
			return nil
		})
	})
	if err != nil {
		return 0, err
	}
	return n, nil
}
