-- name: ListPeople :many
SELECT p.id, p.name, CAST(COUNT(t.id) AS INTEGER) AS transaction_count
FROM people p LEFT JOIN transactions t ON t.person_id = p.id
GROUP BY p.id
ORDER BY p.sort_order;

-- name: GetPerson :one
SELECT * FROM people WHERE id = ?;

-- name: CreatePerson :exec
INSERT INTO people (id, name, sort_order) VALUES (?, ?, ?);

-- name: RenamePerson :exec
UPDATE people SET name = ? WHERE id = ?;

-- name: DeletePerson :exec
DELETE FROM people WHERE id = ?;

-- name: CountTransactionsForPerson :one
SELECT COUNT(*) FROM transactions WHERE person_id = ?;
