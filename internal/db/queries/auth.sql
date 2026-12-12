-- name: CreateUser :one
INSERT INTO users (username, password_hash, created_at) VALUES (?, ?, ?)
RETURNING id;

-- name: GetUserByUsername :one
SELECT * FROM users WHERE username = ?;

-- name: CreateSession :exec
INSERT INTO sessions (token_hash, user_id, expires_at) VALUES (?, ?, ?);

-- name: GetSessionUser :one
SELECT u.id, u.username
FROM sessions s JOIN users u ON u.id = s.user_id
WHERE s.token_hash = ? AND s.expires_at > ?;

-- name: DeleteSession :exec
DELETE FROM sessions WHERE token_hash = ?;

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions WHERE expires_at <= ?;

-- name: CreateAPIToken :exec
INSERT INTO api_tokens (name, token_hash, created_at) VALUES (?, ?, ?);

-- name: GetAPITokenByHash :one
SELECT id, name FROM api_tokens WHERE token_hash = ?;

-- name: TouchAPIToken :exec
UPDATE api_tokens SET last_used_at = ? WHERE id = ?;

-- name: DeleteAPIToken :execrows
DELETE FROM api_tokens WHERE name = ?;

-- name: GetUserPasswordHash :one
SELECT password_hash FROM users WHERE id = ?;

-- name: SetUserPassword :exec
UPDATE users SET password_hash = ? WHERE id = ?;

-- name: DeleteOtherSessions :exec
DELETE FROM sessions WHERE user_id = ? AND token_hash != ?;
