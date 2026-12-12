-- +goose Up
-- The household's people are its users: one is the admin, any can be deactivated.
-- Transactions say which user they were for and which user added them, and every
-- API token belongs to a user. Everything that exists goes to the first user.
ALTER TABLE users ADD COLUMN is_admin INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN active INTEGER NOT NULL DEFAULT 1;
UPDATE users SET is_admin = 1 WHERE id = (SELECT MIN(id) FROM users);
ALTER TABLE transactions ADD COLUMN for_user_id INTEGER REFERENCES users(id);
ALTER TABLE transactions ADD COLUMN created_by INTEGER REFERENCES users(id);
UPDATE transactions SET created_by = (SELECT MIN(id) FROM users);

-- api_tokens gets a required owner, so it is rebuilt with its rows copied over.
CREATE TABLE api_tokens_new (
  id           INTEGER PRIMARY KEY,
  user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name         TEXT NOT NULL,
  token_hash   BLOB NOT NULL UNIQUE,
  created_at   TEXT NOT NULL,
  last_used_at TEXT,
  UNIQUE (user_id, name)
);
INSERT INTO api_tokens_new (id, user_id, name, token_hash, created_at, last_used_at)
SELECT id, (SELECT MIN(id) FROM users), name, token_hash, created_at, last_used_at
FROM api_tokens WHERE (SELECT MIN(id) FROM users) IS NOT NULL;
DROP TABLE api_tokens;
ALTER TABLE api_tokens_new RENAME TO api_tokens;

-- +goose StatementBegin
CREATE TRIGGER transactions_transfer_no_who_insert
BEFORE INSERT ON transactions
WHEN NEW.for_user_id IS NOT NULL AND NEW.transfer_id IS NOT NULL
BEGIN
  SELECT RAISE(ABORT, 'transfers cannot have a who');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER transactions_transfer_no_who_update
BEFORE UPDATE OF for_user_id, transfer_id ON transactions
WHEN NEW.for_user_id IS NOT NULL AND NEW.transfer_id IS NOT NULL
BEGIN
  SELECT RAISE(ABORT, 'transfers cannot have a who');
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER transactions_transfer_no_who_update;
DROP TRIGGER transactions_transfer_no_who_insert;
CREATE TABLE api_tokens_old (
  id           INTEGER PRIMARY KEY,
  name         TEXT NOT NULL UNIQUE,
  token_hash   BLOB NOT NULL UNIQUE,
  created_at   TEXT NOT NULL,
  last_used_at TEXT
);
INSERT INTO api_tokens_old (id, name, token_hash, created_at, last_used_at)
SELECT id, name, token_hash, created_at, last_used_at FROM api_tokens;
DROP TABLE api_tokens;
ALTER TABLE api_tokens_old RENAME TO api_tokens;
ALTER TABLE transactions DROP COLUMN created_by;
ALTER TABLE transactions DROP COLUMN for_user_id;
ALTER TABLE users DROP COLUMN active;
ALTER TABLE users DROP COLUMN is_admin;
