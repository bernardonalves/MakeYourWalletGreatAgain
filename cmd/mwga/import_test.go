package main

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mwga/internal/db"
	"mwga/internal/ledger"
)

// The tables the importer reads, with one account and one transaction.
const tinyExport = `
CREATE TABLE accounts (id TEXT PRIMARY KEY, name TEXT, offbudget INTEGER DEFAULT 0, closed INTEGER DEFAULT 0, sort_order REAL, tombstone INTEGER DEFAULT 0);
CREATE TABLE category_groups (id TEXT PRIMARY KEY, name TEXT, is_income INTEGER DEFAULT 0, sort_order REAL, hidden BOOLEAN NOT NULL DEFAULT 0, tombstone INTEGER DEFAULT 0);
CREATE TABLE categories (id TEXT PRIMARY KEY, name TEXT, is_income INTEGER DEFAULT 0, cat_group TEXT, sort_order REAL, hidden BOOLEAN NOT NULL DEFAULT 0, tombstone INTEGER DEFAULT 0);
CREATE TABLE category_mapping (id TEXT PRIMARY KEY, transferId TEXT);
CREATE TABLE payees (id TEXT PRIMARY KEY, name TEXT, category TEXT, tombstone INTEGER DEFAULT 0, transfer_acct TEXT);
CREATE TABLE payee_mapping (id TEXT PRIMARY KEY, targetId TEXT);
CREATE TABLE transactions (id TEXT PRIMARY KEY, isParent INTEGER DEFAULT 0, isChild INTEGER DEFAULT 0, acct TEXT, category TEXT,
  amount INTEGER, description TEXT, notes TEXT, date INTEGER, starting_balance_flag INTEGER DEFAULT 0, transferred_id TEXT,
  sort_order REAL, tombstone INTEGER DEFAULT 0, cleared INTEGER DEFAULT 1, parent_id TEXT, reconciled INTEGER DEFAULT 0);
CREATE TABLE reflect_budgets (id TEXT PRIMARY KEY, month INTEGER, category TEXT, amount INTEGER DEFAULT 0, carryover INTEGER DEFAULT 0);
INSERT INTO accounts VALUES ('vac', 'Vacation', 0, 0, 1, 0);
INSERT INTO category_groups VALUES ('trips', 'Trips', 0, 1, 0, 0);
INSERT INTO categories VALUES ('flights', 'Flights', 0, 'trips', 1, 0, 0);
INSERT INTO category_mapping VALUES ('flights', 'flights');
INSERT INTO transactions (id, acct, category, amount, date, sort_order) VALUES ('t1', 'vac', 'flights', -12000, 20261201, 1);
`

func writeExport(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "db.sqlite")
	src, err := sql.Open("sqlite", "file:"+dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.Exec(tinyExport); err != nil {
		t.Fatal(err)
	}
	src.Close()
	zipPath := filepath.Join(dir, "export.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, _ := zw.Create("Trips/db.sqlite")
	b, _ := os.ReadFile(dbPath)
	w.Write(b)
	zw.Close()
	f.Close()
	return zipPath
}

func TestImportActualCommand(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(ctx, filepath.Join(t.TempDir(), "mwga.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	l := ledger.New(conn)
	export := writeExport(t)
	run := func(args ...string) (string, error) {
		var out bytes.Buffer
		err := importActual(ctx, conn, args, &out)
		return out.String(), err
	}

	if _, err := run(); err == nil || !strings.Contains(err.Error(), "takes an export file") {
		t.Fatalf("no file: %v", err)
	}
	if _, err := l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget}); err != nil {
		t.Fatal(err)
	}
	// Without --budget: an empty database only, as before.
	if _, err := run(export); err == nil || !strings.Contains(err.Error(), "already has accounts") {
		t.Fatalf("into a database with accounts: %v", err)
	}
	if _, err := run(export, "--budget", "Nope"); err == nil || err.Error() != `no budget named "Nope"` {
		t.Fatalf("unknown budget: %v", err)
	}
	trips, err := l.CreateBudget(ctx, "Trips")
	if err != nil {
		t.Fatal(err)
	}
	out, err := run("--budget", "trips", export)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "Imported into Trips: 1 accounts") || !strings.Contains(out, "\n0 mismatches") || !strings.Contains(out, "\n0 budget mismatches") {
		t.Fatalf("report:\n%s", out)
	}
	a, err := l.ResolveAccount(ctx, "Vacation")
	if err != nil || a.BudgetID != trips {
		t.Fatalf("Vacation in %q: %v", a.BudgetID, err)
	}
	if _, err := run(export, "--budget", trips); err == nil || !strings.Contains(err.Error(), "isn't empty") {
		t.Fatalf("again, by id: %v", err)
	}
}
