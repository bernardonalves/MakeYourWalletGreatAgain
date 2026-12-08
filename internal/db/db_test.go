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

func TestCardsStayInTheirAccount(t *testing.T) {
	conn := OpenTest(t)
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO accounts (id, name, sort_order) VALUES ('a', 'Checking', 1), ('b', 'Savings', 2)`,
		`INSERT INTO cards (id, account_id, name) VALUES ('ca', 'a', 'Visa'), ('cb', 'b', 'Visa')`,
		`INSERT INTO transactions (id, account_id, date, amount, card_id, sort_order) VALUES ('t1', 'a', '2026-01-01', -1, 'ca', 1)`,
	} {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	for name, c := range map[string]struct{ q, want string }{
		"insert":       {`INSERT INTO transactions (id, account_id, date, amount, card_id, sort_order) VALUES ('t2', 'a', '2026-01-01', -1, 'cb', 2)`, "card must belong to its account"},
		"set card":     {`UPDATE transactions SET card_id = 'cb' WHERE id = 't1'`, "card must belong to its account"},
		"move account": {`UPDATE transactions SET account_id = 'b' WHERE id = 't1'`, "card must belong to its account"},
		"move card":    {`UPDATE cards SET account_id = 'b' WHERE id = 'ca'`, "card cannot move"},
		"same name":    {`INSERT INTO cards (id, account_id, name) VALUES ('cc', 'a', 'VISA')`, "UNIQUE"},
	} {
		if _, err := conn.ExecContext(ctx, c.q); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v", name, err)
		}
	}

	if _, err := conn.ExecContext(ctx, `DELETE FROM cards WHERE id = 'ca'`); err != nil {
		t.Fatal(err)
	}
	var card any
	if err := conn.QueryRowContext(ctx, `SELECT card_id FROM transactions WHERE id = 't1'`).Scan(&card); err != nil || card != nil {
		t.Fatalf("card after delete = %v, %v", card, err)
	}
}
