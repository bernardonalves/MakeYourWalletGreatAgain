-- name: CreateUser :one
INSERT INTO users (username, password_hash, created_at, is_admin) VALUES (?, ?, ?, ?)
RETURNING id;

-- name: CountUsers :one
SELECT COUNT(*) FROM users;

-- name: ListUsers :many
SELECT id, username, is_admin, active FROM users ORDER BY id;

-- name: GetUser :one
SELECT id, username, is_admin, active FROM users WHERE id = ?;

-- name: RenameUser :exec
UPDATE users SET username = ? WHERE id = ?;

-- name: SetUserActive :exec
UPDATE users SET active = ? WHERE id = ?;

-- name: DeleteUserSessions :exec
DELETE FROM sessions WHERE user_id = ?;

-- name: GetUserByUsername :one
SELECT * FROM users WHERE username = ?;

-- name: CreateSession :exec
INSERT INTO sessions (token_hash, user_id, expires_at) VALUES (?, ?, ?);

-- name: GetSessionUser :one
-- A deactivated user's sessions count as none.
SELECT u.id, u.username, u.is_admin, u.active
FROM sessions s JOIN users u ON u.id = s.user_id
WHERE s.token_hash = ? AND s.expires_at > ? AND u.active = 1;

-- name: DeleteSession :exec
DELETE FROM sessions WHERE token_hash = ?;

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions WHERE expires_at <= ?;

-- name: CreateAPIToken :exec
INSERT INTO api_tokens (user_id, name, token_hash, created_at) VALUES (?, ?, ?, ?);

-- name: GetAPITokenByHash :one
SELECT t.id, t.name, u.id AS user_id, u.username, u.is_admin, u.active
FROM api_tokens t JOIN users u ON u.id = t.user_id
WHERE t.token_hash = ?;

-- name: TouchAPIToken :exec
UPDATE api_tokens SET last_used_at = ? WHERE id = ?;

-- name: DeleteAPIToken :execrows
DELETE FROM api_tokens WHERE user_id = ? AND name = ?;

-- name: DeleteUserAPITokens :exec
DELETE FROM api_tokens WHERE user_id = ?;

-- name: ListAPITokens :many
SELECT name, created_at, last_used_at FROM api_tokens WHERE user_id = ? ORDER BY created_at, name;

-- name: GetUsername :one
SELECT username FROM users WHERE id = ?;

-- name: GetUserPasswordHash :one
SELECT password_hash FROM users WHERE id = ?;

-- name: SetUserPassword :exec
UPDATE users SET password_hash = ? WHERE id = ?;

-- name: DeleteOtherSessions :exec
DELETE FROM sessions WHERE user_id = ? AND token_hash != ?;
