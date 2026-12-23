package budget

import (
	"context"
	"testing"
	"time"

	"mwga/internal/db"
	"mwga/internal/ledger"
)

type fixture struct {
	b                                 *Budget
	l                                 *ledger.Ledger
	checking, savings, brokerage      string
	groceries, fun, secret, misc, sal string
}

func setup(t *testing.T) fixture {
	t.Helper()
	ctx := context.Background()
	conn := db.OpenTest(t)
	f := fixture{b: New(conn), l: ledger.New(conn)}
	f.b.now = func() time.Time { return time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC) }
	id := func(s string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	f.checking = id(f.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget, StartingBalance: 100000}))
	f.savings = id(f.l.CreateAccount(ctx, ledger.NewAccount{Name: "Savings", BudgetID: ledger.DefaultBudget}))
	f.brokerage = id(f.l.CreateAccount(ctx, ledger.NewAccount{Name: "Brokerage"}))
	food := id(f.l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Food", false))
	f.groceries = id(f.l.CreateCategory(ctx, food, "Groceries"))
	f.fun = id(f.l.CreateCategory(ctx, food, "Fun"))
	f.secret = id(f.l.CreateCategory(ctx, food, "Secret"))
	if err := f.l.UpdateCategory(ctx, f.secret, "Secret", food, true, false); err != nil {
		t.Fatal(err)
	}
	old := id(f.l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Old", false))
	f.misc = id(f.l.CreateCategory(ctx, old, "Misc"))
	if err := f.l.UpdateCategoryGroup(ctx, old, "Old", true); err != nil {
		t.Fatal(err)
	}
	income := id(f.l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Income", true))
	f.sal = id(f.l.CreateCategory(ctx, income, "Salary"))
	return f
}

func (f fixture) spend(t *testing.T, cat, date string, amount int64) {
	t.Helper()
	_, _, err := f.l.CreateTransaction(context.Background(), ledger.TxInput{AccountID: f.checking, Date: date, Amount: amount, CategoryID: cat})
	if err != nil {
		t.Fatal(err)
	}
}

func (f fixture) set(t *testing.T, month string, amounts map[string]int64) {
	t.Helper()
	if err := f.b.SetBudgets(context.Background(), ledger.DefaultBudget, month, amounts); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) cat(t *testing.T, month, id string) CategoryMonth {
	t.Helper()
	c, err := f.b.Category(context.Background(), month, id)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func check(t *testing.T, label string, c CategoryMonth, budgeted, spent, carried, balance int64) {
	t.Helper()
	if c.Budgeted != budgeted || c.Spent != spent || c.CarriedIn != carried || c.Balance != balance {
		t.Errorf("%s: got budgeted %d spent %d carried %d balance %d; want %d %d %d %d",
			label, c.Budgeted, c.Spent, c.CarriedIn, c.Balance, budgeted, spent, carried, balance)
	}
}

func TestBalanceChainAndRollover(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.set(t, "2026-01", map[string]int64{f.groceries: 100, f.fun: 10})
	f.set(t, "2026-02", map[string]int64{f.groceries: 100, f.fun: 10})
	f.set(t, "2026-03", map[string]int64{f.groceries: 50})
	f.spend(t, f.groceries, "2026-01-10", -80)
	f.spend(t, f.groceries, "2026-02-10", -120)
	f.spend(t, f.groceries, "2026-03-10", -10)
	f.spend(t, f.fun, "2026-01-20", -30)

	// Without rollover nothing carries.
	check(t, "groceries feb, no rollover", f.cat(t, "2026-02", f.groceries), 100, -120, 0, -20)

	f.b.SetRollover(ctx, "2026-01", f.groceries, true)
	f.b.SetRollover(ctx, "2026-03", f.groceries, false)
	f.b.SetRollover(ctx, "2026-01", f.fun, true)

	check(t, "groceries jan", f.cat(t, "2026-01", f.groceries), 100, -80, 0, 20)
	check(t, "groceries feb", f.cat(t, "2026-02", f.groceries), 100, -120, 20, 0)
	check(t, "groceries mar", f.cat(t, "2026-03", f.groceries), 50, -10, 0, 40)
	check(t, "groceries apr (rollover off in mar)", f.cat(t, "2026-04", f.groceries), 0, 0, 0, 0)
	check(t, "fun feb, negative carry", f.cat(t, "2026-02", f.fun), 10, 0, -20, -10)
	check(t, "fun dec, carries all year", f.cat(t, "2026-12", f.fun), 0, 0, -10, -10)
	if !f.cat(t, "2026-02", f.groceries).Rollover || f.cat(t, "2026-03", f.groceries).Rollover {
		t.Error("rollover flags")
	}

	// Turning it on from Feb replaces the later "off".
	f.b.SetRollover(ctx, "2026-02", f.groceries, true)
	check(t, "groceries apr after re-enabling", f.cat(t, "2026-04", f.groceries), 0, 0, 40, 40)
}

func TestIncomeAndTotals(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.set(t, "2026-01", map[string]int64{f.groceries: 100, f.fun: 10, f.sal: 3000, f.secret: 50, f.misc: 5})
	f.spend(t, f.groceries, "2026-01-10", -80)
	f.spend(t, f.fun, "2026-01-11", -30)
	f.spend(t, f.secret, "2026-01-12", -40)
	f.spend(t, f.misc, "2026-01-13", -7)
	f.spend(t, f.sal, "2026-01-25", 2900)

	check(t, "salary", f.cat(t, "2026-01", f.sal), 3000, 2900, 0, 100)

	v, err := f.b.Month(ctx, ledger.DefaultBudget, "2026-01")
	if err != nil {
		t.Fatal(err)
	}
	if v.IncomeBudgeted != 3000 || v.IncomeReceived != 2900 || v.ExpenseBudgeted != 110 || v.ExpenseSpent != -110 ||
		v.ProjectedSaved != 2890 || v.Saved != 2790 {
		t.Fatalf("totals: %+v", v)
	}
	for _, g := range v.Groups {
		if g.Name == "Old" {
			t.Error("hidden group shown")
		}
		for _, c := range g.Categories {
			if c.Name == "Secret" {
				t.Error("hidden category shown")
			}
		}
	}
}

func TestUncategorizedCount(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	tx := func(in ledger.TxInput) {
		t.Helper()
		if _, _, err := f.l.CreateTransaction(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	tx(ledger.TxInput{AccountID: f.checking, Date: "2026-06-01", Amount: -5})                                 // counted
	tx(ledger.TxInput{AccountID: f.checking, Date: "2026-06-02", Amount: -5, TransferAccountID: f.savings})   // on-budget transfer: not counted
	tx(ledger.TxInput{AccountID: f.checking, Date: "2026-06-03", Amount: -5, TransferAccountID: f.brokerage}) // to off-budget: counted
	tx(ledger.TxInput{AccountID: f.brokerage, Date: "2026-06-04", Amount: -5})                                // off-budget: not counted
	tx(ledger.TxInput{AccountID: f.checking, Date: "2026-07-01", Amount: -5})                                 // other month
	v, _ := f.b.Month(ctx, ledger.DefaultBudget, "2026-06")
	if v.Uncategorized != 2 {
		t.Fatalf("uncategorized = %d, want 2 (starting balance must not count)", v.Uncategorized)
	}
}

func TestTransferToOffBudgetCountsAsSpending(t *testing.T) {
	f := setup(t)
	_, _, err := f.l.CreateTransaction(context.Background(), ledger.TxInput{
		AccountID: f.checking, Date: "2026-01-05", Amount: -500, TransferAccountID: f.brokerage, CategoryID: f.fun,
	})
	if err != nil {
		t.Fatal(err)
	}
	check(t, "fun", f.cat(t, "2026-01", f.fun), 0, -500, 0, -500)
}

func TestCopyLastMonthAndZero(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.set(t, "2026-02", map[string]int64{f.groceries: 100, f.sal: 3000, f.secret: 50})
	if err := f.b.CopyLastMonth(ctx, ledger.DefaultBudget, "2026-03"); err != nil {
		t.Fatal(err)
	}
	if f.cat(t, "2026-03", f.groceries).Budgeted != 100 || f.cat(t, "2026-03", f.sal).Budgeted != 3000 {
		t.Error("visible categories (income included) should be copied")
	}
	if f.cat(t, "2026-03", f.secret).Budgeted != 0 {
		t.Error("hidden category was copied")
	}
	f.set(t, "2026-03", map[string]int64{f.secret: 7})
	if err := f.b.Zero(ctx, ledger.DefaultBudget, "2026-03"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{f.groceries, f.sal, f.secret} {
		if f.cat(t, "2026-03", id).Budgeted != 0 {
			t.Errorf("%s not zeroed", id)
		}
	}
}

func TestAverages(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	// Groceries: first activity in April; -3 in April, -2 in May.
	f.spend(t, f.groceries, "2026-04-10", -3)
	f.spend(t, f.groceries, "2026-05-10", -2)
	f.spend(t, f.sal, "2026-05-25", 1001)

	// June: start at May (May < current month June). Two months only, because April is the first activity.
	// (-3 + -2) / 2 = -2.5 rounds to -2 like JavaScript, then negated.
	if err := f.b.SetAverage(ctx, ledger.DefaultBudget, "2026-06", 3); err != nil {
		t.Fatal(err)
	}
	if got := f.cat(t, "2026-06", f.groceries).Budgeted; got != 2 {
		t.Errorf("groceries avg3 = %d, want 2", got)
	}
	// Salary's first activity is May: one month, positive.
	if got := f.cat(t, "2026-06", f.sal).Budgeted; got != 1001 {
		t.Errorf("salary avg3 = %d, want 1001", got)
	}

	// September is after the current month, so the window still ends in May.
	avgs, err := f.b.Averages(ctx, "2026-09", f.groceries, false)
	if err != nil {
		t.Fatal(err)
	}
	if avgs[3] != 2 || avgs[12] != 2 {
		t.Errorf("future month averages: %v", avgs)
	}
}

func TestFill(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.set(t, "2026-09", map[string]int64{f.groceries: 100})
	f.set(t, "2026-10", map[string]int64{f.groceries: 120})
	if err := f.b.Fill(ctx, "2026-10", f.groceries, "year-end"); err != nil {
		t.Fatal(err)
	}
	if f.cat(t, "2026-11", f.groceries).Budgeted != 120 || f.cat(t, "2026-12", f.groceries).Budgeted != 120 {
		t.Error("year-end copy")
	}
	if f.cat(t, "2027-01", f.groceries).Budgeted != 0 {
		t.Error("year-end copy spilled into next year")
	}
	if err := f.b.Fill(ctx, "2026-10", f.groceries, "last"); err != nil {
		t.Fatal(err)
	}
	if f.cat(t, "2026-10", f.groceries).Budgeted != 100 {
		t.Error("fill from last month")
	}
}

func TestBudgetingSetting(t *testing.T) {
	ctx := context.Background()
	b := New(db.OpenTest(t))
	if on, err := b.Budgeting(ctx, ledger.DefaultBudget); err != nil || !on {
		t.Fatalf("default: %v %v", on, err)
	}
	for _, on := range []bool{false, false, true} {
		if err := b.SetBudgeting(ctx, ledger.DefaultBudget, on); err != nil {
			t.Fatal(err)
		}
		if got, err := b.Budgeting(ctx, ledger.DefaultBudget); err != nil || got != on {
			t.Fatalf("after SetBudgeting(%v): %v %v", on, got, err)
		}
	}
}
