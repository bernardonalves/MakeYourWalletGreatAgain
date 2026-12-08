-- +goose Up
-- A card holds part of its account's balance. The balance is stored and moved by
-- the ledger; the triggers only guard which card a transaction may name.
CREATE TABLE cards (
  id         TEXT PRIMARY KEY,
  account_id TEXT NOT NULL REFERENCES accounts(id),
  name       TEXT NOT NULL COLLATE NOCASE,
  balance    INTEGER NOT NULL DEFAULT 0,
  UNIQUE (account_id, name)
);
ALTER TABLE transactions ADD COLUMN card_id TEXT REFERENCES cards(id) ON DELETE SET NULL;
CREATE INDEX transactions_card ON transactions(card_id) WHERE card_id IS NOT NULL;

-- +goose StatementBegin
CREATE TRIGGER transactions_card_account_insert
BEFORE INSERT ON transactions
WHEN NEW.card_id IS NOT NULL
  AND (SELECT account_id FROM cards WHERE id = NEW.card_id) IS NOT NEW.account_id
BEGIN
  SELECT RAISE(ABORT, 'a transaction''s card must belong to its account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER transactions_card_account_update
BEFORE UPDATE OF card_id, account_id ON transactions
WHEN NEW.card_id IS NOT NULL
  AND (SELECT account_id FROM cards WHERE id = NEW.card_id) IS NOT NEW.account_id
BEGIN
  SELECT RAISE(ABORT, 'a transaction''s card must belong to its account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER cards_account_fixed
BEFORE UPDATE OF account_id ON cards
WHEN NEW.account_id IS NOT OLD.account_id
BEGIN
  SELECT RAISE(ABORT, 'a card cannot move to another account');
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER cards_account_fixed;
DROP TRIGGER transactions_card_account_update;
DROP TRIGGER transactions_card_account_insert;
DROP INDEX transactions_card;
ALTER TABLE transactions DROP COLUMN card_id;
DROP TABLE cards;
