-- name: ListKategoriByJenis :many
SELECT * FROM kategori WHERE jenis = ? ORDER BY nama;

-- name: GetKategori :one
SELECT * FROM kategori WHERE id = ?;

-- Dipakai saat mencatat transaksi: shared lock supaya jenis kategori tidak bisa
-- diganti sampai transaksi itu commit.
-- name: GetKategoriForShare :one
SELECT * FROM kategori WHERE id = ? FOR SHARE;

-- name: LockKategori :one
SELECT * FROM kategori WHERE id = ? FOR UPDATE;

-- name: CreateKategori :execlastid
INSERT INTO kategori (nama, jenis) VALUES (?, ?);

-- name: UpdateKategori :exec
UPDATE kategori SET nama = ?, jenis = ? WHERE id = ?;

-- name: DeleteKategori :exec
DELETE FROM kategori WHERE id = ?;

-- name: CountTransaksiKategori :one
SELECT COUNT(*) FROM transaksi WHERE kategori_id = ?;

-- Kategori "Penyesuaian saldo" (F26); shared lock seperti GetKategoriForShare.
-- name: GetKategoriByNamaForShare :one
SELECT * FROM kategori WHERE jenis = ? AND nama = ? FOR SHARE;
