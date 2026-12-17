-- name: ListAccountsWithBalances :many
SELECT a.id, a.name, a.on_budget, a.closed, a.budget_id,
       CAST(IFNULL(SUM(t.amount), 0) AS INTEGER) AS balance,
       CAST(IFNULL(SUM(CASE WHEN t.cleared = 1 THEN t.amount END), 0) AS INTEGER) AS cleared_balance
FROM accounts a
LEFT JOIN transactions t ON t.account_id = a.id
GROUP BY a.id
ORDER BY a.closed, a.sort_order, a.name;

-- name: GetAccount :one
SELECT * FROM accounts WHERE id = ?;

-- name: GetAccountByName :one
SELECT * FROM accounts WHERE name = ?;

-- name: GetAccountBalance :one
SELECT CAST(IFNULL(SUM(amount), 0) AS INTEGER) AS balance,
       CAST(IFNULL(SUM(CASE WHEN cleared = 1 THEN amount END), 0) AS INTEGER) AS cleared_balance
FROM transactions WHERE account_id = ?;

-- name: CountAccounts :one
SELECT COUNT(*) FROM accounts;

-- name: NextAccountSortOrder :one
SELECT CAST(IFNULL(MAX(sort_order), 0) + 1 AS REAL) FROM accounts;

-- name: CreateAccount :exec
INSERT INTO accounts (id, name, on_budget, budget_id, closed, sort_order) VALUES (?, ?, ?, ?, ?, ?);

-- name: RenameAccount :exec
UPDATE accounts SET name = ? WHERE id = ?;

-- name: SetAccountClosed :exec
UPDATE accounts SET closed = ? WHERE id = ?;

-- name: CountAccountTransactions :one
SELECT COUNT(*) FROM transactions WHERE account_id = ?;

-- name: ListAccountTransfers :many
-- The account's transfer legs and the other leg of each, in another account.
SELECT id, CAST(transfer_id AS TEXT) AS other_id
FROM transactions WHERE account_id = ? AND transfer_id IS NOT NULL;

-- name: DetachTransfer :exec
-- Turns a transfer leg into a plain transaction paid to payee_id.
UPDATE transactions SET transfer_id = NULL, payee_id = ? WHERE id = ?;

-- name: DeleteAccountTransactions :exec
DELETE FROM transactions WHERE account_id = ?;

-- name: DeleteAccountCards :exec
DELETE FROM cards WHERE account_id = ?;

-- name: DeleteAccount :exec
DELETE FROM accounts WHERE id = ?;
