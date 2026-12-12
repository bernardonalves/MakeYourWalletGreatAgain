package ledger

import (
	"context"
	"testing"
)

func TestPeople(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	eu := must(t)(f.l.CreatePerson(ctx, "Eu"))
	must(t)(f.l.CreatePerson(ctx, "Namorada"))
	_, err := f.l.CreatePerson(ctx, "eu")
	wantError(t, err, `"eu" is already on the list`)
	wantError(t, f.l.RenamePerson(ctx, eu, "NAMORADA"), "already on the list")
	if err := f.l.RenamePerson(ctx, eu, "Me"); err != nil {
		t.Fatal(err)
	}

	id, _, err := f.l.CreateTransaction(ctx, TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -500, PersonID: eu})
	if err != nil {
		t.Fatal(err)
	}
	people, _ := f.l.People(ctx)
	if len(people) != 2 || people[0].Name != "Me" || people[0].TransactionCount != 1 || people[1].Name != "Namorada" {
		t.Fatalf("people: %+v", people)
	}
	wantError(t, f.l.DeletePerson(ctx, eu), `"Me" is used by 1 transactions`)
	if err := f.l.DeletePerson(ctx, people[1].ID); err != nil {
		t.Fatal(err)
	}
	if tx, _ := f.l.Transaction(ctx, id); tx.PersonID != eu {
		t.Fatalf("person not kept: %+v", tx)
	}
	if row, _ := f.l.RegisterRow(ctx, id); row.PersonName != "Me" {
		t.Fatalf("register row: %+v", row)
	}
}

func TestWhoRules(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	eu := must(t)(f.l.CreatePerson(ctx, "Eu"))
	_, _, err := f.l.CreateTransaction(ctx, TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -1, PersonID: "nobody"})
	wantError(t, err, "unknown person")

	// Transfers never have a who: the pick is dropped, on both sides.
	id, _, err := f.l.CreateTransaction(ctx, TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -100, TransferAccountID: f.savings, PersonID: eu})
	if err != nil {
		t.Fatal(err)
	}
	if tx, _ := f.l.Transaction(ctx, id); tx.PersonID != "" {
		t.Fatalf("transfer kept a who: %+v", tx)
	}
	// Turning a payment into a transfer drops it too.
	pay, _, _ := f.l.CreateTransaction(ctx, TxInput{AccountID: f.checking, Date: "2026-12-02", Amount: -50, PayeeName: "Shop", PersonID: eu})
	if err := f.l.UpdateTransaction(ctx, pay, TxInput{AccountID: f.checking, Date: "2026-12-02", Amount: -50, TransferAccountID: f.savings, PersonID: eu}); err != nil {
		t.Fatal(err)
	}
	if tx, _ := f.l.Transaction(ctx, pay); tx.PersonID != "" {
		t.Fatalf("payment turned transfer kept a who: %+v", tx)
	}
}

func TestAddedBy(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	if _, err := f.l.db.ExecContext(ctx, `INSERT INTO users (id, username, password_hash, created_at) VALUES (3, 'me', 'x', 'now'), (4, 'her', 'x', 'now')`); err != nil {
		t.Fatal(err)
	}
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

	acct, _, err := f.l.ImportAccount(ctx, NewAccount{Name: "Imported", OnBudget: true, CreatedBy: 4}, importRows())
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
