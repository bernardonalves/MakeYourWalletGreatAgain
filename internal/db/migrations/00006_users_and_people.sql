-- +goose Up
-- Who a transaction was for (Eu, Namorada, Ambos), which user added it, and an owner
-- for every API token. Everything that exists goes to the first user.
CREATE TABLE people (
  id         TEXT PRIMARY KEY,
  name       TEXT NOT NULL UNIQUE COLLATE NOCASE,
  sort_order REAL NOT NULL
);
ALTER TABLE transactions ADD COLUMN person_id TEXT REFERENCES people(id);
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
CREATE TRIGGER transactions_transfer_no_person_insert
BEFORE INSERT ON transactions
WHEN NEW.person_id IS NOT NULL AND NEW.transfer_id IS NOT NULL
BEGIN
  SELECT RAISE(ABORT, 'transfers cannot have a who');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER transactions_transfer_no_person_update
BEFORE UPDATE OF person_id, transfer_id ON transactions
WHEN NEW.person_id IS NOT NULL AND NEW.transfer_id IS NOT NULL
BEGIN
  SELECT RAISE(ABORT, 'transfers cannot have a who');
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER transactions_transfer_no_person_update;
DROP TRIGGER transactions_transfer_no_person_insert;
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
ALTER TABLE transactions DROP COLUMN person_id;
DROP TABLE people;
