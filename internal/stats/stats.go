// Package stats summarises a month for the Statistics page: income, spending per
// category group and category, and what was saved, for everyone, shared money or one
// person. It counts what the Budget page counts. See docs/specs/statistics.md.
package stats

import (
	"context"
	"database/sql"
	"strconv"

	"mwga/internal/budget"
	"mwga/internal/db/gen"
)

// Who picks whose money a month shows: All, Shared (no who) or a user id.
type Who int64

const (
	All    Who = -1
	Shared Who = 0
)

// ParseWho reads the ?who= value: "shared", a user id, or anything else for All.
func ParseWho(s string) Who {
	if s == "shared" {
		return Shared
	}
	if id, err := strconv.ParseInt(s, 10, 64); err == nil && id > 0 {
		return Who(id)
	}
	return All
}

// String is the ?who= value that selects w.
func (w Who) String() string {
	switch w {
	case All:
		return "all"
	case Shared:
		return "shared"
	}
	return strconv.FormatInt(int64(w), 10)
}

func (w Who) includes(forUser sql.NullInt64) bool {
	switch w {
	case All:
		return true
	case Shared:
		return !forUser.Valid
	}
	return forUser.Valid && forUser.Int64 == int64(w)
}

// Category is one expense category's net spending: payments minus refunds, positive
// when money went out.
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
	Income, Spent, Saved int64 // as on the Budget page; Saved < 0 when spending beat income
	Groups               []Group
	Uncategorized        int64
	Users                []int64 // users with transactions this month, for the who switch
}

type Stats struct{ db *sql.DB }

func New(conn *sql.DB) *Stats { return &Stats{db: conn} }

// Month adds up one month for who.
func (s *Stats) Month(ctx context.Context, month string, who Who) (Month, error) {
	m := Month{Month: month}
	q := gen.New(s.db)
	start, end := budget.Bounds(month)
	flows, err := q.MonthFlows(ctx, gen.MonthFlowsParams{Start: start, End: end})
	if err != nil {
		return m, err
	}
	seen := map[int64]bool{}
	byCategory := map[string]int64{}
	for _, f := range flows {
		if f.ForUserID.Valid && !seen[f.ForUserID.Int64] {
			seen[f.ForUserID.Int64] = true
			m.Users = append(m.Users, f.ForUserID.Int64)
		}
		if who.includes(f.ForUserID) {
			byCategory[f.CategoryID] += f.Amount
		}
	}

	cats, err := q.ListCategories(ctx)
	if err != nil {
		return m, err
	}
	for _, c := range cats {
		if c.Hidden == 1 || c.GroupHidden == 1 {
			continue // left out of every total, as on the Budget page
		}
		amount := byCategory[c.ID]
		if c.IsIncome == 1 {
			m.Income += amount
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

	counts, err := q.UncategorizedByWho(ctx, gen.UncategorizedByWhoParams{Start: start, End: end})
	if err != nil {
		return m, err
	}
	for _, c := range counts {
		if who.includes(c.ForUserID) {
			m.Uncategorized += c.N
		}
	}
	return m, nil
}
