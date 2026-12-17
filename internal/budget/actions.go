package budget

import (
	"context"
	"errors"
	"math"

	"mwga/internal/db/gen"
	"mwga/internal/ledger"
)

func (b *Budget) inTx(ctx context.Context, fn func(q *gen.Queries) error) error {
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(gen.New(tx)); err != nil {
		return err
	}
	return tx.Commit()
}

// setBudget stores an amount; zero removes the row, since a missing row means 0.
func setBudget(ctx context.Context, q *gen.Queries, month, categoryID string, amount int64) error {
	if amount == 0 {
		return q.DeleteBudgetAmount(ctx, gen.DeleteBudgetAmountParams{Month: month, CategoryID: categoryID})
	}
	return q.UpsertBudgetAmount(ctx, gen.UpsertBudgetAmountParams{Month: month, CategoryID: categoryID, Amount: amount})
}

// SetBudgets saves several of a budget's categories' amounts for one month together.
func (b *Budget) SetBudgets(ctx context.Context, budgetID, month string, amounts map[string]int64) error {
	ids, err := b.categoryIDs(ctx, budgetID)
	if err != nil {
		return err
	}
	return b.inTx(ctx, func(q *gen.Queries) error {
		for id, amount := range amounts {
			if !ids[id] {
				return ledger.ErrNotFound
			}
			if err := setBudget(ctx, q, month, id, amount); err != nil {
				return err
			}
		}
		return nil
	})
}

// SetRollover turns rollover on or off from month on, replacing any later setting.
func (b *Budget) SetRollover(ctx context.Context, month, categoryID string, enabled bool) error {
	if _, err := ledger.New(b.db).Category(ctx, categoryID); err != nil {
		return err
	}
	return b.inTx(ctx, func(q *gen.Queries) error {
		if err := q.DeleteRolloversAfter(ctx, gen.DeleteRolloversAfterParams{CategoryID: categoryID, FromMonth: month}); err != nil {
			return err
		}
		if err := q.DeleteRollover(ctx, gen.DeleteRolloverParams{CategoryID: categoryID, FromMonth: month}); err != nil {
			return err
		}
		rows, err := q.ListRollovers(ctx)
		if err != nil {
			return err
		}
		before := false
		for _, r := range rows {
			if r.CategoryID == categoryID {
				before = r.Enabled == 1
			}
		}
		if before == enabled {
			return nil
		}
		return q.UpsertRollover(ctx, gen.UpsertRolloverParams{CategoryID: categoryID, FromMonth: month, Enabled: boolInt(enabled)})
	})
}

// CopyLastMonth sets every visible category's budget to last month's amount.
func (b *Budget) CopyLastMonth(ctx context.Context, budgetID, month string) error {
	d, err := b.load(ctx, month)
	if err != nil {
		return err
	}
	cats, err := b.Categories(ctx, budgetID, month)
	if err != nil {
		return err
	}
	prev := AddMonths(month, -1)
	return b.inTx(ctx, func(q *gen.Queries) error {
		for _, c := range cats {
			if c.Hidden {
				continue
			}
			if err := setBudget(ctx, q, month, c.ID, d.budgets[c.ID][prev]); err != nil {
				return err
			}
		}
		return nil
	})
}

// SetAverage sets every visible category's budget to its average over the last n months.
func (b *Budget) SetAverage(ctx context.Context, budgetID, month string, n int) error {
	d, err := b.load(ctx, month)
	if err != nil {
		return err
	}
	cats, err := b.Categories(ctx, budgetID, month)
	if err != nil {
		return err
	}
	current := b.CurrentMonth()
	return b.inTx(ctx, func(q *gen.Queries) error {
		for _, c := range cats {
			if c.Hidden {
				continue
			}
			if err := setBudget(ctx, q, month, c.ID, d.average(c.ID, c.IsIncome, month, current, n)); err != nil {
				return err
			}
		}
		return nil
	})
}

// Zero clears the month's budget for every category of a budget, hidden ones included.
func (b *Budget) Zero(ctx context.Context, budgetID, month string) error {
	return gen.New(b.db).DeleteBudgetAmountsForMonth(ctx, gen.DeleteBudgetAmountsForMonthParams{Month: month, BudgetID: budgetID})
}

// Fill sets one category's budget from a source: "last" (last month's budget),
// "avg3", "avg6" or "avg12" (average spending), or "year-end" (copy this month's
// amount to every later month of the same year).
func (b *Budget) Fill(ctx context.Context, month, categoryID, source string) error {
	c, err := b.Category(ctx, month, categoryID)
	if err != nil {
		return err
	}
	d, err := b.load(ctx, month)
	if err != nil {
		return err
	}
	return b.inTx(ctx, func(q *gen.Queries) error {
		switch source {
		case "last":
			return setBudget(ctx, q, month, categoryID, d.budgets[categoryID][AddMonths(month, -1)])
		case "avg3", "avg6", "avg12":
			n := map[string]int{"avg3": 3, "avg6": 6, "avg12": 12}[source]
			return setBudget(ctx, q, month, categoryID, d.average(categoryID, c.IsIncome, month, b.CurrentMonth(), n))
		case "year-end":
			for m := AddMonths(month, 1); m[:4] == month[:4]; m = AddMonths(m, 1) {
				if err := setBudget(ctx, q, m, categoryID, c.Budgeted); err != nil {
					return err
				}
			}
			return nil
		}
		return errors.New("unknown fill source " + source)
	})
}

// Averages returns the 3, 6 and 12-month averages Fill would use, for button labels.
func (b *Budget) Averages(ctx context.Context, month, categoryID string, isIncome bool) (map[int]int64, error) {
	d, err := b.load(ctx, month)
	if err != nil {
		return nil, err
	}
	out := map[int]int64{}
	for _, n := range []int{3, 6, 12} {
		out[n] = d.average(categoryID, isIncome, month, b.CurrentMonth(), n)
	}
	return out, nil
}

// average follows Actual's getCategoryAverage: the n months before month (or before
// the current month, if month is next month or later), stopping at the category's
// first month with a budget or spending. Expense averages are negated so the budget
// is positive. Rounded like JavaScript's Math.round.
func (d data) average(cat string, isIncome bool, month, current string, n int) int64 {
	start := AddMonths(month, -1)
	if start >= current {
		start = AddMonths(current, -1)
	}
	first := d.firstMonth(cat)
	var sum int64
	count := 0
	for m := start; count < n; m = AddMonths(m, -1) {
		if first != "" && m < first {
			break
		}
		sum += d.spent[cat][m]
		count++
	}
	if count == 0 {
		return 0
	}
	avg := int64(math.Floor(float64(sum)/float64(count) + 0.5))
	if !isIncome {
		avg = -avg
	}
	return avg
}

// Category computes one category for the month, in the budget it belongs to.
func (b *Budget) Category(ctx context.Context, month, categoryID string) (CategoryMonth, error) {
	budgetID, err := ledger.New(b.db).CategoryBudget(ctx, categoryID)
	if err != nil {
		return CategoryMonth{}, err
	}
	cats, err := b.Categories(ctx, budgetID, month)
	if err != nil {
		return CategoryMonth{}, err
	}
	for _, c := range cats {
		if c.ID == categoryID {
			return c, nil
		}
	}
	return CategoryMonth{}, ledger.ErrNotFound
}

func (b *Budget) categoryIDs(ctx context.Context, budgetID string) (map[string]bool, error) {
	groups, err := ledger.New(b.db).CategoryGroups(ctx, budgetID)
	if err != nil {
		return nil, err
	}
	ids := map[string]bool{}
	for _, g := range groups {
		for _, c := range g.Categories {
			ids[c.ID] = true
		}
	}
	return ids, nil
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}
