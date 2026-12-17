package ledger

import (
	"context"
	"testing"
)

// addUsers adds two users straight into the database (auth owns creating them).
func addUsers(t *testing.T, l *Ledger) {
	t.Helper()
	if _, err := l.db.ExecContext(context.Background(), `INSERT INTO users (id, username, password_hash, created_at) VALUES (3, 'me', 'x', 'now'), (4, 'her', 'x', 'now')`); err != nil {
		t.Fatal(err)
	}
}

func TestWho(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	addUsers(t, f.l)
	_, _, err := f.l.CreateTransaction(ctx, TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -1, ForUserID: 99})
	wantError(t, err, "unknown user")

	id, _, err := f.l.CreateTransaction(ctx, TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -500, ForUserID: 4})
	if err != nil {
		t.Fatal(err)
	}
	if tx, _ := f.l.Transaction(ctx, id); tx.ForUserID != 4 {
		t.Fatalf("who not kept: %+v", tx)
	}
	if row, _ := f.l.RegisterRow(ctx, id); row.ForName != "her" {
		t.Fatalf("register row: %+v", row)
	}

	// Transfers never have a who: the pick is dropped, also when a payment becomes one.
	tr, _, err := f.l.CreateTransaction(ctx, TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -100, TransferAccountID: f.savings, ForUserID: 3})
	if err != nil {
		t.Fatal(err)
	}
	if tx, _ := f.l.Transaction(ctx, tr); tx.ForUserID != 0 {
		t.Fatalf("transfer kept a who: %+v", tx)
	}
	if err := f.l.UpdateTransaction(ctx, id, TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -500, TransferAccountID: f.savings, ForUserID: 4}); err != nil {
		t.Fatal(err)
	}
	if tx, _ := f.l.Transaction(ctx, id); tx.ForUserID != 0 {
		t.Fatalf("payment turned transfer kept a who: %+v", tx)
	}
}

func TestAddedBy(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	addUsers(t, f.l)
	in := TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -100, TransferAccountID: f.savings, CreatedBy: 3}
	id, _, err := f.l.CreateTransaction(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	rows, _, _ := f.l.Register(ctx, f.savings, 1)
	for _, tid := range []string{id, rows[0].ID} {
		if tx, _ := f.l.Transaction(ctx, tid); tx.CreatedByName != "me" {
			t.Fatalf("added by on %s: %q", tid, tx.CreatedByName)
		}
	}

	// Someone else editing it doesn't change who added it.
	in.Amount, in.CreatedBy = -200, 4
	if err := f.l.UpdateTransaction(ctx, id, in); err != nil {
		t.Fatal(err)
	}
	if tx, _ := f.l.Transaction(ctx, id); tx.CreatedByName != "me" {
		t.Fatalf("added by after an edit: %q", tx.CreatedByName)
	}

	acct, _, err := f.l.ImportAccount(ctx, NewAccount{Name: "Imported", BudgetID: DefaultBudget, CreatedBy: 4}, importRows())
	if err != nil {
		t.Fatal(err)
	}
	imported, _, _ := f.l.Register(ctx, acct, 1)
	if tx, _ := f.l.Transaction(ctx, imported[0].ID); tx.CreatedByName != "her" {
		t.Fatalf("imported added by %q", tx.CreatedByName)
	}
	if tx, _ := f.l.Transaction(ctx, mustRow(t, f.l, f.checking, 100000)); tx.CreatedByName != "" {
		t.Fatalf("starting balance without a user: %q", tx.CreatedByName)
	}
}

func TestParseWho(t *testing.T) {
	for in, want := range map[string]Who{"": All, "all": All, "shared": Shared, "7": 7, "0": All, "-3": All, "x": All} {
		if got := ParseWho(in); got != want {
			t.Errorf("ParseWho(%q) = %d, want %d", in, got, want)
		}
	}
	for _, w := range []Who{All, Shared, 7} {
		if ParseWho(w.String()) != w {
			t.Errorf("%d doesn't round-trip through %q", w, w.String())
		}
	}
}
