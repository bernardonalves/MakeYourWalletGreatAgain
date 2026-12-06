-- name: ListPayees :many
SELECT * FROM payees ORDER BY name;

-- name: ListPayeesWithCounts :many
SELECT p.id, p.name, COUNT(t.id) AS transaction_count
FROM payees p LEFT JOIN transactions t ON t.payee_id = p.id
GROUP BY p.id
ORDER BY p.name;

-- name: GetPayee :one
SELECT * FROM payees WHERE id = ?;

-- name: GetPayeeByName :one
SELECT * FROM payees WHERE name = ?;

-- name: CreatePayee :exec
INSERT INTO payees (id, name) VALUES (?, ?);

-- name: RenamePayee :exec
UPDATE payees SET name = ? WHERE id = ?;

-- name: ReassignPayee :exec
UPDATE transactions SET payee_id = sqlc.arg(to_id) WHERE payee_id = sqlc.arg(from_id);

-- name: DeletePayee :exec
DELETE FROM payees WHERE id = ?;

-- name: CountTransactionsForPayee :one
SELECT COUNT(*) FROM transactions WHERE payee_id = ?;
