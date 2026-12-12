package budget

import (
	"context"
	"database/sql"
	"errors"

	"mwga/internal/db/gen"
)

// Budgeting reports whether categories are budgeted each month (the default). Off,
// the budget page only tracks what was spent per category; budgeted amounts are kept
// in the database, hidden, for when it's turned back on.
func (b *Budget) Budgeting(ctx context.Context) (bool, error) {
	v, err := gen.New(b.db).GetSetting(ctx, "budgeting")
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	return v != "off", err
}

func (b *Budget) SetBudgeting(ctx context.Context, on bool) error {
	value := "on"
	if !on {
		value = "off"
	}
	return gen.New(b.db).SetSetting(ctx, gen.SetSettingParams{Key: "budgeting", Value: value})
}
