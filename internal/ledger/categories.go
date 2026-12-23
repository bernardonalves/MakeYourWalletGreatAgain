package ledger

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"mwga/internal/db/gen"
)

type CategoryGroup struct {
	ID         string
	BudgetID   string
	Name       string
	IsIncome   bool
	Hidden     bool
	Categories []Category
}

type Category struct {
	ID        string
	GroupID   string
	GroupName string
	Name      string
	Hidden    bool
	Savings   bool // counts as saved, not spent, on the Statistics page
}

// CategoryGroups returns a budget's expense groups then its income groups, each with
// its categories in order.
func (l *Ledger) CategoryGroups(ctx context.Context, budgetID string) ([]CategoryGroup, error) {
	return groupsOf(ctx, l.q(), budgetID)
}

func groupsOf(ctx context.Context, q *gen.Queries, budgetID string) ([]CategoryGroup, error) {
	groups, err := q.ListCategoryGroups(ctx)
	if err != nil {
		return nil, err
	}
	cats, err := q.ListCategories(ctx)
	if err != nil {
		return nil, err
	}
	var out []CategoryGroup
	index := map[string]int{}
	for _, g := range groups {
		if g.BudgetID != budgetID {
			continue
		}
		index[g.ID] = len(out)
		out = append(out, CategoryGroup{ID: g.ID, BudgetID: g.BudgetID, Name: g.Name, IsIncome: g.IsIncome == 1, Hidden: g.Hidden == 1})
	}
	for _, c := range cats {
		i, ok := index[c.GroupID]
		if !ok {
			continue
		}
		out[i].Categories = append(out[i].Categories, Category{
			ID: c.ID, GroupID: c.GroupID, GroupName: c.GroupName, Name: c.Name, Hidden: c.Hidden == 1, Savings: c.Savings == 1,
		})
	}
	return out, nil
}

func (l *Ledger) CategoryGroup(ctx context.Context, id string) (CategoryGroup, error) {
	g, err := l.q().GetCategoryGroup(ctx, id)
	if err != nil {
		return CategoryGroup{}, notFound(err)
	}
	return CategoryGroup{ID: g.ID, BudgetID: g.BudgetID, Name: g.Name, IsIncome: g.IsIncome == 1, Hidden: g.Hidden == 1}, nil
}

// CategoryBudget is the budget a category belongs to.
func (l *Ledger) CategoryBudget(ctx context.Context, id string) (string, error) {
	return categoryBudget(ctx, l.q(), id)
}

// categoryBudget is the budget a category belongs to, through its group.
func categoryBudget(ctx context.Context, q *gen.Queries, id string) (string, error) {
	c, err := q.GetCategory(ctx, id)
	if err != nil {
		return "", notFound(err)
	}
	g, err := q.GetCategoryGroup(ctx, c.GroupID)
	if err != nil {
		return "", err
	}
	return g.BudgetID, nil
}

func (l *Ledger) Category(ctx context.Context, id string) (Category, error) {
	c, err := l.q().GetCategory(ctx, id)
	if err != nil {
		return Category{}, notFound(err)
	}
	return Category{ID: c.ID, GroupID: c.GroupID, Name: c.Name, Hidden: c.Hidden == 1, Savings: c.Savings == 1}, nil
}

// AmbiguousCategoryError lists the categories that share the requested name.
type AmbiguousCategoryError struct {
	Name    string
	Matches []Category
}

func (e *AmbiguousCategoryError) Error() string {
	ids := make([]string, len(e.Matches))
	for i, m := range e.Matches {
		ids[i] = fmt.Sprintf("%s (%s/%s)", m.ID, m.GroupName, m.Name)
	}
	return fmt.Sprintf("category %q matches more than one category, use its id: %s", e.Name, strings.Join(ids, ", "))
}

// ResolveCategory finds one of a budget's categories by id, then by name
// (case-insensitive).
func (l *Ledger) ResolveCategory(ctx context.Context, budgetID, ref string) (Category, error) {
	c, err := l.Category(ctx, ref)
	if err == nil {
		if b, err := categoryBudget(ctx, l.q(), ref); err != nil || b != budgetID {
			return Category{}, ErrNotFound
		}
		return c, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return c, err
	}
	rows, err := l.q().FindCategoriesByName(ctx, gen.FindCategoriesByNameParams{Name: ref, BudgetID: budgetID})
	if err != nil {
		return Category{}, err
	}
	switch len(rows) {
	case 0:
		return Category{}, ErrNotFound
	case 1:
		return Category{ID: rows[0].ID, Name: rows[0].Name, GroupName: rows[0].GroupName}, nil
	}
	amb := &AmbiguousCategoryError{Name: ref}
	for _, r := range rows {
		amb.Matches = append(amb.Matches, Category{ID: r.ID, Name: r.Name, GroupName: r.GroupName})
	}
	return Category{}, amb
}

func (l *Ledger) CreateCategoryGroup(ctx context.Context, budgetID, name string, isIncome bool) (string, error) {
	name, err := cleanName("name", name)
	if err != nil {
		return "", err
	}
	if _, err := l.Budget(ctx, budgetID); err != nil {
		return "", invalid("budget", "unknown budget")
	}
	id := NewID()
	err = l.inTx(ctx, func(q *gen.Queries) error {
		order, err := q.NextGroupSortOrder(ctx)
		if err != nil {
			return err
		}
		return q.CreateCategoryGroup(ctx, gen.CreateCategoryGroupParams{
			ID: id, BudgetID: budgetID, Name: name, IsIncome: boolInt(isIncome), SortOrder: order,
		})
	})
	if isUniqueViolation(err) {
		return "", invalid("name", "a group named %q already exists", name)
	}
	return id, err
}

func (l *Ledger) UpdateCategoryGroup(ctx context.Context, id, name string, hidden bool) error {
	name, err := cleanName("name", name)
	if err != nil {
		return err
	}
	if _, err := l.CategoryGroup(ctx, id); err != nil {
		return err
	}
	err = l.q().UpdateCategoryGroup(ctx, gen.UpdateCategoryGroupParams{Name: name, Hidden: boolInt(hidden), ID: id})
	if isUniqueViolation(err) {
		return invalid("name", "a group named %q already exists", name)
	}
	return err
}

func (l *Ledger) DeleteCategoryGroup(ctx context.Context, id string) error {
	g, err := l.CategoryGroup(ctx, id)
	if err != nil {
		return err
	}
	n, err := l.q().CountCategoriesInGroup(ctx, id)
	if err != nil {
		return err
	}
	if n > 0 {
		return invalid("group", "group %q still has %d categories", g.Name, n)
	}
	return l.q().DeleteCategoryGroup(ctx, id)
}

func (l *Ledger) CreateCategory(ctx context.Context, groupID, name string) (string, error) {
	name, err := cleanName("name", name)
	if err != nil {
		return "", err
	}
	if _, err := l.CategoryGroup(ctx, groupID); err != nil {
		return "", err
	}
	id := NewID()
	err = l.inTx(ctx, func(q *gen.Queries) error {
		order, err := q.NextCategorySortOrder(ctx, groupID)
		if err != nil {
			return err
		}
		return q.CreateCategory(ctx, gen.CreateCategoryParams{ID: id, GroupID: groupID, Name: name, SortOrder: order})
	})
	if isUniqueViolation(err) {
		return "", invalid("name", "%q already exists in this group", name)
	}
	return id, err
}

// UpdateCategory saves a category. Income categories can't be savings, so moving one
// into an income group clears the flag.
func (l *Ledger) UpdateCategory(ctx context.Context, id, name, groupID string, hidden, savings bool) error {
	name, err := cleanName("name", name)
	if err != nil {
		return err
	}
	c, err := l.Category(ctx, id)
	if err != nil {
		return err
	}
	g, err := l.CategoryGroup(ctx, groupID)
	if err != nil {
		return invalid("group", "unknown group")
	}
	if old, err := l.CategoryGroup(ctx, c.GroupID); err != nil {
		return err
	} else if old.BudgetID != g.BudgetID {
		return invalid("group", "that group is in another budget")
	}
	err = l.q().UpdateCategory(ctx, gen.UpdateCategoryParams{
		Name: name, GroupID: groupID, Hidden: boolInt(hidden), Savings: boolInt(savings && !g.IsIncome), ID: id,
	})
	if isUniqueViolation(err) {
		return invalid("name", "%q already exists in that group", name)
	}
	return err
}

// DeleteCategory only removes unused categories; hide a used one instead.
func (l *Ledger) DeleteCategory(ctx context.Context, id string) error {
	c, err := l.Category(ctx, id)
	if err != nil {
		return err
	}
	n, err := l.q().CountTransactionsForCategory(ctx, nullString(id))
	if err != nil {
		return err
	}
	if n > 0 {
		return invalid("category", "%q is used by %d transactions; hide it instead", c.Name, n)
	}
	if r, err := l.q().CountRulesForCategory(ctx, nullString(id)); err != nil {
		return err
	} else if r > 0 {
		return invalid("category", "%q is used by %s; change or delete them in Rules first", c.Name, rulesCount(r))
	}
	// Deleting budget amounts would silently change past months' totals.
	b, err := l.q().CountNonZeroBudgetAmounts(ctx, id)
	if err != nil {
		return err
	}
	if b > 0 {
		return invalid("category", "%q has budget amounts in %d months; hide it instead", c.Name, b)
	}
	return l.inTx(ctx, func(q *gen.Queries) error {
		if err := q.DeleteRolloversForCategory(ctx, id); err != nil {
			return err
		}
		return q.DeleteCategory(ctx, id)
	})
}

// MoveCategoryGroup and MoveCategory swap an item with its neighbor (in its budget,
// or its group). Siblings are renumbered first, because imported sort orders can tie.
func (l *Ledger) MoveCategoryGroup(ctx context.Context, id string, up bool) error {
	return l.inTx(ctx, func(q *gen.Queries) error {
		g, err := q.GetCategoryGroup(ctx, id)
		if err != nil {
			return notFound(err)
		}
		groups, err := q.ListCategoryGroups(ctx)
		if err != nil {
			return err
		}
		var ids []string
		for _, s := range groups {
			if s.BudgetID == g.BudgetID {
				ids = append(ids, s.ID)
			}
		}
		return reorder(ids, id, up, func(id string, order float64) error {
			return q.SetCategoryGroupSortOrder(ctx, gen.SetCategoryGroupSortOrderParams{SortOrder: order, ID: id})
		})
	})
}

func (l *Ledger) MoveCategory(ctx context.Context, id string, up bool) error {
	return l.inTx(ctx, func(q *gen.Queries) error {
		c, err := q.GetCategory(ctx, id)
		if err != nil {
			return notFound(err)
		}
		cats, err := q.ListCategories(ctx)
		if err != nil {
			return err
		}
		var ids []string
		for _, s := range cats {
			if s.GroupID == c.GroupID {
				ids = append(ids, s.ID)
			}
		}
		return reorder(ids, id, up, func(id string, order float64) error {
			return q.SetCategorySortOrder(ctx, gen.SetCategorySortOrderParams{SortOrder: order, ID: id})
		})
	})
}

func reorder(ids []string, id string, up bool, set func(string, float64) error) error {
	i := -1
	for k, v := range ids {
		if v == id {
			i = k
		}
	}
	if i < 0 {
		return ErrNotFound
	}
	j := i + 1
	if up {
		j = i - 1
	}
	if j >= 0 && j < len(ids) {
		ids[i], ids[j] = ids[j], ids[i]
	}
	for k, v := range ids {
		if err := set(v, float64(k+1)); err != nil {
			return err
		}
	}
	return nil
}
