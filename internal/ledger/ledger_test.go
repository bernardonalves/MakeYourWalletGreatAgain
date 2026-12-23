package ledger

import (
	"context"
	"errors"
	"testing"

	"mwga/internal/db"
)

func TestParseAmount(t *testing.T) {
	cases := []struct {
		in   string
		want int64
	}{
		{"12.50", 1250},
		{"12,50", 1250},
		{"-12.5", -1250},
		{"+3", 300},
		{"1.234,56", 123456},
		{"1,234.56", 123456},
		{"1,234", 123400},
		{"0.05", 5},
		{",5", 50},
		{" 7 ", 700},
		{"-1\u00a0234,50", -123450}, // iOS formatting: non-breaking space groups thousands
		{"1\u202f234.5", 123450},    // narrow no-break space
		{"\u221212,5", -1250},       // Unicode minus sign
	}
	for _, c := range cases {
		got, err := ParseAmount(c.in)
		if err != nil || got != c.want {
			t.Errorf("ParseAmount(%q) = %d, %v; want %d", c.in, got, err, c.want)
		}
	}
	for _, bad := range []string{"", "-", "abc", "12a", "1.2.3x"} {
		if _, err := ParseAmount(bad); err == nil {
			t.Errorf("ParseAmount(%q) should fail", bad)
		}
	}
}

func TestFormatAmount(t *testing.T) {
	cases := map[int64]string{0: "0.00", 5: "0.05", -1250: "-12.50", 123456789: "1,234,567.89"}
	for in, want := range cases {
		if got := FormatAmount(in); got != want {
			t.Errorf("FormatAmount(%d) = %q, want %q", in, got, want)
		}
	}
}

type fixture struct {
	l                      *Ledger
	checking, savings, inv string
	groceries              string
}

func setup(t *testing.T) fixture {
	t.Helper()
	ctx := context.Background()
	l := New(db.OpenTest(t))
	f := fixture{l: l}
	var err error
	f.checking = must(t)(l.CreateAccount(ctx, NewAccount{Name: "Checking", BudgetID: DefaultBudget, StartingBalance: 100000}))
	f.savings = must(t)(l.CreateAccount(ctx, NewAccount{Name: "Savings", BudgetID: DefaultBudget}))
	f.inv = must(t)(l.CreateAccount(ctx, NewAccount{Name: "Investments"}))
	g := must(t)(l.CreateCategoryGroup(ctx, DefaultBudget, "Food", false))
	f.groceries, err = l.CreateCategory(ctx, g, "Groceries")
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func must(t *testing.T) func(string, error) string {
	return func(s string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
}

func balance(t *testing.T, l *Ledger, id string) int64 {
	t.Helper()
	a, err := l.Account(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return a.Balance
}

func TestStartingBalance(t *testing.T) {
	f := setup(t)
	if got := balance(t, f.l, f.checking); got != 100000 {
		t.Fatalf("checking balance = %d", got)
	}
}

func TestCreateIsIdempotent(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	in := TxInput{ID: NewID(), AccountID: f.checking, Date: "2026-12-01", Amount: -500, PayeeName: "Cafe", CategoryID: f.groceries}
	_, created, err := f.l.CreateTransaction(ctx, in)
	if err != nil || !created {
		t.Fatalf("first create: %v %v", created, err)
	}
	_, created, err = f.l.CreateTransaction(ctx, in)
	if err != nil || created {
		t.Fatalf("second create: %v %v", created, err)
	}
	if got := balance(t, f.l, f.checking); got != 99500 {
		t.Fatalf("balance = %d, want 99500", got)
	}
}

// A client-supplied id must be a UUID; it is stored in canonical form, so a retry
// in another spelling still finds it.
func TestCreateChecksClientID(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	in := TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -500, PayeeName: "Cafe"}
	for _, bad := range []string{"../people/2/deactivate?x=", "not-a-uuid", "019b4a2e-7c1d-7e3f-9a4b-5c6d7e8f9a0"} {
		in.ID = bad
		_, _, err := f.l.CreateTransaction(ctx, in)
		var ve *ValidationError
		if !errors.As(err, &ve) || ve.Field != "id" {
			t.Errorf("%q: got %v", bad, err)
		}
	}
	in.ID = "{019B4A2E-7C1D-7E3F-9A4B-5C6D7E8F9A0B}"
	id, created, err := f.l.CreateTransaction(ctx, in)
	if err != nil || !created || id != "019b4a2e-7c1d-7e3f-9a4b-5c6d7e8f9a0b" {
		t.Fatalf("braced upper-case id: %q %v %v", id, created, err)
	}
	in.ID = "019b4a2e-7c1d-7e3f-9a4b-5c6d7e8f9a0b"
	if _, created, err := f.l.CreateTransaction(ctx, in); err != nil || created {
		t.Fatalf("retry in canonical form: %v %v", created, err)
	}
	if got := balance(t, f.l, f.checking); got != 99500 {
		t.Fatalf("balance = %d, want 99500", got)
	}
}

func TestPayeeIsReusedCaseInsensitively(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.l.CreateTransaction(ctx, TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -1, PayeeName: "Cafe"})
	f.l.CreateTransaction(ctx, TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -1, PayeeName: "cafe"})
	payees, _ := f.l.Payees(ctx)
	n := 0
	for _, p := range payees {
		if p.Name == "Cafe" {
			n++
			if p.TransactionCount != 2 {
				t.Fatalf("Cafe count = %d", p.TransactionCount)
			}
		}
	}
	if n != 1 {
		t.Fatalf("found %d Cafe payees", n)
	}
}

func TestTransferLifecycle(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	id, _, err := f.l.CreateTransaction(ctx, TxInput{
		AccountID: f.checking, Date: "2026-12-01", Amount: -20000, TransferAccountID: f.savings,
		CategoryID: f.groceries, Notes: "save",
	})
	if err != nil {
		t.Fatal(err)
	}
	if b := balance(t, f.l, f.savings); b != 20000 {
		t.Fatalf("savings = %d", b)
	}
	tx, _ := f.l.Transaction(ctx, id)
	if tx.TransferAccountID != f.savings || tx.CategoryID != "" || tx.PayeeName != "" {
		t.Fatalf("on-budget to on-budget transfer: %+v", tx)
	}

	// Edit: amount and date follow to the other leg.
	err = f.l.UpdateTransaction(ctx, id, TxInput{AccountID: f.checking, Date: "2026-12-02", Amount: -30000, TransferAccountID: f.savings})
	if err != nil {
		t.Fatal(err)
	}
	rows, _, _ := f.l.Register(ctx, f.savings, 1)
	if len(rows) != 1 || rows[0].Amount != 30000 || rows[0].Date != "2026-12-02" || rows[0].TransferAccountName != "Checking" {
		t.Fatalf("savings register: %+v", rows)
	}

	// Retarget to the off-budget account: counterpart moves, category stays on the on-budget leg.
	err = f.l.UpdateTransaction(ctx, id, TxInput{AccountID: f.checking, Date: "2026-12-02", Amount: -30000, TransferAccountID: f.inv, CategoryID: f.groceries})
	if err != nil {
		t.Fatal(err)
	}
	if b := balance(t, f.l, f.savings); b != 0 {
		t.Fatalf("savings after retarget = %d", b)
	}
	if b := balance(t, f.l, f.inv); b != 30000 {
		t.Fatalf("investments after retarget = %d", b)
	}
	tx, _ = f.l.Transaction(ctx, id)
	if tx.CategoryID != f.groceries {
		t.Fatalf("on-budget leg lost its category: %+v", tx)
	}

	// Turn into a normal transaction: counterpart disappears.
	err = f.l.UpdateTransaction(ctx, id, TxInput{AccountID: f.checking, Date: "2026-12-02", Amount: -30000, PayeeName: "Shop"})
	if err != nil {
		t.Fatal(err)
	}
	if b := balance(t, f.l, f.inv); b != 0 {
		t.Fatalf("investments after unlink = %d", b)
	}

	// Back to a transfer, then delete: both legs go.
	f.l.UpdateTransaction(ctx, id, TxInput{AccountID: f.checking, Date: "2026-12-02", Amount: -30000, TransferAccountID: f.savings})
	if err := f.l.DeleteTransaction(ctx, id); err != nil {
		t.Fatal(err)
	}
	if b := balance(t, f.l, f.savings); b != 0 {
		t.Fatalf("savings after delete = %d", b)
	}
	if b := balance(t, f.l, f.checking); b != 100000 {
		t.Fatalf("checking after delete = %d", b)
	}
}

func TestEditingCounterpartUpdatesOriginal(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	id, _, _ := f.l.CreateTransaction(ctx, TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -100, TransferAccountID: f.savings})
	src, _ := f.l.Transaction(ctx, id)
	rows, _, _ := f.l.Register(ctx, f.savings, 1)
	other := rows[0].ID
	err := f.l.UpdateTransaction(ctx, other, TxInput{AccountID: f.savings, Date: "2026-12-01", Amount: 250, TransferAccountID: f.checking})
	if err != nil {
		t.Fatal(err)
	}
	src2, _ := f.l.Transaction(ctx, id)
	if src2.Amount != -250 || src.ID != src2.ID {
		t.Fatalf("original leg: %+v", src2)
	}
}

func TestCategoryRules(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	id, _, _ := f.l.CreateTransaction(ctx, TxInput{AccountID: f.inv, Date: "2026-12-01", Amount: 100, CategoryID: f.groceries})
	tx, _ := f.l.Transaction(ctx, id)
	if tx.CategoryID != "" {
		t.Fatal("off-budget transaction kept a category")
	}

	// Entered on the off-budget side: the category lands on the on-budget leg.
	id, _, _ = f.l.CreateTransaction(ctx, TxInput{AccountID: f.inv, Date: "2026-12-01", Amount: 100, TransferAccountID: f.checking, CategoryID: f.groceries})
	tx, _ = f.l.Transaction(ctx, id)
	rows, _, _ := f.l.Register(ctx, f.checking, 1)
	onBudgetLeg := ""
	for _, r := range rows {
		if r.TransferAccountName == "Investments" {
			onBudgetLeg = r.Category
		}
	}
	if tx.CategoryID != "" || onBudgetLeg != "Groceries" {
		t.Fatalf("off-budget leg %q, on-budget leg %q", tx.CategoryID, onBudgetLeg)
	}
}

func TestValidation(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	var ve *ValidationError
	_, _, err := f.l.CreateTransaction(ctx, TxInput{AccountID: f.checking, Date: "12/01/2026", Amount: 1})
	if !errors.As(err, &ve) || ve.Field != "date" {
		t.Fatalf("bad date: %v", err)
	}
	_, _, err = f.l.CreateTransaction(ctx, TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: 1, TransferAccountID: f.checking})
	if !errors.As(err, &ve) || ve.Field != "payee" {
		t.Fatalf("self transfer: %v", err)
	}
	if err := f.l.CloseAccount(ctx, f.checking); !errors.As(err, &ve) {
		t.Fatalf("closing non-zero account: %v", err)
	}
	if err := f.l.CloseAccount(ctx, f.savings); err != nil {
		t.Fatal(err)
	}
	_, _, err = f.l.CreateTransaction(ctx, TxInput{AccountID: f.savings, Date: "2026-12-01", Amount: 1})
	if !errors.As(err, &ve) || ve.Field != "account" {
		t.Fatalf("closed account: %v", err)
	}
}

func TestMergePayee(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.l.CreateTransaction(ctx, TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -1, PayeeName: "Amazon"})
	f.l.CreateTransaction(ctx, TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -1, PayeeName: "AMZN Mktp"})
	var from, to string
	payees, _ := f.l.Payees(ctx)
	for _, p := range payees {
		switch p.Name {
		case "AMZN Mktp":
			from = p.ID
		case "Amazon":
			to = p.ID
		}
	}
	if err := f.l.MergePayee(ctx, from, to); err != nil {
		t.Fatal(err)
	}
	p, _ := f.l.Payee(ctx, to)
	if p.TransactionCount != 2 {
		t.Fatalf("merged count = %d", p.TransactionCount)
	}
	if _, err := f.l.Payee(ctx, from); !errors.Is(err, ErrNotFound) {
		t.Fatalf("merged payee still exists: %v", err)
	}
}

func TestCategoryDeleteAndMove(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.l.CreateTransaction(ctx, TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -1, CategoryID: f.groceries})
	var ve *ValidationError
	if err := f.l.DeleteCategory(ctx, f.groceries); !errors.As(err, &ve) {
		t.Fatalf("deleting used category: %v", err)
	}

	c, _ := f.l.Category(ctx, f.groceries)
	second, _ := f.l.CreateCategory(ctx, c.GroupID, "Restaurants")
	if err := f.l.MoveCategory(ctx, second, true); err != nil {
		t.Fatal(err)
	}
	groups, _ := f.l.CategoryGroups(ctx, DefaultBudget)
	if groups[0].Categories[0].ID != second {
		t.Fatalf("order after move: %+v", groups[0].Categories)
	}

	if _, err := f.l.CreateCategory(ctx, c.GroupID, "restaurants"); !errors.As(err, &ve) {
		t.Fatalf("duplicate name in group: %v", err)
	}
	other, _ := f.l.CreateCategoryGroup(ctx, DefaultBudget, "Other", false)
	if _, err := f.l.CreateCategory(ctx, other, "Restaurants"); err != nil {
		t.Fatalf("same name in another group should be allowed: %v", err)
	}
	var amb *AmbiguousCategoryError
	if _, err := f.l.ResolveCategory(ctx, DefaultBudget, "restaurants"); !errors.As(err, &amb) || len(amb.Matches) != 2 {
		t.Fatalf("ambiguous resolve: %v", err)
	}
}

func TestDeleteCategoryWithBudget(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	c, _ := f.l.Category(ctx, f.groceries)
	unused, _ := f.l.CreateCategory(ctx, c.GroupID, "Unused")
	f.l.db.Exec(`INSERT INTO budget_amounts (month, category_id, amount) VALUES ('2026-01', ?, 100)`, unused)
	f.l.db.Exec(`INSERT INTO rollovers (category_id, from_month, enabled) VALUES (?, '2026-01', 1)`, unused)
	var ve *ValidationError
	if err := f.l.DeleteCategory(ctx, unused); !errors.As(err, &ve) {
		t.Fatalf("deleting a category with a budget: %v", err)
	}
	f.l.db.Exec(`DELETE FROM budget_amounts WHERE category_id = ?`, unused)
	if err := f.l.DeleteCategory(ctx, unused); err != nil {
		t.Fatalf("category with only a rollover setting should delete: %v", err)
	}
}

func TestSetClearedChangesOnlyThatLeg(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	visa := must(t)(f.l.CreateCard(ctx, f.checking, "Visa"))
	id, _, err := f.l.CreateTransaction(ctx, TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -1000, TransferAccountID: f.savings, CardID: visa, Cleared: true})
	if err != nil {
		t.Fatal(err)
	}
	rows, _, _ := f.l.Register(ctx, f.savings, 1)
	other := rows[0].ID
	if err := f.l.SetCleared(ctx, other, true); err != nil {
		t.Fatal(err)
	}
	if err := f.l.SetCleared(ctx, id, false); err != nil {
		t.Fatal(err)
	}
	tx, _ := f.l.Transaction(ctx, id)
	leg, _ := f.l.Transaction(ctx, other)
	a, _ := f.l.Account(ctx, f.checking)
	if tx.Cleared || !leg.Cleared || tx.Amount != -1000 || a.ClearedBalance != 100000 || cards(t, f.l, f.checking)["Visa"] != -1000 {
		t.Fatalf("after unclearing: tx %+v, other leg %+v, cleared balance %d", tx, leg, a.ClearedBalance)
	}
	if row, err := f.l.RegisterRow(ctx, id); err != nil || row.Cleared || row.TransferAccountName != "Savings" || row.CardName != "Visa" {
		t.Fatalf("register row: %+v %v", row, err)
	}
	if err := f.l.SetCleared(ctx, "missing", true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing transaction: %v", err)
	}
}
