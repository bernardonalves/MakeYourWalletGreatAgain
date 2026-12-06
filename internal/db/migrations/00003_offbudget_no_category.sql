-- +goose Up
-- Transactions in off-budget accounts never have a category. The ledger already
-- clears it; these triggers make the database refuse it too.
UPDATE transactions SET category_id = NULL
WHERE category_id IS NOT NULL
  AND account_id IN (SELECT id FROM accounts WHERE on_budget = 0);

-- +goose StatementBegin
CREATE TRIGGER transactions_offbudget_no_category_insert
BEFORE INSERT ON transactions
WHEN NEW.category_id IS NOT NULL
  AND (SELECT on_budget FROM accounts WHERE id = NEW.account_id) = 0
BEGIN
  SELECT RAISE(ABORT, 'off-budget transactions cannot have a category');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER transactions_offbudget_no_category_update
BEFORE UPDATE OF category_id, account_id ON transactions
WHEN NEW.category_id IS NOT NULL
  AND (SELECT on_budget FROM accounts WHERE id = NEW.account_id) = 0
BEGIN
  SELECT RAISE(ABORT, 'off-budget transactions cannot have a category');
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER transactions_offbudget_no_category_update;
DROP TRIGGER transactions_offbudget_no_category_insert;
