package ledger_test

import (
	"context"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"mwga/internal/auth"
	"mwga/internal/budget"
	"mwga/internal/db"
	"mwga/internal/ledger"
)

func TestOnBudgetRegister(t *testing.T) {
	auth.PasswordCost = bcrypt.MinCost
	ctx := context.Background()
	conn := db.OpenTest(t)
	l := ledger.New(conn)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	id := func(s string, err error) string {
		t.Helper()
		check(err)
		return s
	}
	tx := func(in ledger.TxInput) {
		t.Helper()
		_, _, err := l.CreateTransaction(ctx, in)
		check(err)
	}
	a := auth.New(conn)
	check(a.CreateUser(ctx, "me", "correct horse"))
	_, err := a.AddUser(ctx, "her")
	check(err)
	me, _ := a.UserByName(ctx, "me")
	her, _ := a.UserByName(ctx, "her")

	checking := id(l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget, StartingBalance: 100000}))
	card := id(l.CreateAccount(ctx, ledger.NewAccount{Name: "Card", BudgetID: ledger.DefaultBudget}))
	old := id(l.CreateAccount(ctx, ledger.NewAccount{Name: "Old", BudgetID: ledger.DefaultBudget, StartingBalance: 500}))
	broker := id(l.CreateAccount(ctx, ledger.NewAccount{Name: "Broker"}))
	food := id(l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Food", false))
	groceries := id(l.CreateCategory(ctx, food, "Groceries"))
	restaurants := id(l.CreateCategory(ctx, food, "Restaurants"))
	rent := id(l.CreateCategory(ctx, id(l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Home", false)), "Rent"))

	tx(ledger.TxInput{AccountID: checking, Date: "2026-12-01", Amount: -5000, PayeeName: "Shop", CategoryID: groceries, ForUserID: me.ID})
	tx(ledger.TxInput{AccountID: checking, Date: "2026-12-02", Amount: -3000, PayeeName: "Bistro", CategoryID: restaurants, ForUserID: her.ID})
	tx(ledger.TxInput{AccountID: card, Date: "2026-12-03", Amount: -2000, PayeeName: "Shop", CategoryID: groceries})
	tx(ledger.TxInput{AccountID: checking, Date: "2026-12-04", Amount: -10000, TransferAccountID: card})
	tx(ledger.TxInput{AccountID: checking, Date: "2026-12-05", Amount: -20000, TransferAccountID: broker})
	tx(ledger.TxInput{AccountID: checking, Date: "2026-12-06", Amount: -1500, PayeeName: "Kiosk"})
	tx(ledger.TxInput{AccountID: old, Date: "2026-12-07", Amount: -500, PayeeName: "Landlord", CategoryID: rent})
	tx(ledger.TxInput{AccountID: broker, Date: "2026-12-08", Amount: 1200, PayeeName: "Dividend"})
	check(l.CloseAccount(ctx, old))

	everyone := ledger.RegisterFilter{}
	for name, c := range map[string]struct {
		f     ledger.RegisterFilter
		count int
		total int64
	}{
		// Both starting balances, all three accounts (Old is closed), both legs of the
		// on-budget transfer, the leg into Broker, and nothing of Broker's own.
		"everything": {everyone, 10, 100000 - 5000 - 3000 - 2000 - 10000 + 10000 - 20000 - 1500 + 500 - 500},
		// No who, and not a transfer or a starting balance.
		"shared":      {ledger.RegisterFilter{Who: []ledger.Who{ledger.Shared}}, 3, -2000 - 1500 - 500},
		"me":          {ledger.RegisterFilter{Who: []ledger.Who{ledger.Who(me.ID)}}, 1, -5000},
		"me and her":  {ledger.RegisterFilter{Who: []ledger.Who{ledger.Who(me.ID), ledger.Who(her.ID)}}, 2, -8000},
		"me, shared":  {ledger.RegisterFilter{Who: []ledger.Who{ledger.Who(me.ID), ledger.Shared}}, 4, -5000 - 2000 - 1500 - 500},
		"group":       {ledger.RegisterFilter{GroupIDs: []string{food}}, 3, -10000},
		"category":    {ledger.RegisterFilter{CategoryIDs: []string{groceries}}, 2, -7000},
		"two of them": {ledger.RegisterFilter{CategoryIDs: []string{groceries, rent}}, 3, -7500},
		// A group and a category from another group add up.
		"group and rent": {ledger.RegisterFilter{GroupIDs: []string{food}, CategoryIDs: []string{rent}}, 4, -10500},
		// The leg into Broker and the kiosk; not the on-budget transfer or starting balances.
		"uncategorized":           {ledger.RegisterFilter{Uncategorized: true}, 2, -21500},
		"group and uncategorized": {ledger.RegisterFilter{GroupIDs: []string{food}, Uncategorized: true}, 5, -31500},
		"her in the group":        {ledger.RegisterFilter{Who: []ledger.Who{ledger.Who(her.ID)}, GroupIDs: []string{food}}, 1, -3000},
		"shared groceries":        {ledger.RegisterFilter{Who: []ledger.Who{ledger.Shared}, CategoryIDs: []string{groceries}}, 1, -2000},
	} {
		rows, count, total, err := l.BudgetRegister(ctx, ledger.DefaultBudget, c.f, 1)
		check(err)
		if count != c.count || total != c.total || len(rows) != c.count {
			t.Errorf("%s: %d rows, count %d, total %d; want %d and %d", name, len(rows), count, total, c.count, c.total)
		}
		for _, r := range rows {
			if r.AccountID == broker || r.AccountName == "" {
				t.Errorf("%s: row from Broker or without its account: %+v", name, r)
			}
		}
	}

	// Uncategorized is the same set the Budget page counts.
	v, err := budget.New(conn).Month(ctx, ledger.DefaultBudget, "2026-12")
	check(err)
	if _, n, _, _ := l.BudgetRegister(ctx, ledger.DefaultBudget, ledger.RegisterFilter{Uncategorized: true}, 1); int64(n) != v.Uncategorized {
		t.Fatalf("uncategorized: %d here, %d on the Budget page", n, v.Uncategorized)
	}

	rows, count, _, err := l.BudgetRegister(ctx, ledger.DefaultBudget, everyone, 2)
	check(err)
	if len(rows) != 0 || count != 10 {
		t.Fatalf("page 2: %d rows, count %d", len(rows), count)
	}
	rows, _, _, err = l.BudgetRegister(ctx, ledger.DefaultBudget, everyone, 1)
	check(err)
	if rows[0].Date < rows[len(rows)-1].Date {
		t.Fatalf("not newest first: %s .. %s", rows[0].Date, rows[len(rows)-1].Date)
	}
}
