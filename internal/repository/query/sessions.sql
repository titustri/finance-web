-- name: CreateSession :exec
INSERT INTO sessions (token_hash, expires_at, created_at) VALUES (?, ?, ?);

-- name: GetSessionExpiry :one
SELECT expires_at FROM sessions WHERE token_hash = ? AND expires_at > ?;

-- name: DeleteSession :exec
DELETE FROM sessions WHERE token_hash = ?;

-- name: DeleteExpiredSessions :execrows
DELETE FROM sessions WHERE expires_at <= ?;

-- name: DeleteSessionsKecuali :exec
DELETE FROM sessions WHERE token_hash <> ?;

-- name: DeleteAllSessions :exec
DELETE FROM sessions;
