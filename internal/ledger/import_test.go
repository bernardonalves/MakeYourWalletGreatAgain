package ledger

import (
	"context"
	"slices"
	"testing"
)

func importRows() []ImportRow {
	return []ImportRow{
		{Line: 2, Date: "2026-12-03", Amount: -1250, Payee: "Market", Group: "FOOD", Category: "groceries", Cleared: true},
		{Line: 3, Date: "2026-12-02", Amount: -800, Payee: "Arcade", Group: "Fun", Category: "Games"},
		{Line: 4, Date: "2026-12-02", Amount: -300, Payee: "Arcade", Group: "Fun", Category: "Games", Reconciled: true},
		{Line: 5, Date: "2026-12-01", Amount: 50000, Payee: "Starting Balance", Cleared: true, StartingBalance: true},
	}
}

func TestImportAccount(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	id, res, err := f.l.ImportAccount(ctx, NewAccount{Name: "Card", BudgetID: DefaultBudget}, importRows())
	if err != nil {
		t.Fatal(err)
	}
	if res.Imported != 4 || res.Skipped != 0 || !slices.Equal(res.Uncategorized, []string{"Fun: Games"}) {
		t.Fatalf("result: %+v", res)
	}
	a, _ := f.l.Account(ctx, id)
	if a.Name != "Card" || !a.OnBudget || a.Balance != 47650 || a.ClearedBalance != 48450 {
		t.Fatalf("account: %+v", a)
	}
	rows, _, _ := f.l.Register(ctx, id, 1)
	if len(rows) != 4 || rows[0].Category != "Groceries" || rows[0].Payee != "Market" || rows[1].Amount != -800 || rows[2].Amount != -300 ||
		!rows[2].Reconciled || !rows[2].Cleared || rows[1].Cleared || rows[3].Payee != "Starting Balance" {
		t.Fatalf("register: %+v", rows)
	}
	start, _ := f.l.q().GetTransaction(ctx, mustRow(t, f.l, id, 50000))
	if start.IsStartingBalance != 1 {
		t.Fatal("starting balance flag not kept")
	}

	_, _, err = f.l.ImportAccount(ctx, NewAccount{Name: "card"}, importRows())
	wantError(t, err, "already exists")
}

func mustRow(t *testing.T, l *Ledger, accountID string, amount int64) string {
	t.Helper()
	rows, _, _ := l.Register(context.Background(), accountID, 1)
	for _, r := range rows {
		if r.Amount == amount {
			return r.ID
		}
	}
	t.Fatalf("no row of %d", amount)
	return ""
}

func TestImportSkipsWhatIsAlreadyThere(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	if _, err := f.l.ImportTransactions(ctx, f.savings, 0, importRows()); err != nil {
		t.Fatal(err)
	}
	res, err := f.l.ImportTransactions(ctx, f.savings, 0, importRows())
	if err != nil || res.Imported != 0 || res.Skipped != 4 {
		t.Fatalf("second import: %+v %v", res, err)
	}

	// One coffee entered by hand; the file has two identical ones that day.
	f.l.CreateTransaction(ctx, TxInput{AccountID: f.checking, Date: "2026-12-05", Amount: -120, PayeeName: "Cafe"})
	coffee := ImportRow{Line: 2, Date: "2026-12-05", Amount: -120, Payee: "Coffee Shop"}
	res, err = f.l.ImportTransactions(ctx, f.checking, 0, []ImportRow{coffee, coffee})
	if err != nil || res.Imported != 1 || res.Skipped != 1 {
		t.Fatalf("coffees: %+v %v", res, err)
	}
}

func TestImportOffBudgetDropsCategories(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	res, err := f.l.ImportTransactions(ctx, f.inv, 0, importRows())
	if err != nil || res.Imported != 4 || len(res.Uncategorized) != 0 {
		t.Fatalf("off-budget import: %+v %v", res, err)
	}
	rows, _, _ := f.l.Register(ctx, f.inv, 1)
	for _, r := range rows {
		if r.Category != "" {
			t.Fatalf("off-budget row with a category: %+v", r)
		}
	}
}

func TestImportIsAllOrNothing(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	rows := append(importRows(), ImportRow{Line: 7, Date: "12/06/2026", Amount: -1})
	_, err := f.l.ImportTransactions(ctx, f.savings, 0, rows)
	wantError(t, err, "line 7: date must look like 2026-12-31")
	if got, _, _ := f.l.Register(ctx, f.savings, 1); len(got) != 0 {
		t.Fatalf("rows left behind: %d", len(got))
	}
	_, _, err = f.l.ImportAccount(ctx, NewAccount{Name: "Broken"}, rows)
	wantError(t, err, "line 7")
	accounts, _ := f.l.Accounts(ctx)
	for _, a := range accounts {
		if a.Name == "Broken" {
			t.Fatal("account created by a failed import")
		}
	}

	if err := f.l.CloseAccount(ctx, f.savings); err != nil {
		t.Fatal(err)
	}
	_, err = f.l.ImportTransactions(ctx, f.savings, 0, importRows())
	wantError(t, err, "is closed")
}
