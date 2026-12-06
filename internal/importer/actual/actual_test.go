package actual

import (
	"archive/zip"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"mwga/internal/db"
	"mwga/internal/ledger"
)

// Columns are a subset of Actual's schema (sql/init.sql plus migrations) covering what the importer reads.
const actualSchema = `
CREATE TABLE accounts (id TEXT PRIMARY KEY, name TEXT, offbudget INTEGER DEFAULT 0, closed INTEGER DEFAULT 0, sort_order REAL, tombstone INTEGER DEFAULT 0);
CREATE TABLE category_groups (id TEXT PRIMARY KEY, name TEXT, is_income INTEGER DEFAULT 0, sort_order REAL, hidden BOOLEAN NOT NULL DEFAULT 0, tombstone INTEGER DEFAULT 0);
CREATE TABLE categories (id TEXT PRIMARY KEY, name TEXT, is_income INTEGER DEFAULT 0, cat_group TEXT, sort_order REAL, hidden BOOLEAN NOT NULL DEFAULT 0, tombstone INTEGER DEFAULT 0);
CREATE TABLE category_mapping (id TEXT PRIMARY KEY, transferId TEXT);
CREATE TABLE payees (id TEXT PRIMARY KEY, name TEXT, category TEXT, tombstone INTEGER DEFAULT 0, transfer_acct TEXT);
CREATE TABLE payee_mapping (id TEXT PRIMARY KEY, targetId TEXT);
CREATE TABLE transactions (id TEXT PRIMARY KEY, isParent INTEGER DEFAULT 0, isChild INTEGER DEFAULT 0, acct TEXT, category TEXT,
  amount INTEGER, description TEXT, notes TEXT, date INTEGER, starting_balance_flag INTEGER DEFAULT 0, transferred_id TEXT,
  sort_order REAL, tombstone INTEGER DEFAULT 0, cleared INTEGER DEFAULT 1, parent_id TEXT, reconciled INTEGER DEFAULT 0);
`

const actualData = `
INSERT INTO accounts VALUES ('chk', 'Checking', 0, 0, 1, 0), ('sav', 'Savings', 0, 0, 2, 0),
  ('inv', 'Brokerage', 1, 0, 3, 0), ('old', 'Old', 0, 1, 4, 1);
INSERT INTO category_groups VALUES ('food', 'Food', 0, 1, 0, 0), ('inc', 'Income', 1, 2, 0, 0), ('gone', 'Gone', 0, 3, 0, 1);
INSERT INTO categories VALUES ('groc', 'Groceries', 0, 'food', 1, 0, 0), ('rest', 'Restaurants', 0, 'food', 2, 0, 0),
  ('sal', 'Salary', 1, 'inc', 1, 0, 0), ('orph', 'Orphan', 0, 'gone', 1, 0, 0), ('dead', 'Dead', 0, 'food', 3, 0, 1);
-- 'dead' was deleted with its transactions moved to 'rest'.
INSERT INTO category_mapping VALUES ('groc', 'groc'), ('rest', 'rest'), ('sal', 'sal'), ('dead', 'rest');
INSERT INTO payees VALUES ('p1', 'Supermarket', NULL, 0, NULL), ('p2', 'supermarket', NULL, 0, NULL),
  ('p3', 'Employer', NULL, 0, NULL), ('p4', 'Merged Away', NULL, 1, NULL),
  ('tp-chk', '', NULL, 0, 'chk'), ('tp-sav', '', NULL, 0, 'sav'), ('tp-inv', '', NULL, 0, 'inv');
-- p4 was merged into p3.
INSERT INTO payee_mapping VALUES ('p1', 'p1'), ('p2', 'p2'), ('p3', 'p3'), ('p4', 'p3'),
  ('tp-chk', 'tp-chk'), ('tp-sav', 'tp-sav'), ('tp-inv', 'tp-inv');
INSERT INTO transactions (id, acct, category, amount, description, notes, date, transferred_id, sort_order, tombstone, cleared, reconciled, starting_balance_flag) VALUES
  ('t1', 'chk', NULL, 500000, NULL, NULL, 20260101, NULL, 1, 0, 1, 1, 1),
  ('t2', 'chk', 'sal', 300000, 'p4', 'pay', 20260125, NULL, 2, 0, 1, 0, 0),
  ('t3', 'chk', 'groc', -4550, 'p1', NULL, 20260126, NULL, 3, 0, 0, 0, 0),
  ('t4', 'chk', 'dead', -2000, 'p2', NULL, 20260127, NULL, 4, 0, 1, 0, 0),
  ('t5', 'chk', NULL, -100000, 'tp-sav', NULL, 20260128, 't6', 5, 0, 1, 0, 0),
  ('t6', 'sav', NULL, 100000, 'tp-chk', NULL, 20260128, 't5', 6, 0, 0, 0, 0),
  ('t7', 'chk', NULL, -999, 'p1', NULL, 20260129, NULL, 7, 1, 1, 0, 0),
  ('t8', 'inv', 'groc', 25000, 'tp-chk', NULL, 20260130, 'missing', 8, 0, 1, 0, 0),
  ('t9', 'old', NULL, 1, 'p1', NULL, 20260130, NULL, 9, 0, 1, 0, 0),
  ('t10', 'chk', 'orph', -300, 'p1', NULL, 20260131, NULL, 10, 0, 1, 0, 0);
`

func makeExport(t *testing.T, sqlText string) string {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "db.sqlite")
	conn, err := sql.Open("sqlite", "file:"+dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(actualSchema + sqlText); err != nil {
		t.Fatal(err)
	}
	conn.Close()

	zipPath := filepath.Join(dir, "export.zip")
	f, _ := os.Create(zipPath)
	zw := zip.NewWriter(f)
	w, _ := zw.Create("My-Budget/db.sqlite")
	b, _ := os.ReadFile(dbPath)
	w.Write(b)
	m, _ := zw.Create("My-Budget/metadata.json")
	m.Write([]byte(`{"budgetName":"My Budget"}`))
	zw.Close()
	f.Close()
	return zipPath
}

func TestImport(t *testing.T) {
	ctx := context.Background()
	dst := db.OpenTest(t)
	r, err := Import(ctx, dst, makeExport(t, actualData))
	if err != nil {
		t.Fatal(err)
	}

	if r.Accounts != 3 || r.Groups != 2 || r.Categories != 3 || r.Payees != 2 || r.Transactions != 8 {
		t.Fatalf("counts: %+v", r)
	}
	if r.Mismatches != 0 {
		t.Fatalf("mismatches: %+v", r.Balances)
	}
	if len(r.MergedPayees) != 1 || len(r.SkippedCategories) != 1 || len(r.UnpairedTransfers) != 1 || r.OffBudgetCategoriesCleared != 1 {
		t.Fatalf("report: %+v", r)
	}

	l := ledger.New(dst)
	chk, _ := l.Account(ctx, "chk")
	if chk.Balance != 500000+300000-4550-2000-100000-300 || chk.ClearedBalance != chk.Balance+4550 {
		t.Fatalf("checking: %+v", chk)
	}

	t2, _ := l.Transaction(ctx, "t2")
	if t2.PayeeName != "Employer" || t2.CategoryID != "sal" || t2.Notes != "pay" || t2.Date != "2026-01-25" {
		t.Fatalf("merged payee mapping: %+v", t2)
	}
	t4, _ := l.Transaction(ctx, "t4")
	if t4.PayeeName != "Supermarket" || t4.CategoryID != "rest" {
		t.Fatalf("duplicate payee and deleted category mapping: %+v", t4)
	}
	t5, _ := l.Transaction(ctx, "t5")
	if t5.TransferAccountID != "sav" || t5.PayeeName != "" {
		t.Fatalf("transfer pair: %+v", t5)
	}
	t8, _ := l.Transaction(ctx, "t8")
	if t8.TransferAccountID != "" || t8.CategoryID != "" || t8.Amount != 25000 {
		t.Fatalf("unpaired off-budget transfer: %+v", t8)
	}
	t10, _ := l.Transaction(ctx, "t10")
	if t10.CategoryID != "" {
		t.Fatalf("category of a dead group should be dropped: %+v", t10)
	}
	t1, _ := l.Transaction(ctx, "t1")
	if !t1.Reconciled {
		t.Fatalf("reconciled flag lost: %+v", t1)
	}

	// A second import must not run.
	if _, err := Import(ctx, dst, makeExport(t, actualData)); err == nil {
		t.Fatal("import into non-empty database should fail")
	}
}

func TestImportRejectsSplits(t *testing.T) {
	data := actualData + `INSERT INTO transactions (id, acct, amount, date, isParent, sort_order) VALUES ('s1', 'chk', -100, 20260201, 1, 11);`
	_, err := Import(context.Background(), db.OpenTest(t), makeExport(t, data))
	if err == nil {
		t.Fatal("expected split error")
	}
}

func TestImportRejectsDuplicateNames(t *testing.T) {
	data := actualData + `INSERT INTO categories VALUES ('groc2', 'GROCERIES', 0, 'food', 9, 0, 0);
		INSERT INTO accounts VALUES ('chk2', 'checking', 0, 0, 9, 0);`
	dst := db.OpenTest(t)
	_, err := Import(context.Background(), dst, makeExport(t, data))
	var dup *DuplicateNamesError
	if !errors.As(err, &dup) || len(dup.Names) != 2 {
		t.Fatalf("expected 2 duplicates, got %v", err)
	}
	var n int
	dst.QueryRow(`SELECT COUNT(*) FROM accounts`).Scan(&n)
	if n != 0 {
		t.Fatal("failed import left rows behind")
	}
}
