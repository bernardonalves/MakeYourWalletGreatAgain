package budget

import (
	"context"
	"database/sql"
	"errors"

	"mwga/internal/db/gen"
	"mwga/internal/ledger"
)

// Budgeting reports whether a budget's categories are budgeted each month (the
// default). Off, the budget page only tracks what was spent per category; budgeted
// amounts are kept in the database, hidden, for when it's turned back on.
func (b *Budget) Budgeting(ctx context.Context, budgetID string) (bool, error) {
	r, err := gen.New(b.db).GetBudget(ctx, budgetID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ledger.ErrNotFound
	}
	return r.Budgeting == 1, err
}

func (b *Budget) SetBudgeting(ctx context.Context, budgetID string, on bool) error {
	if _, err := b.Budgeting(ctx, budgetID); err != nil {
		return err
	}
	return gen.New(b.db).SetBudgetBudgeting(ctx, gen.SetBudgetBudgetingParams{Budgeting: boolInt(on), ID: budgetID})
}
