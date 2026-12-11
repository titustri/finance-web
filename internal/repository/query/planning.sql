-- name: GetPlanningByBulan :one
SELECT * FROM planning WHERE bulan = ?;

-- name: LockPlanningByBulan :one
SELECT * FROM planning WHERE bulan = ? FOR UPDATE;

-- name: ListBulanPlanning :many
SELECT bulan FROM planning ORDER BY bulan DESC;

-- name: CreatePlanning :execlastid
INSERT INTO planning (bulan) VALUES (?);

-- name: DeletePlanning :exec
DELETE FROM planning WHERE id = ?;

-- name: CountItemTercentang :one
SELECT COUNT(*)
FROM planning_item pi
JOIN planning_section s ON s.id = pi.section_id
WHERE s.planning_id = ? AND pi.transaksi_id IS NOT NULL;

-- Kolom harus sama dengan GetPlanningSection (row type dikonversi di service).
-- Nama template: template bulanan yang diterapkan (section bulanan) atau template asal (section event).
-- name: ListPlanningSection :many
SELECT s.id, s.planning_id, s.tipe, s.nama,
       CAST((SELECT COALESCE(SUM(pp.nominal), 0) FROM planning_pemasukan pp WHERE pp.section_id = s.id) AS SIGNED) AS pemasukan,
       s.template_id,
       tt.template_id AS terapan_template_id, t.nama AS nama_template, p.bulan
FROM planning_section s
JOIN planning p ON p.id = s.planning_id
LEFT JOIN planning_template_terapan tt ON tt.section_id = s.id
LEFT JOIN planning_template t ON t.id = IFNULL(tt.template_id, s.template_id)
WHERE s.planning_id = ?
ORDER BY s.tipe, s.urutan, s.id;

-- name: GetPlanningSection :one
SELECT s.id, s.planning_id, s.tipe, s.nama,
       CAST((SELECT COALESCE(SUM(pp.nominal), 0) FROM planning_pemasukan pp WHERE pp.section_id = s.id) AS SIGNED) AS pemasukan,
       s.template_id,
       tt.template_id AS terapan_template_id, t.nama AS nama_template, p.bulan
FROM planning_section s
JOIN planning p ON p.id = s.planning_id
LEFT JOIN planning_template_terapan tt ON tt.section_id = s.id
LEFT JOIN planning_template t ON t.id = IFNULL(tt.template_id, s.template_id)
WHERE s.id = ?;

-- name: LockPlanningSection :one
SELECT id, planning_id, tipe, nama, template_id FROM planning_section WHERE id = ? FOR UPDATE;

-- name: LockSectionBulanan :one
SELECT id, planning_id, tipe, nama, template_id FROM planning_section
WHERE planning_id = ? AND tipe = 'bulanan' FOR UPDATE;

-- name: GetSectionEventTemplate :one
SELECT id FROM planning_section WHERE planning_id = ? AND template_id = ?;

-- name: CountSectionNama :one
SELECT COUNT(*) FROM planning_section WHERE planning_id = ? AND nama = ? AND id <> sqlc.arg(kecuali_id);

-- name: CreatePlanningSection :execlastid
INSERT INTO planning_section (planning_id, tipe, nama, template_id) VALUES (?, ?, ?, ?);

-- name: UpdatePlanningSection :exec
UPDATE planning_section SET nama = ? WHERE id = ?;

-- name: DeletePlanningSection :exec
DELETE FROM planning_section WHERE id = ?;

-- name: CountItemTercentangSection :one
SELECT COUNT(*) FROM planning_item WHERE section_id = ? AND transaksi_id IS NOT NULL;

-- name: CountItemTercentangTemplate :one
SELECT COUNT(*) FROM planning_item WHERE section_id = ? AND template_id = ? AND transaksi_id IS NOT NULL;

-- name: DeleteItemTemplate :exec
DELETE FROM planning_item WHERE section_id = ? AND template_id = ?;

-- name: GetTemplateTerapan :one
SELECT * FROM planning_template_terapan WHERE section_id = ?;

-- name: CreateTemplateTerapan :exec
INSERT INTO planning_template_terapan (section_id, template_id) VALUES (?, ?);

-- name: DeleteTemplateTerapan :exec
DELETE FROM planning_template_terapan WHERE section_id = ?;

-- name: SalinPemasukanSection :exec
INSERT INTO planning_pemasukan (section_id, nama, nominal, template_id, urutan)
SELECT CAST(sqlc.arg(section_baru) AS SIGNED), nama, nominal, template_id, urutan
FROM planning_pemasukan src
WHERE src.section_id = sqlc.arg(section_lama);

-- Duplikat dari bulan lalu (F17): item section bulanan + jejak template-nya, semua belum tercentang.
-- name: SalinItemSection :exec
INSERT INTO planning_item (section_id, nama, grup, template_id, jenis, kategori_id, rekening_tujuan_id, nominal, catatan, urutan)
SELECT CAST(sqlc.arg(section_baru) AS SIGNED), nama, grup, template_id, jenis, kategori_id, rekening_tujuan_id, nominal, catatan, urutan
FROM planning_item src
WHERE src.section_id = sqlc.arg(section_lama);

-- name: SalinTemplateTerapan :exec
INSERT INTO planning_template_terapan (section_id, template_id)
SELECT CAST(sqlc.arg(section_baru) AS SIGNED), template_id
FROM planning_template_terapan src
WHERE src.section_id = sqlc.arg(section_lama);

-- Kolom harus sama dengan GetPlanningItemView (row type dikonversi di service).
-- name: ListPlanningItem :many
SELECT pi.id, pi.section_id, pi.nama, pi.grup, pi.template_id, pi.jenis, pi.kategori_id, pi.rekening_tujuan_id,
       pi.nominal, pi.catatan, pi.transaksi_id,
       k.nama AS nama_kategori, r.nama_bank AS nama_bank_tujuan, r.nama_rekening AS nama_rekening_tujuan,
       s.tipe AS tipe_section, p.bulan, t.jumlah AS realisasi
FROM planning_item pi
JOIN planning_section s ON s.id = pi.section_id
JOIN planning p ON p.id = s.planning_id
LEFT JOIN transaksi t ON t.id = pi.transaksi_id
LEFT JOIN kategori k ON k.id = pi.kategori_id
LEFT JOIN rekening r ON r.id = pi.rekening_tujuan_id
WHERE s.planning_id = ?
ORDER BY pi.section_id, pi.grup, pi.urutan, pi.id;

-- name: GetPlanningItemView :one
SELECT pi.id, pi.section_id, pi.nama, pi.grup, pi.template_id, pi.jenis, pi.kategori_id, pi.rekening_tujuan_id,
       pi.nominal, pi.catatan, pi.transaksi_id,
       k.nama AS nama_kategori, r.nama_bank AS nama_bank_tujuan, r.nama_rekening AS nama_rekening_tujuan,
       s.tipe AS tipe_section, p.bulan, t.jumlah AS realisasi
FROM planning_item pi
JOIN planning_section s ON s.id = pi.section_id
JOIN planning p ON p.id = s.planning_id
LEFT JOIN transaksi t ON t.id = pi.transaksi_id
LEFT JOIN kategori k ON k.id = pi.kategori_id
LEFT JOIN rekening r ON r.id = pi.rekening_tujuan_id
WHERE pi.id = ?;

-- name: LockPlanningItem :one
SELECT * FROM planning_item WHERE id = ? FOR UPDATE;

-- name: CreatePlanningItem :execlastid
INSERT INTO planning_item (section_id, nama, grup, jenis, kategori_id, rekening_tujuan_id, nominal, catatan)
VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdatePlanningItem :exec
UPDATE planning_item
SET nama = ?, grup = ?, jenis = ?, kategori_id = ?, rekening_tujuan_id = ?, nominal = ?, catatan = ?
WHERE id = ?;

-- name: DeletePlanningItem :exec
DELETE FROM planning_item WHERE id = ?;

-- Pemakaian di item planning dan item template planning.
-- name: CountPlanningItemKategori :one
SELECT (SELECT COUNT(*) FROM planning_item pi WHERE pi.kategori_id = sqlc.arg(id))
     + (SELECT COUNT(*) FROM planning_template_item ti WHERE ti.kategori_id = sqlc.arg(id));

-- name: CountPlanningItemRekening :one
SELECT (SELECT COUNT(*) FROM planning_item pi WHERE pi.rekening_tujuan_id = sqlc.arg(id))
     + (SELECT COUNT(*) FROM planning_template_item ti WHERE ti.rekening_tujuan_id = sqlc.arg(id));

-- name: SetTransaksiPlanningItem :exec
UPDATE planning_item SET transaksi_id = ? WHERE id = ?;

-- Grup NULL = item section event.
-- name: TotalRencanaPerGrup :many
SELECT grup, CAST(SUM(nominal) AS SIGNED) AS total
FROM planning_item
WHERE section_id = ?
GROUP BY grup;

-- name: TotalPlanning :one
SELECT CAST(IFNULL((SELECT SUM(pp.nominal) FROM planning_pemasukan pp JOIN planning_section s ON s.id = pp.section_id
                    WHERE s.planning_id = sqlc.arg(id)), 0) AS SIGNED) AS pemasukan,
       CAST(IFNULL((SELECT SUM(pi.nominal) FROM planning_item pi JOIN planning_section s ON s.id = pi.section_id
                    WHERE s.planning_id = sqlc.arg(id)), 0) AS SIGNED) AS rencana;

-- Baris pemasukan section (F19). Kolom harus sama dengan ListPemasukanSection (row type dikonversi di service).
-- name: ListPlanningPemasukan :many
SELECT pp.id, pp.section_id, pp.nama, pp.nominal
FROM planning_pemasukan pp
JOIN planning_section s ON s.id = pp.section_id
WHERE s.planning_id = ?
ORDER BY pp.section_id, pp.urutan, pp.id;

-- name: ListPemasukanSection :many
SELECT id, section_id, nama, nominal FROM planning_pemasukan WHERE section_id = ? ORDER BY urutan, id;

-- name: GetPlanningPemasukan :one
SELECT pp.id, pp.section_id, pp.nama, pp.nominal, p.bulan
FROM planning_pemasukan pp
JOIN planning_section s ON s.id = pp.section_id
JOIN planning p ON p.id = s.planning_id
WHERE pp.id = ?;

-- name: CreatePlanningPemasukan :execlastid
INSERT INTO planning_pemasukan (section_id, nama, nominal) VALUES (?, ?, ?);

-- name: UpdatePlanningPemasukan :exec
UPDATE planning_pemasukan SET nama = ?, nominal = ? WHERE id = ?;

-- name: DeletePlanningPemasukan :exec
DELETE FROM planning_pemasukan WHERE id = ?;

-- name: DeletePemasukanTemplate :exec
DELETE FROM planning_pemasukan WHERE section_id = ? AND template_id = ?;
