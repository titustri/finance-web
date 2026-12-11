-- name: AnalitikHarian :many
-- Pengeluaran harian = pengeluaran + biaya admin transfer; jumlah pokok transfer tidak dihitung (PRD F14).
SELECT tanggal,
       CAST(SUM(CASE WHEN jenis = 'pemasukan' THEN jumlah ELSE 0 END) AS SIGNED) AS pemasukan,
       CAST(SUM(CASE WHEN jenis = 'pengeluaran' THEN jumlah ELSE 0 END) AS SIGNED) AS pengeluaran,
       CAST(SUM(CASE WHEN jenis = 'transfer' THEN biaya_admin ELSE 0 END) AS SIGNED) AS biaya_admin
FROM transaksi
WHERE tanggal >= sqlc.arg(dari) AND tanggal < sqlc.arg(sampai)
GROUP BY tanggal
ORDER BY tanggal;

-- name: AnalitikRankingKategori :many
SELECT k.id, k.nama, CAST(SUM(t.jumlah) AS SIGNED) AS total
FROM transaksi t
JOIN kategori k ON k.id = t.kategori_id
WHERE t.jenis = 'pengeluaran' AND t.tanggal >= sqlc.arg(dari) AND t.tanggal < sqlc.arg(sampai)
GROUP BY k.id, k.nama
ORDER BY total DESC, k.nama;

-- name: AnalitikTrenKategori :many
SELECT CAST(EXTRACT(YEAR_MONTH FROM tanggal) AS SIGNED) AS bulan, CAST(SUM(jumlah) AS SIGNED) AS total
FROM transaksi
WHERE jenis = 'pengeluaran' AND kategori_id = sqlc.arg(kategori_id)
  AND tanggal >= sqlc.arg(dari) AND tanggal < sqlc.arg(sampai)
GROUP BY bulan
ORDER BY bulan;

-- name: HeatmapPengeluaran :many
-- Definisi pengeluaran sama dengan F14: pengeluaran + biaya admin transfer (kategori_id 0); pokok transfer tidak dihitung.
SELECT CAST(COALESCE(t.kategori_id, 0) AS SIGNED) AS kategori_id,
       k.nama,
       CAST(MONTH(t.tanggal) AS SIGNED) AS bulan,
       CAST(SUM(CASE WHEN t.jenis = 'pengeluaran' THEN t.jumlah ELSE t.biaya_admin END) AS SIGNED) AS total
FROM transaksi t
LEFT JOIN kategori k ON k.id = t.kategori_id
WHERE (t.jenis = 'pengeluaran' OR (t.jenis = 'transfer' AND t.biaya_admin > 0))
  AND t.tanggal >= sqlc.arg(dari) AND t.tanggal < sqlc.arg(sampai)
GROUP BY t.kategori_id, k.nama, bulan;

-- name: AnalitikSurplusBulanan :many
-- Definisi pengeluaran sama dengan F14: pengeluaran + biaya admin transfer; pokok transfer tidak dihitung (PRD F21).
SELECT CAST(EXTRACT(YEAR_MONTH FROM tanggal) AS SIGNED) AS bulan,
       CAST(SUM(CASE WHEN jenis = 'pemasukan' THEN jumlah ELSE 0 END) AS SIGNED) AS pemasukan,
       CAST(SUM(CASE WHEN jenis = 'pengeluaran' THEN jumlah WHEN jenis = 'transfer' THEN biaya_admin ELSE 0 END) AS SIGNED) AS pengeluaran
FROM transaksi
WHERE tanggal >= sqlc.arg(dari) AND tanggal < sqlc.arg(sampai)
GROUP BY bulan
ORDER BY bulan;
