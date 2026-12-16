package db

import (
	"context"
	"database/sql"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pressly/goose/v3"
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

func TestMigrationGivesEverythingToTheFirstUser(t *testing.T) {
	ctx := context.Background()
	conn, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "m.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	sub, _ := fs.Sub(migrations, "migrations")
	p, err := goose.NewProvider(goose.DialectSQLite3, conn, sub)
	if err != nil {
		t.Fatal(err)
	}
	exec := func(queries ...string) {
		t.Helper()
		for _, q := range queries {
			if _, err := conn.ExecContext(ctx, q); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}
	}
	if _, err := p.UpTo(ctx, 5); err != nil {
		t.Fatal(err)
	}
	exec(
		`INSERT INTO users (id, username, password_hash, created_at) VALUES (7, 'me', 'x', 'now')`,
		`INSERT INTO accounts (id, name, sort_order) VALUES ('a', 'Checking', 1), ('b', 'Savings', 2)`,
		`INSERT INTO transactions (id, account_id, date, amount, sort_order) VALUES ('t1', 'a', '2026-01-01', -1, 1)`,
		`INSERT INTO api_tokens (name, token_hash, created_at) VALUES ('iphone', x'01', 'now')`,
	)
	if _, err := p.Up(ctx); err != nil {
		t.Fatal(err)
	}

	var createdBy, owner, admin int64
	var name string
	if err := conn.QueryRowContext(ctx, `SELECT created_by FROM transactions WHERE id = 't1'`).Scan(&createdBy); err != nil || createdBy != 7 {
		t.Fatalf("transaction added by %d, %v", createdBy, err)
	}
	if err := conn.QueryRowContext(ctx, `SELECT is_admin FROM users WHERE id = 7`).Scan(&admin); err != nil || admin != 1 {
		t.Fatalf("first user admin = %d, %v", admin, err)
	}
	if err := conn.QueryRowContext(ctx, `SELECT user_id, name FROM api_tokens`).Scan(&owner, &name); err != nil || owner != 7 || name != "iphone" {
		t.Fatalf("token: %d %q %v", owner, name, err)
	}

	exec(
		`UPDATE transactions SET for_user_id = 7 WHERE id = 't1'`,
		`INSERT INTO transactions (id, account_id, date, amount, transfer_id, sort_order) VALUES ('t2', 'a', '2026-01-01', -5, 't3', 2), ('t3', 'b', '2026-01-01', 5, 't2', 3)`,
	)
	for name, q := range map[string]string{
		"insert": `INSERT INTO transactions (id, account_id, date, amount, transfer_id, for_user_id, sort_order) VALUES ('t4', 'a', '2026-01-01', -5, 't2', 7, 4)`,
		"update": `UPDATE transactions SET for_user_id = 7 WHERE id = 't2'`,
	} {
		if _, err := conn.ExecContext(ctx, q); err == nil || !strings.Contains(err.Error(), "transfers cannot have a who") {
			t.Errorf("%s: got %v", name, err)
		}
	}

	// The migration rolls back and applies again.
	if _, err := p.Down(ctx); err != nil {
		t.Fatalf("down: %v", err)
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("up again: %v", err)
	}
}

func TestBackup(t *testing.T) {
	ctx := context.Background()
	conn := OpenTest(t)
	if _, err := conn.Exec(`INSERT INTO accounts (id, name, sort_order) VALUES ('a', 'Checking', 1)`); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "copy.db")
	if err := Backup(ctx, conn, path); err != nil {
		t.Fatal(err)
	}
	if err := Backup(ctx, conn, path); err == nil {
		t.Fatal("backing up over an existing file worked")
	}
	copied, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer copied.Close()
	var name string
	if err := copied.QueryRow(`SELECT name FROM accounts WHERE id = 'a'`).Scan(&name); err != nil || name != "Checking" {
		t.Fatalf("copy: %q %v", name, err)
	}
}
