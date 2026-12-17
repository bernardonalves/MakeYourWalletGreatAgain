-- name: LockAccountTransactions :execrows
UPDATE transactions SET cleared = 1, reconciled = 1 WHERE account_id = ? AND reconciled = 0;

-- name: UnlockTransaction :exec
UPDATE transactions SET reconciled = 0 WHERE id = ?;

-- name: UnlockAccountTransactions :exec
UPDATE transactions SET reconciled = 0 WHERE account_id = ?;

-- name: CountLockedTransactions :one
SELECT COUNT(*) FROM transactions WHERE account_id = ? AND reconciled = 1;

-- name: CreateReconciliation :exec
INSERT INTO reconciliations (id, account_id, reconciled_on, balance, locked, created_by) VALUES (?, ?, ?, ?, ?, ?);

-- name: LastReconciliation :one
-- Ids are UUIDv7, so the highest is the latest.
SELECT reconciled_on, balance, locked FROM reconciliations WHERE account_id = ? ORDER BY id DESC LIMIT 1;
