-- name: ListRekening :many
SELECT * FROM rekening ORDER BY nama_bank, nama_rekening, id;

-- name: GetRekening :one
SELECT * FROM rekening WHERE id = ?;

-- name: LockRekening :many
SELECT * FROM rekening WHERE id IN (sqlc.slice('ids')) ORDER BY id FOR UPDATE;

-- name: CreateRekening :execlastid
INSERT INTO rekening (nama_bank, nama_rekening, saldo_awal) VALUES (?, ?, ?);

-- name: UpdateRekening :exec
UPDATE rekening SET nama_bank = ?, nama_rekening = ?, saldo_awal = ? WHERE id = ?;

-- name: DeleteRekening :exec
DELETE FROM rekening WHERE id = ?;

-- name: CountTransaksiRekening :one
SELECT COUNT(*) FROM transaksi WHERE rekening_id = sqlc.arg(id) OR rekening_tujuan_id = CAST(sqlc.arg(id) AS SIGNED);

-- Rumus saldo: docs/architecture.md bagian "Perhitungan & Aturan Saldo".
-- name: GetSaldoRekening :one
SELECT CAST(
    r.saldo_awal
    + COALESCE((SELECT SUM(t.jumlah) FROM transaksi t WHERE t.jenis = 'pemasukan' AND t.rekening_id = r.id), 0)
    - COALESCE((SELECT SUM(t.jumlah) FROM transaksi t WHERE t.jenis = 'pengeluaran' AND t.rekening_id = r.id), 0)
    - COALESCE((SELECT SUM(t.jumlah + t.biaya_admin) FROM transaksi t WHERE t.jenis = 'transfer' AND t.rekening_id = r.id), 0)
    + COALESCE((SELECT SUM(t.jumlah) FROM transaksi t WHERE t.jenis = 'transfer' AND t.rekening_tujuan_id = r.id), 0)
    AS SIGNED) AS saldo
FROM rekening r
WHERE r.id = ?;

-- Rumus sama dengan GetSaldoRekening (TestRumusSaldo mengecek keduanya).
-- name: ListSaldoRekening :many
SELECT r.id, r.nama_bank, r.nama_rekening, CAST(
    r.saldo_awal
    + COALESCE((SELECT SUM(t.jumlah) FROM transaksi t WHERE t.jenis = 'pemasukan' AND t.rekening_id = r.id), 0)
    - COALESCE((SELECT SUM(t.jumlah) FROM transaksi t WHERE t.jenis = 'pengeluaran' AND t.rekening_id = r.id), 0)
    - COALESCE((SELECT SUM(t.jumlah + t.biaya_admin) FROM transaksi t WHERE t.jenis = 'transfer' AND t.rekening_id = r.id), 0)
    + COALESCE((SELECT SUM(t.jumlah) FROM transaksi t WHERE t.jenis = 'transfer' AND t.rekening_tujuan_id = r.id), 0)
    AS SIGNED) AS saldo
FROM rekening r
ORDER BY r.nama_bank, r.nama_rekening, r.id;
