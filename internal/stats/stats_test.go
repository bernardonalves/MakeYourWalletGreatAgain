package stats

import (
	"context"
	"slices"
	"testing"

	"mwga/internal/budget"
	"mwga/internal/db"
	"mwga/internal/ledger"
)

type world struct {
	s                            *Stats
	b                            *budget.Budget
	groceries, restaurants, rent string
}

// setup is two users and shared money in December 2026, with everything the
// statistics must leave out: hidden categories, a transfer, uncategorized and
// off-budget transactions, and another month.
func setup(t *testing.T) world {
	t.Helper()
	ctx := context.Background()
	conn := db.OpenTest(t)
	l := ledger.New(conn)
	exec := func(q string) {
		t.Helper()
		if _, err := conn.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO users (id, username, password_hash, created_at) VALUES (1, 'me', 'x', 'now'), (2, 'her', 'x', 'now')`)
	must := func(id string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	chk := must(l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", OnBudget: true}))
	sav := must(l.CreateAccount(ctx, ledger.NewAccount{Name: "Savings", OnBudget: true}))
	inv := must(l.CreateAccount(ctx, ledger.NewAccount{Name: "Brokerage"}))
	food := must(l.CreateCategoryGroup(ctx, "Food", false))
	home := must(l.CreateCategoryGroup(ctx, "Home", false))
	fun := must(l.CreateCategoryGroup(ctx, "Fun", false))
	income := must(l.CreateCategoryGroup(ctx, "Income", true))
	w := world{s: New(conn), b: budget.New(conn)}
	w.groceries = must(l.CreateCategory(ctx, food, "Groceries"))
	w.restaurants = must(l.CreateCategory(ctx, food, "Restaurants"))
	w.rent = must(l.CreateCategory(ctx, home, "Rent"))
	old := must(l.CreateCategory(ctx, home, "Old"))
	games := must(l.CreateCategory(ctx, fun, "Games"))
	salary := must(l.CreateCategory(ctx, income, "Salary"))
	exec(`UPDATE categories SET hidden = 1 WHERE id = '` + old + `'`)
	exec(`UPDATE category_groups SET hidden = 1 WHERE id = '` + fun + `'`)

	add := func(account, date string, amount int64, category string, who int64) {
		t.Helper()
		if _, _, err := l.CreateTransaction(ctx, ledger.TxInput{AccountID: account, Date: date, Amount: amount, CategoryID: category, ForUserID: who}); err != nil {
			t.Fatal(err)
		}
	}
	add(chk, "2026-12-01", 300000, salary, 1)
	add(chk, "2026-12-01", 100000, salary, 2)
	add(chk, "2026-12-03", -10000, w.groceries, 1)
	add(chk, "2026-12-04", -5000, w.groceries, 2)
	add(chk, "2026-12-05", -3000, w.groceries, 0)
	add(chk, "2026-12-06", -4000, w.restaurants, 2)
	add(chk, "2026-12-07", 6000, w.restaurants, 2) // a refund bigger than the spending
	add(chk, "2026-12-08", -120000, w.rent, 0)
	add(chk, "2026-12-09", -1000, old, 1)
	add(chk, "2026-12-09", -500, games, 1)
	add(chk, "2026-12-10", -700, "", 1)
	add(chk, "2026-12-10", -300, "", 0)
	add(inv, "2026-12-11", 10000, "", 0)
	add(chk, "2026-11-30", -99900, w.groceries, 1)
	if _, _, err := l.CreateTransaction(ctx, ledger.TxInput{AccountID: chk, Date: "2026-12-12", Amount: -50000, TransferAccountID: sav}); err != nil {
		t.Fatal(err)
	}
	return w
}

func TestMonthPerWho(t *testing.T) {
	w := setup(t)
	ctx := context.Background()
	month := func(who Who) Month {
		t.Helper()
		m, err := w.s.Month(ctx, "2026-12", who)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}

	all := month(All)
	if all.Income != 400000 || all.Spent != 136000 || all.Saved != 264000 || all.Uncategorized != 2 || !slices.Equal(all.Users, []int64{1, 2}) {
		t.Fatalf("everyone: income %d spent %d saved %d uncategorized %d users %v", all.Income, all.Spent, all.Saved, all.Uncategorized, all.Users)
	}
	if len(all.Groups) != 2 || all.Groups[0].Name != "Food" || all.Groups[0].Spent != 18000 || all.Groups[1].Name != "Home" || all.Groups[1].Spent != 120000 {
		t.Fatalf("groups: %+v", all.Groups)
	}
	if food := all.Groups[0].Categories; len(food) != 2 || food[0] != (Category{w.groceries, "Groceries", 18000}) || food[1] != (Category{w.restaurants, "Restaurants", -2000}) {
		t.Fatalf("food: %+v", food)
	}

	shared, me, her := month(Shared), month(1), month(2)
	for name, got := range map[string][2]int64{
		"shared": {shared.Income, shared.Spent}, "me": {me.Income, me.Spent}, "her": {her.Income, her.Spent},
	} {
		want := map[string][2]int64{"shared": {0, 123000}, "me": {300000, 10000}, "her": {100000, 3000}}[name]
		if got != want {
			t.Errorf("%s: income and spent %v, want %v", name, got, want)
		}
	}
	if shared.Income+me.Income+her.Income != all.Income || shared.Spent+me.Spent+her.Spent != all.Spent {
		t.Error("everyone isn't shared plus each person")
	}
	if shared.Saved != -123000 || shared.Uncategorized != 1 || me.Uncategorized != 1 || her.Uncategorized != 0 {
		t.Errorf("shared saved %d, uncategorized shared %d me %d her %d", shared.Saved, shared.Uncategorized, me.Uncategorized, her.Uncategorized)
	}

	// Everyone matches the Budget page.
	v, err := w.b.Month(ctx, "2026-12")
	if err != nil {
		t.Fatal(err)
	}
	if v.IncomeReceived != all.Income || -v.ExpenseSpent != all.Spent || v.Saved != all.Saved || v.Uncategorized != all.Uncategorized {
		t.Fatalf("budget page: income %d spent %d saved %d uncategorized %d", v.IncomeReceived, -v.ExpenseSpent, v.Saved, v.Uncategorized)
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
