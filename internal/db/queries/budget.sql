-- name: ListBudgetsUpTo :many
SELECT month, category_id, amount FROM budgets WHERE month <= ?;

-- name: GetBudget :one
SELECT amount FROM budgets WHERE month = ? AND category_id = ?;

-- name: UpsertBudget :exec
INSERT INTO budgets (month, category_id, amount) VALUES (?, ?, ?)
ON CONFLICT (month, category_id) DO UPDATE SET amount = excluded.amount;

-- name: DeleteBudget :exec
DELETE FROM budgets WHERE month = ? AND category_id = ?;

-- name: DeleteBudgetsForMonth :exec
DELETE FROM budgets WHERE month = ?;

-- name: CountNonZeroBudgets :one
SELECT COUNT(*) FROM budgets WHERE category_id = ? AND amount != 0;

-- name: ListRollovers :many
SELECT category_id, from_month, enabled FROM rollovers ORDER BY category_id, from_month;

-- name: UpsertRollover :exec
INSERT INTO rollovers (category_id, from_month, enabled) VALUES (?, ?, ?)
ON CONFLICT (category_id, from_month) DO UPDATE SET enabled = excluded.enabled;

-- name: DeleteRollover :exec
DELETE FROM rollovers WHERE category_id = ? AND from_month = ?;

-- name: DeleteRolloversAfter :exec
DELETE FROM rollovers WHERE category_id = ? AND from_month > ?;

-- name: DeleteRolloversForCategory :exec
DELETE FROM rollovers WHERE category_id = ?;

-- name: MonthlySpent :many
-- Per category and month, on-budget accounts only, before the given date.
SELECT CAST(t.category_id AS TEXT) AS category_id,
       CAST(substr(t.date, 1, 7) AS TEXT) AS month,
       CAST(SUM(t.amount) AS INTEGER) AS amount
FROM transactions t JOIN accounts a ON a.id = t.account_id
WHERE a.on_budget = 1 AND t.category_id IS NOT NULL AND t.date < ?
GROUP BY t.category_id, substr(t.date, 1, 7);

-- name: CountUncategorized :one
-- On-budget, no category, not a starting balance, not a transfer between two on-budget accounts.
SELECT COUNT(*) FROM transactions t
JOIN accounts a ON a.id = t.account_id AND a.on_budget = 1
LEFT JOIN transactions t2 ON t2.id = t.transfer_id
LEFT JOIN accounts a2 ON a2.id = t2.account_id
WHERE t.category_id IS NULL AND t.is_starting_balance = 0
  AND t.date >= sqlc.arg(start) AND t.date < sqlc.arg(end)
  AND NOT (t.transfer_id IS NOT NULL AND IFNULL(a2.on_budget, 0) = 1);

-- name: ListCategoryTransactions :many
SELECT t.id, t.date, t.amount, t.notes, p.name AS payee_name, a.name AS account_name
FROM transactions t
JOIN accounts a ON a.id = t.account_id AND a.on_budget = 1
LEFT JOIN payees p ON p.id = t.payee_id
WHERE t.category_id = sqlc.arg(category_id) AND t.date >= sqlc.arg(start) AND t.date < sqlc.arg(end)
ORDER BY t.date DESC, t.sort_order DESC, t.id;
