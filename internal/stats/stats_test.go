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
	l                            *ledger.Ledger
	chk, food                    string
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
	chk := must(l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget}))
	sav := must(l.CreateAccount(ctx, ledger.NewAccount{Name: "Savings", BudgetID: ledger.DefaultBudget}))
	inv := must(l.CreateAccount(ctx, ledger.NewAccount{Name: "Brokerage"}))
	food := must(l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Food", false))
	home := must(l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Home", false))
	fun := must(l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Fun", false))
	income := must(l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Income", true))
	w := world{s: New(conn), b: budget.New(conn), l: l, chk: chk, food: food}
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
	month := func(who ledger.Who) Month {
		t.Helper()
		m, err := w.s.Month(ctx, ledger.DefaultBudget, "2026-12", who)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}

	all := month(ledger.All)
	if all.Income != 400000 || all.Spent != 136000 || all.Saved != 264000 || all.Uncategorized != 2 || !slices.Equal(all.Users, []int64{1, 2}) {
		t.Fatalf("everyone: income %d spent %d saved %d uncategorized %d users %v", all.Income, all.Spent, all.Saved, all.Uncategorized, all.Users)
	}
	if len(all.Groups) != 2 || all.Groups[0].Name != "Food" || all.Groups[0].Spent != 18000 || all.Groups[1].Name != "Home" || all.Groups[1].Spent != 120000 {
		t.Fatalf("groups: %+v", all.Groups)
	}
	if food := all.Groups[0].Categories; len(food) != 2 || food[0] != (Category{w.groceries, "Groceries", 18000}) || food[1] != (Category{w.restaurants, "Restaurants", -2000}) {
		t.Fatalf("food: %+v", food)
	}

	shared, me, her := month(ledger.Shared), month(1), month(2)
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
	v, err := w.b.Month(ctx, ledger.DefaultBudget, "2026-12")
	if err != nil {
		t.Fatal(err)
	}
	if v.IncomeReceived != all.Income || -v.ExpenseSpent != all.Spent || v.Saved != all.Saved || v.Uncategorized != all.Uncategorized {
		t.Fatalf("budget page: income %d spent %d saved %d uncategorized %d", v.IncomeReceived, -v.ExpenseSpent, v.Saved, v.Uncategorized)
	}
}

// Savings categories are saved, not spent: Saved stays Income - Spent, and the Budget
// page still counts them as spending.
func TestMonthSavingsCategories(t *testing.T) {
	w := setup(t)
	ctx := context.Background()
	must := func(id string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	goals := must(w.l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Goals", false))
	vacation := must(w.l.CreateCategory(ctx, w.food, "Vacation")) // in a group with spending
	emergency := must(w.l.CreateCategory(ctx, goals, "Emergency"))
	car := must(w.l.CreateCategory(ctx, goals, "Car"))
	secret := must(w.l.CreateCategory(ctx, goals, "Secret"))
	for _, c := range []struct {
		id, name, group string
		hidden          bool
	}{{vacation, "Vacation", w.food, false}, {emergency, "Emergency", goals, false}, {car, "Car", goals, false}, {secret, "Secret", goals, true}} {
		if err := w.l.UpdateCategory(ctx, c.id, c.name, c.group, c.hidden, true); err != nil {
			t.Fatal(err)
		}
	}
	add := func(amount int64, category string, who int64) {
		t.Helper()
		if _, _, err := w.l.CreateTransaction(ctx, ledger.TxInput{AccountID: w.chk, Date: "2026-12-15", Amount: amount, CategoryID: category, ForUserID: who}); err != nil {
			t.Fatal(err)
		}
	}
	add(-30000, vacation, 1)
	add(-20000, emergency, 0)
	add(5000, emergency, 0)
	add(8000, car, 2) // taken back out of savings
	add(-1000, secret, 0)

	all, err := w.s.Month(ctx, ledger.DefaultBudget, "2026-12", ledger.All)
	if err != nil {
		t.Fatal(err)
	}
	want := []Category{{vacation, "Vacation", 30000}, {emergency, "Emergency", 15000}, {car, "Car", -8000}}
	if !slices.Equal(all.Savings, want) {
		t.Fatalf("savings: %+v", all.Savings)
	}
	if all.Income != 400000 || all.Spent != 136000 || all.Saved != 264000 || all.LeftOver != 264000-37000 {
		t.Fatalf("income %d spent %d saved %d left over %d", all.Income, all.Spent, all.Saved, all.LeftOver)
	}
	if len(all.Groups) != 2 || len(all.Groups[0].Categories) != 2 || all.Groups[0].Spent != 18000 {
		t.Fatalf("a savings category stayed in its group: %+v", all.Groups)
	}

	v, err := w.b.Month(ctx, ledger.DefaultBudget, "2026-12")
	if err != nil {
		t.Fatal(err)
	}
	if -v.ExpenseSpent != all.Spent+37000 || v.Saved != all.Saved-37000 || v.IncomeReceived != all.Income {
		t.Fatalf("budget page: spent %d saved %d", -v.ExpenseSpent, v.Saved)
	}

	var sum int64
	for _, who := range []ledger.Who{ledger.Shared, 1, 2} {
		m, err := w.s.Month(ctx, ledger.DefaultBudget, "2026-12", who)
		if err != nil {
			t.Fatal(err)
		}
		var moved int64
		for _, c := range m.Savings {
			moved += c.Spent
		}
		if m.LeftOver != m.Saved-moved {
			t.Errorf("who %v: left over %d isn't saved %d minus savings %d", who, m.LeftOver, m.Saved, moved)
		}
		sum += moved
	}
	if sum != 37000 {
		t.Errorf("everyone's savings %d isn't shared plus each person", sum)
	}
}
