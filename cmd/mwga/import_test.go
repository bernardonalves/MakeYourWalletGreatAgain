package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"mwga/internal/db"
	"mwga/internal/importer/actual/actualtest"
	"mwga/internal/ledger"
)

// One account with one transaction, for the import command.
const tinyExport = `
INSERT INTO accounts VALUES ('vac', 'Vacation', 0, 0, 1, 0);
INSERT INTO category_groups VALUES ('trips', 'Trips', 0, 1, 0, 0);
INSERT INTO categories VALUES ('flights', 'Flights', 0, 'trips', 1, 0, 0);
INSERT INTO category_mapping VALUES ('flights', 'flights');
INSERT INTO transactions (id, acct, category, amount, date, sort_order) VALUES ('t1', 'vac', 'flights', -12000, 20261201, 1);
`

func TestImportActualCommand(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(ctx, filepath.Join(t.TempDir(), "mwga.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	l := ledger.New(conn)
	export := actualtest.Export(t, tinyExport)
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
