package actual

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"mwga/internal/budget"
	"mwga/internal/db"
	"mwga/internal/importer/actual/actualtest"
	"mwga/internal/ledger"
)

const actualData = `
INSERT INTO accounts VALUES ('chk', 'Checking', 0, 0, 1, 0), ('sav', 'Savings', 0, 0, 2, 0),
  ('inv', 'Brokerage', 1, 0, 3, 0), ('old', 'Old', 0, 1, 4, 1);
INSERT INTO category_groups VALUES ('food', 'Food', 0, 1, 0, 0), ('inc', 'Income', 1, 2, 0, 0), ('gone', 'Gone', 0, 3, 0, 1);
INSERT INTO categories VALUES ('groc', 'Groceries', 0, 'food', 1, 0, 0), ('rest', 'Restaurants', 0, 'food', 2, 0, 0),
  ('sal', 'Salary', 1, 'inc', 1, 0, 0), ('orph', 'Orphan', 0, 'gone', 1, 0, 0), ('dead', 'Dead', 0, 'food', 3, 0, 1);
-- 'dead' was deleted with its transactions moved to 'rest'.
INSERT INTO category_mapping VALUES ('groc', 'groc'), ('rest', 'rest'), ('sal', 'sal'), ('dead', 'rest');
INSERT INTO payees VALUES ('p1', 'Supermarket', NULL, 0, NULL), ('p2', 'supermarket', NULL, 0, NULL),
  ('p3', 'Employer', NULL, 0, NULL), ('p4', 'Merged Away', NULL, 1, NULL),
  ('tp-chk', '', NULL, 0, 'chk'), ('tp-sav', '', NULL, 0, 'sav'), ('tp-inv', '', NULL, 0, 'inv');
-- p4 was merged into p3.
INSERT INTO payee_mapping VALUES ('p1', 'p1'), ('p2', 'p2'), ('p3', 'p3'), ('p4', 'p3'),
  ('tp-chk', 'tp-chk'), ('tp-sav', 'tp-sav'), ('tp-inv', 'tp-inv');
INSERT INTO transactions (id, acct, category, amount, description, notes, date, transferred_id, sort_order, tombstone, cleared, reconciled, starting_balance_flag) VALUES
  ('t1', 'chk', NULL, 500000, NULL, NULL, 20260101, NULL, 1, 0, 1, 1, 1),
  ('t2', 'chk', 'sal', 300000, 'p4', 'pay', 20260125, NULL, 2, 0, 1, 0, 0),
  ('t3', 'chk', 'groc', -4550, 'p1', NULL, 20260126, NULL, 3, 0, 0, 0, 0),
  ('t4', 'chk', 'dead', -2000, 'p2', NULL, 20260127, NULL, 4, 0, 1, 0, 0),
  ('t5', 'chk', NULL, -100000, 'tp-sav', NULL, 20260128, 't6', 5, 0, 1, 0, 0),
  ('t6', 'sav', NULL, 100000, 'tp-chk', NULL, 20260128, 't5', 6, 0, 0, 0, 0),
  ('t7', 'chk', NULL, -999, 'p1', NULL, 20260129, NULL, 7, 1, 1, 0, 0),
  ('t8', 'inv', 'groc', 25000, 'tp-chk', NULL, 20260130, 'missing', 8, 0, 1, 0, 0),
  ('t9', 'old', NULL, 1, 'p1', NULL, 20260130, NULL, 9, 0, 1, 0, 0),
  ('t10', 'chk', 'orph', -300, 'p1', NULL, 20260131, NULL, 10, 0, 1, 0, 0);
-- Groceries rolls over Jan-Mar; Actual saved no row after March, so rollover stops there.
INSERT INTO reflect_budgets (id, month, category, amount, carryover) VALUES
  ('202601-groc', 202601, 'groc', 5000, 1), ('202602-groc', 202602, 'groc', 5000, 1), ('202603-groc', 202603, 'groc', 0, 1),
  ('202601-rest', 202601, 'rest', 1000, 0), ('202601-sal', 202601, 'sal', 300000, 0),
  ('202601-orph', 202601, 'orph', 99, 0), ('202601-dead', 202601, 'dead', 77, 0);
`

func TestImport(t *testing.T) {
	ctx := context.Background()
	dst := db.OpenTest(t)
	r, err := Import(ctx, dst, actualtest.Export(t, actualData))
	if err != nil {
		t.Fatal(err)
	}

	if r.Accounts != 3 || r.Groups != 2 || r.Categories != 3 || r.Payees != 2 || r.Transactions != 8 {
		t.Fatalf("counts: %+v", r)
	}
	if r.Mismatches != 0 {
		t.Fatalf("mismatches: %+v", r.Balances)
	}
	if len(r.MergedPayees) != 1 || len(r.SkippedCategories) != 1 || len(r.UnpairedTransfers) != 1 || r.OffBudgetCategoriesCleared != 1 {
		t.Fatalf("report: %+v", r)
	}

	l := ledger.New(dst)
	chk, _ := l.Account(ctx, "chk")
	if chk.Balance != 500000+300000-4550-2000-100000-300 || chk.ClearedBalance != chk.Balance+4550 {
		t.Fatalf("checking: %+v", chk)
	}

	t2, _ := l.Transaction(ctx, "t2")
	if t2.PayeeName != "Employer" || t2.CategoryID != "sal" || t2.Notes != "pay" || t2.Date != "2026-01-25" {
		t.Fatalf("merged payee mapping: %+v", t2)
	}
	t4, _ := l.Transaction(ctx, "t4")
	if t4.PayeeName != "Supermarket" || t4.CategoryID != "rest" {
		t.Fatalf("duplicate payee and deleted category mapping: %+v", t4)
	}
	t5, _ := l.Transaction(ctx, "t5")
	if t5.TransferAccountID != "sav" || t5.PayeeName != "" {
		t.Fatalf("transfer pair: %+v", t5)
	}
	t8, _ := l.Transaction(ctx, "t8")
	if t8.TransferAccountID != "" || t8.CategoryID != "" || t8.Amount != 25000 {
		t.Fatalf("unpaired off-budget transfer: %+v", t8)
	}
	t10, _ := l.Transaction(ctx, "t10")
	if t10.CategoryID != "" {
		t.Fatalf("category of a dead group should be dropped: %+v", t10)
	}
	t1, _ := l.Transaction(ctx, "t1")
	if !t1.Reconciled {
		t.Fatalf("reconciled flag lost: %+v", t1)
	}

	if r.Budgets != 4 || r.Rollovers != 2 || r.BudgetMismatches != 0 || len(r.RolloverStops) != 1 {
		t.Fatalf("budget report: %+v", r)
	}
	b := budget.New(dst)
	for _, c := range []struct {
		month                      string
		budgeted, carried, balance int64
	}{
		{"2026-01", 5000, 0, 450},
		{"2026-02", 5000, 450, 5450},
		{"2026-04", 0, 5450, 5450}, // March's flag still carries into April
		{"2026-05", 0, 0, 0},       // April has no row in Actual: rollover off
	} {
		got, err := b.Category(ctx, c.month, "groc")
		if err != nil {
			t.Fatal(err)
		}
		if got.Budgeted != c.budgeted || got.CarriedIn != c.carried || got.Balance != c.balance {
			t.Errorf("groceries %s: %+v", c.month, got)
		}
	}

	// A second import must not run.
	if _, err := Import(ctx, dst, actualtest.Export(t, actualData)); err == nil {
		t.Fatal("import into non-empty database should fail")
	}
}

func TestBudgetCheckCatchesDifferences(t *testing.T) {
	// Actual counts categorized spending in a deleted on-budget account; mwga doesn't import it.
	data := actualData + `INSERT INTO transactions (id, acct, category, amount, date, sort_order) VALUES ('x1', 'old', 'groc', -100, 20260215, 11);`
	r, err := Import(context.Background(), db.OpenTest(t), actualtest.Export(t, data))
	if err != nil {
		t.Fatal(err)
	}
	if r.BudgetMismatches == 0 || len(r.BudgetMismatchSamples) == 0 {
		t.Fatalf("expected budget mismatches: %+v", r)
	}
}

func TestImportRejectsSplits(t *testing.T) {
	data := actualData + `INSERT INTO transactions (id, acct, amount, date, isParent, sort_order) VALUES ('s1', 'chk', -100, 20260201, 1, 11);`
	_, err := Import(context.Background(), db.OpenTest(t), actualtest.Export(t, data))
	if err == nil {
		t.Fatal("expected split error")
	}
}

func TestImportRejectsDuplicateNames(t *testing.T) {
	data := actualData + `INSERT INTO categories VALUES ('groc2', 'GROCERIES', 0, 'food', 9, 0, 0);
		INSERT INTO accounts VALUES ('chk2', 'checking', 0, 0, 9, 0);`
	dst := db.OpenTest(t)
	_, err := Import(context.Background(), dst, actualtest.Export(t, data))
	var dup *DuplicateNamesError
	if !errors.As(err, &dup) || len(dup.Names) != 2 {
		t.Fatalf("expected 2 duplicates, got %v", err)
	}
	var n int
	dst.QueryRow(`SELECT COUNT(*) FROM accounts`).Scan(&n)
	if n != 0 {
		t.Fatal("failed import left rows behind")
	}
}

// An export goes into an empty second budget next to a Default budget with data,
// which stays exactly as it was. A payee mwga already has is merged into it.
func TestImportIntoBudget(t *testing.T) {
	ctx := context.Background()
	dst := db.OpenTest(t)
	l, b := ledger.New(dst), budget.New(dst)
	must := func(s string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	main := must(l.CreateAccount(ctx, ledger.NewAccount{Name: "Main", BudgetID: ledger.DefaultBudget, StartingBalance: 10000}))
	rent := must(l.CreateCategory(ctx, must(l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Home", false)), "Rent"))
	if _, _, err := l.CreateTransaction(ctx, ledger.TxInput{AccountID: main, Date: "2026-01-05", Amount: -3000, PayeeName: "Supermarket", CategoryID: rent}); err != nil {
		t.Fatal(err)
	}
	if err := b.SetBudgets(ctx, ledger.DefaultBudget, "2026-01", map[string]int64{rent: 4000}); err != nil {
		t.Fatal(err)
	}
	// Actual starts every budget file with the same category ids, so mwga can
	// already have the export's group, category and payee ids, under other names.
	if _, err := dst.Exec(`INSERT INTO category_groups (id, budget_id, name, sort_order) VALUES ('food', 'default', 'Subsistence', 9);
		INSERT INTO categories (id, group_id, name, sort_order) VALUES ('groc', 'food', 'Fuel', 1);
		INSERT INTO payees (id, name) VALUES ('p3', 'Landlord')`); err != nil {
		t.Fatal(err)
	}
	before, err := b.Month(ctx, ledger.DefaultBudget, "2026-01")
	if err != nil {
		t.Fatal(err)
	}
	side := must(l.CreateBudget(ctx, "Business"))

	r, err := ImportInto(ctx, dst, actualtest.Export(t, actualData), side)
	if err != nil {
		t.Fatal(err)
	}
	if r.Mismatches != 0 || r.BudgetMismatches != 0 || len(r.Balances) != 3 {
		t.Fatalf("report: %+v", r)
	}
	accounts, _ := l.Accounts(ctx)
	where := map[string]string{}
	for _, a := range accounts {
		where[a.Name] = a.BudgetID
	}
	if where["Main"] != ledger.DefaultBudget || where["Checking"] != side || where["Savings"] != side || where["Brokerage"] != "" {
		t.Fatalf("accounts' budgets: %v", where)
	}
	groups, _ := l.CategoryGroups(ctx, side)
	if len(groups) != 2 || groups[0].Name != "Food" || groups[0].ID == "food" || groups[0].Categories[0].Name != "Groceries" || groups[0].Categories[0].ID == "groc" {
		t.Fatalf("Business's groups, with new ids for the taken ones: %+v", groups)
	}
	if rows, _ := b.Transactions(ctx, "2026-01", groups[0].Categories[0].ID); len(rows) != 1 || rows[0].Amount != -4550 {
		t.Fatalf("Groceries's transactions under its new id: %+v", rows)
	}
	var fuel, landlord, employer string
	dst.QueryRow(`SELECT name FROM categories WHERE id = 'groc'`).Scan(&fuel)
	dst.QueryRow(`SELECT name FROM payees WHERE id = 'p3'`).Scan(&landlord)
	dst.QueryRow(`SELECT p.name FROM transactions t JOIN payees p ON p.id = t.payee_id WHERE t.id = 't2'`).Scan(&employer)
	if fuel != "Fuel" || landlord != "Landlord" || employer != "Employer" {
		t.Fatalf("mwga's own rows %q %q, the salary's payee %q", fuel, landlord, employer)
	}
	merged := false
	for _, m := range r.MergedPayees {
		merged = merged || m == "Supermarket (already in mwga)"
	}
	payees, _ := l.Payees(ctx)
	n := 0
	for _, p := range payees {
		if strings.EqualFold(p.Name, "supermarket") {
			n++
		}
	}
	if !merged || n != 1 {
		t.Fatalf("Supermarket merged %v, %d payees named it: %v", merged, n, r.MergedPayees)
	}
	after, err := b.Month(ctx, ledger.DefaultBudget, "2026-01")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("Default changed:\n%+v\n%+v", before, after)
	}
	if m, _ := b.Month(ctx, side, "2026-01"); m.ExpenseBudgeted != 6000 || m.IncomeReceived != 300000 {
		t.Fatalf("Business's January: %+v", m)
	}
}

func TestImportIntoRefuses(t *testing.T) {
	ctx := context.Background()
	dst := db.OpenTest(t)
	l := ledger.New(dst)
	must := func(s string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	export := actualtest.Export(t, actualData)
	count := func() int {
		accounts, _ := l.Accounts(ctx)
		return len(accounts)
	}
	withGroup := must(l.CreateBudget(ctx, "With a group"))
	must(l.CreateCategoryGroup(ctx, withGroup, "Food", false))
	closed := must(l.CreateBudget(ctx, "Closed"))
	if err := l.CloseBudget(ctx, closed); err != nil {
		t.Fatal(err)
	}
	must(l.CreateAccount(ctx, ledger.NewAccount{Name: "checking", BudgetID: ledger.DefaultBudget}))
	empty := must(l.CreateBudget(ctx, "Empty"))

	for name, c := range map[string]struct {
		budget, want string
	}{
		"has accounts": {ledger.DefaultBudget, "isn't empty"},
		"has a group":  {withGroup, "isn't empty"},
		"closed":       {closed, "is closed"},
		"unknown":      {"nope", "no such budget"},
	} {
		if _, err := ImportInto(ctx, dst, export, c.budget); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
	var clash *NameClashError
	if _, err := ImportInto(ctx, dst, export, empty); !errors.As(err, &clash) || strings.Join(clash.Names, ",") != "checking" {
		t.Fatalf("name clash: %v", err)
	}
	if count() != 1 {
		t.Fatalf("a refused import changed accounts: %d", count())
	}

	// The same export twice: refused even with the names freed.
	if err := l.RenameAccount(ctx, must(accountID(l, "checking")), "Mine"); err != nil {
		t.Fatal(err)
	}
	if _, err := ImportInto(ctx, dst, export, empty); err != nil {
		t.Fatal(err)
	}
	again := must(l.CreateBudget(ctx, "Again"))
	for _, a := range []string{"Checking", "Savings", "Brokerage"} {
		if err := l.RenameAccount(ctx, must(accountID(l, a)), a+" 1"); err != nil {
			t.Fatal(err)
		}
	}
	before := count()
	if _, err := ImportInto(ctx, dst, export, again); !errors.Is(err, ErrAlreadyImported) {
		t.Fatalf("the same export twice: %v", err)
	}
	if count() != before {
		t.Fatal("a refused import changed accounts")
	}
}

func accountID(l *ledger.Ledger, name string) (string, error) {
	a, err := l.ResolveAccount(context.Background(), name)
	return a.ID, err
}

// Ids go into the pages' URLs as they are, so an export with an id that isn't made
// of letters, digits, '-' and '_' is refused, and nothing is written.
func TestImportRefusesUnsafeIDs(t *testing.T) {
	bad := "../people/2/deactivate?x="
	for kind, data := range map[string]string{
		"account":        `INSERT INTO accounts VALUES ('` + bad + `', 'Vacation', 0, 0, 1, 0);`,
		"category group": `INSERT INTO category_groups VALUES ('` + bad + `', 'Trips', 0, 1, 0, 0);`,
		"category": `INSERT INTO category_groups VALUES ('trips', 'Trips', 0, 1, 0, 0);
			INSERT INTO categories VALUES ('` + bad + `', 'Flights', 0, 'trips', 1, 0, 0);`,
		"payee": `INSERT INTO accounts VALUES ('vac', 'Vacation', 0, 0, 1, 0);
			INSERT INTO payees VALUES ('` + bad + `', 'Airline', NULL, 0, NULL);
			INSERT INTO payee_mapping VALUES ('` + bad + `', '` + bad + `');
			INSERT INTO transactions (id, acct, amount, description, date, sort_order) VALUES ('t1', 'vac', -100, '` + bad + `', 20261201, 1);`,
		"transaction": `INSERT INTO accounts VALUES ('vac', 'Vacation', 0, 0, 1, 0);
			INSERT INTO transactions (id, acct, amount, date, sort_order) VALUES ('` + bad + `', 'vac', -100, 20261201, 1);`,
	} {
		dst := db.OpenTest(t)
		_, err := Import(context.Background(), dst, actualtest.Export(t, data))
		var refused *Refusal
		if !errors.As(err, &refused) || !strings.Contains(err.Error(), "a "+kind+" id") && !strings.Contains(err.Error(), "an "+kind+" id") {
			t.Errorf("%s: got %v, want a refusal naming it", kind, err)
		}
		var n int
		dst.QueryRow(`SELECT (SELECT COUNT(*) FROM accounts) + (SELECT COUNT(*) FROM category_groups) + (SELECT COUNT(*) FROM payees)`).Scan(&n)
		if n != 0 {
			t.Errorf("%s: a refused import left %d rows", kind, n)
		}
	}
}
