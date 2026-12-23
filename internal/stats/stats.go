// Package stats summarises a month for the Statistics page: income, spending per
// category group and category, and what was saved, for everyone, shared money or one
// person. It counts what the Budget page counts, except that savings categories are
// saved, not spent. See docs/specs/statistics.md and docs/specs/savings-categories.md.
package stats

import (
	"context"
	"database/sql"

	"mwga/internal/budget"
	"mwga/internal/db/gen"
	"mwga/internal/ledger"
)

// Category is one expense category's net spending: payments minus refunds, positive
// when money went out. For a savings category, positive when money went into savings.
type Category struct {
	ID, Name string
	Spent    int64
}

// Group is an expense group. Spent sums its categories that spent money (the ones a
// Sankey can draw); Categories also holds those that took in more than they spent.
type Group struct {
	ID, Name   string
	Spent      int64
	Categories []Category
}

type Month struct {
	Month                string
	Income, Spent, Saved int64      // Saved = Income - Spent, < 0 when spending beat income
	Groups               []Group    // expense groups, without their savings categories
	Savings              []Category // savings categories with money this month
	LeftOver             int64      // Saved minus the savings categories: what stayed in the accounts
	Uncategorized        int64
	Users                []int64 // users with transactions this month, for the who switch
}

type Stats struct{ db *sql.DB }

func New(conn *sql.DB) *Stats { return &Stats{db: conn} }

// Month adds up one budget's month for who.
func (s *Stats) Month(ctx context.Context, budgetID, month string, who ledger.Who) (Month, error) {
	m := Month{Month: month}
	q := gen.New(s.db)
	start, end := budget.Bounds(month)
	all, err := q.ListCategories(ctx)
	if err != nil {
		return m, err
	}
	var cats []gen.ListCategoriesRow
	in := map[string]bool{}
	for _, c := range all {
		if c.BudgetID == budgetID {
			cats = append(cats, c)
			in[c.ID] = true
		}
	}
	flows, err := q.MonthFlows(ctx, gen.MonthFlowsParams{Start: start, End: end})
	if err != nil {
		return m, err
	}
	seen := map[int64]bool{}
	byCategory := map[string]int64{}
	for _, f := range flows {
		if !in[f.CategoryID] {
			continue // another budget's
		}
		if f.ForUserID.Valid && !seen[f.ForUserID.Int64] {
			seen[f.ForUserID.Int64] = true
			m.Users = append(m.Users, f.ForUserID.Int64)
		}
		if who.Includes(f.ForUserID) {
			byCategory[f.CategoryID] += f.Amount
		}
	}

	var moved int64 // into savings categories, net
	for _, c := range cats {
		if c.Hidden == 1 || c.GroupHidden == 1 {
			continue // left out of every total, as on the Budget page
		}
		amount := byCategory[c.ID]
		if c.IsIncome == 1 {
			m.Income += amount
			continue
		}
		if c.Savings == 1 {
			if amount != 0 {
				m.Savings = append(m.Savings, Category{ID: c.ID, Name: c.Name, Spent: -amount})
				moved -= amount
			}
			continue
		}
		m.Spent -= amount
		if amount == 0 {
			continue
		}
		if len(m.Groups) == 0 || m.Groups[len(m.Groups)-1].ID != c.GroupID {
			m.Groups = append(m.Groups, Group{ID: c.GroupID, Name: c.GroupName})
		}
		g := &m.Groups[len(m.Groups)-1]
		g.Categories = append(g.Categories, Category{ID: c.ID, Name: c.Name, Spent: -amount})
		if -amount > 0 {
			g.Spent += -amount
		}
	}
	m.Saved = m.Income - m.Spent
	m.LeftOver = m.Saved - moved

	counts, err := q.UncategorizedByWho(ctx, gen.UncategorizedByWhoParams{
		BudgetID: sql.NullString{String: budgetID, Valid: true}, Start: start, End: end,
	})
	if err != nil {
		return m, err
	}
	for _, c := range counts {
		if who.Includes(c.ForUserID) {
			m.Uncategorized += c.N
		}
	}
	return m, nil
}
