-- Ringkasan per plan (F23): satu agregat, sisa/peringatan dihitung di Go.
-- Kolom harus sama dengan GetBelanjaPlan (row type dikonversi di service).
-- name: ListBelanjaPlan :many
SELECT p.id, p.nama, p.budget, p.diarsip,
       CAST(COALESCE(SUM(i.harga * i.jumlah), 0) AS SIGNED) AS total,
       CAST(COALESCE(SUM(CASE WHEN i.prioritas = 'wajib' THEN i.harga * i.jumlah END), 0) AS SIGNED) AS total_wajib,
       CAST(COALESCE(SUM(CASE WHEN i.dibeli THEN i.harga * i.jumlah END), 0) AS SIGNED) AS total_dibeli,
       CAST(COUNT(i.id) AS SIGNED) AS jumlah_barang,
       CAST(COALESCE(SUM(i.dibeli), 0) AS SIGNED) AS jumlah_dibeli
FROM belanja_plan p
LEFT JOIN belanja_item i ON i.plan_id = p.id
WHERE p.diarsip = ?
GROUP BY p.id
ORDER BY p.updated_at DESC, p.id DESC;

-- name: GetBelanjaPlan :one
SELECT p.id, p.nama, p.budget, p.diarsip,
       CAST(COALESCE(SUM(i.harga * i.jumlah), 0) AS SIGNED) AS total,
       CAST(COALESCE(SUM(CASE WHEN i.prioritas = 'wajib' THEN i.harga * i.jumlah END), 0) AS SIGNED) AS total_wajib,
       CAST(COALESCE(SUM(CASE WHEN i.dibeli THEN i.harga * i.jumlah END), 0) AS SIGNED) AS total_dibeli,
       CAST(COUNT(i.id) AS SIGNED) AS jumlah_barang,
       CAST(COALESCE(SUM(i.dibeli), 0) AS SIGNED) AS jumlah_dibeli
FROM belanja_plan p
LEFT JOIN belanja_item i ON i.plan_id = p.id
WHERE p.id = ?
GROUP BY p.id;

-- name: LockBelanjaPlan :one
SELECT id, diarsip FROM belanja_plan WHERE id = ? FOR UPDATE;

-- name: CreateBelanjaPlan :execlastid
INSERT INTO belanja_plan (nama, budget) VALUES (?, ?);

-- name: UpdateBelanjaPlan :exec
UPDATE belanja_plan SET nama = ?, budget = ? WHERE id = ?;

-- name: SetArsipBelanjaPlan :exec
UPDATE belanja_plan SET diarsip = ? WHERE id = ?;

-- updated_at disentuh saat barang berubah supaya plan naik di urutan list.
-- name: TouchBelanjaPlan :exec
UPDATE belanja_plan SET updated_at = CURRENT_TIMESTAMP WHERE id = ?;

-- name: DeleteBelanjaPlan :execrows
DELETE FROM belanja_plan WHERE id = ?;

-- Wajib dulu lalu Opsional (urutan ENUM), dalam grup urut dibuat.
-- Kolom harus sama dengan GetBelanjaItem (row type dikonversi di service).
-- name: ListBelanjaItem :many
SELECT id, plan_id, nama, harga, jumlah, CAST(harga * jumlah AS SIGNED) AS subtotal, url, prioritas, catatan, dibeli
FROM belanja_item
WHERE plan_id = ?
ORDER BY prioritas, id;

-- name: GetBelanjaItem :one
SELECT id, plan_id, nama, harga, jumlah, CAST(harga * jumlah AS SIGNED) AS subtotal, url, prioritas, catatan, dibeli
FROM belanja_item
WHERE id = ?;

-- name: CreateBelanjaItem :execlastid
INSERT INTO belanja_item (plan_id, nama, harga, jumlah, url, prioritas, catatan) VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: UpdateBelanjaItem :exec
UPDATE belanja_item SET nama = ?, harga = ?, jumlah = ?, url = ?, prioritas = ?, catatan = ? WHERE id = ?;

-- name: SetDibeliBelanjaItem :exec
UPDATE belanja_item SET dibeli = ? WHERE id = ?;

-- name: DeleteBelanjaItem :exec
DELETE FROM belanja_item WHERE id = ?;
