package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"mwga/internal/db"
	"mwga/internal/ledger"
)

func TestDeleteAccountCommand(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "mwga.db")
	conn, err := db.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	l := ledger.New(conn)
	checking, _ := l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", OnBudget: true, StartingBalance: 10000})
	broker, _ := l.CreateAccount(ctx, ledger.NewAccount{Name: "Old Broker", OnBudget: false})
	if _, _, err := l.CreateTransaction(ctx, ledger.TxInput{AccountID: checking, Date: "2026-12-01", Amount: -500, TransferAccountID: broker}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := l.CreateTransaction(ctx, ledger.TxInput{AccountID: broker, Date: "2026-12-02", Amount: -500, TransferAccountID: checking}); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (string, error) {
		var out bytes.Buffer
		err := deleteAccount(ctx, conn, path, args, &out)
		return out.String(), err
	}
	backups := func() []string {
		files, _ := filepath.Glob(path + ".before-delete-*")
		return files
	}

	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"no name":         {nil, "delete-account takes an account name"},
		"two names":       {[]string{"a", "b"}, "delete-account takes an account name"},
		"unknown":         {[]string{"nope", "--yes"}, `no account named "nope"`},
		"still open":      {[]string{"old broker", "--yes"}, "Old Broker is open; close it first"},
		"open, on budget": {[]string{"--yes", "Checking"}, "Checking is open"},
	} {
		if _, err := run(c.args...); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
	if err := l.CloseAccount(ctx, broker); err != nil {
		t.Fatal(err)
	}

	out, err := run("old broker")
	if err != nil || !strings.Contains(out, "Old Broker (closed, off budget) would be deleted with 2 transactions and 0 cards.") ||
		!strings.Contains(out, `2 transfers with other accounts: their other side stays there, as a plain transaction paid to "Old Broker".`) ||
		!strings.Contains(out, "Nothing has changed.") {
		t.Fatalf("preview: %v\n%s", err, out)
	}
	if _, err := l.Account(ctx, broker); err != nil || len(backups()) != 0 {
		t.Fatalf("the preview changed something: %v, backups %v", err, backups())
	}

	out, err = run("Old Broker", "--yes")
	if err != nil || !strings.Contains(out, "Deleted Old Broker, with 2 transactions and 0 cards.") || !strings.Contains(out, "Backup from just before: "+path+".before-delete-Old-Broker-") {
		t.Fatalf("delete: %v\n%s", err, out)
	}
	if _, err := l.Account(ctx, broker); err == nil {
		t.Fatal("Old Broker is still there")
	}
	files := backups()
	if len(files) != 1 {
		t.Fatalf("backups: %v", files)
	}
	copied, err := db.Open(ctx, files[0])
	if err != nil {
		t.Fatal(err)
	}
	defer copied.Close()
	if _, err := ledger.New(copied).ResolveAccount(ctx, "Old Broker"); err != nil {
		t.Fatalf("the backup doesn't hold Old Broker: %v", err)
	}
}

// Accounts imported closed from Actual can still hold money; the command says so.
func TestDeleteAccountCommandWithMoneyLeft(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "mwga.db")
	conn, err := db.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := ledger.New(conn).CreateAccount(ctx, ledger.NewAccount{Name: "Old Loan", OnBudget: false, StartingBalance: 128973}); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`UPDATE accounts SET closed = 1 WHERE name = 'Old Loan'`); err != nil {
		t.Fatal(err)
	}
	// The preview first, then the deletion.
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"Old Loan"}, "It still holds 1,289.73, which goes with it."},
		{[]string{"Old Loan", "--yes"}, "The 1,289.73 it held went with it."},
	} {
		var out bytes.Buffer
		if err := deleteAccount(ctx, conn, path, c.args, &out); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), c.want) {
			t.Errorf("%v: %s", c.args, out.String())
		}
	}
}

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{"Old Broker / EUR": "Old-Broker-EUR", "loan_2019": "loan_2019", "//": "account"} {
		if got := slug(in); got != want {
			t.Errorf("slug(%q) = %q, want %q", in, got, want)
		}
	}
}
