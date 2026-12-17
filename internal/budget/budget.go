// Package budget implements the tracking budget: per month and category, what was
// budgeted, what was spent (or received), and the balance, with optional rollover.
// It follows Actual's tracking budget (loot-core/src/server/budget/tracking.ts).
package budget

import (
	"context"
	"database/sql"
	"time"

	"mwga/internal/db/gen"
	"mwga/internal/ledger"
)

type Budget struct {
	db  *sql.DB
	now func() time.Time
}

func New(conn *sql.DB) *Budget {
	return &Budget{db: conn, now: time.Now}
}

// CurrentMonth is the current month in the server's time zone.
func (b *Budget) CurrentMonth() string { return b.now().Format(MonthLayout) }

type CategoryMonth struct {
	ID        string
	Name      string
	GroupID   string
	IsIncome  bool
	Hidden    bool // the category or its group is hidden
	Budgeted  int64
	Spent     int64 // expenses negative; for income, the amount received
	CarriedIn int64
	Balance   int64
	Rollover  bool // the balance of this month carries into the next
}

type GroupMonth struct {
	ID         string
	Name       string
	IsIncome   bool
	Budgeted   int64
	Spent      int64
	Balance    int64
	Categories []CategoryMonth
}

type MonthView struct {
	Month           string
	IncomeBudgeted  int64
	IncomeReceived  int64
	ExpenseBudgeted int64
	ExpenseSpent    int64 // negative
	ProjectedSaved  int64
	Saved           int64
	Uncategorized   int64
	Groups          []GroupMonth // visible groups and categories only
}

// Month computes one budget's view for one month. Hidden categories and groups are
// left out of the view and of every total, as in Actual's tracking budget.
func (b *Budget) Month(ctx context.Context, budgetID, month string) (MonthView, error) {
	v := MonthView{Month: month}
	cats, err := b.Categories(ctx, budgetID, month)
	if err != nil {
		return v, err
	}
	groups, err := ledger.New(b.db).CategoryGroups(ctx, budgetID)
	if err != nil {
		return v, err
	}
	byID := map[string]CategoryMonth{}
	for _, c := range cats {
		byID[c.ID] = c
	}
	for _, g := range groups {
		if g.Hidden {
			continue
		}
		gm := GroupMonth{ID: g.ID, Name: g.Name, IsIncome: g.IsIncome}
		for _, c := range g.Categories {
			cm := byID[c.ID]
			if cm.Hidden {
				continue
			}
			gm.Categories = append(gm.Categories, cm)
			gm.Budgeted += cm.Budgeted
			gm.Spent += cm.Spent
			gm.Balance += cm.Balance
		}
		if g.IsIncome {
			v.IncomeBudgeted += gm.Budgeted
			v.IncomeReceived += gm.Spent
		} else {
			v.ExpenseBudgeted += gm.Budgeted
			v.ExpenseSpent += gm.Spent
		}
		v.Groups = append(v.Groups, gm)
	}
	v.ProjectedSaved = v.IncomeBudgeted - v.ExpenseBudgeted
	v.Saved = v.IncomeReceived + v.ExpenseSpent

	start, end := Bounds(month)
	v.Uncategorized, err = gen.New(b.db).CountUncategorized(ctx, gen.CountUncategorizedParams{
		BudgetID: sql.NullString{String: budgetID, Valid: true}, Start: start, End: end,
	})
	return v, err
}

// Categories computes every category of a budget for the month, hidden ones included.
// A category's spending only ever comes from its own budget's accounts: the database
// refuses a category from another budget.
func (b *Budget) Categories(ctx context.Context, budgetID, month string) ([]CategoryMonth, error) {
	d, err := b.load(ctx, month)
	if err != nil {
		return nil, err
	}
	groups, err := ledger.New(b.db).CategoryGroups(ctx, budgetID)
	if err != nil {
		return nil, err
	}
	var out []CategoryMonth
	for _, g := range groups {
		for _, c := range g.Categories {
			cm := d.compute(c.ID, g.IsIncome, month)
			cm.Name, cm.GroupID, cm.Hidden = c.Name, g.ID, c.Hidden || g.Hidden
			out = append(out, cm)
		}
	}
	return out, nil
}

// data holds everything the balance formula needs, keyed by category then month.
type data struct {
	spent     map[string]map[string]int64
	budgets   map[string]map[string]int64
	rollovers map[string][]change
}

type change struct {
	from    string
	enabled bool
}

func (b *Budget) load(ctx context.Context, upTo string) (data, error) {
	q := gen.New(b.db)
	d := data{spent: map[string]map[string]int64{}, budgets: map[string]map[string]int64{}, rollovers: map[string][]change{}}
	_, end := Bounds(upTo)
	spent, err := q.MonthlySpent(ctx, end)
	if err != nil {
		return d, err
	}
	for _, r := range spent {
		put(d.spent, r.CategoryID, r.Month, r.Amount)
	}
	budgets, err := q.ListBudgetAmountsUpTo(ctx, upTo)
	if err != nil {
		return d, err
	}
	for _, r := range budgets {
		put(d.budgets, r.CategoryID, r.Month, r.Amount)
	}
	rolls, err := q.ListRollovers(ctx)
	if err != nil {
		return d, err
	}
	for _, r := range rolls {
		d.rollovers[r.CategoryID] = append(d.rollovers[r.CategoryID], change{r.FromMonth, r.Enabled == 1})
	}
	return d, nil
}

func put(m map[string]map[string]int64, cat, month string, v int64) {
	if m[cat] == nil {
		m[cat] = map[string]int64{}
	}
	m[cat][month] = v
}

// rollover reports whether the category's balance in month carries into the next month.
func (d data) rollover(cat, month string) bool {
	on := false
	for _, c := range d.rollovers[cat] {
		if c.from > month {
			break
		}
		on = c.enabled
	}
	return on
}

// firstMonth is the category's earliest month with a budget or spending, or "" if none.
func (d data) firstMonth(cat string) string {
	first := ""
	for _, m := range []map[string]int64{d.spent[cat], d.budgets[cat]} {
		for month := range m {
			if first == "" || month < first {
				first = month
			}
		}
	}
	return first
}

// compute walks the category's months up to month, carrying the balance where
// rollover was on in the previous month.
func (d data) compute(cat string, isIncome bool, month string) CategoryMonth {
	cm := CategoryMonth{ID: cat, IsIncome: isIncome, Rollover: d.rollover(cat, month)}
	first := d.firstMonth(cat)
	if first == "" || first > month {
		return cm
	}
	var prevBalance int64
	prevRollover := false
	for m := first; m <= month; m = AddMonths(m, 1) {
		budgeted, spent := d.budgets[cat][m], d.spent[cat][m]
		var carried int64
		if prevRollover {
			carried = prevBalance
		}
		balance := budgeted + spent + carried
		if isIncome {
			balance = budgeted - spent + carried
		}
		cm.Budgeted, cm.Spent, cm.CarriedIn, cm.Balance = budgeted, spent, carried, balance
		prevBalance, prevRollover = balance, d.rollover(cat, m)
	}
	return cm
}

type CategoryTransaction struct {
	ID      string
	Date    string
	Amount  int64
	Payee   string
	Account string
	Notes   string
}

// Transactions lists the category's on-budget transactions in the month, newest first.
func (b *Budget) Transactions(ctx context.Context, month, categoryID string) ([]CategoryTransaction, error) {
	start, end := Bounds(month)
	rows, err := gen.New(b.db).ListCategoryTransactions(ctx, gen.ListCategoryTransactionsParams{
		CategoryID: sql.NullString{String: categoryID, Valid: true}, Start: start, End: end,
	})
	if err != nil {
		return nil, err
	}
	out := make([]CategoryTransaction, len(rows))
	for i, r := range rows {
		out[i] = CategoryTransaction{ID: r.ID, Date: r.Date, Amount: r.Amount, Payee: r.PayeeName.String, Account: r.AccountName, Notes: r.Notes}
	}
	return out, nil
}
