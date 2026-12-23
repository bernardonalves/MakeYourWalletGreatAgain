package ledger_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"mwga/internal/budget"
	"mwga/internal/db"
	"mwga/internal/ledger"
	"mwga/internal/stats"
)

func TestBudgets(t *testing.T) {
	ctx := context.Background()
	l := ledger.New(db.OpenTest(t))
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	names := func() string {
		t.Helper()
		bs, err := l.Budgets(ctx)
		check(err)
		var out []string
		for _, b := range bs {
			n := b.Name
			if b.Closed {
				n += " (closed)"
			}
			out = append(out, n)
		}
		return strings.Join(out, ", ")
	}
	if got := names(); got != "Default" {
		t.Fatalf("a new database: %s", got)
	}

	side, err := l.CreateBudget(ctx, " Side ")
	check(err)
	if _, err := l.CreateBudget(ctx, "side"); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("same name: %v", err)
	}
	check(l.RenameBudget(ctx, ledger.DefaultBudget, "Household"))
	check(l.MoveBudget(ctx, side, true))
	if got := names(); got != "Side, Household" {
		t.Fatalf("after rename and move: %s", got)
	}

	// Closing needs the budget's accounts closed, and another open budget.
	acct, err := l.CreateAccount(ctx, ledger.NewAccount{Name: "Side bank", BudgetID: side})
	check(err)
	if err := l.CloseBudget(ctx, side); err == nil || !strings.Contains(err.Error(), "still has 1 open accounts") {
		t.Fatalf("close with an open account: %v", err)
	}
	check(l.CloseAccount(ctx, acct))
	check(l.CloseBudget(ctx, side))
	if err := l.CloseBudget(ctx, ledger.DefaultBudget); err == nil || !strings.Contains(err.Error(), "only open budget") {
		t.Fatalf("close the last open budget: %v", err)
	}
	if _, err := l.CreateAccount(ctx, ledger.NewAccount{Name: "New", BudgetID: side}); err == nil || !strings.Contains(err.Error(), "is closed") {
		t.Fatalf("an account in a closed budget: %v", err)
	}
	if got := names(); got != "Household, Side (closed)" {
		t.Fatalf("after closing: %s", got)
	}
	open, err := l.OpenBudgets(ctx)
	check(err)
	if len(open) != 1 || open[0].ID != ledger.DefaultBudget {
		t.Fatalf("open budgets: %+v", open)
	}
	check(l.ReopenBudget(ctx, side))
	if _, err := l.CreateAccount(ctx, ledger.NewAccount{Name: "Elsewhere", BudgetID: "nope"}); err == nil || !strings.Contains(err.Error(), "unknown budget") {
		t.Fatalf("an unknown budget: %v", err)
	}
}

func TestCopyCategories(t *testing.T) {
	ctx := context.Background()
	l := ledger.New(db.OpenTest(t))
	id := func(s string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	food := id(l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Food", false))
	groceries := id(l.CreateCategory(ctx, food, "Groceries"))
	eatingOut := id(l.CreateCategory(ctx, food, "Eating out"))
	coffee := id(l.CreateCategory(ctx, food, "Coffee"))
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(l.UpdateCategory(ctx, coffee, "Coffee", food, true, false))
	income := id(l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Income", true))
	salary := id(l.CreateCategory(ctx, income, "Salary"))
	side := id(l.CreateBudget(ctx, "Side"))
	// The target already has a FOOD group with Groceries.
	sideFood := id(l.CreateCategoryGroup(ctx, side, "FOOD", false))
	id(l.CreateCategory(ctx, sideFood, "groceries"))

	res, err := l.CopyCategories(ctx, ledger.DefaultBudget, side, []string{groceries, eatingOut, coffee, salary})
	check(err)
	if res != (ledger.CopyResult{Groups: 1, Categories: 3, SkippedGroups: 1, SkippedCategories: 1}) {
		t.Fatalf("result: %+v", res)
	}
	groups, err := l.CategoryGroups(ctx, side)
	check(err)
	var got []string
	for _, g := range groups {
		s := g.Name + ":"
		if g.IsIncome {
			s += "income:"
		}
		for _, c := range g.Categories {
			s += " " + c.Name
			if c.Hidden {
				s += "(hidden)"
			}
		}
		got = append(got, s)
	}
	if want := "FOOD: groceries Eating out Coffee(hidden) | Income:income: Salary"; strings.Join(got, " | ") != want {
		t.Fatalf("side's categories:\n%s\nwant\n%s", strings.Join(got, " | "), want)
	}
	// Copying again adds nothing; the source is untouched.
	if res, err := l.CopyCategories(ctx, ledger.DefaultBudget, side, []string{groceries, salary}); err != nil || res.Groups+res.Categories != 0 {
		t.Fatalf("again: %+v %v", res, err)
	}
	if def, _ := l.CategoryGroups(ctx, ledger.DefaultBudget); len(def) != 2 || len(def[0].Categories) != 3 {
		t.Fatalf("source changed: %+v", def)
	}
	if _, err := l.CopyCategories(ctx, side, side, []string{groceries}); err == nil {
		t.Fatal("copying a budget into itself")
	}
}

func TestSavingsCategories(t *testing.T) {
	ctx := context.Background()
	l := ledger.New(db.OpenTest(t))
	id := func(s string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	goals := id(l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Goals", false))
	income := id(l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Income", true))
	vacation := id(l.CreateCategory(ctx, goals, "Vacation"))
	salary := id(l.CreateCategory(ctx, income, "Salary"))
	if err := l.UpdateCategory(ctx, vacation, "Vacation", goals, false, true); err != nil {
		t.Fatal(err)
	}
	if c, _ := l.Category(ctx, vacation); !c.Savings {
		t.Fatal("savings not saved")
	}
	if err := l.UpdateCategory(ctx, salary, "Salary", income, false, true); err != nil {
		t.Fatal(err)
	}
	if c, _ := l.Category(ctx, salary); c.Savings {
		t.Fatal("an income category became savings")
	}

	// Copying keeps the flag; moving into an income group clears it.
	side := id(l.CreateBudget(ctx, "Side"))
	if _, err := l.CopyCategories(ctx, ledger.DefaultBudget, side, []string{vacation}); err != nil {
		t.Fatal(err)
	}
	if groups, _ := l.CategoryGroups(ctx, side); len(groups) != 1 || !groups[0].Categories[0].Savings {
		t.Fatalf("copy: %+v", groups)
	}
	if err := l.UpdateCategory(ctx, vacation, "Vacation", income, false, true); err != nil {
		t.Fatal(err)
	}
	if c, _ := l.Category(ctx, vacation); c.Savings || c.GroupID != income {
		t.Fatalf("moved into income: %+v", c)
	}
}

// Two budgets keep to themselves: categories, budget pages and statistics. A transfer
// between them is money out of one and into the other; within one it is neither.
func TestTwoBudgets(t *testing.T) {
	ctx := context.Background()
	conn := db.OpenTest(t)
	l, b, st := ledger.New(conn), budget.New(conn), stats.New(conn)
	id := func(s string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	tx := func(in ledger.TxInput) string {
		t.Helper()
		s, _, err := l.CreateTransaction(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	side := id(l.CreateBudget(ctx, "Side"))
	checking := id(l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget, StartingBalance: 100000}))
	savings := id(l.CreateAccount(ctx, ledger.NewAccount{Name: "Savings", BudgetID: ledger.DefaultBudget}))
	sideBank := id(l.CreateAccount(ctx, ledger.NewAccount{Name: "Side bank", BudgetID: side}))
	homeFood := id(l.CreateCategory(ctx, id(l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Food", false)), "Groceries"))
	toSide := id(l.CreateCategory(ctx, id(l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Business", false)), "Into the business"))
	sideFood := id(l.CreateCategory(ctx, id(l.CreateCategoryGroup(ctx, side, "Food", false)), "Groceries"))
	fromHome := id(l.CreateCategory(ctx, id(l.CreateCategoryGroup(ctx, side, "Income", true)), "From home"))

	tx(ledger.TxInput{AccountID: checking, Date: "2026-12-01", Amount: -5000, PayeeName: "Shop", CategoryID: homeFood})
	tx(ledger.TxInput{AccountID: sideBank, Date: "2026-12-02", Amount: -700, PayeeName: "Shop", CategoryID: sideFood})
	// A category of the other budget is refused.
	if _, _, err := l.CreateTransaction(ctx, ledger.TxInput{AccountID: sideBank, Date: "2026-12-03", Amount: -1, CategoryID: homeFood}); err == nil || !strings.Contains(err.Error(), "another budget") {
		t.Fatalf("another budget's category: %v", err)
	}
	// Within a budget: no category on either side.
	within := tx(ledger.TxInput{AccountID: checking, Date: "2026-12-04", Amount: -2000, TransferAccountID: savings, CategoryID: homeFood})
	if got, _ := l.Transaction(ctx, within); got.CategoryID != "" {
		t.Fatalf("a transfer within a budget got a category: %+v", got)
	}
	// Across budgets: this side takes the category; the other side gets its own later,
	// and keeps it when this side is edited.
	across := tx(ledger.TxInput{AccountID: checking, Date: "2026-12-05", Amount: -30000, TransferAccountID: sideBank, CategoryID: toSide})
	var other string
	rows, _, _ := l.Register(ctx, sideBank, 1)
	for _, r := range rows {
		if r.Amount == 30000 {
			other = r.ID
		}
	}
	if err := l.UpdateTransaction(ctx, other, ledger.TxInput{AccountID: sideBank, Date: "2026-12-05", Amount: 30000, TransferAccountID: checking, CategoryID: fromHome}); err != nil {
		t.Fatal(err)
	}
	if err := l.UpdateTransaction(ctx, across, ledger.TxInput{AccountID: checking, Date: "2026-12-05", Amount: -30000, TransferAccountID: sideBank, CategoryID: toSide, Notes: "monthly"}); err != nil {
		t.Fatal(err)
	}
	if o, _ := l.Transaction(ctx, other); o.CategoryID != fromHome || o.Notes != "monthly" {
		t.Fatalf("the other side lost its category: %+v", o)
	}

	home, err := b.Month(ctx, ledger.DefaultBudget, "2026-12")
	if err != nil {
		t.Fatal(err)
	}
	away, err := b.Month(ctx, side, "2026-12")
	if err != nil {
		t.Fatal(err)
	}
	if home.ExpenseSpent != -35000 || home.IncomeReceived != 0 || home.Uncategorized != 0 || len(home.Groups) != 2 {
		t.Fatalf("Default's month: %+v", home)
	}
	if away.ExpenseSpent != -700 || away.IncomeReceived != 30000 || away.Saved != 29300 || len(away.Groups) != 2 {
		t.Fatalf("Side's month: %+v", away)
	}
	// Uncategorized counts per budget, and a transfer across budgets with no category
	// counts in its budget.
	tx(ledger.TxInput{AccountID: sideBank, Date: "2026-12-06", Amount: -100, TransferAccountID: checking})
	home, _ = b.Month(ctx, ledger.DefaultBudget, "2026-12")
	away, _ = b.Month(ctx, side, "2026-12")
	if home.Uncategorized != 1 || away.Uncategorized != 1 {
		t.Fatalf("uncategorized: Default %d, Side %d", home.Uncategorized, away.Uncategorized)
	}
	homeStats, err := st.Month(ctx, ledger.DefaultBudget, "2026-12", ledger.All)
	if err != nil {
		t.Fatal(err)
	}
	if homeStats.Spent != 35000 || homeStats.Income != 0 {
		t.Fatalf("Default's statistics: %+v", homeStats)
	}
	if sideStats, _ := st.Month(ctx, side, "2026-12", ledger.All); sideStats.Spent != 700 || sideStats.Income != 30000 {
		t.Fatalf("Side's statistics: %+v", sideStats)
	}
	// The combined view lists one budget's accounts.
	_, n, total, err := l.BudgetRegister(ctx, side, ledger.RegisterFilter{}, 1)
	if err != nil || n != 3 || total != -700+30000-100 {
		t.Fatalf("Side's combined view: %d rows, total %d, %v", n, total, err)
	}
	// Copying categories and moving them stays inside a budget.
	if err := l.UpdateCategory(ctx, sideFood, "Groceries", mustGroup(t, l, ledger.DefaultBudget, "Food"), false, false); err == nil || !strings.Contains(err.Error(), "another budget") {
		t.Fatalf("moving a category to another budget's group: %v", err)
	}
	if _, err := l.ResolveCategory(ctx, side, homeFood); !errors.Is(err, ledger.ErrNotFound) {
		t.Fatalf("resolving another budget's category by id: %v", err)
	}
	c, err := l.ResolveCategory(ctx, side, "groceries")
	if err != nil || c.ID != sideFood {
		t.Fatalf("resolving by name in a budget: %+v %v", c, err)
	}
	if !reflect.DeepEqual(names(t, l, side), []string{"Food", "Income"}) {
		t.Fatalf("side's groups: %v", names(t, l, side))
	}
}

func mustGroup(t *testing.T, l *ledger.Ledger, budgetID, name string) string {
	t.Helper()
	groups, err := l.CategoryGroups(context.Background(), budgetID)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range groups {
		if g.Name == name {
			return g.ID
		}
	}
	t.Fatalf("no group %q", name)
	return ""
}

func names(t *testing.T, l *ledger.Ledger, budgetID string) []string {
	t.Helper()
	groups, err := l.CategoryGroups(context.Background(), budgetID)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, g := range groups {
		out = append(out, g.Name)
	}
	return out
}
