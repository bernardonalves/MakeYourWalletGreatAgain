-- +goose Up
CREATE TABLE budgets (
  month       TEXT NOT NULL,
  category_id TEXT NOT NULL REFERENCES categories(id),
  amount      INTEGER NOT NULL,
  PRIMARY KEY (month, category_id)
);

CREATE TABLE rollovers (
  category_id TEXT NOT NULL REFERENCES categories(id),
  from_month  TEXT NOT NULL,
  enabled     INTEGER NOT NULL,
  PRIMARY KEY (category_id, from_month)
);

-- +goose Down
DROP TABLE rollovers;
DROP TABLE budgets;
