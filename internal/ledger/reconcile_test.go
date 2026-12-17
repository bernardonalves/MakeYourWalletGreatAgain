package ledger

import (
	"context"
	"testing"
)

func create(t *testing.T, l *Ledger, in TxInput) string {
	t.Helper()
	id, _, err := l.CreateTransaction(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func locked(t *testing.T, l *Ledger, accountID string) (cleared, locked int) {
	t.Helper()
	rows, _, err := l.Register(context.Background(), accountID, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Cleared {
			cleared++
		}
		if r.Reconciled {
			locked++
		}
	}
	return cleared, locked
}

func TestReconcileWithoutCards(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	id := create(t, f.l, TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -500, PayeeName: "Cafe"})

	if _, err := f.l.Reconcile(ctx, f.checking, nil, 0); err == nil {
		t.Fatal("no balance typed")
	}
	c, err := f.l.Reconcile(ctx, f.checking, map[string]int64{"": 100000}, 0)
	if err != nil || c.Matched || len(c.Lines) != 1 || c.Lines[0].Typed != 100000 || c.Lines[0].Mwga != 99500 {
		t.Fatalf("off by 5: %+v %v", c, err)
	}
	if _, n := locked(t, f.l, f.checking); n != 0 {
		t.Fatal("no match locked something")
	}
	if last, _ := f.l.LastReconciliation(ctx, f.checking); last.On != "" {
		t.Fatalf("no match recorded: %+v", last)
	}

	// A match counts uncleared transactions too, and clears them.
	c, err = f.l.Reconcile(ctx, f.checking, map[string]int64{"": 99500}, 0)
	if err != nil || !c.Matched || c.Locked != 2 {
		t.Fatalf("match: %+v %v", c, err)
	}
	if cleared, n := locked(t, f.l, f.checking); cleared != 2 || n != 2 {
		t.Fatalf("after the match: %d cleared, %d locked", cleared, n)
	}
	if last, _ := f.l.LastReconciliation(ctx, f.checking); last.On != f.l.Today() || last.Balance != 99500 || last.Locked != 2 {
		t.Fatalf("recorded: %+v", last)
	}

	in := TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -700, PayeeName: "Cafe", Cleared: true}
	wantError(t, f.l.UpdateTransaction(ctx, id, in), "locked; unlock it first")
	wantError(t, f.l.SetCleared(ctx, id, false), "locked; unlock it first")
	wantError(t, f.l.DeleteTransaction(ctx, id), "locked; unlock it first")

	if err := f.l.Unlock(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := f.l.UpdateTransaction(ctx, id, in); err != nil {
		t.Fatalf("edit after unlocking: %v", err)
	}
	if tx, _ := f.l.Transaction(ctx, id); !tx.Cleared || tx.Reconciled {
		t.Fatalf("after unlocking: cleared %v, locked %v", tx.Cleared, tx.Reconciled)
	}
	// The next match locks only what isn't locked.
	if c, err := f.l.Reconcile(ctx, f.checking, map[string]int64{"": 99300}, 0); err != nil || !c.Matched || c.Locked != 1 {
		t.Fatalf("second match: %+v %v", c, err)
	}

	if err := f.l.CloseAccount(ctx, f.savings); err != nil {
		t.Fatal(err)
	}
	if _, err := f.l.Reconcile(ctx, f.savings, map[string]int64{"": 0}, 0); err == nil {
		t.Fatal("reconciled a closed account")
	}
}

func TestReconcileWithCards(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	visa := must(t)(f.l.CreateCard(ctx, f.checking, "Visa"))
	meal := must(t)(f.l.CreateCard(ctx, f.checking, "Meal"))
	if err := f.l.SetCardBalances(ctx, f.checking, map[string]int64{visa: 60000, meal: 40000}); err != nil {
		t.Fatal(err)
	}

	wantError(t, func() error { _, err := f.l.Reconcile(ctx, f.checking, map[string]int64{visa: 60000}, 0); return err }(), "enter the balance of Meal")
	c, err := f.l.Reconcile(ctx, f.checking, map[string]int64{visa: 60000, meal: 39000}, 0)
	if err != nil || c.Matched || len(c.Lines) != 2 || c.CardsTotal != 100000 {
		t.Fatalf("Meal off: %+v %v", c, err)
	}

	// Every card matches, but a transaction without a card leaves the account off.
	id := create(t, f.l, TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -500, PayeeName: "Cafe"})
	c, err = f.l.Reconcile(ctx, f.checking, map[string]int64{visa: 60000, meal: 40000}, 0)
	if err != nil || c.Matched || c.CardsTotal != 100000 || c.Balance != 99500 {
		t.Fatalf("a transaction without a card: %+v %v", c, err)
	}
	if err := f.l.UpdateTransaction(ctx, id, TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -500, PayeeName: "Cafe", CardID: meal}); err != nil {
		t.Fatal(err)
	}
	c, err = f.l.Reconcile(ctx, f.checking, map[string]int64{visa: 60000, meal: 39500}, 0)
	if err != nil || !c.Matched || c.Locked != 2 {
		t.Fatalf("match: %+v %v", c, err)
	}
}

func TestLockedTransferLegs(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	in := TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -1000, TransferAccountID: f.savings, Notes: "move"}
	id := create(t, f.l, in)
	rows, _, _ := f.l.Register(ctx, f.savings, 1)
	if c, err := f.l.Reconcile(ctx, f.savings, map[string]int64{"": 1000}, 0); err != nil || !c.Matched {
		t.Fatalf("lock Savings: %+v %v", c, err)
	}

	edit := in
	edit.Amount = -2000
	wantError(t, f.l.UpdateTransaction(ctx, id, edit), "in Savings, is locked")
	edit = in
	edit.Notes = "other"
	wantError(t, f.l.UpdateTransaction(ctx, id, edit), "in Savings, is locked")
	edit = in
	edit.TransferAccountID, edit.PayeeName = "", "Shop"
	wantError(t, f.l.UpdateTransaction(ctx, id, edit), "in Savings, is locked")
	wantError(t, f.l.DeleteTransaction(ctx, id), "in Savings, is locked")

	// Only this leg's own fields: the locked side doesn't change, so it's allowed.
	edit = in
	edit.Cleared = true
	edit.CardID = must(t)(f.l.CreateCard(ctx, f.checking, "Visa"))
	if err := f.l.UpdateTransaction(ctx, id, edit); err != nil {
		t.Fatalf("this leg's card and cleared flag: %v", err)
	}

	if err := f.l.Unlock(ctx, rows[0].ID); err != nil {
		t.Fatal(err)
	}
	edit.Amount = -2000
	if err := f.l.UpdateTransaction(ctx, id, edit); err != nil {
		t.Fatalf("after unlocking Savings: %v", err)
	}
}

func TestDeleteAccountWithLockedTransactions(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	for _, amount := range []int64{500, -500} {
		create(t, f.l, TxInput{AccountID: f.inv, Date: "2026-12-01", Amount: amount, PayeeName: "Broker"})
	}
	if c, err := f.l.Reconcile(ctx, f.inv, map[string]int64{"": 0}, 0); err != nil || c.Locked != 2 {
		t.Fatalf("lock: %+v %v", c, err)
	}
	if err := f.l.CloseAccount(ctx, f.inv); err != nil {
		t.Fatal(err)
	}
	if d, err := f.l.AccountDeletion(ctx, f.inv); err != nil || d.Locked != 2 {
		t.Fatalf("preview: %+v %v", d, err)
	}
	if _, err := f.l.DeleteAccount(ctx, f.inv); err != nil {
		t.Fatal(err)
	}
}
