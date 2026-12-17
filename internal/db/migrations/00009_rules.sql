-- +goose Up
-- Rules fill in new transactions: a rule whose conditions match renames the payee
-- and sets the category. See docs/specs/phase-3.md.
CREATE TABLE rules (
  id              TEXT PRIMARY KEY,
  match_any       INTEGER NOT NULL DEFAULT 0,
  set_payee_id    TEXT REFERENCES payees(id),
  set_category_id TEXT REFERENCES categories(id),
  sort_order      REAL NOT NULL,
  CHECK (set_payee_id IS NOT NULL OR set_category_id IS NOT NULL)
);
CREATE TABLE rule_conditions (
  id         TEXT PRIMARY KEY,
  rule_id    TEXT NOT NULL REFERENCES rules(id) ON DELETE CASCADE,
  field      TEXT NOT NULL CHECK (field IN ('payee', 'notes', 'account')),
  op         TEXT NOT NULL CHECK (op IN ('is', 'contains', 'starts_with')),
  value      TEXT NOT NULL DEFAULT '',
  account_id TEXT REFERENCES accounts(id),
  position   INTEGER NOT NULL,
  CHECK ((field = 'account') = (account_id IS NOT NULL)),
  CHECK (field <> 'account' OR op = 'is')
);
CREATE INDEX rule_conditions_rule ON rule_conditions(rule_id);

-- +goose Down
DROP TABLE rule_conditions;
DROP TABLE rules;
