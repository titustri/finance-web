-- name: GetAkun :one
SELECT username, password_hash FROM akun WHERE id = 1;

-- name: GetAkunForUpdate :one
SELECT username, password_hash FROM akun WHERE id = 1 FOR UPDATE;

-- name: CreateAkun :exec
INSERT INTO akun (id, username, password_hash) VALUES (1, ?, ?);

-- name: UpdateAkun :exec
UPDATE akun SET username = ?, password_hash = ? WHERE id = 1;
