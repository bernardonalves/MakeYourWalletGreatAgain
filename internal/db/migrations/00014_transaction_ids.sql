-- +goose Up
-- Transaction ids go into URL paths and CSS selectors unescaped (the register's
-- hx-post and hx-target), so they hold only letters, digits, '-' and '_', at most
-- 64 of them. mwga's own ids and Actual's are UUIDs; the ledger also requires a
-- UUID for ids a client sends. Rows from before this migration are not checked.

-- +goose StatementBegin
CREATE TRIGGER transactions_id_url_safe_insert
BEFORE INSERT ON transactions
WHEN NEW.id = '' OR length(NEW.id) > 64 OR NEW.id GLOB '*[^0-9A-Za-z_-]*'
BEGIN
  SELECT RAISE(ABORT, 'transaction ids are letters, digits, ''-'' and ''_'', at most 64');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER transactions_id_url_safe_update
BEFORE UPDATE OF id ON transactions
WHEN NEW.id = '' OR length(NEW.id) > 64 OR NEW.id GLOB '*[^0-9A-Za-z_-]*'
BEGIN
  SELECT RAISE(ABORT, 'transaction ids are letters, digits, ''-'' and ''_'', at most 64');
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER transactions_id_url_safe_update;
DROP TRIGGER transactions_id_url_safe_insert;
