package db

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenMigratesAndEnforcesForeignKeys(t *testing.T) {
	ctx := context.Background()
	conn, err := Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	_, err = conn.ExecContext(ctx, `INSERT INTO transactions (id, account_id, date, amount, sort_order) VALUES ('t1', 'missing', '2026-01-01', 1, 0)`)
	if err == nil {
		t.Fatal("expected foreign key error for missing account")
	}
}

func TestOffBudgetTransactionsRejectCategories(t *testing.T) {
	conn := OpenTest(t)
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO accounts (id, name, on_budget, sort_order) VALUES ('on', 'Checking', 1, 1), ('off', 'Brokerage', 0, 2)`,
		`INSERT INTO category_groups (id, name, sort_order) VALUES ('g', 'Food', 1)`,
		`INSERT INTO categories (id, group_id, name, sort_order) VALUES ('c', 'g', 'Groceries', 1)`,
		`INSERT INTO transactions (id, account_id, date, amount, category_id, sort_order) VALUES ('t1', 'on', '2026-01-01', -1, 'c', 1)`,
		`INSERT INTO transactions (id, account_id, date, amount, sort_order) VALUES ('t2', 'off', '2026-01-01', -1, 2)`,
	} {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	for name, q := range map[string]string{
		"insert":       `INSERT INTO transactions (id, account_id, date, amount, category_id, sort_order) VALUES ('t3', 'off', '2026-01-01', -1, 'c', 3)`,
		"set category": `UPDATE transactions SET category_id = 'c' WHERE id = 't2'`,
		"move account": `UPDATE transactions SET account_id = 'off' WHERE id = 't1'`,
	} {
		if _, err := conn.ExecContext(ctx, q); err == nil || !strings.Contains(err.Error(), "off-budget transactions cannot have a category") {
			t.Errorf("%s: got %v", name, err)
		}
	}
}
