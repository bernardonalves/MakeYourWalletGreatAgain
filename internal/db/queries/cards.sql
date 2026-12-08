-- name: ListAccountCards :many
SELECT * FROM cards WHERE account_id = ? ORDER BY name;

-- name: ListOpenCards :many
SELECT c.* FROM cards c JOIN accounts a ON a.id = c.account_id AND a.closed = 0
ORDER BY c.name;

-- name: GetCard :one
SELECT * FROM cards WHERE id = ?;

-- name: CreateCard :exec
INSERT INTO cards (id, account_id, name) VALUES (?, ?, ?);

-- name: RenameCard :exec
UPDATE cards SET name = ? WHERE id = ?;

-- name: DeleteCard :exec
DELETE FROM cards WHERE id = ?;

-- name: SetCardBalance :exec
UPDATE cards SET balance = ? WHERE id = ?;

-- name: AddToCardBalance :exec
UPDATE cards SET balance = balance + sqlc.arg(delta) WHERE id = sqlc.arg(id);
