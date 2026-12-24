// Package actual imports an Actual Budget export (zip with db.sqlite) into an empty
// mwga budget (Import: an empty database's Default budget; ImportInto: any empty
// budget), then checks every imported account's balance against the source.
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

// Refusal is an import that didn't happen because of the budget, the export or what
// mwga already holds; nothing changed. Err says why.
type Refusal struct{ Err error }

func (e *Refusal) Error() string { return e.Err.Error() }
func (e *Refusal) Unwrap() error { return e.Err }

// NameClashError lists Actual accounts whose names mwga already uses. Rename them in
// Actual or in mwga and import again.
type NameClashError struct{ Names []string }

func (e *NameClashError) Error() string {
	return "mwga already has accounts with these names; rename them in Actual or in mwga and import again: " + strings.Join(e.Names, ", ")
}

// ErrAlreadyImported means the export's rows are already in mwga: it was imported
// before, into this or another budget.
var ErrAlreadyImported = errors.New("this export is already in mwga: it was imported before")

// Import copies the export at zipPath into dst, which must have no accounts, putting
// it in the Default budget. Everything is written in one transaction; any error
// leaves dst unchanged.
func Import(ctx context.Context, dst *sql.DB, zipPath string) (Report, error) {
	n, err := gen.New(dst).CountAccounts(ctx)
	if err != nil {
		return Report{}, err
	}
	if n > 0 {
		return Report{}, errors.New("the mwga database already has accounts; import into an empty budget instead (--budget)")
	}
	return ImportInto(ctx, dst, zipPath, ledger.DefaultBudget)
}

// ImportInto copies the export at zipPath into an empty open budget of dst: on-budget
// accounts, category groups, categories, amounts and rollovers go into budgetID;
// off-budget accounts and payees are shared, and a payee whose name mwga already
// has is merged into it. Nothing changes when the budget isn't empty, an account
// name is taken, or the export was imported before.
func ImportInto(ctx context.Context, dst *sql.DB, zipPath, budgetID string) (Report, error) {
	var r Report
	if err := emptyBudget(ctx, dst, budgetID); err != nil {
		return r, err
	}

	dir, err := os.MkdirTemp("", "mwga-import-")
	if err != nil {
		return r, err
	}
	defer os.RemoveAll(dir)
	dbPath, err := extractDB(zipPath, dir)
	if err != nil {
		return r, &Refusal{err}
	}
	src, err := sql.Open("sqlite", "file:"+dbPath+"?mode=ro")
	if err != nil {
		return r, err
	}
	defer src.Close()

	data, err := load(ctx, src, &r)
	if err != nil {
		return r, &Refusal{err} // the export isn't one mwga can read
	}
	if err := fit(ctx, dst, &data, &r); err != nil {
		return r, err
	}
	if err := write(ctx, dst, data, budgetID); err != nil {
		return r, err
	}
	if err := check(ctx, src, dst, data, &r); err != nil {
		return r, err
	}
	return r, checkBudgets(ctx, src, dst, data, budgetID, &r)
}

// emptyBudget refuses a budget that is closed, missing, or already has accounts or
// category groups.
func emptyBudget(ctx context.Context, dst *sql.DB, budgetID string) error {
	l := ledger.New(dst)
	b, err := l.Budget(ctx, budgetID)
	if errors.Is(err, ledger.ErrNotFound) {
		return &Refusal{errors.New("no such budget")}
	}
	if err != nil {
		return err
	}
	if b.Closed {
		return &Refusal{fmt.Errorf("the budget %s is closed", b.Name)}
	}
	empty, err := l.EmptyBudgets(ctx)
	if err != nil {
		return err
	}
	if !empty[b.ID] {
		return &Refusal{fmt.Errorf("the budget %s isn't empty: import into a new budget", b.Name)}
	}
	return nil
}

// fit checks the export against what mwga already holds. Account names must be
// free. Accounts and transactions get random ids in Actual, so one mwga already has
// means the export was imported before. Actual starts every budget file with the
// same category ids, so a group, category or payee whose id mwga already uses gets
// a new one (d.renamed). A payee whose name mwga already has is merged into it.
func fit(ctx context.Context, dst *sql.DB, d *dataset, r *Report) error {
	names := map[string]string{} // lower-case account name -> mwga's spelling
	err := query(ctx, dst, `SELECT name FROM accounts`, func(rows *sql.Rows) error {
		var n string
		if err := rows.Scan(&n); err != nil {
			return err
		}
		names[nocase(n)] = n
		return nil
	})
	if err != nil {
		return err
	}
	var clashes []string
	for _, a := range d.accounts {
		if n, ok := names[nocase(a.name)]; ok {
			clashes = append(clashes, n)
		}
	}
	if len(clashes) > 0 {
		sort.Strings(clashes)
		return &Refusal{&NameClashError{Names: clashes}}
	}

	ids := func(q string) (map[string]bool, error) {
		out := map[string]bool{}
		return out, query(ctx, dst, q, func(rows *sql.Rows) error {
			var id string
			if err := rows.Scan(&id); err != nil {
				return err
			}
			out[id] = true
			return nil
		})
	}
	taken, err := ids(`SELECT id FROM accounts UNION ALL SELECT id FROM transactions`)
	if err != nil {
		return err
	}
	for _, a := range d.accounts {
		if taken[a.id] {
			return &Refusal{ErrAlreadyImported}
		}
	}
	for _, t := range d.txns {
		if taken[t.id] {
			return &Refusal{ErrAlreadyImported}
		}
	}

	used, err := ids(`SELECT id FROM category_groups UNION ALL SELECT id FROM categories UNION ALL SELECT id FROM payees`)
	if err != nil {
		return err
	}
	d.renamed = map[string]string{}
	for _, g := range d.groups {
		if used[g.id] {
			d.renamed[g.id] = ledger.NewID()
		}
	}
	for _, c := range d.categories {
		if used[c.id] {
			d.renamed[c.id] = ledger.NewID()
		}
	}

	existing := map[string]string{} // lower-case payee name -> mwga's payee id
	err = query(ctx, dst, `SELECT id, name FROM payees`, func(rows *sql.Rows) error {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return err
		}
		existing[nocase(name)] = id
		return nil
	})
	if err != nil {
		return err
	}
	var kept []payee
	for _, p := range d.payees {
		if id, ok := existing[nocase(p.name)]; ok {
			d.renamed[p.id] = id
			r.MergedPayees = append(r.MergedPayees, p.name+" (already in mwga)")
			continue
		}
		if used[p.id] {
			d.renamed[p.id] = ledger.NewID()
		}
		kept = append(kept, p)
	}
	d.payees = kept
	r.Payees = len(d.payees)
	return nil
}

// maxExportDB bounds the db.sqlite unpacked from an export, so a small zip can't
// fill the disk; years of data are a few MB. The zip header's size is the check:
// archive/zip refuses to read a file past the size its header gives.
var maxExportDB uint64 = 1 << 30

func extractDB(zipPath, dir string) (string, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", errors.New("that file isn't a zip: export the budget from Actual's Settings > Export")
	}
	defer zr.Close()
	for _, f := range zr.File {
		if path.Base(f.Name) != "db.sqlite" || strings.Count(strings.Trim(f.Name, "/"), "/") > 1 {
			continue
		}
		if f.UncompressedSize64 > maxExportDB {
			return "", fmt.Errorf("db.sqlite in the zip is larger than %d MB", maxExportDB>>20)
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
	renamed    map[string]string // Actual id -> the id it gets in mwga, when not its own
}

// id is the id an Actual row gets in mwga.
func (d dataset) id(actualID string) string {
	if id, ok := d.renamed[actualID]; ok {
		return id
	}
	return actualID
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
	return d, d.checkIDs()
}

// checkIDs refuses an export with an id mwga can't keep. The ids of the rows it
// writes go into the pages' URLs as they are, so they must be letters, digits, '-'
// and '_', at most 64: Actual's own ids, which are UUIDs, always are. The database
// refuses any other id too (migrations 00014 and 00015).
func (d dataset) checkIDs() error {
	check := func(kind, id string) error {
		if !urlSafeID(id) {
			return fmt.Errorf("%s id in the export isn't one Actual makes (letters, digits, '-' and '_'): %.40q", kind, id)
		}
		return nil
	}
	for _, a := range d.accounts {
		if err := check("an account", a.id); err != nil {
			return err
		}
	}
	for _, g := range d.groups {
		if err := check("a category group", g.id); err != nil {
			return err
		}
	}
	for _, c := range d.categories {
		if err := check("a category", c.id); err != nil {
			return err
		}
	}
	for _, p := range d.payees {
		if err := check("a payee", p.id); err != nil {
			return err
		}
	}
	for _, t := range d.txns {
		if err := check("a transaction", t.id); err != nil {
			return err
		}
	}
	return nil
}

func urlSafeID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	ok := func(c rune) bool {
		return c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c == '-' || c == '_'
	}
	return !strings.ContainsFunc(id, func(c rune) bool { return !ok(c) })
}

// write puts on-budget accounts and every group in budgetID; off-budget accounts
// have no budget.
func write(ctx context.Context, dst *sql.DB, d dataset, budgetID string) error {
	tx, err := dst.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := gen.New(tx)
	for _, a := range d.accounts {
		var accountBudget sql.NullString
		if !a.offBudget {
			accountBudget = sql.NullString{String: budgetID, Valid: true}
		}
		err := q.CreateAccount(ctx, gen.CreateAccountParams{
			ID: a.id, Name: a.name, OnBudget: boolInt(!a.offBudget), BudgetID: accountBudget, Closed: boolInt(a.closed), SortOrder: a.sortOrder,
		})
		if err != nil {
			return fmt.Errorf("account %q: %w", a.name, err)
		}
	}
	for _, g := range d.groups {
		err := q.CreateCategoryGroup(ctx, gen.CreateCategoryGroupParams{
			ID: d.id(g.id), BudgetID: budgetID, Name: g.name, IsIncome: boolInt(g.isIncome), Hidden: boolInt(g.hidden), SortOrder: g.sortOrder,
		})
		if err != nil {
			return fmt.Errorf("category group %q: %w", g.name, err)
		}
	}
	for _, c := range d.categories {
		err := q.CreateCategory(ctx, gen.CreateCategoryParams{
			ID: d.id(c.id), GroupID: d.id(c.groupID), Name: c.name, Hidden: boolInt(c.hidden), SortOrder: c.sortOrder,
		})
		if err != nil {
			return fmt.Errorf("category %q: %w", c.name, err)
		}
	}
	for _, p := range d.payees {
		if err := q.CreatePayee(ctx, gen.CreatePayeeParams{ID: d.id(p.id), Name: p.name}); err != nil {
			return fmt.Errorf("payee %q: %w", p.name, err)
		}
	}
	for _, t := range d.txns {
		err := q.InsertTransaction(ctx, gen.InsertTransactionParams{
			ID: t.id, AccountID: t.accountID, Date: t.date, Amount: t.amount,
			PayeeID: nullString(d.id(t.payeeID)), CategoryID: nullString(d.id(t.categoryID)), Notes: t.notes,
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
	imported := map[string]bool{}
	for _, a := range d.accounts {
		imported[a.id] = true
	}
	for _, m := range mwga {
		if !imported[m.ID] {
			continue // mwga's own accounts aren't in the export
		}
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
