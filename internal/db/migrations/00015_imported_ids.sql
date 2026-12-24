-- +goose Up
-- An Actual import writes the export's own ids for accounts, category groups,
-- categories and payees, and like a transaction's (migration 00014) they go into
-- URL paths unescaped. They are held to the same characters: letters, digits, '-'
-- and '_', at most 64. The importer refuses such an export first; this backs it.
-- Rows from before this migration are not checked.

-- +goose StatementBegin
CREATE TRIGGER accounts_id_url_safe_insert
BEFORE INSERT ON accounts
WHEN NEW.id = '' OR length(NEW.id) > 64 OR NEW.id GLOB '*[^0-9A-Za-z_-]*'
BEGIN
  SELECT RAISE(ABORT, 'account ids are letters, digits, ''-'' and ''_'', at most 64');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER accounts_id_url_safe_update
BEFORE UPDATE OF id ON accounts
WHEN NEW.id = '' OR length(NEW.id) > 64 OR NEW.id GLOB '*[^0-9A-Za-z_-]*'
BEGIN
  SELECT RAISE(ABORT, 'account ids are letters, digits, ''-'' and ''_'', at most 64');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER category_groups_id_url_safe_insert
BEFORE INSERT ON category_groups
WHEN NEW.id = '' OR length(NEW.id) > 64 OR NEW.id GLOB '*[^0-9A-Za-z_-]*'
BEGIN
  SELECT RAISE(ABORT, 'category group ids are letters, digits, ''-'' and ''_'', at most 64');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER category_groups_id_url_safe_update
BEFORE UPDATE OF id ON category_groups
WHEN NEW.id = '' OR length(NEW.id) > 64 OR NEW.id GLOB '*[^0-9A-Za-z_-]*'
BEGIN
  SELECT RAISE(ABORT, 'category group ids are letters, digits, ''-'' and ''_'', at most 64');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER categories_id_url_safe_insert
BEFORE INSERT ON categories
WHEN NEW.id = '' OR length(NEW.id) > 64 OR NEW.id GLOB '*[^0-9A-Za-z_-]*'
BEGIN
  SELECT RAISE(ABORT, 'category ids are letters, digits, ''-'' and ''_'', at most 64');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER categories_id_url_safe_update
BEFORE UPDATE OF id ON categories
WHEN NEW.id = '' OR length(NEW.id) > 64 OR NEW.id GLOB '*[^0-9A-Za-z_-]*'
BEGIN
  SELECT RAISE(ABORT, 'category ids are letters, digits, ''-'' and ''_'', at most 64');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER payees_id_url_safe_insert
BEFORE INSERT ON payees
WHEN NEW.id = '' OR length(NEW.id) > 64 OR NEW.id GLOB '*[^0-9A-Za-z_-]*'
BEGIN
  SELECT RAISE(ABORT, 'payee ids are letters, digits, ''-'' and ''_'', at most 64');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER payees_id_url_safe_update
BEFORE UPDATE OF id ON payees
WHEN NEW.id = '' OR length(NEW.id) > 64 OR NEW.id GLOB '*[^0-9A-Za-z_-]*'
BEGIN
  SELECT RAISE(ABORT, 'payee ids are letters, digits, ''-'' and ''_'', at most 64');
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER payees_id_url_safe_update;
DROP TRIGGER payees_id_url_safe_insert;
DROP TRIGGER categories_id_url_safe_update;
DROP TRIGGER categories_id_url_safe_insert;
DROP TRIGGER category_groups_id_url_safe_update;
DROP TRIGGER category_groups_id_url_safe_insert;
DROP TRIGGER accounts_id_url_safe_update;
DROP TRIGGER accounts_id_url_safe_insert;
