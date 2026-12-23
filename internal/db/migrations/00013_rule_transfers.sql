-- +goose Up
-- Rules can make a transfer to any account: see docs/specs/rule-transfers.md. The
-- action CHECK changes, so rules is rebuilt as in 00012: rule_conditions goes aside
-- first, and both tables' triggers come back as they were.
CREATE TABLE rule_conditions_copy AS SELECT * FROM rule_conditions;
DROP TABLE rule_conditions;
CREATE TABLE rules_new (
  id              TEXT PRIMARY KEY,
  budget_id       TEXT REFERENCES budgets(id),  -- NULL: the off-budget accounts' rules
  match_any       INTEGER NOT NULL DEFAULT 0,
  set_payee_id    TEXT REFERENCES payees(id),
  set_category_id TEXT REFERENCES categories(id),
  set_card_id     TEXT REFERENCES cards(id),
  set_transfer_account_id TEXT REFERENCES accounts(id),  -- any account: the other leg
  sort_order      REAL NOT NULL,
  CHECK (set_payee_id IS NOT NULL OR set_category_id IS NOT NULL OR set_card_id IS NOT NULL
    OR set_transfer_account_id IS NOT NULL),
  CHECK (set_payee_id IS NULL OR set_transfer_account_id IS NULL),
  CHECK (budget_id IS NOT NULL OR set_category_id IS NULL)
);
INSERT INTO rules_new (id, budget_id, match_any, set_payee_id, set_category_id, set_card_id, sort_order)
SELECT id, budget_id, match_any, set_payee_id, set_category_id, set_card_id, sort_order FROM rules;
DROP TABLE rules;
ALTER TABLE rules_new RENAME TO rules;
CREATE TABLE rule_conditions (
  id          TEXT PRIMARY KEY,
  rule_id     TEXT NOT NULL REFERENCES rules(id) ON DELETE CASCADE,
  field       TEXT NOT NULL CHECK (field IN ('payee', 'notes', 'account', 'category')),
  op          TEXT NOT NULL CHECK (op IN ('is', 'contains', 'starts_with')),
  value       TEXT NOT NULL DEFAULT '',
  account_id  TEXT REFERENCES accounts(id),
  category_id TEXT REFERENCES categories(id),
  position    INTEGER NOT NULL,
  CHECK ((field = 'account') = (account_id IS NOT NULL)),
  CHECK ((field = 'category') = (category_id IS NOT NULL)),
  CHECK (field NOT IN ('account', 'category') OR op = 'is')
);
INSERT INTO rule_conditions (id, rule_id, field, op, value, account_id, category_id, position)
SELECT c.id, c.rule_id, c.field, c.op, c.value, c.account_id, c.category_id, c.position
FROM rule_conditions_copy c JOIN rules r ON r.id = c.rule_id;
DROP TABLE rule_conditions_copy;
CREATE INDEX rule_conditions_rule ON rule_conditions(rule_id);

-- A rule's category is in its budget and its card in one of its list's accounts.
-- +goose StatementBegin
CREATE TRIGGER rules_fit_insert
BEFORE INSERT ON rules
WHEN (NEW.set_category_id IS NOT NULL
    AND (SELECT g.budget_id FROM categories c JOIN category_groups g ON g.id = c.group_id WHERE c.id = NEW.set_category_id) IS NOT NEW.budget_id)
  OR (NEW.set_card_id IS NOT NULL
    AND (SELECT a.budget_id FROM cards k JOIN accounts a ON a.id = k.account_id WHERE k.id = NEW.set_card_id) IS NOT NEW.budget_id)
BEGIN
  SELECT RAISE(ABORT, 'a rule''s category and card must be in its list');
END;
-- +goose StatementEnd

-- The same on update; a rule changing lists must not keep conditions of the old one.
-- +goose StatementBegin
CREATE TRIGGER rules_fit_update
BEFORE UPDATE OF budget_id, set_category_id, set_card_id ON rules
WHEN (NEW.set_category_id IS NOT NULL
    AND (SELECT g.budget_id FROM categories c JOIN category_groups g ON g.id = c.group_id WHERE c.id = NEW.set_category_id) IS NOT NEW.budget_id)
  OR (NEW.set_card_id IS NOT NULL
    AND (SELECT a.budget_id FROM cards k JOIN accounts a ON a.id = k.account_id WHERE k.id = NEW.set_card_id) IS NOT NEW.budget_id)
  OR (NEW.budget_id IS NOT OLD.budget_id AND EXISTS (
    SELECT 1 FROM rule_conditions rc
    LEFT JOIN accounts a ON a.id = rc.account_id
    LEFT JOIN categories c ON c.id = rc.category_id
    LEFT JOIN category_groups g ON g.id = c.group_id
    WHERE rc.rule_id = NEW.id
      AND ((rc.account_id IS NOT NULL AND a.budget_id IS NOT NEW.budget_id)
        OR (rc.category_id IS NOT NULL AND g.budget_id IS NOT NEW.budget_id))))
BEGIN
  SELECT RAISE(ABORT, 'a rule''s category and card must be in its list');
END;
-- +goose StatementEnd

-- A condition's account and category are in its rule's list.
-- +goose StatementBegin
CREATE TRIGGER rule_conditions_fit_insert
BEFORE INSERT ON rule_conditions
WHEN (NEW.account_id IS NOT NULL
    AND (SELECT budget_id FROM accounts WHERE id = NEW.account_id) IS NOT (SELECT budget_id FROM rules WHERE id = NEW.rule_id))
  OR (NEW.category_id IS NOT NULL
    AND (SELECT g.budget_id FROM categories c JOIN category_groups g ON g.id = c.group_id WHERE c.id = NEW.category_id)
      IS NOT (SELECT budget_id FROM rules WHERE id = NEW.rule_id))
BEGIN
  SELECT RAISE(ABORT, 'a condition''s account and category must be in its rule''s list');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER rule_conditions_fit_update
BEFORE UPDATE OF rule_id, account_id, category_id ON rule_conditions
WHEN (NEW.account_id IS NOT NULL
    AND (SELECT budget_id FROM accounts WHERE id = NEW.account_id) IS NOT (SELECT budget_id FROM rules WHERE id = NEW.rule_id))
  OR (NEW.category_id IS NOT NULL
    AND (SELECT g.budget_id FROM categories c JOIN category_groups g ON g.id = c.group_id WHERE c.id = NEW.category_id)
      IS NOT (SELECT budget_id FROM rules WHERE id = NEW.rule_id))
BEGIN
  SELECT RAISE(ABORT, 'a condition''s account and category must be in its rule''s list');
END;
-- +goose StatementEnd

-- +goose Down
-- Transfer actions go, with any rule left without an action.
CREATE TABLE rule_conditions_copy AS SELECT * FROM rule_conditions;
DROP TABLE rule_conditions;
CREATE TABLE rules_old (
  id              TEXT PRIMARY KEY,
  budget_id       TEXT REFERENCES budgets(id),
  match_any       INTEGER NOT NULL DEFAULT 0,
  set_payee_id    TEXT REFERENCES payees(id),
  set_category_id TEXT REFERENCES categories(id),
  set_card_id     TEXT REFERENCES cards(id),
  sort_order      REAL NOT NULL,
  CHECK (set_payee_id IS NOT NULL OR set_category_id IS NOT NULL OR set_card_id IS NOT NULL),
  CHECK (budget_id IS NOT NULL OR set_category_id IS NULL)
);
INSERT INTO rules_old (id, budget_id, match_any, set_payee_id, set_category_id, set_card_id, sort_order)
SELECT id, budget_id, match_any, set_payee_id, set_category_id, set_card_id, sort_order FROM rules
WHERE set_payee_id IS NOT NULL OR set_category_id IS NOT NULL OR set_card_id IS NOT NULL;
DROP TABLE rules;
ALTER TABLE rules_old RENAME TO rules;
CREATE TABLE rule_conditions (
  id          TEXT PRIMARY KEY,
  rule_id     TEXT NOT NULL REFERENCES rules(id) ON DELETE CASCADE,
  field       TEXT NOT NULL CHECK (field IN ('payee', 'notes', 'account', 'category')),
  op          TEXT NOT NULL CHECK (op IN ('is', 'contains', 'starts_with')),
  value       TEXT NOT NULL DEFAULT '',
  account_id  TEXT REFERENCES accounts(id),
  category_id TEXT REFERENCES categories(id),
  position    INTEGER NOT NULL,
  CHECK ((field = 'account') = (account_id IS NOT NULL)),
  CHECK ((field = 'category') = (category_id IS NOT NULL)),
  CHECK (field NOT IN ('account', 'category') OR op = 'is')
);
INSERT INTO rule_conditions (id, rule_id, field, op, value, account_id, category_id, position)
SELECT c.id, c.rule_id, c.field, c.op, c.value, c.account_id, c.category_id, c.position
FROM rule_conditions_copy c JOIN rules r ON r.id = c.rule_id;
DROP TABLE rule_conditions_copy;
CREATE INDEX rule_conditions_rule ON rule_conditions(rule_id);

-- A rule's category is in its budget and its card in one of its list's accounts.
-- +goose StatementBegin
CREATE TRIGGER rules_fit_insert
BEFORE INSERT ON rules
WHEN (NEW.set_category_id IS NOT NULL
    AND (SELECT g.budget_id FROM categories c JOIN category_groups g ON g.id = c.group_id WHERE c.id = NEW.set_category_id) IS NOT NEW.budget_id)
  OR (NEW.set_card_id IS NOT NULL
    AND (SELECT a.budget_id FROM cards k JOIN accounts a ON a.id = k.account_id WHERE k.id = NEW.set_card_id) IS NOT NEW.budget_id)
BEGIN
  SELECT RAISE(ABORT, 'a rule''s category and card must be in its list');
END;
-- +goose StatementEnd

-- The same on update; a rule changing lists must not keep conditions of the old one.
-- +goose StatementBegin
CREATE TRIGGER rules_fit_update
BEFORE UPDATE OF budget_id, set_category_id, set_card_id ON rules
WHEN (NEW.set_category_id IS NOT NULL
    AND (SELECT g.budget_id FROM categories c JOIN category_groups g ON g.id = c.group_id WHERE c.id = NEW.set_category_id) IS NOT NEW.budget_id)
  OR (NEW.set_card_id IS NOT NULL
    AND (SELECT a.budget_id FROM cards k JOIN accounts a ON a.id = k.account_id WHERE k.id = NEW.set_card_id) IS NOT NEW.budget_id)
  OR (NEW.budget_id IS NOT OLD.budget_id AND EXISTS (
    SELECT 1 FROM rule_conditions rc
    LEFT JOIN accounts a ON a.id = rc.account_id
    LEFT JOIN categories c ON c.id = rc.category_id
    LEFT JOIN category_groups g ON g.id = c.group_id
    WHERE rc.rule_id = NEW.id
      AND ((rc.account_id IS NOT NULL AND a.budget_id IS NOT NEW.budget_id)
        OR (rc.category_id IS NOT NULL AND g.budget_id IS NOT NEW.budget_id))))
BEGIN
  SELECT RAISE(ABORT, 'a rule''s category and card must be in its list');
END;
-- +goose StatementEnd

-- A condition's account and category are in its rule's list.
-- +goose StatementBegin
CREATE TRIGGER rule_conditions_fit_insert
BEFORE INSERT ON rule_conditions
WHEN (NEW.account_id IS NOT NULL
    AND (SELECT budget_id FROM accounts WHERE id = NEW.account_id) IS NOT (SELECT budget_id FROM rules WHERE id = NEW.rule_id))
  OR (NEW.category_id IS NOT NULL
    AND (SELECT g.budget_id FROM categories c JOIN category_groups g ON g.id = c.group_id WHERE c.id = NEW.category_id)
      IS NOT (SELECT budget_id FROM rules WHERE id = NEW.rule_id))
BEGIN
  SELECT RAISE(ABORT, 'a condition''s account and category must be in its rule''s list');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER rule_conditions_fit_update
BEFORE UPDATE OF rule_id, account_id, category_id ON rule_conditions
WHEN (NEW.account_id IS NOT NULL
    AND (SELECT budget_id FROM accounts WHERE id = NEW.account_id) IS NOT (SELECT budget_id FROM rules WHERE id = NEW.rule_id))
  OR (NEW.category_id IS NOT NULL
    AND (SELECT g.budget_id FROM categories c JOIN category_groups g ON g.id = c.group_id WHERE c.id = NEW.category_id)
      IS NOT (SELECT budget_id FROM rules WHERE id = NEW.rule_id))
BEGIN
  SELECT RAISE(ABORT, 'a condition''s account and category must be in its rule''s list');
END;
-- +goose StatementEnd
