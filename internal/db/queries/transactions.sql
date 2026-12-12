-- name: GetTransaction :one
SELECT * FROM transactions WHERE id = ?;

-- name: ListRegister :many
SELECT t.id, t.date, t.amount, t.notes, t.cleared, t.reconciled, t.transfer_id,
       t.payee_id, p.name AS payee_name,
       t.category_id, c.name AS category_name,
       ta.id AS transfer_account_id, ta.name AS transfer_account_name,
       cd.name AS card_name, fu.username AS for_name
FROM transactions t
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
       cd.name AS card_name, fu.username AS for_name
FROM transactions t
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
