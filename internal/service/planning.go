package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"

	"keuangan/internal/repository"
)

var (
	ErrPlanningTidakAda        = errors.New("planning tidak ada")
	ErrPlanningAdaCentang      = errors.New("planning punya item tercentang")
	ErrSectionTidakAda         = errors.New("section planning tidak ada")
	ErrTemplateTidakDiterapkan = errors.New("template tidak diterapkan di bulan ini")
	ErrItemTidakAda            = errors.New("item planning tidak ada")
	ErrItemTercentang          = errors.New("item planning sudah tercentang")
	ErrItemBelumTercentang     = errors.New("item planning belum tercentang")
	ErrPemasukanTidakAda       = errors.New("baris pemasukan planning tidak ada")
)

const namaSectionBulanan = "Bulanan"

// SumberPlanning (F17): asal isi section bulanan saat planning bulan dibuat.
type SumberPlanning string

const (
	SumberDefault   SumberPlanning = "default"
	SumberTemplate  SumberPlanning = "template"
	SumberBulanLalu SumberPlanning = "bulan_lalu"
	SumberKosong    SumberPlanning = "kosong"
)

// CentangInput: isian modal centang. BiayaAdmin hanya untuk item transfer.
type CentangInput struct {
	RekeningID int64
	Jumlah     int64
	BiayaAdmin int64
	Tanggal    time.Time
}

// PlanningItem: item plus nama kategori / rekening tujuan untuk ditampilkan.
// Tercentang = TransaksiID terisi (F10).
type PlanningItem = repository.GetPlanningItemViewRow

// BarisPemasukan: satu baris rincian pemasukan section (F19).
type BarisPemasukan = repository.ListPemasukanSectionRow

// PemasukanPlanning: baris pemasukan beserta bulan planning-nya.
type PemasukanPlanning = repository.GetPlanningPemasukanRow

// Section (F17): section bulanan atau event beserta ringkasan dan baris pemasukannya. Items hanya diisi oleh Detail.
type Section struct {
	repository.GetPlanningSectionRow
	Ringkasan      RingkasanPlanning
	BarisPemasukan []BarisPemasukan
	Items          []PlanningItem
}

func (s Section) Event() bool { return s.Tipe == repository.PlanningSectionTipeEvent }

// PlanningDetail: isi halaman planning satu bulan. Ringkasan = gabungan semua section (tanpa grup).
type PlanningDetail struct {
	Planning  repository.Planning
	Ringkasan RingkasanPlanning
	Sections  []Section
}

// EventInput: TemplateID > 0 = dari template event; selain itu event ad-hoc (Nama).
type EventInput struct {
	TemplateID int64
	Nama       string
}

// PemasukanInput: baris pemasukan section atau template (F19).
type PemasukanInput struct {
	Nama    string
	Nominal int64
}

func (in PemasukanInput) normalisasi() (PemasukanInput, error) {
	in.Nama = strings.TrimSpace(in.Nama)
	switch {
	case in.Nama == "":
		return in, ValidationError{"Nama pemasukan wajib diisi."}
	case utf8.RuneCountInString(in.Nama) > 100:
		return in, ValidationError{"Nama pemasukan maksimal 100 karakter."}
	case in.Nominal <= 0:
		return in, ValidationError{"Nominal pemasukan harus lebih dari 0."}
	}
	return in, nil
}

// PlanningItemInput: jenis pengeluaran pakai KategoriID, transfer pakai RekeningTujuanID.
// Grup kosong untuk item section/template event.
type PlanningItemInput struct {
	Nama             string
	Grup             repository.PlanningItemGrup
	Jenis            repository.PlanningItemJenis
	KategoriID       int64
	RekeningTujuanID int64
	Nominal          int64
	Catatan          string
}

// normalisasi: aturan item bulanan (grup wajib) atau event (tanpa grup); jenis pengeluaran/transfer di keduanya. Dipakai
// item planning dan item template.
func (in PlanningItemInput) normalisasi(event bool) (PlanningItemInput, error) {
	in.Nama = strings.TrimSpace(in.Nama)
	in.Catatan = strings.TrimSpace(in.Catatan)
	switch {
	case in.Nama == "":
		return in, ValidationError{"Nama item wajib diisi."}
	case utf8.RuneCountInString(in.Nama) > 100:
		return in, ValidationError{"Nama item maksimal 100 karakter."}
	case event && in.Grup != "":
		return in, ValidationError{"Item event tidak memakai grup."}
	case !event && in.Grup != repository.PlanningItemGrupLiving && in.Grup != repository.PlanningItemGrupPlaying && in.Grup != repository.PlanningItemGrupSaving:
		return in, ValidationError{"Grup harus Living, Playing, atau Saving."}
	case in.Nominal <= 0:
		return in, ValidationError{"Nominal rencana harus lebih dari 0."}
	case utf8.RuneCountInString(in.Catatan) > 255:
		return in, ValidationError{"Catatan maksimal 255 karakter."}
	}
	switch in.Jenis {
	case repository.PlanningItemJenisPengeluaran:
		switch {
		case in.KategoriID <= 0:
			return in, ValidationError{"Kategori wajib dipilih."}
		case in.RekeningTujuanID != 0:
			return in, ValidationError{"Rekening tujuan hanya untuk item transfer."}
		}
	case repository.PlanningItemJenisTransfer:
		switch {
		case in.RekeningTujuanID <= 0:
			return in, ValidationError{"Rekening tujuan wajib dipilih."}
		case in.KategoriID != 0:
			return in, ValidationError{"Item transfer tidak pakai kategori."}
		}
	default:
		return in, ValidationError{"Jenis item harus pengeluaran atau transfer."}
	}
	return in, nil
}

func validasiSection(nama string) (string, error) {
	nama = strings.TrimSpace(nama)
	switch {
	case nama == "":
		return nama, ValidationError{"Nama wajib diisi."}
	case utf8.RuneCountInString(nama) > 100:
		return nama, ValidationError{"Nama maksimal 100 karakter."}
	}
	return nama, nil
}

type Planning struct {
	q    *repository.Queries
	inTx TxFunc
}

func NewPlanning(q *repository.Queries, inTx TxFunc) *Planning {
	return &Planning{q: q, inTx: inTx}
}

// AwalBulan: bulan planning selalu disimpan sebagai tanggal 1.
func AwalBulan(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.Local)
}

func (s *Planning) Get(ctx context.Context, bulan time.Time) (repository.Planning, error) {
	p, err := s.q.GetPlanningByBulan(ctx, AwalBulan(bulan))
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrPlanningTidakAda
	}
	if err != nil {
		return p, fmt.Errorf("get planning %s: %w", bulan.Format("2006-01"), err)
	}
	return p, nil
}

// ListBulan: bulan yang sudah punya planning, terbaru dulu (history).
func (s *Planning) ListBulan(ctx context.Context) ([]time.Time, error) {
	bulan, err := s.q.ListBulanPlanning(ctx)
	if err != nil {
		return nil, fmt.Errorf("list bulan planning: %w", err)
	}
	return bulan, nil
}

// Detail: planning bulan itu dengan semua section (bulanan dulu, lalu event urut dibuat), item, dan ringkasan.
func (s *Planning) Detail(ctx context.Context, bulan time.Time) (PlanningDetail, error) {
	p, err := s.Get(ctx, bulan)
	if err != nil {
		return PlanningDetail{}, err
	}
	rows, err := s.q.ListPlanningSection(ctx, p.ID)
	if err != nil {
		return PlanningDetail{}, fmt.Errorf("list section planning: %w", err)
	}
	items, err := s.q.ListPlanningItem(ctx, p.ID)
	if err != nil {
		return PlanningDetail{}, fmt.Errorf("list item planning: %w", err)
	}
	pemasukan, err := s.q.ListPlanningPemasukan(ctx, p.ID)
	if err != nil {
		return PlanningDetail{}, fmt.Errorf("list pemasukan planning: %w", err)
	}
	d := PlanningDetail{Planning: p, Sections: make([]Section, len(rows))}
	indeks := make(map[int64]int, len(rows))
	for i, r := range rows {
		d.Sections[i] = Section{GetPlanningSectionRow: repository.GetPlanningSectionRow(r)}
		indeks[r.ID] = i
	}
	for _, b := range pemasukan {
		i := indeks[b.SectionID]
		d.Sections[i].BarisPemasukan = append(d.Sections[i].BarisPemasukan, BarisPemasukan(b))
	}
	total := make(map[int64]map[repository.PlanningItemGrup]int64, len(rows))
	var totalPemasukan, rencana int64
	for _, it := range items {
		i := indeks[it.SectionID]
		d.Sections[i].Items = append(d.Sections[i].Items, PlanningItem(it))
		if total[it.SectionID] == nil {
			total[it.SectionID] = map[repository.PlanningItemGrup]int64{}
		}
		total[it.SectionID][it.Grup.PlanningItemGrup] += it.Nominal
		rencana += it.Nominal
	}
	for i := range d.Sections {
		sec := &d.Sections[i]
		sec.Ringkasan = ringkasanSection(sec.Event(), sec.Pemasukan, total[sec.ID])
		totalPemasukan += sec.Pemasukan
	}
	d.Ringkasan = ringkasanTotal(totalPemasukan, rencana)
	return d, nil
}

// GetSection: section beserta ringkasan dan baris pemasukannya (tanpa item).
func (s *Planning) GetSection(ctx context.Context, id int64) (Section, error) {
	r, err := s.q.GetPlanningSection(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Section{}, ErrSectionTidakAda
	}
	if err != nil {
		return Section{}, fmt.Errorf("get section planning %d: %w", id, err)
	}
	rows, err := s.q.TotalRencanaPerGrup(ctx, id)
	if err != nil {
		return Section{}, fmt.Errorf("total rencana per grup: %w", err)
	}
	total := make(map[repository.PlanningItemGrup]int64, len(rows))
	for _, t := range rows {
		total[t.Grup.PlanningItemGrup] = t.Total
	}
	sec := Section{GetPlanningSectionRow: r}
	sec.Ringkasan = ringkasanSection(sec.Event(), sec.Pemasukan, total)
	if sec.BarisPemasukan, err = s.q.ListPemasukanSection(ctx, id); err != nil {
		return Section{}, fmt.Errorf("list pemasukan section %d: %w", id, err)
	}
	return sec, nil
}

// RingkasanBulan: total pemasukan & rencana semua section dalam satu planning.
func (s *Planning) RingkasanBulan(ctx context.Context, planningID int64) (RingkasanPlanning, error) {
	t, err := s.q.TotalPlanning(ctx, repository.TotalPlanningParams{ID: planningID})
	if err != nil {
		return RingkasanPlanning{}, fmt.Errorf("total planning %d: %w", planningID, err)
	}
	return ringkasanTotal(t.Pemasukan, t.Rencana), nil
}

// Create membuat planning + section bulanan yang isinya dari sumber (F17). Semua dalam satu DB transaction.
func (s *Planning) Create(ctx context.Context, bulan time.Time, sumber SumberPlanning, templateID int64) (repository.Planning, error) {
	bulan = AwalBulan(bulan)
	err := s.inTx(ctx, func(q *repository.Queries) error {
		nama := namaSectionBulanan
		var sectionLama int64
		switch sumber {
		case SumberDefault:
			id, err := q.GetTemplateDefault(ctx)
			if errors.Is(err, sql.ErrNoRows) {
				return ValidationError{"Belum ada template default."}
			}
			if err != nil {
				return fmt.Errorf("get template default: %w", err)
			}
			templateID = id
		case SumberTemplate:
			if templateID <= 0 {
				return ValidationError{"Pilih template bulanan."}
			}
		case SumberBulanLalu:
			lalu, err := q.GetPlanningByBulan(ctx, bulan.AddDate(0, -1, 0))
			if errors.Is(err, sql.ErrNoRows) {
				return ValidationError{"Bulan sebelumnya belum punya planning."}
			}
			if err != nil {
				return fmt.Errorf("get planning bulan lalu: %w", err)
			}
			sec, err := q.LockSectionBulanan(ctx, lalu.ID)
			if err != nil {
				return fmt.Errorf("lock section bulanan bulan lalu: %w", err)
			}
			nama, sectionLama = sec.Nama, sec.ID
		case SumberKosong:
		default:
			return ValidationError{"Pilih sumber planning."}
		}

		planningID, err := q.CreatePlanning(ctx, bulan)
		var me *mysql.MySQLError
		if errors.As(err, &me) && me.Number == mysqlDuplicateEntry {
			return ValidationError{"Planning bulan ini sudah ada."}
		}
		if err != nil {
			return fmt.Errorf("buat planning: %w", err)
		}
		sectionID, err := q.CreatePlanningSection(ctx, repository.CreatePlanningSectionParams{
			PlanningID: planningID, Tipe: repository.PlanningSectionTipeBulanan, Nama: nama,
		})
		if err != nil {
			return fmt.Errorf("buat section bulanan: %w", err)
		}

		switch sumber {
		case SumberDefault, SumberTemplate:
			return terapkanBulanan(ctx, q, sectionID, templateID)
		case SumberBulanLalu:
			salin := repository.SalinItemSectionParams{SectionBaru: sectionID, SectionLama: sectionLama}
			if err := q.SalinItemSection(ctx, salin); err != nil {
				return fmt.Errorf("salin item bulan lalu: %w", err)
			}
			if err := q.SalinPemasukanSection(ctx, repository.SalinPemasukanSectionParams(salin)); err != nil {
				return fmt.Errorf("salin pemasukan bulan lalu: %w", err)
			}
			if err := q.SalinTemplateTerapan(ctx, repository.SalinTemplateTerapanParams(salin)); err != nil {
				return fmt.Errorf("salin template terapan bulan lalu: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return repository.Planning{}, err
	}
	return s.Get(ctx, bulan)
}

// Delete menghapus planning beserta section & itemnya; ditolak kalau ada item tercentang.
func (s *Planning) Delete(ctx context.Context, bulan time.Time) error {
	return s.inTx(ctx, func(q *repository.Queries) error {
		p, err := q.LockPlanningByBulan(ctx, AwalBulan(bulan))
		if errors.Is(err, sql.ErrNoRows) {
			return ErrPlanningTidakAda
		}
		if err != nil {
			return fmt.Errorf("lock planning: %w", err)
		}
		n, err := q.CountItemTercentang(ctx, p.ID)
		if err != nil {
			return fmt.Errorf("hitung item tercentang: %w", err)
		}
		if n > 0 {
			return ErrPlanningAdaCentang
		}
		if err := q.DeletePlanning(ctx, p.ID); err != nil {
			return fmt.Errorf("hapus planning: %w", err)
		}
		return nil
	})
}

func lockPlanning(ctx context.Context, q *repository.Queries, bulan time.Time) (repository.Planning, error) {
	p, err := q.LockPlanningByBulan(ctx, AwalBulan(bulan))
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrPlanningTidakAda
	}
	if err != nil {
		return p, fmt.Errorf("lock planning: %w", err)
	}
	return p, nil
}

func lockSection(ctx context.Context, q *repository.Queries, id int64) (repository.LockPlanningSectionRow, error) {
	sec, err := q.LockPlanningSection(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return sec, ErrSectionTidakAda
	}
	if err != nil {
		return sec, fmt.Errorf("lock section planning %d: %w", id, err)
	}
	return sec, nil
}

// cekNamaSection: nama section unik dalam satu bulan (kecualiID = section yang sedang diubah).
func cekNamaSection(ctx context.Context, q *repository.Queries, planningID int64, nama string, kecualiID int64) error {
	n, err := q.CountSectionNama(ctx, repository.CountSectionNamaParams{PlanningID: planningID, Nama: nama, KecualiID: kecualiID})
	if err != nil {
		return fmt.Errorf("cek nama section: %w", err)
	}
	if n > 0 {
		return ValidationError{fmt.Sprintf("%q sudah ada di planning bulan ini.", nama)}
	}
	return nil
}

// UpdateSection: ubah nama section (pemasukan lewat baris pemasukan, F19).
func (s *Planning) UpdateSection(ctx context.Context, id int64, nama string) (Section, error) {
	nama, err := validasiSection(nama)
	if err != nil {
		return Section{}, err
	}
	err = s.inTx(ctx, func(q *repository.Queries) error {
		sec, err := lockSection(ctx, q, id)
		if err != nil {
			return err
		}
		if err := cekNamaSection(ctx, q, sec.PlanningID, nama, id); err != nil {
			return err
		}
		if err := q.UpdatePlanningSection(ctx, repository.UpdatePlanningSectionParams{ID: id, Nama: nama}); err != nil {
			return fmt.Errorf("update section planning %d: %w", id, err)
		}
		return nil
	})
	if err != nil {
		return Section{}, err
	}
	return s.GetSection(ctx, id)
}

// TambahEvent menambah section event dari template event atau ad-hoc; return id section baru.
func (s *Planning) TambahEvent(ctx context.Context, bulan time.Time, in EventInput) (int64, error) {
	var id int64
	err := s.inTx(ctx, func(q *repository.Queries) error {
		p, err := lockPlanning(ctx, q, bulan)
		if err != nil {
			return err
		}
		var templateID sql.NullInt64
		if in.TemplateID > 0 {
			t, err := q.GetPlanningTemplateForShare(ctx, in.TemplateID)
			if errors.Is(err, sql.ErrNoRows) {
				return ValidationError{"Template tidak ditemukan."}
			}
			if err != nil {
				return fmt.Errorf("get template planning %d: %w", in.TemplateID, err)
			}
			if t.Tipe != repository.PlanningTemplateTipeEvent {
				return ValidationError{fmt.Sprintf("Template %q bukan template event.", t.Nama)}
			}
			templateID = nullInt64(t.ID)
			_, err = q.GetSectionEventTemplate(ctx, repository.GetSectionEventTemplateParams{PlanningID: p.ID, TemplateID: templateID})
			if err == nil {
				return ValidationError{fmt.Sprintf("Template %q sudah diterapkan di bulan ini.", t.Nama)}
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("cek section template %d: %w", t.ID, err)
			}
			in.Nama = t.Nama
		} else if in.Nama, err = validasiSection(in.Nama); err != nil {
			return err
		}
		if err := cekNamaSection(ctx, q, p.ID, in.Nama, 0); err != nil {
			return err
		}
		id, err = q.CreatePlanningSection(ctx, repository.CreatePlanningSectionParams{
			PlanningID: p.ID, Tipe: repository.PlanningSectionTipeEvent, Nama: in.Nama, TemplateID: templateID,
		})
		if err != nil {
			return fmt.Errorf("buat section event: %w", err)
		}
		if templateID.Valid {
			return salinIsiTemplate(ctx, q, id, templateID.Int64)
		}
		return nil
	})
	return id, err
}

// Terapkan menerapkan template bulanan ke section bulanan bulan itu (F17).
func (s *Planning) Terapkan(ctx context.Context, bulan time.Time, templateID int64) error {
	if templateID <= 0 {
		return ValidationError{"Pilih template bulanan."}
	}
	return s.inTx(ctx, func(q *repository.Queries) error {
		p, err := lockPlanning(ctx, q, bulan)
		if err != nil {
			return err
		}
		sec, err := q.LockSectionBulanan(ctx, p.ID)
		if err != nil {
			return fmt.Errorf("lock section bulanan: %w", err)
		}
		return terapkanBulanan(ctx, q, sec.ID, templateID)
	})
}

// salinIsiTemplate: item dan baris pemasukan template masuk section, ditandai template asalnya.
func salinIsiTemplate(ctx context.Context, q *repository.Queries, sectionID, templateID int64) error {
	if err := q.TerapkanTemplateKeSection(ctx, repository.TerapkanTemplateKeSectionParams{SectionID: sectionID, TemplateID: templateID}); err != nil {
		return fmt.Errorf("salin item template %d: %w", templateID, err)
	}
	if err := q.TerapkanPemasukanKeSection(ctx, repository.TerapkanPemasukanKeSectionParams{SectionID: sectionID, TemplateID: templateID}); err != nil {
		return fmt.Errorf("salin pemasukan template %d: %w", templateID, err)
	}
	return nil
}

// terapkanBulanan: item & baris pemasukan template masuk section bulanan, dan jejaknya dicatat
// di planning_template_terapan untuk lepas template. Satu template bulanan per section.
func terapkanBulanan(ctx context.Context, q *repository.Queries, sectionID, templateID int64) error {
	t, err := q.GetPlanningTemplateForShare(ctx, templateID)
	if errors.Is(err, sql.ErrNoRows) {
		return ValidationError{"Template tidak ditemukan."}
	}
	if err != nil {
		return fmt.Errorf("get template planning %d: %w", templateID, err)
	}
	if t.Tipe != repository.PlanningTemplateTipeBulanan {
		return ValidationError{fmt.Sprintf("Template %q bukan template bulanan.", t.Nama)}
	}
	tt, err := q.GetTemplateTerapan(ctx, sectionID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return fmt.Errorf("get template terapan: %w", err)
	case tt.TemplateID.Valid:
		return ValidationError{"Bulan ini sudah memakai template bulanan. Lepas template itu dulu untuk ganti."}
	default:
		// Template-nya sudah dihapus dari menu Template: jejak lama tidak bisa dilepas, jadi diganti.
		if err := q.DeleteTemplateTerapan(ctx, sectionID); err != nil {
			return fmt.Errorf("hapus template terapan lama: %w", err)
		}
	}
	if err := salinIsiTemplate(ctx, q, sectionID, t.ID); err != nil {
		return err
	}
	if err := q.CreateTemplateTerapan(ctx, repository.CreateTemplateTerapanParams{SectionID: sectionID, TemplateID: nullInt64(t.ID)}); err != nil {
		return fmt.Errorf("catat template terapan: %w", err)
	}
	return nil
}

// Lepas template (F17): bulanan -> hapus item & baris pemasukan asal template;
// event -> hapus section-nya. Ditolak kalau ada item yang sudah dicentang.
func (s *Planning) Lepas(ctx context.Context, bulan time.Time, templateID int64) error {
	return s.inTx(ctx, func(q *repository.Queries) error {
		p, err := lockPlanning(ctx, q, bulan)
		if err != nil {
			return err
		}
		sec, err := q.LockSectionBulanan(ctx, p.ID)
		if err != nil {
			return fmt.Errorf("lock section bulanan: %w", err)
		}
		tt, err := q.GetTemplateTerapan(ctx, sec.ID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("get template terapan: %w", err)
		}
		if err == nil && tt.TemplateID.Int64 == templateID {
			return lepasBulanan(ctx, q, sec.ID, tt)
		}
		evID, err := q.GetSectionEventTemplate(ctx, repository.GetSectionEventTemplateParams{PlanningID: p.ID, TemplateID: nullInt64(templateID)})
		if errors.Is(err, sql.ErrNoRows) {
			return ErrTemplateTidakDiterapkan
		}
		if err != nil {
			return fmt.Errorf("get section template %d: %w", templateID, err)
		}
		return hapusEvent(ctx, q, evID)
	})
}

func lepasBulanan(ctx context.Context, q *repository.Queries, sectionID int64, tt repository.PlanningTemplateTerapan) error {
	n, err := q.CountItemTercentangTemplate(ctx, repository.CountItemTercentangTemplateParams{SectionID: sectionID, TemplateID: tt.TemplateID})
	if err != nil {
		return fmt.Errorf("hitung item tercentang template: %w", err)
	}
	if n > 0 {
		return ValidationError{"Template tidak bisa dilepas: ada item dari template ini yang sudah dicentang. Batalkan centangnya dulu."}
	}
	if err := q.DeleteItemTemplate(ctx, repository.DeleteItemTemplateParams{SectionID: sectionID, TemplateID: tt.TemplateID}); err != nil {
		return fmt.Errorf("hapus item template: %w", err)
	}
	if err := q.DeletePemasukanTemplate(ctx, repository.DeletePemasukanTemplateParams{SectionID: sectionID, TemplateID: tt.TemplateID}); err != nil {
		return fmt.Errorf("hapus pemasukan template: %w", err)
	}
	if err := q.DeleteTemplateTerapan(ctx, sectionID); err != nil {
		return fmt.Errorf("hapus template terapan: %w", err)
	}
	return nil
}

// HapusSection menghapus section event (item ikut terhapus); section bulanan tidak bisa dihapus.
func (s *Planning) HapusSection(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(q *repository.Queries) error {
		return hapusEvent(ctx, q, id)
	})
}

func hapusEvent(ctx context.Context, q *repository.Queries, id int64) error {
	sec, err := lockSection(ctx, q, id)
	if err != nil {
		return err
	}
	if sec.Tipe != repository.PlanningSectionTipeEvent {
		return ValidationError{"Section bulanan tidak bisa dihapus."}
	}
	n, err := q.CountItemTercentangSection(ctx, id)
	if err != nil {
		return fmt.Errorf("hitung item tercentang section: %w", err)
	}
	if n > 0 {
		return ValidationError{"Event tidak bisa dihapus: ada item yang sudah dicentang. Batalkan centangnya dulu."}
	}
	if err := q.DeletePlanningSection(ctx, id); err != nil {
		return fmt.Errorf("hapus section planning %d: %w", id, err)
	}
	return nil
}

func (s *Planning) GetPemasukan(ctx context.Context, id int64) (PemasukanPlanning, error) {
	b, err := s.q.GetPlanningPemasukan(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return b, ErrPemasukanTidakAda
	}
	if err != nil {
		return b, fmt.Errorf("get pemasukan planning %d: %w", id, err)
	}
	return b, nil
}

// CreatePemasukan menambah baris pemasukan manual (template_id NULL). Pemasukan hanya rencana, jadi
// tidak terkunci oleh item tercentang dan tidak menyentuh saldo.
func (s *Planning) CreatePemasukan(ctx context.Context, sectionID int64, in PemasukanInput) error {
	in, err := in.normalisasi()
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(q *repository.Queries) error {
		if _, err := lockSection(ctx, q, sectionID); err != nil {
			return err
		}
		_, err := q.CreatePlanningPemasukan(ctx, repository.CreatePlanningPemasukanParams{SectionID: sectionID, Nama: in.Nama, Nominal: in.Nominal})
		if err != nil {
			return fmt.Errorf("buat pemasukan planning: %w", err)
		}
		return nil
	})
}

func (s *Planning) UpdatePemasukan(ctx context.Context, id int64, in PemasukanInput) error {
	in, err := in.normalisasi()
	if err != nil {
		return err
	}
	if _, err := s.GetPemasukan(ctx, id); err != nil {
		return err
	}
	if err := s.q.UpdatePlanningPemasukan(ctx, repository.UpdatePlanningPemasukanParams{ID: id, Nama: in.Nama, Nominal: in.Nominal}); err != nil {
		return fmt.Errorf("update pemasukan planning %d: %w", id, err)
	}
	return nil
}

func (s *Planning) DeletePemasukan(ctx context.Context, id int64) error {
	if _, err := s.GetPemasukan(ctx, id); err != nil {
		return err
	}
	if err := s.q.DeletePlanningPemasukan(ctx, id); err != nil {
		return fmt.Errorf("hapus pemasukan planning %d: %w", id, err)
	}
	return nil
}

func (s *Planning) GetItem(ctx context.Context, id int64) (PlanningItem, error) {
	it, err := s.q.GetPlanningItemView(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return it, ErrItemTidakAda
	}
	if err != nil {
		return it, fmt.Errorf("get item planning %d: %w", id, err)
	}
	return it, nil
}

func (s *Planning) CreateItem(ctx context.Context, sectionID int64, in PlanningItemInput) (PlanningItem, error) {
	var id int64
	err := s.inTx(ctx, func(q *repository.Queries) error {
		sec, err := lockSection(ctx, q, sectionID)
		if err != nil {
			return err
		}
		if in, err = in.normalisasi(sec.Tipe == repository.PlanningSectionTipeEvent); err != nil {
			return err
		}
		if err := cekReferensiItem(ctx, q, in); err != nil {
			return err
		}
		id, err = q.CreatePlanningItem(ctx, repository.CreatePlanningItemParams{
			SectionID:        sectionID,
			Nama:             in.Nama,
			Grup:             repository.NullPlanningItemGrup{PlanningItemGrup: in.Grup, Valid: in.Grup != ""},
			Jenis:            in.Jenis,
			KategoriID:       nullInt64(in.KategoriID),
			RekeningTujuanID: nullInt64(in.RekeningTujuanID),
			Nominal:          in.Nominal,
			Catatan:          nullString(in.Catatan),
		})
		if err != nil {
			return fmt.Errorf("buat item planning: %w", err)
		}
		return nil
	})
	if err != nil {
		return PlanningItem{}, err
	}
	return s.GetItem(ctx, id)
}

func (s *Planning) UpdateItem(ctx context.Context, id int64, in PlanningItemInput) (PlanningItem, error) {
	err := s.inTx(ctx, func(q *repository.Queries) error {
		it, err := lockItem(ctx, q, id)
		if err != nil {
			return err
		}
		if it.TransaksiID.Valid {
			return ErrItemTercentang
		}
		sec, err := lockSection(ctx, q, it.SectionID)
		if err != nil {
			return err
		}
		if in, err = in.normalisasi(sec.Tipe == repository.PlanningSectionTipeEvent); err != nil {
			return err
		}
		if err := cekReferensiItem(ctx, q, in); err != nil {
			return err
		}
		err = q.UpdatePlanningItem(ctx, repository.UpdatePlanningItemParams{
			ID:               id,
			Nama:             in.Nama,
			Grup:             repository.NullPlanningItemGrup{PlanningItemGrup: in.Grup, Valid: in.Grup != ""},
			Jenis:            in.Jenis,
			KategoriID:       nullInt64(in.KategoriID),
			RekeningTujuanID: nullInt64(in.RekeningTujuanID),
			Nominal:          in.Nominal,
			Catatan:          nullString(in.Catatan),
		})
		if err != nil {
			return fmt.Errorf("update item planning %d: %w", id, err)
		}
		return nil
	})
	if err != nil {
		return PlanningItem{}, err
	}
	return s.GetItem(ctx, id)
}

func (s *Planning) DeleteItem(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(q *repository.Queries) error {
		it, err := lockItem(ctx, q, id)
		if err != nil {
			return err
		}
		if it.TransaksiID.Valid {
			return ErrItemTercentang
		}
		if err := q.DeletePlanningItem(ctx, id); err != nil {
			return fmt.Errorf("hapus item planning %d: %w", id, err)
		}
		return nil
	})
}

// cekReferensiItem: kategori harus kategori pengeluaran (FOR SHARE, sama seperti transaksi, supaya
// jenisnya tidak diganti di tengah jalan); rekening tujuan harus ada.
func cekReferensiItem(ctx context.Context, q *repository.Queries, in PlanningItemInput) error {
	if in.Jenis == repository.PlanningItemJenisTransfer {
		if _, err := q.GetRekening(ctx, in.RekeningTujuanID); errors.Is(err, sql.ErrNoRows) {
			return ValidationError{"Rekening tujuan tidak ditemukan."}
		} else if err != nil {
			return fmt.Errorf("get rekening %d: %w", in.RekeningTujuanID, err)
		}
		return nil
	}
	k, err := q.GetKategoriForShare(ctx, in.KategoriID)
	if errors.Is(err, sql.ErrNoRows) {
		return ValidationError{"Kategori tidak ditemukan."}
	}
	if err != nil {
		return fmt.Errorf("get kategori %d: %w", in.KategoriID, err)
	}
	if k.Jenis != repository.KategoriJenisPengeluaran {
		return ValidationError{fmt.Sprintf("Kategori %q bukan kategori pengeluaran.", k.Nama)}
	}
	return nil
}

// Centang membuat tepat satu transaksi sesuai item (pengeluaran dengan kategori item, atau transfer
// ke rekening tujuan item; catatan = nama item) lalu menandai item. Satu DB transaction: kalau aturan
// saldo menolak, transaksi tidak dibuat dan item tetap belum tercentang.
func (s *Planning) Centang(ctx context.Context, itemID int64, in CentangInput) (PlanningItem, error) {
	err := s.inTx(ctx, func(q *repository.Queries) error {
		it, err := lockItem(ctx, q, itemID)
		if err != nil {
			return err
		}
		if it.TransaksiID.Valid {
			return ErrItemTercentang
		}
		trxID, err := buatTransaksi(ctx, q, TransaksiInput{
			Jenis:            repository.TransaksiJenis(it.Jenis),
			RekeningID:       in.RekeningID,
			RekeningTujuanID: it.RekeningTujuanID.Int64,
			KategoriID:       it.KategoriID.Int64,
			Jumlah:           in.Jumlah,
			BiayaAdmin:       in.BiayaAdmin,
			Tanggal:          in.Tanggal,
			Catatan:          it.Nama,
		})
		if err != nil {
			return err
		}
		err = q.SetTransaksiPlanningItem(ctx, repository.SetTransaksiPlanningItemParams{
			ID: itemID, TransaksiID: sql.NullInt64{Int64: trxID, Valid: true},
		})
		if err != nil {
			return fmt.Errorf("tandai item planning %d: %w", itemID, err)
		}
		return nil
	})
	if err != nil {
		return PlanningItem{}, err
	}
	return s.GetItem(ctx, itemID)
}

// Uncheck menghapus transaksi hasil centang (aturan saldo); transaksi_id item jadi NULL lewat FK.
func (s *Planning) Uncheck(ctx context.Context, itemID int64) (PlanningItem, error) {
	err := s.inTx(ctx, func(q *repository.Queries) error {
		it, err := lockItem(ctx, q, itemID)
		if err != nil {
			return err
		}
		if !it.TransaksiID.Valid {
			return ErrItemBelumTercentang
		}
		return hapusTransaksi(ctx, q, it.TransaksiID.Int64)
	})
	if err != nil {
		return PlanningItem{}, err
	}
	return s.GetItem(ctx, itemID)
}

func lockItem(ctx context.Context, q *repository.Queries, id int64) (repository.PlanningItem, error) {
	it, err := q.LockPlanningItem(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return it, ErrItemTidakAda
	}
	if err != nil {
		return it, fmt.Errorf("lock item planning %d: %w", id, err)
	}
	return it, nil
}
