-- +goose Up
-- Rules per list: a budget, or the off-budget accounts when budget_id is NULL. Rules
-- also match on a category, set a card and make a transfer. See
-- docs/specs/rules-per-budget.md and docs/specs/rule-transfers.md.
-- SQLite can't change a CHECK in place, so both tables are rebuilt. rule_conditions
-- goes aside first, so dropping rules cascades into nothing.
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

-- Each rule goes where it acts today: an "all" rule with an account condition only
-- ever matched in that account's list; otherwise a rule's category only applied in
-- its budget; otherwise the first open budget. A category that never applied in the
-- chosen list is dropped, and a rule left with no action with it.
-- +goose StatementBegin
WITH placed AS (
  SELECT r.*,
    CASE
      WHEN r.match_any = 0 AND EXISTS (SELECT 1 FROM rule_conditions_copy c WHERE c.rule_id = r.id AND c.field = 'account') THEN
        (SELECT a.budget_id FROM rule_conditions_copy c JOIN accounts a ON a.id = c.account_id
         WHERE c.rule_id = r.id AND c.field = 'account' ORDER BY c.position LIMIT 1)
      WHEN r.set_category_id IS NOT NULL THEN
        (SELECT g.budget_id FROM categories c JOIN category_groups g ON g.id = c.group_id WHERE c.id = r.set_category_id)
      ELSE (SELECT id FROM budgets ORDER BY closed, sort_order LIMIT 1)
    END AS list,
    (SELECT g.budget_id FROM categories c JOIN category_groups g ON g.id = c.group_id WHERE c.id = r.set_category_id) AS category_budget
  FROM rules r
)
INSERT INTO rules_new (id, budget_id, match_any, set_payee_id, set_category_id, sort_order)
SELECT id, list, match_any, set_payee_id, CASE WHEN category_budget IS list THEN set_category_id END, sort_order
FROM placed
WHERE set_payee_id IS NOT NULL OR category_budget IS list;
-- +goose StatementEnd

-- An "all" rule with an account condition in another list never matched anything.
DELETE FROM rules_new WHERE match_any = 0 AND id IN (
  SELECT c.rule_id FROM rule_conditions_copy c JOIN accounts a ON a.id = c.account_id
  WHERE c.field = 'account' AND a.budget_id IS NOT rules_new.budget_id
);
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
-- An "any" rule's account condition in another list could never match: it is dropped.
INSERT INTO rule_conditions (id, rule_id, field, op, value, account_id, position)
SELECT c.id, c.rule_id, c.field, c.op, c.value, c.account_id, c.position
FROM rule_conditions_copy c JOIN rules r ON r.id = c.rule_id
WHERE c.field <> 'account' OR (SELECT budget_id FROM accounts WHERE id = c.account_id) IS r.budget_id;
DROP TABLE rule_conditions_copy;
CREATE INDEX rule_conditions_rule ON rule_conditions(rule_id);
-- A rule with no condition left would match everything.
DELETE FROM rules WHERE id NOT IN (SELECT rule_id FROM rule_conditions);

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
-- Back to one list: card and transfer actions and category conditions go, with any
-- rule left without an action or a condition.
CREATE TABLE rule_conditions_copy AS SELECT * FROM rule_conditions WHERE field <> 'category';
DROP TABLE rule_conditions;
CREATE TABLE rules_old (
  id              TEXT PRIMARY KEY,
  match_any       INTEGER NOT NULL DEFAULT 0,
  set_payee_id    TEXT REFERENCES payees(id),
  set_category_id TEXT REFERENCES categories(id),
  sort_order      REAL NOT NULL,
  CHECK (set_payee_id IS NOT NULL OR set_category_id IS NOT NULL)
);
INSERT INTO rules_old (id, match_any, set_payee_id, set_category_id, sort_order)
SELECT id, match_any, set_payee_id, set_category_id, sort_order FROM rules
WHERE set_payee_id IS NOT NULL OR set_category_id IS NOT NULL;
DROP TABLE rules;
ALTER TABLE rules_old RENAME TO rules;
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
INSERT INTO rule_conditions (id, rule_id, field, op, value, account_id, position)
SELECT c.id, c.rule_id, c.field, c.op, c.value, c.account_id, c.position
FROM rule_conditions_copy c JOIN rules r ON r.id = c.rule_id;
DROP TABLE rule_conditions_copy;
CREATE INDEX rule_conditions_rule ON rule_conditions(rule_id);
DELETE FROM rules WHERE id NOT IN (SELECT rule_id FROM rule_conditions);
