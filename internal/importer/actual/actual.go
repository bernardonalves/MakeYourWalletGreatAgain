// Package actual imports an Actual Budget export (zip with db.sqlite) into an
// empty mwga database, then checks every account balance against the source.
package actual

import (
	"archive/zip"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"mwga/internal/db/gen"
	"mwga/internal/ledger"
)

type Report struct {
	Accounts, Groups, Categories, Payees, Transactions int
	MergedPayees                                       []string // "amazon -> Amazon"
	SkippedCategories                                  []string // categories whose group is gone
	UnpairedTransfers                                  []string // transaction ids imported as plain transactions
	OffBudgetCategoriesCleared                         int
	Balances                                           []BalanceCheck
	Mismatches                                         int

	Budgets, Rollovers    int
	RolloverStops         []string // rollovers that end only because Actual saved no later months
	BudgetMismatches      int
	BudgetMismatchSamples []string // the first 10
}

type BalanceCheck struct {
	Account                    string
	ActualBalance, MwgaBalance int64
	ActualCleared, MwgaCleared int64
}

// DuplicateNamesError lists names that collide case-insensitively. Fix them in Actual and export again.
type DuplicateNamesError struct{ Names []string }

func (e *DuplicateNamesError) Error() string {
	return "duplicate names in the Actual budget, fix them in Actual and export again:\n  " + strings.Join(e.Names, "\n  ")
}

// Import copies the export at zipPath into dst, which must have no accounts.
// Everything is written in one transaction; any error leaves dst unchanged.
func Import(ctx context.Context, dst *sql.DB, zipPath string) (Report, error) {
	var r Report
	n, err := gen.New(dst).CountAccounts(ctx)
	if err != nil {
		return r, err
	}
	if n > 0 {
		return r, errors.New("the mwga database already has accounts; import only into an empty database")
	}

	dir, err := os.MkdirTemp("", "mwga-import-")
	if err != nil {
		return r, err
	}
	defer os.RemoveAll(dir)
	dbPath, err := extractDB(zipPath, dir)
	if err != nil {
		return r, err
	}
	src, err := sql.Open("sqlite", "file:"+dbPath+"?mode=ro")
	if err != nil {
		return r, err
	}
	defer src.Close()

	data, err := load(ctx, src, &r)
	if err != nil {
		return r, err
	}
	if err := write(ctx, dst, data); err != nil {
		return r, err
	}
	if err := check(ctx, src, dst, data, &r); err != nil {
		return r, err
	}
	return r, checkBudgets(ctx, src, dst, data, &r)
}

func extractDB(zipPath, dir string) (string, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if path.Base(f.Name) != "db.sqlite" || strings.Count(strings.Trim(f.Name, "/"), "/") > 1 {
			continue
		}
		in, err := f.Open()
		if err != nil {
			return "", err
		}
		defer in.Close()
		out := filepath.Join(dir, "db.sqlite")
		w, err := os.Create(out)
		if err != nil {
			return "", err
		}
		if _, err := io.Copy(w, in); err != nil {
			w.Close()
			return "", err
		}
		return out, w.Close()
	}
	return "", errors.New("no db.sqlite found in the zip (expected at the root or in one folder)")
}

type account struct {
	id, name          string
	offBudget, closed bool
	sortOrder         float64
}

type group struct {
	id, name         string
	isIncome, hidden bool
	sortOrder        float64
}

type category struct {
	id, name, groupID string
	hidden            bool
	sortOrder         float64
}

type payee struct{ id, name string }

type txn struct {
	id, accountID, date            string
	amount                         int64
	payeeID, categoryID, notes     string
	transferID                     string
	cleared, reconciled, startFlag bool
	sortOrder                      float64
}

type dataset struct {
	accounts   []account
	groups     []group
	categories []category
	payees     []payee
	txns       []txn
	budgets    []budgetRow
	rollovers  []rolloverRow
}

// sourceTxns mirrors Actual's own views (aql/schema/index.ts, v_transactions_internal
// and v_transactions_internal_alive): payee and category go through the mapping
// tables, tombstoned rows and rows of deleted accounts are skipped.
const sourceTxns = `
FROM transactions t
LEFT JOIN payee_mapping pm ON pm.id = t.description
LEFT JOIN category_mapping cm ON cm.id = t.category
JOIN accounts a ON a.id = t.acct AND IFNULL(a.tombstone, 0) = 0
WHERE t.date IS NOT NULL AND IFNULL(t.tombstone, 0) = 0 AND IFNULL(t.isChild, 0) = 0`

func load(ctx context.Context, src *sql.DB, r *Report) (dataset, error) {
	var d dataset
	var splits int
	err := src.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions WHERE isParent = 1 AND IFNULL(tombstone, 0) = 0`).Scan(&splits)
	if err != nil {
		return d, fmt.Errorf("reading Actual database: %w", err)
	}
	if splits > 0 {
		return d, fmt.Errorf("found %d split transactions; mwga doesn't support splits yet", splits)
	}

	var dupes []string
	err = query(ctx, src, `SELECT id, IFNULL(name, ''), IFNULL(offbudget, 0), IFNULL(closed, 0), IFNULL(sort_order, 0)
		FROM accounts WHERE IFNULL(tombstone, 0) = 0`, func(rows *sql.Rows) error {
		var a account
		if err := rows.Scan(&a.id, &a.name, &a.offBudget, &a.closed, &a.sortOrder); err != nil {
			return err
		}
		d.accounts = append(d.accounts, a)
		return nil
	})
	if err != nil {
		return d, err
	}
	dupes = append(dupes, duplicates("account", len(d.accounts), func(i int) string { return d.accounts[i].name })...)

	groupIDs := map[string]bool{}
	err = query(ctx, src, `SELECT id, IFNULL(name, ''), IFNULL(is_income, 0), IFNULL(hidden, 0), IFNULL(sort_order, 0)
		FROM category_groups WHERE IFNULL(tombstone, 0) = 0`, func(rows *sql.Rows) error {
		var g group
		if err := rows.Scan(&g.id, &g.name, &g.isIncome, &g.hidden, &g.sortOrder); err != nil {
			return err
		}
		d.groups = append(d.groups, g)
		groupIDs[g.id] = true
		return nil
	})
	if err != nil {
		return d, err
	}
	dupes = append(dupes, duplicates("category group", len(d.groups), func(i int) string { return d.groups[i].name })...)

	err = query(ctx, src, `SELECT id, IFNULL(name, ''), IFNULL(cat_group, ''), IFNULL(hidden, 0), IFNULL(sort_order, 0)
		FROM categories WHERE IFNULL(tombstone, 0) = 0`, func(rows *sql.Rows) error {
		var c category
		if err := rows.Scan(&c.id, &c.name, &c.groupID, &c.hidden, &c.sortOrder); err != nil {
			return err
		}
		if !groupIDs[c.groupID] {
			r.SkippedCategories = append(r.SkippedCategories, c.name)
			return nil
		}
		d.categories = append(d.categories, c)
		return nil
	})
	if err != nil {
		return d, err
	}
	byGroup := map[string][]string{}
	for _, c := range d.categories {
		byGroup[c.groupID] = append(byGroup[c.groupID], c.name)
	}
	for _, names := range byGroup {
		dupes = append(dupes, duplicates("category", len(names), func(i int) string { return names[i] })...)
	}
	if len(dupes) > 0 {
		sort.Strings(dupes)
		return d, &DuplicateNamesError{Names: dupes}
	}

	// Payees: transfer payees are dropped (mwga links transfers directly); names
	// that only differ in case are merged into the first one seen.
	payeeIDs := map[string]string{} // Actual payee id -> imported payee id
	transferPayees := map[string]bool{}
	byName := map[string]payee{}
	err = query(ctx, src, `SELECT id, TRIM(IFNULL(name, '')), IFNULL(transfer_acct, '')
		FROM payees WHERE IFNULL(tombstone, 0) = 0 ORDER BY id`, func(rows *sql.Rows) error {
		var p payee
		var transferAcct string
		if err := rows.Scan(&p.id, &p.name, &transferAcct); err != nil {
			return err
		}
		if transferAcct != "" {
			transferPayees[p.id] = true
			return nil
		}
		if p.name == "" {
			return nil
		}
		if first, ok := byName[nocase(p.name)]; ok {
			payeeIDs[p.id] = first.id
			r.MergedPayees = append(r.MergedPayees, p.name+" -> "+first.name)
			return nil
		}
		byName[nocase(p.name)] = p
		payeeIDs[p.id] = p.id
		d.payees = append(d.payees, p)
		return nil
	})
	if err != nil {
		return d, err
	}

	offBudget := map[string]bool{}
	for _, a := range d.accounts {
		offBudget[a.id] = a.offBudget
	}
	categoryIDs := map[string]bool{}
	for _, c := range d.categories {
		categoryIDs[c.id] = true
	}

	var raw []txn
	rawPayee := map[string]string{}
	err = query(ctx, src, `SELECT t.id, t.acct, t.date, IFNULL(t.amount, 0), IFNULL(pm.targetId, ''), IFNULL(cm.transferId, ''),
		IFNULL(t.notes, ''), IFNULL(t.transferred_id, ''), IFNULL(t.cleared, 0) = 1, IFNULL(t.reconciled, 0) = 1,
		IFNULL(t.starting_balance_flag, 0) = 1, IFNULL(t.sort_order, 0)`+sourceTxns, func(rows *sql.Rows) error {
		var t txn
		var date int64
		var payeeID string
		if err := rows.Scan(&t.id, &t.accountID, &date, &t.amount, &payeeID, &t.categoryID, &t.notes,
			&t.transferID, &t.cleared, &t.reconciled, &t.startFlag, &t.sortOrder); err != nil {
			return err
		}
		t.date = fmt.Sprintf("%04d-%02d-%02d", date/10000, date/100%100, date%100)
		rawPayee[t.id] = payeeID
		raw = append(raw, t)
		return nil
	})
	if err != nil {
		return d, err
	}

	byID := map[string]*txn{}
	for i := range raw {
		byID[raw[i].id] = &raw[i]
	}
	for i := range raw {
		t := &raw[i]
		other := byID[t.transferID]
		paired := other != nil && other.transferID == t.id && other.accountID != t.accountID
		pid := rawPayee[t.id]
		switch {
		case paired:
			t.payeeID = ""
		case t.transferID != "" || transferPayees[pid]:
			r.UnpairedTransfers = append(r.UnpairedTransfers, t.id)
			t.transferID, t.payeeID = "", ""
		default:
			t.transferID, t.payeeID = "", payeeIDs[pid]
		}
		if !categoryIDs[t.categoryID] {
			t.categoryID = ""
		}
		if offBudget[t.accountID] && t.categoryID != "" {
			t.categoryID = ""
			r.OffBudgetCategoriesCleared++
		}
	}
	d.txns = raw

	if err := loadBudgets(ctx, src, &d, r); err != nil {
		return d, err
	}
	r.Accounts, r.Groups, r.Categories, r.Payees, r.Transactions =
		len(d.accounts), len(d.groups), len(d.categories), len(d.payees), len(d.txns)
	return d, nil
}

func write(ctx context.Context, dst *sql.DB, d dataset) error {
	tx, err := dst.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := gen.New(tx)
	// Everything goes into the Default budget, which migration 00007 creates.
	for _, a := range d.accounts {
		var budgetID sql.NullString
		if !a.offBudget {
			budgetID = sql.NullString{String: ledger.DefaultBudget, Valid: true}
		}
		err := q.CreateAccount(ctx, gen.CreateAccountParams{
			ID: a.id, Name: a.name, OnBudget: boolInt(!a.offBudget), BudgetID: budgetID, Closed: boolInt(a.closed), SortOrder: a.sortOrder,
		})
		if err != nil {
			return fmt.Errorf("account %q: %w", a.name, err)
		}
	}
	for _, g := range d.groups {
		err := q.CreateCategoryGroup(ctx, gen.CreateCategoryGroupParams{
			ID: g.id, BudgetID: ledger.DefaultBudget, Name: g.name, IsIncome: boolInt(g.isIncome), Hidden: boolInt(g.hidden), SortOrder: g.sortOrder,
		})
		if err != nil {
			return fmt.Errorf("category group %q: %w", g.name, err)
		}
	}
	for _, c := range d.categories {
		err := q.CreateCategory(ctx, gen.CreateCategoryParams{
			ID: c.id, GroupID: c.groupID, Name: c.name, Hidden: boolInt(c.hidden), SortOrder: c.sortOrder,
		})
		if err != nil {
			return fmt.Errorf("category %q: %w", c.name, err)
		}
	}
	for _, p := range d.payees {
		if err := q.CreatePayee(ctx, gen.CreatePayeeParams{ID: p.id, Name: p.name}); err != nil {
			return fmt.Errorf("payee %q: %w", p.name, err)
		}
	}
	for _, t := range d.txns {
		err := q.InsertTransaction(ctx, gen.InsertTransactionParams{
			ID: t.id, AccountID: t.accountID, Date: t.date, Amount: t.amount,
			PayeeID: nullString(t.payeeID), CategoryID: nullString(t.categoryID), Notes: t.notes,
			TransferID: nullString(t.transferID), Cleared: boolInt(t.cleared), Reconciled: boolInt(t.reconciled),
			IsStartingBalance: boolInt(t.startFlag), SortOrder: t.sortOrder,
		})
		if err != nil {
			return fmt.Errorf("transaction %s: %w", t.id, err)
		}
	}
	if err := writeBudgets(ctx, q, d); err != nil {
		return err
	}
	return tx.Commit()
}

// check compares each account's balance and cleared balance in Actual with mwga.
func check(ctx context.Context, src, dst *sql.DB, d dataset, r *Report) error {
	type sums struct{ balance, cleared int64 }
	actual := map[string]sums{}
	err := query(ctx, src, `SELECT t.acct, IFNULL(SUM(IFNULL(t.amount, 0)), 0),
		IFNULL(SUM(CASE WHEN t.cleared = 1 THEN IFNULL(t.amount, 0) END), 0)`+sourceTxns+` GROUP BY t.acct`,
		func(rows *sql.Rows) error {
			var id string
			var s sums
			if err := rows.Scan(&id, &s.balance, &s.cleared); err != nil {
				return err
			}
			actual[id] = s
			return nil
		})
	if err != nil {
		return err
	}
	mwga, err := gen.New(dst).ListAccountsWithBalances(ctx)
	if err != nil {
		return err
	}
	for _, m := range mwga {
		a := actual[m.ID]
		r.Balances = append(r.Balances, BalanceCheck{
			Account: m.Name, ActualBalance: a.balance, MwgaBalance: m.Balance,
			ActualCleared: a.cleared, MwgaCleared: m.ClearedBalance,
		})
		if a.balance != m.Balance || a.cleared != m.ClearedBalance {
			r.Mismatches++
		}
	}
	return nil
}

func query(ctx context.Context, conn *sql.DB, q string, scan func(*sql.Rows) error) error {
	rows, err := conn.QueryContext(ctx, q)
	if err != nil {
		return fmt.Errorf("reading Actual database: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func duplicates(kind string, n int, name func(int) string) []string {
	seen := map[string]bool{}
	var out []string
	for i := range n {
		k := nocase(name(i))
		if seen[k] {
			out = append(out, fmt.Sprintf("%s %q", kind, name(i)))
		}
		seen[k] = true
	}
	return out
}

// nocase folds ASCII letters only, matching SQLite's NOCASE collation.
func nocase(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

func nullString(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}
