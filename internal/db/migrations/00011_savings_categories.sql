-- +goose Up
-- Savings categories: expense categories whose money counts as saved, not spent, on
-- the Statistics page. Income categories can't be savings; a group's is_income never
-- changes, so checking the category is enough. See docs/specs/savings-categories.md.
ALTER TABLE categories ADD COLUMN savings INTEGER NOT NULL DEFAULT 0 CHECK (savings IN (0, 1));

-- +goose StatementBegin
CREATE TRIGGER categories_savings_insert
BEFORE INSERT ON categories
WHEN NEW.savings = 1 AND (SELECT is_income FROM category_groups WHERE id = NEW.group_id) = 1
BEGIN
  SELECT RAISE(ABORT, 'income categories cannot be savings');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER categories_savings_update
BEFORE UPDATE OF savings, group_id ON categories
WHEN NEW.savings = 1 AND (SELECT is_income FROM category_groups WHERE id = NEW.group_id) = 1
BEGIN
  SELECT RAISE(ABORT, 'income categories cannot be savings');
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER categories_savings_update;
DROP TRIGGER categories_savings_insert;
ALTER TABLE categories DROP COLUMN savings;
