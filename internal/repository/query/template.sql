-- name: ListPlanningTemplate :many
SELECT t.id, t.nama, t.tipe,
       CAST((SELECT COALESCE(SUM(tp.nominal), 0) FROM planning_template_pemasukan tp WHERE tp.template_id = t.id) AS SIGNED) AS pemasukan,
       t.is_default, COUNT(i.id) AS jumlah_item
FROM planning_template t
LEFT JOIN planning_template_item i ON i.template_id = t.id
GROUP BY t.id, t.nama, t.tipe, t.is_default
ORDER BY t.tipe, t.nama;

-- name: GetPlanningTemplate :one
SELECT t.id, t.nama, t.tipe,
       CAST((SELECT COALESCE(SUM(tp.nominal), 0) FROM planning_template_pemasukan tp WHERE tp.template_id = t.id) AS SIGNED) AS pemasukan,
       t.is_default
FROM planning_template t WHERE t.id = ?;

-- name: GetPlanningTemplateForShare :one
SELECT id, nama, tipe, is_default FROM planning_template WHERE id = ? FOR SHARE;

-- name: LockPlanningTemplate :one
SELECT id, nama, tipe, is_default FROM planning_template WHERE id = ? FOR UPDATE;

-- name: GetTemplateDefault :one
SELECT id FROM planning_template WHERE is_default;

-- name: CreatePlanningTemplate :execlastid
INSERT INTO planning_template (nama, tipe) VALUES (?, ?);

-- name: UpdatePlanningTemplate :exec
UPDATE planning_template SET nama = ?, tipe = ? WHERE id = ?;

-- name: LepasTemplateDefault :exec
UPDATE planning_template SET is_default = FALSE WHERE is_default;

-- name: SetTemplateDefault :exec
UPDATE planning_template SET is_default = TRUE WHERE id = ?;

-- name: CountPlanningTemplateItem :one
SELECT COUNT(*) FROM planning_template_item WHERE template_id = ?;

-- name: SalinItemTemplate :exec
INSERT INTO planning_template_item (template_id, nama, grup, jenis, kategori_id, rekening_tujuan_id, nominal, catatan, urutan)
SELECT CAST(sqlc.arg(template_baru) AS SIGNED), nama, grup, jenis, kategori_id, rekening_tujuan_id, nominal, catatan, urutan
FROM planning_template_item src
WHERE src.template_id = sqlc.arg(template_lama);

-- name: DeletePlanningTemplate :exec
DELETE FROM planning_template WHERE id = ?;

-- Kolom harus sama dengan GetPlanningTemplateItemView (row type dikonversi di service).
-- name: ListPlanningTemplateItem :many
SELECT i.id, i.template_id, i.nama, i.grup, i.jenis, i.kategori_id, i.rekening_tujuan_id, i.nominal, i.catatan,
       k.nama AS nama_kategori, r.nama_bank AS nama_bank_tujuan, r.nama_rekening AS nama_rekening_tujuan
FROM planning_template_item i
LEFT JOIN kategori k ON k.id = i.kategori_id
LEFT JOIN rekening r ON r.id = i.rekening_tujuan_id
WHERE i.template_id = ?
ORDER BY i.grup, i.urutan, i.id;

-- name: GetPlanningTemplateItemView :one
SELECT i.id, i.template_id, i.nama, i.grup, i.jenis, i.kategori_id, i.rekening_tujuan_id, i.nominal, i.catatan,
       k.nama AS nama_kategori, r.nama_bank AS nama_bank_tujuan, r.nama_rekening AS nama_rekening_tujuan
FROM planning_template_item i
LEFT JOIN kategori k ON k.id = i.kategori_id
LEFT JOIN rekening r ON r.id = i.rekening_tujuan_id
WHERE i.id = ?;

-- name: CreatePlanningTemplateItem :execlastid
INSERT INTO planning_template_item (template_id, nama, grup, jenis, kategori_id, rekening_tujuan_id, nominal, catatan)
VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdatePlanningTemplateItem :exec
UPDATE planning_template_item
SET nama = ?, grup = ?, jenis = ?, kategori_id = ?, rekening_tujuan_id = ?, nominal = ?, catatan = ?
WHERE id = ?;

-- name: DeletePlanningTemplateItem :exec
DELETE FROM planning_template_item WHERE id = ?;

-- Item ditandai template asalnya (dipakai saat lepas template).
-- name: TerapkanTemplateKeSection :exec
INSERT INTO planning_item (section_id, nama, grup, template_id, jenis, kategori_id, rekening_tujuan_id, nominal, catatan, urutan)
SELECT CAST(sqlc.arg(section_id) AS SIGNED), nama, grup, template_id, jenis, kategori_id, rekening_tujuan_id, nominal, catatan, urutan
FROM planning_template_item src
WHERE src.template_id = sqlc.arg(template_id);

-- Baris pemasukan template (F19). Kolom List harus sama dengan Get (row type dikonversi di service).
-- name: ListTemplatePemasukan :many
SELECT id, template_id, nama, nominal FROM planning_template_pemasukan WHERE template_id = ? ORDER BY urutan, id;

-- name: GetTemplatePemasukan :one
SELECT id, template_id, nama, nominal FROM planning_template_pemasukan WHERE id = ?;

-- name: CreateTemplatePemasukan :execlastid
INSERT INTO planning_template_pemasukan (template_id, nama, nominal) VALUES (?, ?, ?);

-- name: UpdateTemplatePemasukan :exec
UPDATE planning_template_pemasukan SET nama = ?, nominal = ? WHERE id = ?;

-- name: DeleteTemplatePemasukan :exec
DELETE FROM planning_template_pemasukan WHERE id = ?;

-- name: SalinPemasukanTemplate :exec
INSERT INTO planning_template_pemasukan (template_id, nama, nominal, urutan)
SELECT CAST(sqlc.arg(template_baru) AS SIGNED), nama, nominal, urutan
FROM planning_template_pemasukan src
WHERE src.template_id = sqlc.arg(template_lama);

-- Baris ditandai template asalnya (dipakai saat lepas template).
-- name: TerapkanPemasukanKeSection :exec
INSERT INTO planning_pemasukan (section_id, nama, nominal, template_id, urutan)
SELECT CAST(sqlc.arg(section_id) AS SIGNED), nama, nominal, template_id, urutan
FROM planning_template_pemasukan src
WHERE src.template_id = sqlc.arg(template_id);
