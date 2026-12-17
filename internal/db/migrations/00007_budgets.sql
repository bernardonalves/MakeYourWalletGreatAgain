-- +goose Up
-- Several budgets in one instance (docs/specs/multiple-budgets.md). A budget holds
-- on-budget accounts and category groups, and through them categories, amounts,
-- rollovers and transactions. Everything there is goes into the Default budget.
-- The amounts table was called budgets; it becomes budget_amounts, and budgets is
-- the list. The budget_id columns have no REFERENCES clause, so Down can drop them;
-- triggers check that the budget exists instead.
ALTER TABLE budgets RENAME TO budget_amounts;

CREATE TABLE budgets (
  id         TEXT PRIMARY KEY,
  name       TEXT NOT NULL UNIQUE COLLATE NOCASE,
  budgeting  INTEGER NOT NULL DEFAULT 1, -- 0: tracks spending only
  closed     INTEGER NOT NULL DEFAULT 0,
  sort_order REAL NOT NULL
);

-- The household-wide budgeting setting becomes the Default budget's.
INSERT INTO budgets (id, name, budgeting, sort_order)
VALUES ('default', 'Default', IFNULL((SELECT value <> 'off' FROM settings WHERE key = 'budgeting'), 1), 1);
DELETE FROM settings WHERE key = 'budgeting';

ALTER TABLE accounts ADD COLUMN budget_id TEXT;
UPDATE accounts SET budget_id = 'default' WHERE on_budget = 1;
CREATE INDEX accounts_budget ON accounts(budget_id) WHERE budget_id IS NOT NULL;

-- Group names were unique in the whole database; now they are unique per budget,
-- so two budgets can both have "Food". SQLite can't drop a UNIQUE constraint, so the
-- table is rebuilt under its own name: categories' foreign keys name it, and are
-- checked when this migration's transaction commits. Dropping it counts a deferred
-- violation per category; inserting each group back into the new table clears it.
-- (Renaming a rebuilt table into place would not.)
PRAGMA defer_foreign_keys = ON;
CREATE TABLE category_groups_copy AS SELECT * FROM category_groups;
DROP TABLE category_groups;
CREATE TABLE category_groups (
  id         TEXT PRIMARY KEY,
  budget_id  TEXT NOT NULL,
  name       TEXT NOT NULL COLLATE NOCASE,
  is_income  INTEGER NOT NULL DEFAULT 0,
  hidden     INTEGER NOT NULL DEFAULT 0,
  sort_order REAL NOT NULL,
  UNIQUE (budget_id, name)
);
INSERT INTO category_groups (id, budget_id, name, is_income, hidden, sort_order)
SELECT id, 'default', name, is_income, hidden, sort_order FROM category_groups_copy;
DROP TABLE category_groups_copy;

-- An account is on budget exactly when it belongs to a budget, which must exist.
-- +goose StatementBegin
CREATE TRIGGER accounts_budget_insert
BEFORE INSERT ON accounts
WHEN (NEW.on_budget = 1) IS NOT (NEW.budget_id IS NOT NULL)
  OR (NEW.budget_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM budgets WHERE id = NEW.budget_id))
BEGIN
  SELECT RAISE(ABORT, 'an account is on budget exactly when it belongs to a budget');
END;
-- +goose StatementEnd

-- Accounts stay in their budget: moving one would leave its transactions with
-- another budget's categories.
-- +goose StatementBegin
CREATE TRIGGER accounts_budget_fixed
BEFORE UPDATE OF on_budget, budget_id ON accounts
WHEN NEW.on_budget IS NOT OLD.on_budget OR NEW.budget_id IS NOT OLD.budget_id
BEGIN
  SELECT RAISE(ABORT, 'an account cannot move to another budget');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER category_groups_budget_insert
BEFORE INSERT ON category_groups
WHEN NOT EXISTS (SELECT 1 FROM budgets WHERE id = NEW.budget_id)
BEGIN
  SELECT RAISE(ABORT, 'no such budget');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER category_groups_budget_fixed
BEFORE UPDATE OF budget_id ON category_groups
WHEN NEW.budget_id IS NOT OLD.budget_id
BEGIN
  SELECT RAISE(ABORT, 'a category group cannot move to another budget');
END;
-- +goose StatementEnd

-- A category can move between groups of its own budget only.
-- +goose StatementBegin
CREATE TRIGGER categories_budget_fixed
BEFORE UPDATE OF group_id ON categories
WHEN (SELECT budget_id FROM category_groups WHERE id = NEW.group_id)
  IS NOT (SELECT budget_id FROM category_groups WHERE id = OLD.group_id)
BEGIN
  SELECT RAISE(ABORT, 'a category cannot move to another budget');
END;
-- +goose StatementEnd

-- A transaction's category belongs to its account's budget. Off-budget accounts
-- take no category at all (00003).
-- +goose StatementBegin
CREATE TRIGGER transactions_category_budget_insert
BEFORE INSERT ON transactions
WHEN NEW.category_id IS NOT NULL
  AND (SELECT budget_id FROM accounts WHERE id = NEW.account_id) IS NOT NULL
  AND (SELECT g.budget_id FROM categories c JOIN category_groups g ON g.id = c.group_id WHERE c.id = NEW.category_id)
    IS NOT (SELECT budget_id FROM accounts WHERE id = NEW.account_id)
BEGIN
  SELECT RAISE(ABORT, 'a transaction''s category must be in its account''s budget');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER transactions_category_budget_update
BEFORE UPDATE OF category_id, account_id ON transactions
WHEN NEW.category_id IS NOT NULL
  AND (SELECT budget_id FROM accounts WHERE id = NEW.account_id) IS NOT NULL
  AND (SELECT g.budget_id FROM categories c JOIN category_groups g ON g.id = c.group_id WHERE c.id = NEW.category_id)
    IS NOT (SELECT budget_id FROM accounts WHERE id = NEW.account_id)
BEGIN
  SELECT RAISE(ABORT, 'a transaction''s category must be in its account''s budget');
END;
-- +goose StatementEnd

-- +goose Down
-- For development databases: with more than one budget, which accounts and
-- categories belonged where is lost.
DROP TRIGGER transactions_category_budget_update;
DROP TRIGGER transactions_category_budget_insert;
DROP TRIGGER categories_budget_fixed;
DROP TRIGGER category_groups_budget_fixed;
DROP TRIGGER category_groups_budget_insert;
DROP TRIGGER accounts_budget_fixed;
DROP TRIGGER accounts_budget_insert;
DROP INDEX accounts_budget;
ALTER TABLE accounts DROP COLUMN budget_id;
PRAGMA defer_foreign_keys = ON;
CREATE TABLE category_groups_copy AS SELECT * FROM category_groups;
DROP TABLE category_groups;
CREATE TABLE category_groups (
  id         TEXT PRIMARY KEY,
  name       TEXT NOT NULL UNIQUE COLLATE NOCASE,
  is_income  INTEGER NOT NULL DEFAULT 0,
  hidden     INTEGER NOT NULL DEFAULT 0,
  sort_order REAL NOT NULL
);
INSERT INTO category_groups (id, name, is_income, hidden, sort_order)
SELECT id, name, is_income, hidden, sort_order FROM category_groups_copy;
DROP TABLE category_groups_copy;
INSERT INTO settings (key, value)
SELECT 'budgeting', CASE budgeting WHEN 1 THEN 'on' ELSE 'off' END FROM budgets WHERE id = 'default';
DROP TABLE budgets;
ALTER TABLE budget_amounts RENAME TO budgets;
