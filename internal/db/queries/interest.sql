-- name: GetInterest :one
SELECT * FROM interest WHERE account_id = ?;

-- name: ListInterestAccounts :many
-- The open accounts with interest on.
SELECT a.id, a.name FROM interest i JOIN accounts a ON a.id = i.account_id
WHERE i.active = 1 AND a.closed = 0
ORDER BY a.sort_order, a.name;

-- name: SaveInterest :exec
INSERT INTO interest (account_id, active, schedule, tanb, tax, year_days, category_id, card_id, counted_through, unpaid)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (account_id) DO UPDATE SET
  active = excluded.active, schedule = excluded.schedule, tanb = excluded.tanb, tax = excluded.tax,
  year_days = excluded.year_days, category_id = excluded.category_id, card_id = excluded.card_id,
  counted_through = excluded.counted_through, unpaid = excluded.unpaid;

-- name: TurnOffInterest :exec
-- Keeps the values typed; what was counted but not paid is dropped.
UPDATE interest SET active = 0, unpaid = 0 WHERE account_id = ?;

-- name: SetInterestCounted :exec
UPDATE interest SET counted_through = ?, unpaid = ? WHERE account_id = ?;

-- name: GetBalanceOn :one
-- An account's balance at the end of a day.
SELECT CAST(IFNULL(SUM(amount), 0) AS INTEGER) FROM transactions WHERE account_id = ? AND date <= ?;

-- name: ListDailyChanges :many
-- How much an account's balance changed on each day after one date and up to another.
SELECT date, CAST(SUM(amount) AS INTEGER) AS amount FROM transactions
WHERE account_id = sqlc.arg(account_id) AND date > sqlc.arg(after) AND date <= sqlc.arg(through)
GROUP BY date;
