-- name: ListBudgets :many
SELECT * FROM budgets ORDER BY closed, sort_order, name;

-- name: GetBudget :one
SELECT * FROM budgets WHERE id = ?;

-- name: NextBudgetSortOrder :one
SELECT CAST(IFNULL(MAX(sort_order), 0) + 1 AS REAL) FROM budgets;

-- name: CreateBudget :exec
INSERT INTO budgets (id, name, sort_order) VALUES (?, ?, ?);

-- name: RenameBudget :exec
UPDATE budgets SET name = ? WHERE id = ?;

-- name: SetBudgetSortOrder :exec
UPDATE budgets SET sort_order = ? WHERE id = ?;

-- name: SetBudgetClosed :exec
UPDATE budgets SET closed = ? WHERE id = ?;

-- name: SetBudgetBudgeting :exec
UPDATE budgets SET budgeting = ? WHERE id = ?;

-- name: CountOpenBudgetAccounts :one
SELECT COUNT(*) FROM accounts WHERE budget_id = ? AND closed = 0;

-- name: CountOpenBudgets :one
SELECT COUNT(*) FROM budgets WHERE closed = 0;
