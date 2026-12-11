package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"

	"keuangan/internal/repository"
)

var (
	ErrTemplateTidakAda          = errors.New("template planning tidak ada")
	ErrTemplateItemTidakAda      = errors.New("item template tidak ada")
	ErrTemplatePemasukanTidakAda = errors.New("baris pemasukan template tidak ada")
)

// Template: template planning (F12, F17) tanpa kolom teknis.
type Template = repository.GetPlanningTemplateRow

// TemplateItem: item template plus nama kategori / rekening tujuan untuk ditampilkan.
type TemplateItem = repository.GetPlanningTemplateItemViewRow

// TemplateRingkas: baris daftar template (dengan jumlah item).
type TemplateRingkas = repository.ListPlanningTemplateRow

// TemplatePemasukan: baris pemasukan template (F19).
type TemplatePemasukan = repository.GetTemplatePemasukanRow

// TemplateInput: tipe hanya bisa diganti selama template belum punya item.
type TemplateInput struct {
	Nama string
	Tipe repository.PlanningTemplateTipe
}

func (in TemplateInput) normalisasi() (TemplateInput, error) {
	in.Nama = strings.TrimSpace(in.Nama)
	switch {
	case in.Nama == "":
		return in, ValidationError{"Nama template wajib diisi."}
	case utf8.RuneCountInString(in.Nama) > 100:
		return in, ValidationError{"Nama template maksimal 100 karakter."}
	case in.Tipe != repository.PlanningTemplateTipeBulanan && in.Tipe != repository.PlanningTemplateTipeEvent:
		return in, ValidationError{"Tipe template harus Bulanan atau Event."}
	}
	return in, nil
}

// PlanningTemplate (F12, F17, F19): template bulanan/event berisi baris pemasukan + item. Item memakai
// validasi yang sama dengan item planning (PlanningItemInput) sesuai tipe template.
type PlanningTemplate struct {
	q    *repository.Queries
	inTx TxFunc
}

func NewPlanningTemplate(q *repository.Queries, inTx TxFunc) *PlanningTemplate {
	return &PlanningTemplate{q: q, inTx: inTx}
}

func templateDuplikat(err error, nama string) error {
	var me *mysql.MySQLError
	if errors.As(err, &me) && me.Number == mysqlDuplicateEntry {
		return ValidationError{fmt.Sprintf("Template %q sudah ada.", nama)}
	}
	return nil
}

func (s *PlanningTemplate) List(ctx context.Context) ([]TemplateRingkas, error) {
	list, err := s.q.ListPlanningTemplate(ctx)
	if err != nil {
		return nil, fmt.Errorf("list template planning: %w", err)
	}
	return list, nil
}

func (s *PlanningTemplate) Get(ctx context.Context, id int64) (Template, error) {
	t, err := s.q.GetPlanningTemplate(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrTemplateTidakAda
	}
	if err != nil {
		return t, fmt.Errorf("get template planning %d: %w", id, err)
	}
	return t, nil
}

func (s *PlanningTemplate) Create(ctx context.Context, in TemplateInput) (Template, error) {
	in, err := in.normalisasi()
	if err != nil {
		return Template{}, err
	}
	id, err := s.q.CreatePlanningTemplate(ctx, repository.CreatePlanningTemplateParams{Nama: in.Nama, Tipe: in.Tipe})
	if dup := templateDuplikat(err, in.Nama); dup != nil {
		return Template{}, dup
	}
	if err != nil {
		return Template{}, fmt.Errorf("buat template planning: %w", err)
	}
	return s.Get(ctx, id)
}

// Update: rename atau ganti tipe (hanya kalau belum punya item).
// Planning yang sudah memakai template ini tidak ikut berubah.
func (s *PlanningTemplate) Update(ctx context.Context, id int64, in TemplateInput) (Template, error) {
	in, err := in.normalisasi()
	if err != nil {
		return Template{}, err
	}
	err = s.inTx(ctx, func(q *repository.Queries) error {
		t, err := lockTemplate(ctx, q, id)
		if err != nil {
			return err
		}
		if in.Tipe != t.Tipe {
			n, err := q.CountPlanningTemplateItem(ctx, id)
			if err != nil {
				return fmt.Errorf("hitung item template %d: %w", id, err)
			}
			switch {
			case n > 0:
				return ValidationError{"Tipe template tidak bisa diganti karena sudah punya item."}
			case t.IsDefault:
				return ValidationError{"Template default harus bertipe bulanan."}
			}
		}
		err = q.UpdatePlanningTemplate(ctx, repository.UpdatePlanningTemplateParams{ID: id, Nama: in.Nama, Tipe: in.Tipe})
		if dup := templateDuplikat(err, in.Nama); dup != nil {
			return dup
		}
		if err != nil {
			return fmt.Errorf("update template planning %d: %w", id, err)
		}
		return nil
	})
	if err != nil {
		return Template{}, err
	}
	return s.Get(ctx, id)
}

// SetDefault menandai template bulanan sebagai default; default sebelumnya otomatis lepas.
func (s *PlanningTemplate) SetDefault(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(q *repository.Queries) error {
		t, err := lockTemplate(ctx, q, id)
		if err != nil {
			return err
		}
		if t.Tipe != repository.PlanningTemplateTipeBulanan {
			return ValidationError{"Hanya template bulanan yang bisa jadi default."}
		}
		if err := q.LepasTemplateDefault(ctx); err != nil {
			return fmt.Errorf("lepas template default: %w", err)
		}
		if err := q.SetTemplateDefault(ctx, id); err != nil {
			return fmt.Errorf("set template default %d: %w", id, err)
		}
		return nil
	})
}

// Duplikat membuat "<nama> (salinan)" dengan tipe, baris pemasukan, dan semua item yang sama (bukan default).
func (s *PlanningTemplate) Duplikat(ctx context.Context, id int64) (Template, error) {
	var baru int64
	err := s.inTx(ctx, func(q *repository.Queries) error {
		t, err := q.GetPlanningTemplateForShare(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrTemplateTidakAda
		}
		if err != nil {
			return fmt.Errorf("get template planning %d: %w", id, err)
		}
		in, err := TemplateInput{Nama: t.Nama + " (salinan)", Tipe: t.Tipe}.normalisasi()
		if err != nil {
			return err
		}
		baru, err = q.CreatePlanningTemplate(ctx, repository.CreatePlanningTemplateParams{Nama: in.Nama, Tipe: in.Tipe})
		if dup := templateDuplikat(err, in.Nama); dup != nil {
			return dup
		}
		if err != nil {
			return fmt.Errorf("buat template salinan: %w", err)
		}
		if err := q.SalinItemTemplate(ctx, repository.SalinItemTemplateParams{TemplateBaru: baru, TemplateLama: id}); err != nil {
			return fmt.Errorf("salin item template %d: %w", id, err)
		}
		if err := q.SalinPemasukanTemplate(ctx, repository.SalinPemasukanTemplateParams{TemplateBaru: baru, TemplateLama: id}); err != nil {
			return fmt.Errorf("salin pemasukan template %d: %w", id, err)
		}
		return nil
	})
	if err != nil {
		return Template{}, err
	}
	return s.Get(ctx, baru)
}

// Delete menghapus template beserta itemnya (FK CASCADE); planning yang memakainya tidak terpengaruh
// (jejak template_id di section/item jadi NULL).
func (s *PlanningTemplate) Delete(ctx context.Context, id int64) error {
	if _, err := s.Get(ctx, id); err != nil {
		return err
	}
	if err := s.q.DeletePlanningTemplate(ctx, id); err != nil {
		return fmt.Errorf("hapus template planning %d: %w", id, err)
	}
	return nil
}

func lockTemplate(ctx context.Context, q *repository.Queries, id int64) (repository.LockPlanningTemplateRow, error) {
	t, err := q.LockPlanningTemplate(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrTemplateTidakAda
	}
	if err != nil {
		return t, fmt.Errorf("lock template planning %d: %w", id, err)
	}
	return t, nil
}

func (s *PlanningTemplate) Items(ctx context.Context, templateID int64) ([]TemplateItem, error) {
	rows, err := s.q.ListPlanningTemplateItem(ctx, templateID)
	if err != nil {
		return nil, fmt.Errorf("list item template %d: %w", templateID, err)
	}
	items := make([]TemplateItem, len(rows))
	for i, r := range rows {
		items[i] = TemplateItem(r)
	}
	return items, nil
}

func (s *PlanningTemplate) GetItem(ctx context.Context, id int64) (TemplateItem, error) {
	it, err := s.q.GetPlanningTemplateItemView(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return it, ErrTemplateItemTidakAda
	}
	if err != nil {
		return it, fmt.Errorf("get item template %d: %w", id, err)
	}
	return it, nil
}

// normalisasiItemTemplate: aturan item mengikuti tipe template (FOR SHARE supaya tipe tidak diganti di tengah jalan).
func normalisasiItemTemplate(ctx context.Context, q *repository.Queries, templateID int64, in PlanningItemInput) (PlanningItemInput, error) {
	t, err := q.GetPlanningTemplateForShare(ctx, templateID)
	if errors.Is(err, sql.ErrNoRows) {
		return in, ErrTemplateTidakAda
	}
	if err != nil {
		return in, fmt.Errorf("get template planning %d: %w", templateID, err)
	}
	if in, err = in.normalisasi(t.Tipe == repository.PlanningTemplateTipeEvent); err != nil {
		return in, err
	}
	return in, cekReferensiItem(ctx, q, in)
}

func (s *PlanningTemplate) CreateItem(ctx context.Context, templateID int64, in PlanningItemInput) (TemplateItem, error) {
	var id int64
	err := s.inTx(ctx, func(q *repository.Queries) error {
		in, err := normalisasiItemTemplate(ctx, q, templateID, in)
		if err != nil {
			return err
		}
		id, err = q.CreatePlanningTemplateItem(ctx, repository.CreatePlanningTemplateItemParams{
			TemplateID:       templateID,
			Nama:             in.Nama,
			Grup:             repository.NullPlanningTemplateItemGrup{PlanningTemplateItemGrup: repository.PlanningTemplateItemGrup(in.Grup), Valid: in.Grup != ""},
			Jenis:            repository.PlanningTemplateItemJenis(in.Jenis),
			KategoriID:       nullInt64(in.KategoriID),
			RekeningTujuanID: nullInt64(in.RekeningTujuanID),
			Nominal:          in.Nominal,
			Catatan:          nullString(in.Catatan),
		})
		if err != nil {
			return fmt.Errorf("buat item template: %w", err)
		}
		return nil
	})
	if err != nil {
		return TemplateItem{}, err
	}
	return s.GetItem(ctx, id)
}

func (s *PlanningTemplate) UpdateItem(ctx context.Context, id int64, in PlanningItemInput) (TemplateItem, error) {
	lama, err := s.GetItem(ctx, id)
	if err != nil {
		return TemplateItem{}, err
	}
	err = s.inTx(ctx, func(q *repository.Queries) error {
		in, err := normalisasiItemTemplate(ctx, q, lama.TemplateID, in)
		if err != nil {
			return err
		}
		err = q.UpdatePlanningTemplateItem(ctx, repository.UpdatePlanningTemplateItemParams{
			ID:               id,
			Nama:             in.Nama,
			Grup:             repository.NullPlanningTemplateItemGrup{PlanningTemplateItemGrup: repository.PlanningTemplateItemGrup(in.Grup), Valid: in.Grup != ""},
			Jenis:            repository.PlanningTemplateItemJenis(in.Jenis),
			KategoriID:       nullInt64(in.KategoriID),
			RekeningTujuanID: nullInt64(in.RekeningTujuanID),
			Nominal:          in.Nominal,
			Catatan:          nullString(in.Catatan),
		})
		if err != nil {
			return fmt.Errorf("update item template %d: %w", id, err)
		}
		return nil
	})
	if err != nil {
		return TemplateItem{}, err
	}
	return s.GetItem(ctx, id)
}

func (s *PlanningTemplate) DeleteItem(ctx context.Context, id int64) error {
	if _, err := s.GetItem(ctx, id); err != nil {
		return err
	}
	if err := s.q.DeletePlanningTemplateItem(ctx, id); err != nil {
		return fmt.Errorf("hapus item template %d: %w", id, err)
	}
	return nil
}

func (s *PlanningTemplate) Pemasukan(ctx context.Context, templateID int64) ([]TemplatePemasukan, error) {
	rows, err := s.q.ListTemplatePemasukan(ctx, templateID)
	if err != nil {
		return nil, fmt.Errorf("list pemasukan template %d: %w", templateID, err)
	}
	list := make([]TemplatePemasukan, len(rows))
	for i, r := range rows {
		list[i] = TemplatePemasukan(r)
	}
	return list, nil
}

func (s *PlanningTemplate) GetPemasukan(ctx context.Context, id int64) (TemplatePemasukan, error) {
	b, err := s.q.GetTemplatePemasukan(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return b, ErrTemplatePemasukanTidakAda
	}
	if err != nil {
		return b, fmt.Errorf("get pemasukan template %d: %w", id, err)
	}
	return b, nil
}

func (s *PlanningTemplate) CreatePemasukan(ctx context.Context, templateID int64, in PemasukanInput) error {
	in, err := in.normalisasi()
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(q *repository.Queries) error {
		if _, err := q.GetPlanningTemplateForShare(ctx, templateID); errors.Is(err, sql.ErrNoRows) {
			return ErrTemplateTidakAda
		} else if err != nil {
			return fmt.Errorf("get template planning %d: %w", templateID, err)
		}
		_, err := q.CreateTemplatePemasukan(ctx, repository.CreateTemplatePemasukanParams{TemplateID: templateID, Nama: in.Nama, Nominal: in.Nominal})
		if err != nil {
			return fmt.Errorf("buat pemasukan template: %w", err)
		}
		return nil
	})
}

func (s *PlanningTemplate) UpdatePemasukan(ctx context.Context, id int64, in PemasukanInput) error {
	in, err := in.normalisasi()
	if err != nil {
		return err
	}
	if _, err := s.GetPemasukan(ctx, id); err != nil {
		return err
	}
	if err := s.q.UpdateTemplatePemasukan(ctx, repository.UpdateTemplatePemasukanParams{ID: id, Nama: in.Nama, Nominal: in.Nominal}); err != nil {
		return fmt.Errorf("update pemasukan template %d: %w", id, err)
	}
	return nil
}

func (s *PlanningTemplate) DeletePemasukan(ctx context.Context, id int64) error {
	if _, err := s.GetPemasukan(ctx, id); err != nil {
		return err
	}
	if err := s.q.DeleteTemplatePemasukan(ctx, id); err != nil {
		return fmt.Errorf("hapus pemasukan template %d: %w", id, err)
	}
	return nil
}

// RingkasanTemplate (F20): ringkasan & grafik template dari pemasukan dan item-nya; template event tanpa grup.
func RingkasanTemplate(t Template, items []TemplateItem) RingkasanPlanning {
	total := map[repository.PlanningItemGrup]int64{}
	for _, it := range items {
		total[repository.PlanningItemGrup(it.Grup.PlanningTemplateItemGrup)] += it.Nominal
	}
	return ringkasanSection(t.Tipe == repository.PlanningTemplateTipeEvent, t.Pemasukan, total)
}
