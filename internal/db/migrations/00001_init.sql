-- +goose Up
CREATE TABLE users (
  id            INTEGER PRIMARY KEY,
  username      TEXT NOT NULL UNIQUE COLLATE NOCASE,
  password_hash TEXT NOT NULL,
  created_at    TEXT NOT NULL
);

CREATE TABLE sessions (
  token_hash BLOB PRIMARY KEY,
  user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at TEXT NOT NULL
);

CREATE TABLE api_tokens (
  id           INTEGER PRIMARY KEY,
  name         TEXT NOT NULL UNIQUE,
  token_hash   BLOB NOT NULL UNIQUE,
  created_at   TEXT NOT NULL,
  last_used_at TEXT
);

CREATE TABLE accounts (
  id         TEXT PRIMARY KEY,
  name       TEXT NOT NULL UNIQUE COLLATE NOCASE,
  on_budget  INTEGER NOT NULL DEFAULT 1,
  closed     INTEGER NOT NULL DEFAULT 0,
  sort_order REAL NOT NULL
);

CREATE TABLE category_groups (
  id         TEXT PRIMARY KEY,
  name       TEXT NOT NULL UNIQUE COLLATE NOCASE,
  is_income  INTEGER NOT NULL DEFAULT 0,
  hidden     INTEGER NOT NULL DEFAULT 0,
  sort_order REAL NOT NULL
);

CREATE TABLE categories (
  id         TEXT PRIMARY KEY,
  group_id   TEXT NOT NULL REFERENCES category_groups(id),
  name       TEXT NOT NULL COLLATE NOCASE,
  hidden     INTEGER NOT NULL DEFAULT 0,
  sort_order REAL NOT NULL,
  UNIQUE (group_id, name)
);

CREATE TABLE payees (
  id   TEXT PRIMARY KEY,
  name TEXT NOT NULL UNIQUE COLLATE NOCASE
);

CREATE TABLE transactions (
  id                  TEXT PRIMARY KEY,
  account_id          TEXT NOT NULL REFERENCES accounts(id),
  date                TEXT NOT NULL,
  amount              INTEGER NOT NULL,
  payee_id            TEXT REFERENCES payees(id),
  category_id         TEXT REFERENCES categories(id),
  notes               TEXT NOT NULL DEFAULT '',
  transfer_id         TEXT UNIQUE REFERENCES transactions(id) DEFERRABLE INITIALLY DEFERRED,
  cleared             INTEGER NOT NULL DEFAULT 1,
  reconciled          INTEGER NOT NULL DEFAULT 0,
  is_starting_balance INTEGER NOT NULL DEFAULT 0,
  sort_order          REAL NOT NULL,
  CHECK (transfer_id IS NULL OR payee_id IS NULL)
);
CREATE INDEX transactions_account_date ON transactions(account_id, date DESC, sort_order DESC);
CREATE INDEX transactions_category_date ON transactions(category_id, date);
CREATE INDEX transactions_payee ON transactions(payee_id);

-- +goose Down
DROP TABLE transactions;
DROP TABLE payees;
DROP TABLE categories;
DROP TABLE category_groups;
DROP TABLE accounts;
DROP TABLE api_tokens;
DROP TABLE sessions;
DROP TABLE users;
