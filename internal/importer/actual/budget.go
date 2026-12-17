package actual

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"time"

	"mwga/internal/budget"
	"mwga/internal/db/gen"
	"mwga/internal/ledger"
)

type budgetRow struct {
	month, categoryID string
	amount            int64
}

type rolloverRow struct {
	categoryID, fromMonth string
	enabled               bool
}

type actualBudget struct {
	amount int64
	carry  bool
}

// readBudgets returns Actual's tracking budget rows (reflect_budgets) for imported
// categories, keyed by category then "YYYY-MM".
func readBudgets(ctx context.Context, src *sql.DB, d dataset) (map[string]map[string]actualBudget, error) {
	imported := map[string]bool{}
	for _, c := range d.categories {
		imported[c.id] = true
	}
	out := map[string]map[string]actualBudget{}
	err := query(ctx, src, `SELECT month, category, IFNULL(amount, 0), IFNULL(carryover, 0) = 1 FROM reflect_budgets`,
		func(rows *sql.Rows) error {
			var month int64
			var cat string
			var b actualBudget
			if err := rows.Scan(&month, &cat, &b.amount, &b.carry); err != nil {
				return err
			}
			if !imported[cat] {
				return nil
			}
			if out[cat] == nil {
				out[cat] = map[string]actualBudget{}
			}
			out[cat][fmt.Sprintf("%04d-%02d", month/100, month%100)] = b
			return nil
		})
	return out, err
}

// loadBudgets keeps non-zero amounts and turns Actual's per-month rollover flags into
// change points. In Actual a month without a row has rollover off, so a rollover
// that was on in the last saved month stops in the month after; that is kept and reported.
func loadBudgets(ctx context.Context, src *sql.DB, d *dataset, r *Report) error {
	rows, err := readBudgets(ctx, src, *d)
	if err != nil {
		return err
	}
	names := map[string]string{}
	for _, c := range d.categories {
		names[c.id] = c.name
	}
	cats := make([]string, 0, len(rows))
	for cat := range rows {
		cats = append(cats, cat)
	}
	sort.Strings(cats)

	for _, cat := range cats {
		months := make([]string, 0, len(rows[cat]))
		for m, b := range rows[cat] {
			months = append(months, m)
			if b.amount != 0 {
				d.budgets = append(d.budgets, budgetRow{month: m, categoryID: cat, amount: b.amount})
			}
		}
		sort.Strings(months)
		first, last := months[0], months[len(months)-1]
		on := false
		for m := first; m <= budget.AddMonths(last, 1); m = budget.AddMonths(m, 1) {
			flag := rows[cat][m].carry
			if flag != on {
				d.rollovers = append(d.rollovers, rolloverRow{categoryID: cat, fromMonth: m, enabled: flag})
				on = flag
			}
		}
		if rows[cat][last].carry {
			r.RolloverStops = append(r.RolloverStops,
				fmt.Sprintf("%s: rollover stops after %s (Actual saved it only up to then)", names[cat], last))
		}
	}
	r.Budgets, r.Rollovers = len(d.budgets), len(d.rollovers)
	return nil
}

func writeBudgets(ctx context.Context, q *gen.Queries, d dataset) error {
	for _, b := range d.budgets {
		if err := q.UpsertBudgetAmount(ctx, gen.UpsertBudgetAmountParams{Month: b.month, CategoryID: d.id(b.categoryID), Amount: b.amount}); err != nil {
			return fmt.Errorf("budget %s %s: %w", b.month, b.categoryID, err)
		}
	}
	for _, ro := range d.rollovers {
		err := q.UpsertRollover(ctx, gen.UpsertRolloverParams{CategoryID: d.id(ro.categoryID), FromMonth: ro.fromMonth, Enabled: boolInt(ro.enabled)})
		if err != nil {
			return fmt.Errorf("rollover %s %s: %w", ro.fromMonth, ro.categoryID, err)
		}
	}
	return nil
}

// checkBudgets recomputes Actual's budgeted, spent and balance straight from
// Actual's tables with Actual's rules (tracking.ts; spending as in base.ts
// getSumAmountsByMonth) and compares them with mwga's engine, every category and
// month from the first month with data to the current month + 12.
func checkBudgets(ctx context.Context, src, dst *sql.DB, d dataset, budgetID string, r *Report) error {
	rows, err := readBudgets(ctx, src, d)
	if err != nil {
		return err
	}
	spent := map[string]map[string]int64{}
	err = query(ctx, src, `SELECT cm.transferId, t.date / 100, SUM(t.amount)
		FROM transactions t
		LEFT JOIN category_mapping cm ON cm.id = t.category
		LEFT JOIN accounts a ON a.id = t.acct
		WHERE t.date IS NOT NULL AND t.acct IS NOT NULL AND IFNULL(t.tombstone, 0) = 0 AND IFNULL(t.isChild, 0) = 0
		  AND cm.transferId IS NOT NULL AND a.offbudget = 0
		GROUP BY cm.transferId, t.date / 100`, func(rs *sql.Rows) error {
		var cat string
		var month, amount int64
		if err := rs.Scan(&cat, &month, &amount); err != nil {
			return err
		}
		if spent[cat] == nil {
			spent[cat] = map[string]int64{}
		}
		spent[cat][fmt.Sprintf("%04d-%02d", month/100, month%100)] = amount
		return nil
	})
	if err != nil {
		return err
	}

	start, end := "", time.Now().AddDate(0, 12, 0).Format(budget.MonthLayout)
	for _, months := range spent {
		for month := range months {
			if start == "" || month < start {
				start = month
			}
		}
	}
	for _, months := range rows {
		for month := range months {
			if start == "" || month < start {
				start = month
			}
			if month > end {
				end = month
			}
		}
	}
	if start == "" {
		return nil
	}

	income := map[string]bool{}
	for _, g := range d.groups {
		income[g.id] = g.isIncome
	}
	eng := budget.New(dst)
	prevBalance := map[string]int64{}
	for m := start; m <= end; m = budget.AddMonths(m, 1) {
		cats, err := eng.Categories(ctx, budgetID, m)
		if err != nil {
			return err
		}
		byID := map[string]budget.CategoryMonth{}
		for _, cm := range cats {
			byID[cm.ID] = cm
		}
		prev := budget.AddMonths(m, -1)
		for _, c := range d.categories {
			b, s := rows[c.id][m].amount, spent[c.id][m]
			var carried int64
			if rows[c.id][prev].carry {
				carried = prevBalance[c.id]
			}
			balance := b + s + carried
			if income[c.groupID] {
				balance = b - s + carried
			}
			prevBalance[c.id] = balance

			got := byID[d.id(c.id)]
			if got.Budgeted != b || got.Spent != s || got.Balance != balance {
				r.BudgetMismatches++
				if len(r.BudgetMismatchSamples) < 10 {
					r.BudgetMismatchSamples = append(r.BudgetMismatchSamples, fmt.Sprintf(
						"%s %s: Actual budgeted %s spent %s balance %s; mwga %s %s %s", m, c.name,
						ledger.FormatAmount(b), ledger.FormatAmount(s), ledger.FormatAmount(balance),
						ledger.FormatAmount(got.Budgeted), ledger.FormatAmount(got.Spent), ledger.FormatAmount(got.Balance)))
				}
			}
		}
	}
	return nil
}
