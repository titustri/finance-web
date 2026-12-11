package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"

	"keuangan/internal/money"
	"keuangan/internal/repository"
)

var (
	ErrPlanBelanjaTidakAda   = errors.New("plan belanja tidak ada")
	ErrBarangBelanjaTidakAda = errors.New("barang belanja tidak ada")
)

const (
	maksHargaBarang  = 1_000_000_000_000
	maksJumlahBarang = 9_999
	maksPanjangLink  = 2_048
)

// Belanja (F23): plan belanja lepas dari bulan. Murni pencatatan; tidak menyentuh planning maupun transaksi.
type Belanja struct {
	q    *repository.Queries
	inTx TxFunc
}

func NewBelanja(q *repository.Queries, inTx TxFunc) *Belanja {
	return &Belanja{q: q, inTx: inTx}
}

// RingkasanBelanja: angka ringkasan plan. Info terisi kalau total melebihi budget tapi barang Wajib masih cukup.
type RingkasanBelanja struct {
	Budget        int64
	Total         int64
	Sisa          int64
	Over          bool
	Lebih         int64
	TotalWajib    int64
	TotalOpsional int64
	Info          string
	TotalDibeli   int64
	TotalBelum    int64
	JumlahBarang  int64
	JumlahDibeli  int64
	ProgresCSS    string
	Bar           []SegmenGrafik
}

// PlanBelanja: plan + ringkasan. Diarsip = read-only sampai dikembalikan.
type PlanBelanja struct {
	ID        int64
	Nama      string
	Diarsip   bool
	Ringkasan RingkasanBelanja
}

// BarangBelanja: Subtotal = harga × jumlah (dihitung di query).
type BarangBelanja struct {
	repository.GetBelanjaItemRow
}

// Domain: teks link toko, host tanpa "www." (mis. "tokopedia.com").
func (b BarangBelanja) Domain() string {
	u, err := url.Parse(b.Url.String)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(u.Hostname(), "www.")
}

func hitungRingkasanBelanja(r repository.GetBelanjaPlanRow) RingkasanBelanja {
	s := RingkasanBelanja{
		Budget: r.Budget, Total: r.Total, Sisa: r.Budget - r.Total,
		TotalWajib: r.TotalWajib, TotalOpsional: r.Total - r.TotalWajib,
		TotalDibeli: r.TotalDibeli, TotalBelum: r.Total - r.TotalDibeli,
		JumlahBarang: r.JumlahBarang, JumlahDibeli: r.JumlahDibeli,
		ProgresCSS: persenCSS(permilAman(r.JumlahDibeli, r.JumlahBarang)),
	}
	if s.Sisa < 0 {
		s.Over, s.Lebih = true, -s.Sisa
		if s.TotalWajib <= s.Budget {
			s.Info = fmt.Sprintf("Budget cukup untuk barang Wajib, sisa %s untuk Opsional", money.Format(s.Budget-s.TotalWajib))
		}
	}
	skala := max(s.Budget, s.Total)
	s.Bar = []SegmenGrafik{
		{Kunci: "budget", Label: "Budget", Nilai: permilAman(s.Budget, skala), Rupiah: s.Budget},
		{Kunci: "belanja", Label: "Belanja", Nilai: permilAman(s.Total, skala), Rupiah: s.Total},
	}
	return s
}

func planBelanja(r repository.GetBelanjaPlanRow) PlanBelanja {
	return PlanBelanja{ID: r.ID, Nama: r.Nama, Diarsip: r.Diarsip, Ringkasan: hitungRingkasanBelanja(r)}
}

// PlanBelanjaInput: budget sudah diparse handler (bilangan bulat Rupiah).
type PlanBelanjaInput struct {
	Nama   string
	Budget int64
}

func (in PlanBelanjaInput) normalisasi() (PlanBelanjaInput, error) {
	in.Nama = strings.TrimSpace(in.Nama)
	switch {
	case in.Nama == "":
		return in, ValidationError{"Nama plan wajib diisi."}
	case utf8.RuneCountInString(in.Nama) > 100:
		return in, ValidationError{"Nama plan maksimal 100 karakter."}
	case in.Budget < 0:
		return in, ValidationError{"Budget tidak boleh negatif."}
	}
	return in, nil
}

// planDuplikat: UNIQUE nama di DB (collation case-insensitive) yang menjaga keunikan.
func planDuplikat(err error, nama string) error {
	var me *mysql.MySQLError
	if errors.As(err, &me) && me.Number == mysqlDuplicateEntry {
		return ValidationError{fmt.Sprintf("Plan belanja %q sudah ada.", nama)}
	}
	return nil
}

type BarangBelanjaInput struct {
	Nama      string
	Harga     int64
	Jumlah    int64
	URL       string
	Prioritas repository.BelanjaItemPrioritas
	Catatan   string
}

func (in BarangBelanjaInput) normalisasi() (BarangBelanjaInput, error) {
	in.Nama = strings.TrimSpace(in.Nama)
	in.URL = strings.TrimSpace(in.URL)
	in.Catatan = strings.TrimSpace(in.Catatan)
	switch {
	case in.Nama == "":
		return in, ValidationError{"Nama barang wajib diisi."}
	case utf8.RuneCountInString(in.Nama) > 150:
		return in, ValidationError{"Nama barang maksimal 150 karakter."}
	case in.Harga <= 0:
		return in, ValidationError{"Harga harus lebih dari 0."}
	case in.Harga > maksHargaBarang:
		return in, ValidationError{"Harga maksimal Rp 1.000.000.000.000."}
	case in.Jumlah < 1 || in.Jumlah > maksJumlahBarang:
		return in, ValidationError{"Jumlah harus 1 sampai 9.999."}
	case in.Prioritas != repository.BelanjaItemPrioritasWajib && in.Prioritas != repository.BelanjaItemPrioritasOpsional:
		return in, ValidationError{"Prioritas harus Wajib atau Opsional."}
	case utf8.RuneCountInString(in.Catatan) > 255:
		return in, ValidationError{"Catatan maksimal 255 karakter."}
	}
	if in.URL != "" {
		if len(in.URL) > maksPanjangLink {
			return in, ValidationError{"Link maksimal 2.048 karakter."}
		}
		// Link hanya disimpan & ditampilkan, tidak pernah di-fetch server; scheme dibatasi supaya href aman diklik.
		u, err := url.Parse(in.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
			return in, ValidationError{"Link harus diawali http:// atau https://"}
		}
	}
	return in, nil
}

func (s *Belanja) List(ctx context.Context, arsip bool) ([]PlanBelanja, error) {
	rows, err := s.q.ListBelanjaPlan(ctx, arsip)
	if err != nil {
		return nil, fmt.Errorf("list plan belanja: %w", err)
	}
	list := make([]PlanBelanja, len(rows))
	for i, r := range rows {
		list[i] = planBelanja(repository.GetBelanjaPlanRow(r))
	}
	return list, nil
}

func (s *Belanja) Get(ctx context.Context, id int64) (PlanBelanja, error) {
	r, err := s.q.GetBelanjaPlan(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return PlanBelanja{}, ErrPlanBelanjaTidakAda
	}
	if err != nil {
		return PlanBelanja{}, fmt.Errorf("get plan belanja %d: %w", id, err)
	}
	return planBelanja(r), nil
}

func (s *Belanja) Create(ctx context.Context, in PlanBelanjaInput) (PlanBelanja, error) {
	in, err := in.normalisasi()
	if err != nil {
		return PlanBelanja{}, err
	}
	id, err := s.q.CreateBelanjaPlan(ctx, repository.CreateBelanjaPlanParams{Nama: in.Nama, Budget: in.Budget})
	if dup := planDuplikat(err, in.Nama); dup != nil {
		return PlanBelanja{}, dup
	}
	if err != nil {
		return PlanBelanja{}, fmt.Errorf("buat plan belanja: %w", err)
	}
	return s.Get(ctx, id)
}

// lockPlan: plan harus ada; kalau ubahBarang, plan arsip ditolak (read-only).
func lockPlan(ctx context.Context, q *repository.Queries, id int64, ubahBarang bool) error {
	p, err := q.LockBelanjaPlan(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrPlanBelanjaTidakAda
	}
	if err != nil {
		return fmt.Errorf("lock plan belanja %d: %w", id, err)
	}
	if ubahBarang && p.Diarsip {
		return ValidationError{"Plan diarsip, kembalikan dulu untuk mengubah."}
	}
	return nil
}

// Update: nama & budget; plan arsip juga read-only.
func (s *Belanja) Update(ctx context.Context, id int64, in PlanBelanjaInput) (PlanBelanja, error) {
	in, err := in.normalisasi()
	if err != nil {
		return PlanBelanja{}, err
	}
	err = s.inTx(ctx, func(q *repository.Queries) error {
		if err := lockPlan(ctx, q, id, true); err != nil {
			return err
		}
		err := q.UpdateBelanjaPlan(ctx, repository.UpdateBelanjaPlanParams{Nama: in.Nama, Budget: in.Budget, ID: id})
		if dup := planDuplikat(err, in.Nama); dup != nil {
			return dup
		}
		if err != nil {
			return fmt.Errorf("ubah plan belanja %d: %w", id, err)
		}
		return nil
	})
	if err != nil {
		return PlanBelanja{}, err
	}
	return s.Get(ctx, id)
}

func (s *Belanja) SetArsip(ctx context.Context, id int64, arsip bool) error {
	return s.inTx(ctx, func(q *repository.Queries) error {
		if err := lockPlan(ctx, q, id, false); err != nil {
			return err
		}
		if err := q.SetArsipBelanjaPlan(ctx, repository.SetArsipBelanjaPlanParams{Diarsip: arsip, ID: id}); err != nil {
			return fmt.Errorf("arsip plan belanja %d: %w", id, err)
		}
		return nil
	})
}

// Delete: barang ikut terhapus (FK CASCADE).
func (s *Belanja) Delete(ctx context.Context, id int64) error {
	n, err := s.q.DeleteBelanjaPlan(ctx, id)
	if err != nil {
		return fmt.Errorf("hapus plan belanja %d: %w", id, err)
	}
	if n == 0 {
		return ErrPlanBelanjaTidakAda
	}
	return nil
}

func (s *Belanja) Items(ctx context.Context, planID int64) ([]BarangBelanja, error) {
	rows, err := s.q.ListBelanjaItem(ctx, planID)
	if err != nil {
		return nil, fmt.Errorf("list barang plan %d: %w", planID, err)
	}
	list := make([]BarangBelanja, len(rows))
	for i, r := range rows {
		list[i] = BarangBelanja{repository.GetBelanjaItemRow(r)}
	}
	return list, nil
}

func (s *Belanja) GetItem(ctx context.Context, id int64) (BarangBelanja, error) {
	r, err := s.q.GetBelanjaItem(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return BarangBelanja{}, ErrBarangBelanjaTidakAda
	}
	if err != nil {
		return BarangBelanja{}, fmt.Errorf("get barang belanja %d: %w", id, err)
	}
	return BarangBelanja{r}, nil
}

// ubahBarang: semua perubahan barang lewat sini; plan dikunci (tolak kalau arsip) dan updated_at-nya disentuh.
func (s *Belanja) ubahBarang(ctx context.Context, planID int64, fn func(q *repository.Queries) error) error {
	return s.inTx(ctx, func(q *repository.Queries) error {
		if err := lockPlan(ctx, q, planID, true); err != nil {
			return err
		}
		if err := fn(q); err != nil {
			return err
		}
		if err := q.TouchBelanjaPlan(ctx, planID); err != nil {
			return fmt.Errorf("sentuh plan belanja %d: %w", planID, err)
		}
		return nil
	})
}

func (s *Belanja) CreateItem(ctx context.Context, planID int64, in BarangBelanjaInput) (BarangBelanja, error) {
	in, err := in.normalisasi()
	if err != nil {
		return BarangBelanja{}, err
	}
	var id int64
	err = s.ubahBarang(ctx, planID, func(q *repository.Queries) error {
		id, err = q.CreateBelanjaItem(ctx, repository.CreateBelanjaItemParams{
			PlanID: planID, Nama: in.Nama, Harga: in.Harga, Jumlah: int32(in.Jumlah),
			Url: nullString(in.URL), Prioritas: in.Prioritas, Catatan: nullString(in.Catatan),
		})
		if err != nil {
			return fmt.Errorf("buat barang belanja: %w", err)
		}
		return nil
	})
	if err != nil {
		return BarangBelanja{}, err
	}
	return s.GetItem(ctx, id)
}

func (s *Belanja) UpdateItem(ctx context.Context, id int64, in BarangBelanjaInput) (BarangBelanja, error) {
	in, err := in.normalisasi()
	if err != nil {
		return BarangBelanja{}, err
	}
	b, err := s.GetItem(ctx, id)
	if err != nil {
		return BarangBelanja{}, err
	}
	err = s.ubahBarang(ctx, b.PlanID, func(q *repository.Queries) error {
		err := q.UpdateBelanjaItem(ctx, repository.UpdateBelanjaItemParams{
			Nama: in.Nama, Harga: in.Harga, Jumlah: int32(in.Jumlah),
			Url: nullString(in.URL), Prioritas: in.Prioritas, Catatan: nullString(in.Catatan), ID: id,
		})
		if err != nil {
			return fmt.Errorf("ubah barang belanja %d: %w", id, err)
		}
		return nil
	})
	if err != nil {
		return BarangBelanja{}, err
	}
	return s.GetItem(ctx, id)
}

// SetDibeli: tandai / batal dibeli. Murni status, tidak membuat atau menghapus transaksi.
func (s *Belanja) SetDibeli(ctx context.Context, id int64, dibeli bool) (BarangBelanja, error) {
	b, err := s.GetItem(ctx, id)
	if err != nil {
		return BarangBelanja{}, err
	}
	err = s.ubahBarang(ctx, b.PlanID, func(q *repository.Queries) error {
		if err := q.SetDibeliBelanjaItem(ctx, repository.SetDibeliBelanjaItemParams{Dibeli: dibeli, ID: id}); err != nil {
			return fmt.Errorf("tandai dibeli barang %d: %w", id, err)
		}
		return nil
	})
	if err != nil {
		return BarangBelanja{}, err
	}
	return s.GetItem(ctx, id)
}

func (s *Belanja) DeleteItem(ctx context.Context, id int64) error {
	b, err := s.GetItem(ctx, id)
	if err != nil {
		return err
	}
	return s.ubahBarang(ctx, b.PlanID, func(q *repository.Queries) error {
		if err := q.DeleteBelanjaItem(ctx, id); err != nil {
			return fmt.Errorf("hapus barang belanja %d: %w", id, err)
		}
		return nil
	})
}
