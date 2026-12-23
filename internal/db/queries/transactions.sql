-- name: GetTransaction :one
SELECT * FROM transactions WHERE id = ?;

-- name: ListRegister :many
SELECT t.id, t.date, t.amount, t.notes, t.cleared, t.reconciled, t.transfer_id,
       t.payee_id, p.name AS payee_name,
       t.category_id, c.name AS category_name,
       ta.id AS transfer_account_id, ta.name AS transfer_account_name,
       cd.name AS card_name, fu.username AS for_name,
       a.id AS account_id, a.name AS account_name
FROM transactions t
JOIN accounts a ON a.id = t.account_id
LEFT JOIN payees p ON p.id = t.payee_id
LEFT JOIN categories c ON c.id = t.category_id
LEFT JOIN cards cd ON cd.id = t.card_id
LEFT JOIN users fu ON fu.id = t.for_user_id
LEFT JOIN transactions t2 ON t2.id = t.transfer_id
LEFT JOIN accounts ta ON ta.id = t2.account_id
WHERE t.account_id = ?
ORDER BY t.date DESC, t.is_starting_balance, t.sort_order DESC, t.id
LIMIT ? OFFSET ?;

-- name: GetRegisterRow :one
SELECT t.id, t.date, t.amount, t.notes, t.cleared, t.reconciled, t.transfer_id,
       t.payee_id, p.name AS payee_name,
       t.category_id, c.name AS category_name,
       ta.id AS transfer_account_id, ta.name AS transfer_account_name,
       cd.name AS card_name, fu.username AS for_name,
       a.id AS account_id, a.name AS account_name
FROM transactions t
JOIN accounts a ON a.id = t.account_id
LEFT JOIN payees p ON p.id = t.payee_id
LEFT JOIN categories c ON c.id = t.category_id
LEFT JOIN cards cd ON cd.id = t.card_id
LEFT JOIN users fu ON fu.id = t.for_user_id
LEFT JOIN transactions t2 ON t2.id = t.transfer_id
LEFT JOIN accounts ta ON ta.id = t2.account_id
WHERE t.id = ?;

-- name: CountByDateAmount :many
-- How many transactions an account has per date and amount, to skip imported rows already there.
SELECT date, amount, COUNT(*) AS n FROM transactions WHERE account_id = ? GROUP BY date, amount;

-- name: ListTransferMatches :many
-- An account's transactions that could be the other leg of a transfer a rule makes.
SELECT * FROM transactions
WHERE account_id = ? AND date = ? AND amount = ? AND transfer_id IS NULL AND is_starting_balance = 0;

-- name: CountRegister :one
SELECT COUNT(*) FROM transactions WHERE account_id = ?;

-- name: InsertTransaction :exec
INSERT INTO transactions (
  id, account_id, date, amount, payee_id, category_id, notes,
  transfer_id, cleared, reconciled, is_starting_balance, sort_order, card_id,
  for_user_id, created_by
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdateTransaction :exec
UPDATE transactions
SET account_id = ?, date = ?, amount = ?, payee_id = ?, category_id = ?, notes = ?, cleared = ?, transfer_id = ?, card_id = ?, for_user_id = ?
WHERE id = ?;

-- name: SetTransactionCleared :exec
UPDATE transactions SET cleared = ? WHERE id = ?;

-- name: DeleteTransaction :exec
DELETE FROM transactions WHERE id = ?;

-- The combined view: every transaction of one budget's accounts. Each filter applies when
-- its any_ flag is 1: who is any of user_ids, or shared (no who, and not a transfer
-- or a starting balance); the category is in any of group_ids or category_ids, or
-- uncategorized (the budget's rule: no category, not a starting balance, not a
-- transfer between two accounts of the same budget). The id lists are JSON arrays, read with
-- json_each; sqlc.slice binds out of order next to LIMIT and OFFSET. CountOnBudgetRegister
-- repeats the same WHERE.

-- name: ListOnBudgetRegister :many
SELECT t.id, t.date, t.amount, t.notes, t.cleared, t.reconciled, t.transfer_id,
       t.payee_id, p.name AS payee_name,
       t.category_id, c.name AS category_name,
       ta.id AS transfer_account_id, ta.name AS transfer_account_name,
       cd.name AS card_name, fu.username AS for_name,
       a.id AS account_id, a.name AS account_name
FROM transactions t
JOIN accounts a ON a.id = t.account_id AND a.budget_id = sqlc.arg(budget_id)
LEFT JOIN payees p ON p.id = t.payee_id
LEFT JOIN categories c ON c.id = t.category_id
LEFT JOIN cards cd ON cd.id = t.card_id
LEFT JOIN users fu ON fu.id = t.for_user_id
LEFT JOIN transactions t2 ON t2.id = t.transfer_id
LEFT JOIN accounts ta ON ta.id = t2.account_id
WHERE (CAST(sqlc.arg(any_who) AS INTEGER) = 0
       OR (CAST(sqlc.arg(shared) AS INTEGER) = 1 AND t.for_user_id IS NULL AND t.transfer_id IS NULL AND t.is_starting_balance = 0)
       OR t.for_user_id IN (SELECT value FROM json_each(CAST(sqlc.arg(user_ids) AS TEXT))))
  AND (CAST(sqlc.arg(any_category) AS INTEGER) = 0
       OR c.group_id IN (SELECT value FROM json_each(CAST(sqlc.arg(group_ids) AS TEXT)))
       OR t.category_id IN (SELECT value FROM json_each(CAST(sqlc.arg(category_ids) AS TEXT)))
       OR (CAST(sqlc.arg(uncategorized) AS INTEGER) = 1 AND t.category_id IS NULL AND t.is_starting_balance = 0
           AND NOT (t.transfer_id IS NOT NULL AND ta.budget_id IS a.budget_id)))
ORDER BY t.date DESC, t.is_starting_balance, t.sort_order DESC, t.id
LIMIT sqlc.arg(lim) OFFSET sqlc.arg(off);

-- name: CountOnBudgetRegister :one
SELECT COUNT(*) AS n, CAST(IFNULL(SUM(t.amount), 0) AS INTEGER) AS total
FROM transactions t
JOIN accounts a ON a.id = t.account_id AND a.budget_id = sqlc.arg(budget_id)
LEFT JOIN categories c ON c.id = t.category_id
LEFT JOIN transactions t2 ON t2.id = t.transfer_id
LEFT JOIN accounts ta ON ta.id = t2.account_id
WHERE (CAST(sqlc.arg(any_who) AS INTEGER) = 0
       OR (CAST(sqlc.arg(shared) AS INTEGER) = 1 AND t.for_user_id IS NULL AND t.transfer_id IS NULL AND t.is_starting_balance = 0)
       OR t.for_user_id IN (SELECT value FROM json_each(CAST(sqlc.arg(user_ids) AS TEXT))))
  AND (CAST(sqlc.arg(any_category) AS INTEGER) = 0
       OR c.group_id IN (SELECT value FROM json_each(CAST(sqlc.arg(group_ids) AS TEXT)))
       OR t.category_id IN (SELECT value FROM json_each(CAST(sqlc.arg(category_ids) AS TEXT)))
       OR (CAST(sqlc.arg(uncategorized) AS INTEGER) = 1 AND t.category_id IS NULL AND t.is_starting_balance = 0
           AND NOT (t.transfer_id IS NOT NULL AND ta.budget_id IS a.budget_id)));
