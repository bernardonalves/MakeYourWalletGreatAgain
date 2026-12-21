-- +goose Up
-- Accounts that earn interest: the bank's yearly gross rate (TANB) and withholding
-- tax, and how far the interest has been counted. counted_through moves in the same
-- database transaction that adds the interest, so no day is ever counted twice.
-- See docs/specs/interest-accounts.md.
CREATE TABLE interest (
  account_id      TEXT PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
  active          INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)),
  schedule        TEXT NOT NULL CHECK (schedule IN ('daily', 'monthly')),
  tanb            INTEGER NOT NULL CHECK (tanb BETWEEN 1 AND 100000),  -- thousandths of a percent: 2.5% is 2500
  tax             INTEGER NOT NULL CHECK (tax BETWEEN 0 AND 100000),   -- the same unit: 28% is 28000
  year_days       INTEGER NOT NULL CHECK (year_days IN (360, 365)),
  category_id     TEXT REFERENCES categories(id) ON DELETE SET NULL,
  card_id         TEXT REFERENCES cards(id) ON DELETE SET NULL,
  counted_through TEXT NOT NULL,                                      -- the last day already counted
  unpaid          INTEGER NOT NULL DEFAULT 0 CHECK (unpaid >= 0)      -- counted, not paid yet: millionths of a cent after tax
);

-- The category and the card end up on the account's transactions, so the same limits
-- apply: a category of the account's budget (none off budget), a card of the account.
-- +goose StatementBegin
CREATE TRIGGER interest_insert
BEFORE INSERT ON interest
WHEN (NEW.category_id IS NOT NULL
    AND (SELECT g.budget_id FROM categories c JOIN category_groups g ON g.id = c.group_id WHERE c.id = NEW.category_id)
      IS NOT (SELECT budget_id FROM accounts WHERE id = NEW.account_id))
  OR (NEW.card_id IS NOT NULL AND (SELECT account_id FROM cards WHERE id = NEW.card_id) IS NOT NEW.account_id)
BEGIN
  SELECT RAISE(ABORT, 'interest needs a category of the account''s budget and a card of the account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER interest_update
BEFORE UPDATE OF account_id, category_id, card_id ON interest
WHEN (NEW.category_id IS NOT NULL
    AND (SELECT g.budget_id FROM categories c JOIN category_groups g ON g.id = c.group_id WHERE c.id = NEW.category_id)
      IS NOT (SELECT budget_id FROM accounts WHERE id = NEW.account_id))
  OR (NEW.card_id IS NOT NULL AND (SELECT account_id FROM cards WHERE id = NEW.card_id) IS NOT NEW.account_id)
BEGIN
  SELECT RAISE(ABORT, 'interest needs a category of the account''s budget and a card of the account');
END;
-- +goose StatementEnd

-- +goose Down
DROP TABLE interest;
