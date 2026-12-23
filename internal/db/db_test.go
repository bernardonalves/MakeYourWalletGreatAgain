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
		`INSERT INTO accounts (id, name, on_budget, budget_id, sort_order) VALUES ('on', 'Checking', 1, 'default', 1), ('off', 'Brokerage', 0, NULL, 2)`,
		`INSERT INTO category_groups (id, budget_id, name, sort_order) VALUES ('g', 'default', 'Food', 1)`,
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
		`INSERT INTO accounts (id, name, budget_id, sort_order) VALUES ('a', 'Checking', 'default', 1), ('b', 'Savings', 'default', 2)`,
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

func TestLockedTransactionsDontChange(t *testing.T) {
	conn := OpenTest(t)
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO accounts (id, name, budget_id, sort_order) VALUES ('a', 'Checking', 'default', 1), ('b', 'Savings', 'default', 2)`,
		`INSERT INTO payees (id, name) VALUES ('p', 'Shop')`,
		`INSERT INTO transactions (id, account_id, date, amount, sort_order, cleared, reconciled) VALUES ('t1', 'a', '2026-01-01', -1, 1, 1, 1)`,
	} {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	for name, q := range map[string]string{
		"amount":  `UPDATE transactions SET amount = -2 WHERE id = 't1'`,
		"account": `UPDATE transactions SET account_id = 'b' WHERE id = 't1'`,
		"date":    `UPDATE transactions SET date = '2026-01-02' WHERE id = 't1'`,
		"cleared": `UPDATE transactions SET cleared = 0 WHERE id = 't1'`,
		"delete":  `DELETE FROM transactions WHERE id = 't1'`,
	} {
		if _, err := conn.ExecContext(ctx, q); err == nil || !strings.Contains(err.Error(), "locked; unlock it first") {
			t.Errorf("%s: got %v", name, err)
		}
	}
	// Housekeeping still works, and unlocking in the same statement is allowed.
	for _, q := range []string{
		`UPDATE transactions SET payee_id = 'p', notes = 'x' WHERE id = 't1'`,
		`UPDATE transactions SET reconciled = 0, amount = -3 WHERE id = 't1'`,
		`DELETE FROM transactions WHERE id = 't1'`,
	} {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			t.Errorf("%s: %v", q, err)
		}
	}
}

func TestRulesShape(t *testing.T) {
	conn := OpenTest(t)
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO accounts (id, name, budget_id, sort_order) VALUES ('a', 'Checking', 'default', 1)`,
		`INSERT INTO payees (id, name) VALUES ('p', 'Shop')`,
		`INSERT INTO rules (id, set_payee_id, sort_order) VALUES ('r', 'p', 1)`,
		`INSERT INTO rule_conditions (id, rule_id, field, op, value, position) VALUES ('c1', 'r', 'payee', 'contains', 'shop', 0)`,
		`INSERT INTO rule_conditions (id, rule_id, field, op, account_id, position) VALUES ('c2', 'r', 'account', 'is', 'a', 1)`,
	} {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	for name, q := range map[string]string{
		"no action":             `INSERT INTO rules (id, sort_order) VALUES ('r2', 2)`,
		"unknown payee":         `INSERT INTO rules (id, set_payee_id, sort_order) VALUES ('r2', 'nope', 2)`,
		"unknown field":         `INSERT INTO rule_conditions (id, rule_id, field, op, position) VALUES ('c3', 'r', 'amount', 'is', 2)`,
		"account without one":   `INSERT INTO rule_conditions (id, rule_id, field, op, position) VALUES ('c3', 'r', 'account', 'is', 2)`,
		"account, contains":     `INSERT INTO rule_conditions (id, rule_id, field, op, account_id, position) VALUES ('c3', 'r', 'account', 'contains', 'a', 2)`,
		"payee with an account": `INSERT INTO rule_conditions (id, rule_id, field, op, account_id, position) VALUES ('c3', 'r', 'payee', 'is', 'a', 2)`,
		"a payee in use":        `DELETE FROM payees WHERE id = 'p'`,
	} {
		if _, err := conn.ExecContext(ctx, q); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := conn.ExecContext(ctx, `DELETE FROM rules WHERE id = 'r'`); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM rule_conditions`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("conditions left after deleting the rule: %d %v", n, err)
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
	if _, err := conn.Exec(`INSERT INTO accounts (id, name, budget_id, sort_order) VALUES ('a', 'Checking', 'default', 1)`); err != nil {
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

func TestMigrationPutsEverythingInTheDefaultBudget(t *testing.T) {
	ctx := context.Background()
	conn, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "m.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)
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
	refused := func(want string, queries map[string]string) {
		t.Helper()
		for name, q := range queries {
			if _, err := conn.ExecContext(ctx, q); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s: got %v, want %q", name, err, want)
			}
		}
	}
	one := func(q string) string {
		t.Helper()
		var v sql.NullString
		if err := conn.QueryRowContext(ctx, q).Scan(&v); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return v.String
	}
	if _, err := p.UpTo(ctx, 6); err != nil {
		t.Fatal(err)
	}
	exec(
		`INSERT INTO accounts (id, name, on_budget, sort_order) VALUES ('a', 'Checking', 1, 1), ('o', 'Broker', 0, 2)`,
		`INSERT INTO category_groups (id, name, sort_order) VALUES ('g', 'Food', 1)`,
		`INSERT INTO category_groups (id, name, is_income, sort_order) VALUES ('inc', 'Income', 1, 2)`,
		`INSERT INTO categories (id, group_id, name, sort_order) VALUES ('c', 'g', 'Groceries', 1), ('pay', 'inc', 'Salary', 1)`,
		`INSERT INTO budgets (month, category_id, amount) VALUES ('2026-12', 'c', 30000)`,
		`INSERT INTO rollovers (category_id, from_month, enabled) VALUES ('c', '2026-11', 1)`,
		`INSERT INTO settings (key, value) VALUES ('budgeting', 'off')`,
		`INSERT INTO transactions (id, account_id, date, amount, category_id, sort_order) VALUES ('t1', 'a', '2026-12-01', -1000, 'c', 1)`,
	)
	if _, err := p.Up(ctx); err != nil {
		t.Fatal(err)
	}

	for q, want := range map[string]string{
		`SELECT name || ':' || budgeting || ':' || closed FROM budgets`: "Default:0:0",
		`SELECT count(*) FROM settings WHERE key = 'budgeting'`:         "0",
		`SELECT budget_id FROM accounts WHERE id = 'a'`:                 "default",
		`SELECT budget_id FROM accounts WHERE id = 'o'`:                 "",
		`SELECT group_concat(budget_id) FROM category_groups`:           "default,default",
		`SELECT amount FROM budget_amounts WHERE category_id = 'c'`:     "30000",
		`SELECT count(*) FROM rollovers`:                                "1",
		`SELECT category_id FROM transactions WHERE id = 't1'`:          "c",
		`SELECT count(*) FROM categories`:                               "2",
		`SELECT count(*) FROM pragma_foreign_key_check`:                 "0",
	} {
		if got := one(q); got != want {
			t.Errorf("%s = %q, want %q", q, got, want)
		}
	}

	exec(`INSERT INTO budgets (id, name, sort_order) VALUES ('b2', 'Side', 2)`,
		`INSERT INTO accounts (id, name, on_budget, budget_id, sort_order) VALUES ('s', 'Side bank', 1, 'b2', 3)`,
		// Group names are unique per budget now.
		`INSERT INTO category_groups (id, budget_id, name, sort_order) VALUES ('g2', 'b2', 'Food', 3)`,
		`INSERT INTO categories (id, group_id, name, sort_order) VALUES ('c2', 'g2', 'Groceries', 1)`,
		`INSERT INTO transactions (id, account_id, date, amount, category_id, sort_order) VALUES ('t2', 's', '2026-12-02', -500, 'c2', 2)`,
		`INSERT INTO transactions (id, account_id, date, amount, sort_order) VALUES ('t3', 'a', '2026-12-03', -100, 3)`,
	)
	refused("UNIQUE", map[string]string{"group name twice in a budget": `INSERT INTO category_groups (id, budget_id, name, sort_order) VALUES ('g3', 'b2', 'FOOD', 4)`})
	refused("an account is on budget exactly when it belongs to a budget", map[string]string{
		"on budget, no budget":      `INSERT INTO accounts (id, name, on_budget, sort_order) VALUES ('x', 'X', 1, 9)`,
		"off budget, a budget":      `INSERT INTO accounts (id, name, on_budget, budget_id, sort_order) VALUES ('x', 'X', 0, 'b2', 9)`,
		"a budget that isn't there": `INSERT INTO accounts (id, name, on_budget, budget_id, sort_order) VALUES ('x', 'X', 1, 'nope', 9)`,
	})
	refused("an account cannot move to another budget", map[string]string{
		"move":       `UPDATE accounts SET budget_id = 'b2' WHERE id = 'a'`,
		"off budget": `UPDATE accounts SET on_budget = 0, budget_id = NULL WHERE id = 'a'`,
	})
	refused("no such budget", map[string]string{"group": `INSERT INTO category_groups (id, budget_id, name, sort_order) VALUES ('g4', 'nope', 'X', 5)`})
	refused("a category group cannot move to another budget", map[string]string{"group": `UPDATE category_groups SET budget_id = 'b2' WHERE id = 'g'`})
	refused("a category cannot move to another budget", map[string]string{"category": `UPDATE categories SET group_id = 'g2' WHERE id = 'c'`})
	refused("a transaction's category must be in its account's budget", map[string]string{
		"insert":       `INSERT INTO transactions (id, account_id, date, amount, category_id, sort_order) VALUES ('t4', 'a', '2026-12-04', -1, 'c2', 4)`,
		"set category": `UPDATE transactions SET category_id = 'c2' WHERE id = 't3'`,
		"move account": `UPDATE transactions SET account_id = 's' WHERE id = 't1'`,
	})

	// Down puts the old shape back, setting included (here, with the second budget's
	// rows removed first: Down can't keep two groups named Food).
	exec(`DELETE FROM transactions WHERE id = 't2'`, `DELETE FROM accounts WHERE id = 's'`, `DELETE FROM categories WHERE id = 'c2'`,
		`DELETE FROM category_groups WHERE id = 'g2'`, `DELETE FROM budgets WHERE id = 'b2'`)
	if _, err := p.DownTo(ctx, 6); err != nil {
		t.Fatal(err)
	}
	if got := one(`SELECT value FROM settings WHERE key = 'budgeting'`); got != "off" {
		t.Errorf("budgeting after Down = %q", got)
	}
	if got := one(`SELECT amount FROM budgets WHERE category_id = 'c'`); got != "30000" {
		t.Errorf("amounts after Down = %q", got)
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("Up again: %v", err)
	}
}

func TestInterestLimits(t *testing.T) {
	conn := OpenTest(t)
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO budgets (id, name, sort_order) VALUES ('other', 'Other', 2)`,
		`INSERT INTO accounts (id, name, on_budget, budget_id, sort_order) VALUES ('a', 'Savings', 1, 'default', 1), ('b', 'Joint', 1, 'other', 2), ('off', 'Broker', 0, NULL, 3)`,
		`INSERT INTO category_groups (id, budget_id, name, is_income, sort_order) VALUES ('g', 'default', 'Income', 1, 1)`,
		`INSERT INTO categories (id, group_id, name, sort_order) VALUES ('c', 'g', 'Interest', 1)`,
		`INSERT INTO cards (id, account_id, name) VALUES ('ca', 'a', 'Visa')`,
		`INSERT INTO interest (account_id, schedule, tanb, tax, year_days, category_id, card_id, counted_through) VALUES ('a', 'daily', 2500, 28000, 365, 'c', 'ca', '2026-12-01')`,
		`INSERT INTO interest (account_id, schedule, tanb, tax, year_days, counted_through) VALUES ('off', 'monthly', 2125, 0, 360, '2026-11-30')`,
	} {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	const insert = `INSERT INTO interest (account_id, schedule, tanb, tax, year_days, category_id, card_id, counted_through) VALUES `
	for name, q := range map[string]string{
		"schedule":              `UPDATE interest SET schedule = 'weekly' WHERE account_id = 'a'`,
		"no rate":               `UPDATE interest SET tanb = 0 WHERE account_id = 'a'`,
		"tax over 100%":         `UPDATE interest SET tax = 100001 WHERE account_id = 'a'`,
		"year":                  `UPDATE interest SET year_days = 366 WHERE account_id = 'a'`,
		"negative unpaid":       `UPDATE interest SET unpaid = -1 WHERE account_id = 'a'`,
		"category off budget":   `UPDATE interest SET category_id = 'c' WHERE account_id = 'off'`,
		"other account's card":  `UPDATE interest SET card_id = 'ca' WHERE account_id = 'off'`,
		"other budget category": insert + `('b', 'daily', 2500, 0, 365, 'c', NULL, '2026-12-01')`,
		"other card on insert":  insert + `('b', 'daily', 2500, 0, 365, NULL, 'ca', '2026-12-01')`,
	} {
		if _, err := conn.ExecContext(ctx, q); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}

	// Deleting the category or the card clears it; deleting the account removes the row.
	for _, q := range []string{`DELETE FROM categories WHERE id = 'c'`, `DELETE FROM cards WHERE id = 'ca'`, `DELETE FROM accounts WHERE id = 'off'`} {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	var rows, set int
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*), COUNT(category_id) + COUNT(card_id) FROM interest`).Scan(&rows, &set); err != nil || rows != 1 || set != 0 {
		t.Fatalf("after deleting: %d rows, %d still set, %v", rows, set, err)
	}
}

func TestSavingsCategoriesLimits(t *testing.T) {
	conn := OpenTest(t)
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO category_groups (id, budget_id, name, is_income, sort_order) VALUES ('e', 'default', 'Goals', 0, 1), ('i', 'default', 'Income', 1, 2)`,
		`INSERT INTO categories (id, group_id, name, savings, sort_order) VALUES ('vacation', 'e', 'Vacation', 1, 1)`,
		`INSERT INTO categories (id, group_id, name, sort_order) VALUES ('salary', 'i', 'Salary', 1)`,
	} {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	for name, q := range map[string]string{
		"not 0 or 1":        `UPDATE categories SET savings = 2 WHERE id = 'vacation'`,
		"income on insert":  `INSERT INTO categories (id, group_id, name, savings, sort_order) VALUES ('bonus', 'i', 'Bonus', 1, 2)`,
		"income on update":  `UPDATE categories SET savings = 1 WHERE id = 'salary'`,
		"moved into income": `UPDATE categories SET group_id = 'i' WHERE id = 'vacation'`,
	} {
		if _, err := conn.ExecContext(ctx, q); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
