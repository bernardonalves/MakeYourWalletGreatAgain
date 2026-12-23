package ledger

import (
	"context"
	"strings"

	"mwga/internal/db/gen"
)

// DefaultBudget is the id migration 00007 gave the budget that holds everything
// from before there were several. It is an ordinary budget otherwise: it can be
// renamed and closed.
const DefaultBudget = "default"

// Budget is one of the instance's budgets: it holds on-budget accounts and category
// groups. See docs/specs/multiple-budgets.md.
type Budget struct {
	ID        string
	Name      string
	Budgeting bool // false: tracks spending only
	Closed    bool
}

// Budgets returns the open budgets in order, then the closed ones.
func (l *Ledger) Budgets(ctx context.Context) ([]Budget, error) {
	rows, err := l.q().ListBudgets(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Budget, len(rows))
	for i, r := range rows {
		out[i] = toBudget(r)
	}
	return out, nil
}

// OpenBudgets is Budgets without the closed ones.
func (l *Ledger) OpenBudgets(ctx context.Context) ([]Budget, error) {
	all, err := l.Budgets(ctx)
	var open []Budget
	for _, b := range all {
		if !b.Closed {
			open = append(open, b)
		}
	}
	return open, err
}

func (l *Ledger) Budget(ctx context.Context, id string) (Budget, error) {
	r, err := l.q().GetBudget(ctx, id)
	if err != nil {
		return Budget{}, notFound(err)
	}
	return toBudget(r), nil
}

// EmptyBudgets returns the ids of the budgets with no accounts and no category
// groups: the ones an Actual export can be imported into.
func (l *Ledger) EmptyBudgets(ctx context.Context) (map[string]bool, error) {
	ids, err := l.q().ListEmptyBudgets(ctx)
	out := map[string]bool{}
	for _, id := range ids {
		out[id] = true
	}
	return out, err
}

func toBudget(r gen.Budget) Budget {
	return Budget{ID: r.ID, Name: r.Name, Budgeting: r.Budgeting == 1, Closed: r.Closed == 1}
}

func (l *Ledger) CreateBudget(ctx context.Context, name string) (string, error) {
	name, err := cleanName("name", name)
	if err != nil {
		return "", err
	}
	id := NewID()
	err = l.inTx(ctx, func(q *gen.Queries) error {
		order, err := q.NextBudgetSortOrder(ctx)
		if err != nil {
			return err
		}
		return q.CreateBudget(ctx, gen.CreateBudgetParams{ID: id, Name: name, SortOrder: order})
	})
	if isUniqueViolation(err) {
		return "", invalid("name", "a budget named %q already exists", name)
	}
	return id, err
}

func (l *Ledger) RenameBudget(ctx context.Context, id, name string) error {
	name, err := cleanName("name", name)
	if err != nil {
		return err
	}
	if _, err := l.Budget(ctx, id); err != nil {
		return err
	}
	err = l.q().RenameBudget(ctx, gen.RenameBudgetParams{Name: name, ID: id})
	if isUniqueViolation(err) {
		return invalid("name", "a budget named %q already exists", name)
	}
	return err
}

// MoveBudget swaps an open budget with its open neighbor.
func (l *Ledger) MoveBudget(ctx context.Context, id string, up bool) error {
	return l.inTx(ctx, func(q *gen.Queries) error {
		rows, err := q.ListBudgets(ctx)
		if err != nil {
			return err
		}
		var ids []string
		for _, r := range rows {
			if r.Closed == 0 {
				ids = append(ids, r.ID)
			}
		}
		return reorder(ids, id, up, func(id string, order float64) error {
			return q.SetBudgetSortOrder(ctx, gen.SetBudgetSortOrderParams{SortOrder: order, ID: id})
		})
	})
}

// CloseBudget hides a budget once all its accounts are closed, as long as another
// budget stays open. Nothing in it is deleted; ReopenBudget brings it back.
func (l *Ledger) CloseBudget(ctx context.Context, id string) error {
	return l.inTx(ctx, func(q *gen.Queries) error {
		b, err := q.GetBudget(ctx, id)
		if err != nil {
			return notFound(err)
		}
		if b.Closed == 1 {
			return nil
		}
		n, err := q.CountOpenBudgetAccounts(ctx, nullString(id))
		if err != nil {
			return err
		}
		if n > 0 {
			return invalid("budget", "%s still has %d open accounts; close them first", b.Name, n)
		}
		open, err := q.CountOpenBudgets(ctx)
		if err != nil {
			return err
		}
		if open <= 1 {
			return invalid("budget", "%s is the only open budget", b.Name)
		}
		return q.SetBudgetClosed(ctx, gen.SetBudgetClosedParams{Closed: 1, ID: id})
	})
}

func (l *Ledger) ReopenBudget(ctx context.Context, id string) error {
	if _, err := l.Budget(ctx, id); err != nil {
		return err
	}
	return l.q().SetBudgetClosed(ctx, gen.SetBudgetClosedParams{Closed: 0, ID: id})
}

// CopyResult says what CopyCategories added, and what it found already there.
type CopyResult struct {
	Groups, Categories               int
	SkippedGroups, SkippedCategories int // already in the target, by name (any case)
}

// CopyCategories copies the given categories of the budget from into the budget to,
// with their groups, in one database transaction. A group the target already has
// (by name, any case) gets the categories it lacks; nothing is duplicated. Names,
// order, hidden and savings flags and income groups are copied; amounts and rollovers
// are not.
func (l *Ledger) CopyCategories(ctx context.Context, from, to string, categoryIDs []string) (CopyResult, error) {
	var res CopyResult
	if from == to {
		return res, invalid("budget", "pick another budget to copy from")
	}
	want := map[string]bool{}
	for _, id := range categoryIDs {
		want[id] = true
	}
	err := l.inTx(ctx, func(q *gen.Queries) error {
		if _, err := q.GetBudget(ctx, from); err != nil {
			return notFound(err)
		}
		if b, err := q.GetBudget(ctx, to); err != nil {
			return notFound(err)
		} else if b.Closed == 1 {
			return invalid("budget", "%s is closed", b.Name)
		}
		source, err := groupsOf(ctx, q, from)
		if err != nil {
			return err
		}
		target, err := groupsOf(ctx, q, to)
		if err != nil {
			return err
		}
		have := map[string]*CategoryGroup{} // the target's groups by lowercase name
		for i := range target {
			have[strings.ToLower(target[i].Name)] = &target[i]
		}
		for _, g := range source {
			var picked []Category
			for _, c := range g.Categories {
				if want[c.ID] {
					picked = append(picked, c)
				}
			}
			if len(picked) == 0 {
				continue
			}
			dest, ok := have[strings.ToLower(g.Name)]
			if ok {
				res.SkippedGroups++
			} else {
				order, err := q.NextGroupSortOrder(ctx)
				if err != nil {
					return err
				}
				id := NewID()
				if err := q.CreateCategoryGroup(ctx, gen.CreateCategoryGroupParams{
					ID: id, BudgetID: to, Name: g.Name, IsIncome: boolInt(g.IsIncome), Hidden: boolInt(g.Hidden), SortOrder: order,
				}); err != nil {
					return err
				}
				res.Groups++
				dest = &CategoryGroup{ID: id, Name: g.Name}
				have[strings.ToLower(g.Name)] = dest
			}
			existing := map[string]bool{}
			for _, c := range dest.Categories {
				existing[strings.ToLower(c.Name)] = true
			}
			for _, c := range picked {
				if existing[strings.ToLower(c.Name)] {
					res.SkippedCategories++
					continue
				}
				order, err := q.NextCategorySortOrder(ctx, dest.ID)
				if err != nil {
					return err
				}
				if err := q.CreateCategory(ctx, gen.CreateCategoryParams{
					ID: NewID(), GroupID: dest.ID, Name: c.Name, Hidden: boolInt(c.Hidden), Savings: boolInt(c.Savings), SortOrder: order,
				}); err != nil {
					return err
				}
				existing[strings.ToLower(c.Name)] = true
				res.Categories++
			}
		}
		return nil
	})
	return res, err
}
