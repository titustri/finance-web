-- name: GetTransaksi :one
SELECT * FROM transaksi WHERE id = ?;

-- name: LockTransaksi :one
SELECT * FROM transaksi WHERE id = ? FOR UPDATE;

-- name: CreateTransaksi :execlastid
INSERT INTO transaksi (jenis, rekening_id, rekening_tujuan_id, kategori_id, jumlah, biaya_admin, tanggal, catatan)
VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdateTransaksi :exec
UPDATE transaksi
SET rekening_id = ?, rekening_tujuan_id = ?, kategori_id = ?, jumlah = ?, biaya_admin = ?, tanggal = ?, catatan = ?
WHERE id = ?;

-- name: DeleteTransaksi :exec
DELETE FROM transaksi WHERE id = ?;

-- name: GetTransaksiItem :one
SELECT t.id, t.jenis, t.tanggal, t.jumlah, t.biaya_admin, t.catatan,
       r.nama_bank, r.nama_rekening,
       rt.nama_bank AS nama_bank_tujuan, rt.nama_rekening AS nama_rekening_tujuan,
       k.nama AS nama_kategori
FROM transaksi t
JOIN rekening r ON r.id = t.rekening_id
LEFT JOIN rekening rt ON rt.id = t.rekening_tujuan_id
LEFT JOIN kategori k ON k.id = t.kategori_id
WHERE t.id = ?;

-- Filter opsional (NULL = tidak difilter). Filter rekening juga mencakup transfer masuk.
-- q (F27) dari service: '%' + kata ter-escape (\ % _) + '%', jadi cocok sebagian secara harfiah.
-- WHERE harus sama dengan CountTransaksi.
-- name: ListTransaksi :many
SELECT t.id, t.jenis, t.tanggal, t.jumlah, t.biaya_admin, t.catatan,
       r.nama_bank, r.nama_rekening,
       rt.nama_bank AS nama_bank_tujuan, rt.nama_rekening AS nama_rekening_tujuan,
       k.nama AS nama_kategori
FROM transaksi t
JOIN rekening r ON r.id = t.rekening_id
LEFT JOIN rekening rt ON rt.id = t.rekening_tujuan_id
LEFT JOIN kategori k ON k.id = t.kategori_id
WHERE (sqlc.narg('rekening_id') IS NULL OR t.rekening_id = sqlc.narg('rekening_id') OR t.rekening_tujuan_id = sqlc.narg('rekening_id'))
  AND (sqlc.narg('jenis') IS NULL OR t.jenis = sqlc.narg('jenis'))
  AND (sqlc.narg('kategori_id') IS NULL OR t.kategori_id = sqlc.narg('kategori_id'))
  AND (sqlc.narg('dari') IS NULL OR t.tanggal >= sqlc.narg('dari'))
  AND (sqlc.narg('sampai') IS NULL OR t.tanggal <= sqlc.narg('sampai'))
  AND (sqlc.narg('q') IS NULL OR t.catatan LIKE sqlc.narg('q') ESCAPE '\\')
ORDER BY t.tanggal DESC, t.id DESC
LIMIT ? OFFSET ?;

-- name: CountTransaksi :one
SELECT COUNT(*)
FROM transaksi t
WHERE (sqlc.narg('rekening_id') IS NULL OR t.rekening_id = sqlc.narg('rekening_id') OR t.rekening_tujuan_id = sqlc.narg('rekening_id'))
  AND (sqlc.narg('jenis') IS NULL OR t.jenis = sqlc.narg('jenis'))
  AND (sqlc.narg('kategori_id') IS NULL OR t.kategori_id = sqlc.narg('kategori_id'))
  AND (sqlc.narg('dari') IS NULL OR t.tanggal >= sqlc.narg('dari'))
  AND (sqlc.narg('sampai') IS NULL OR t.tanggal <= sqlc.narg('sampai'))
  AND (sqlc.narg('q') IS NULL OR t.catatan LIKE sqlc.narg('q') ESCAPE '\\');

-- name: ListTransaksiUntukDuplikat :many
-- Cek duplikat import F15: dicocokkan di Go (tanggal, jenis, rekening, kategori, jumlah, catatan).
SELECT tanggal, jenis, rekening_id, kategori_id, jumlah, catatan
FROM transaksi
WHERE jenis IN ('pemasukan', 'pengeluaran') AND tanggal BETWEEN sqlc.arg(dari) AND sqlc.arg(sampai);

-- Hapus massal F18: rentang [dari, sampai) dan rekening opsional (asal atau tujuan, sama dengan filter F7).
-- WHERE CountTransaksiMassal & DeleteTransaksiMassal harus sama.
-- name: CountTransaksiMassal :one
SELECT COUNT(*)
FROM transaksi
WHERE (sqlc.narg('dari') IS NULL OR tanggal >= sqlc.narg('dari'))
  AND (sqlc.narg('sampai') IS NULL OR tanggal < sqlc.narg('sampai'))
  AND (sqlc.narg('rekening_id') IS NULL OR rekening_id = sqlc.narg('rekening_id') OR rekening_tujuan_id = sqlc.narg('rekening_id'));

-- name: DeleteTransaksiMassal :execrows
DELETE FROM transaksi
WHERE (sqlc.narg('dari') IS NULL OR tanggal >= sqlc.narg('dari'))
  AND (sqlc.narg('sampai') IS NULL OR tanggal < sqlc.narg('sampai'))
  AND (sqlc.narg('rekening_id') IS NULL OR rekening_id = sqlc.narg('rekening_id') OR rekening_tujuan_id = sqlc.narg('rekening_id'));

-- name: ListBulanTransaksi :many
-- Pilihan bulan di modal hapus massal: hanya bulan yang punya transaksi, terbaru dulu.
SELECT DISTINCT CAST(EXTRACT(YEAR_MONTH FROM tanggal) AS SIGNED) AS bulan
FROM transaksi
ORDER BY bulan DESC;
