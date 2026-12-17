-- +goose Up
-- Reconciling checks an account against what the bank and the card apps show; a
-- match clears and locks every transaction (transactions.reconciled) and is recorded
-- here. A locked transaction's amount, account, date and cleared flag can't change,
-- and it can't be deleted, until it is unlocked. See docs/specs/phase-3.md.
CREATE TABLE reconciliations (
  id            TEXT PRIMARY KEY,
  account_id    TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
  reconciled_on TEXT NOT NULL,
  balance       INTEGER NOT NULL,
  locked        INTEGER NOT NULL,
  created_by    INTEGER REFERENCES users(id)
);
CREATE INDEX reconciliations_account ON reconciliations(account_id);

-- +goose StatementBegin
CREATE TRIGGER transactions_locked_update
BEFORE UPDATE OF amount, account_id, date, cleared ON transactions
WHEN OLD.reconciled = 1 AND NEW.reconciled = 1
  AND (NEW.amount IS NOT OLD.amount OR NEW.account_id IS NOT OLD.account_id
    OR NEW.date IS NOT OLD.date OR NEW.cleared IS NOT OLD.cleared)
BEGIN
  SELECT RAISE(ABORT, 'this transaction is locked; unlock it first');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER transactions_locked_delete
BEFORE DELETE ON transactions
WHEN OLD.reconciled = 1
BEGIN
  SELECT RAISE(ABORT, 'this transaction is locked; unlock it first');
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER transactions_locked_delete;
DROP TRIGGER transactions_locked_update;
DROP TABLE reconciliations;
