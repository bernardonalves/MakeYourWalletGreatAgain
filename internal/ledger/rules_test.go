package ledger

import (
	"context"
	"testing"
)

func TestConditions(t *testing.T) {
	for _, c := range []struct {
		cond  Condition
		payee string
		want  bool
	}{
		{Condition{Field: "payee", Op: "is", Value: "continente"}, " Continente ", true},
		{Condition{Field: "payee", Op: "is", Value: "continente"}, "Continente Batalha", false},
		{Condition{Field: "payee", Op: "contains", Value: "nente ba"}, "CONTINENTE BATALHA 12", true},
		{Condition{Field: "payee", Op: "starts_with", Value: "conti"}, "Continente", true},
		{Condition{Field: "payee", Op: "starts_with", Value: "nente"}, "Continente", false},
		{Condition{Field: "notes", Op: "contains", Value: "gasolina"}, "", false},
		{Condition{Field: "account", Op: "is", AccountID: "a"}, "", true},
		{Condition{Field: "account", Op: "is", AccountID: "b"}, "", false},
	} {
		if got := c.cond.matches(c.payee, "", "a"); got != c.want {
			t.Errorf("%+v on %q = %v", c.cond, c.payee, got)
		}
	}
	all := Rule{Conditions: []Condition{{Field: "payee", Op: "is", Value: "x"}, {Field: "notes", Op: "is", Value: "y"}}}
	anyRule := all
	anyRule.MatchAny = true
	if all.matches("x", "z", "") || !all.matches("x", "y", "") || !anyRule.matches("x", "z", "") || anyRule.matches("w", "z", "") {
		t.Fatal("all and any")
	}
	if (Rule{MatchAny: true}).matches("x", "y", "") {
		t.Fatal("a rule without conditions matched")
	}
}

func TestRulesFillNewTransactions(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	g := must(t)(f.l.CreateCategoryGroup(ctx, DefaultBudget, "Car", false))
	fuel := must(t)(f.l.CreateCategory(ctx, g, "Fuel"))
	side := must(t)(f.l.CreateBudget(ctx, "Side"))
	tools := must(t)(f.l.CreateCategory(ctx, must(t)(f.l.CreateCategoryGroup(ctx, side, "Biz", false)), "Tools"))

	// The category rule comes first in the list, but renames run first, so it sees "Continente".
	must(t)(f.l.CreateRule(ctx, RuleInput{Conditions: []Condition{{Field: "payee", Op: "is", Value: "continente"}}, SetCategoryID: f.groceries}))
	must(t)(f.l.CreateRule(ctx, RuleInput{Conditions: []Condition{{Field: "payee", Op: "contains", Value: "CONTINENTE"}}, SetPayee: "Continente"}))
	gas := must(t)(f.l.CreateRule(ctx, RuleInput{Conditions: []Condition{{Field: "notes", Op: "contains", Value: "gasolina"}}, SetCategoryID: fuel}))
	must(t)(f.l.CreateRule(ctx, RuleInput{Conditions: []Condition{{Field: "notes", Op: "contains", Value: "gas"}}, SetCategoryID: tools}))

	check := func(in TxInput, payee, category string) {
		t.Helper()
		tx, err := f.l.Transaction(ctx, create(t, f.l, in))
		if err != nil {
			t.Fatal(err)
		}
		if tx.PayeeName != payee || tx.CategoryID != category {
			t.Errorf("%+v: payee %q category %q, want %q %q", in, tx.PayeeName, tx.CategoryID, payee, category)
		}
	}
	day := "2026-12-01"
	check(TxInput{AccountID: f.checking, Date: day, Amount: -100, PayeeName: "CONTINENTE BATALHA 1234"}, "Continente", f.groceries)
	check(TxInput{AccountID: f.checking, Date: day, Amount: -100, PayeeName: "Galp", Notes: "Gasolina"}, "Galp", fuel)
	// A picked category stays.
	check(TxInput{AccountID: f.checking, Date: day, Amount: -100, PayeeName: "Galp", Notes: "gasolina", CategoryID: f.groceries}, "Galp", f.groceries)
	// Off budget: no category, but the payee is still renamed.
	check(TxInput{AccountID: f.inv, Date: day, Amount: -100, PayeeName: "continente porto", Notes: "gasolina"}, "Continente", "")
	// Transfers are left alone.
	check(TxInput{AccountID: f.checking, Date: day, Amount: -100, TransferAccountID: f.savings, Notes: "gasolina"}, "", "")

	// With Tools above Fuel, Tools wins where it applies (Side's accounts). In
	// Default's accounts it sets nothing, so Fuel still does.
	if err := f.l.MoveRule(ctx, gas, false); err != nil {
		t.Fatal(err)
	}
	check(TxInput{AccountID: f.checking, Date: day, Amount: -100, PayeeName: "Galp", Notes: "gasolina"}, "Galp", fuel)
	sideBank := must(t)(f.l.CreateAccount(ctx, NewAccount{Name: "Side bank", BudgetID: side}))
	check(TxInput{AccountID: sideBank, Date: day, Amount: -100, PayeeName: "Galp", Notes: "gasolina"}, "Galp", tools)
}

func TestRulesInCSVImports(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	must(t)(f.l.CreateRule(ctx, RuleInput{Conditions: []Condition{{Field: "payee", Op: "starts_with", Value: "continente"}}, SetPayee: "Continente", SetCategoryID: f.groceries}))
	res, err := f.l.ImportTransactions(ctx, f.checking, 0, []ImportRow{
		{Line: 2, Date: "2026-12-01", Amount: -100, Payee: "CONTINENTE BATALHA", Group: "Food", Category: "Unknown"},
		{Line: 3, Date: "2026-12-02", Amount: -200, Payee: "Other", Group: "Food", Category: "Unknown"},
	})
	if err != nil || res.Imported != 2 || len(res.Uncategorized) != 1 {
		t.Fatalf("import: %+v %v", res, err)
	}
	rows, _, _ := f.l.Register(ctx, f.checking, 1)
	for _, r := range rows {
		if r.Amount == -100 && (r.Payee != "Continente" || r.Category != "Groceries") {
			t.Fatalf("the rule's row: %+v", r)
		}
	}
}

func TestApplyRuleToExisting(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	day := "2026-12-01"
	a := create(t, f.l, TxInput{AccountID: f.checking, Date: day, Amount: -100, PayeeName: "CONTINENTE 1"})
	b := create(t, f.l, TxInput{AccountID: f.checking, Date: day, Amount: -200, PayeeName: "Continente 2", CategoryID: f.groceries})
	create(t, f.l, TxInput{AccountID: f.inv, Date: day, Amount: -300, PayeeName: "continente 3"})
	create(t, f.l, TxInput{AccountID: f.checking, Date: day, Amount: -400, PayeeName: "Lidl"})
	if c, err := f.l.Reconcile(ctx, f.inv, map[string]int64{"": -300}, 0); err != nil || !c.Matched {
		t.Fatalf("lock Investments: %+v %v", c, err)
	}
	g := must(t)(f.l.CreateCategoryGroup(ctx, DefaultBudget, "Home", false))
	home := must(t)(f.l.CreateCategory(ctx, g, "Home"))
	id := must(t)(f.l.CreateRule(ctx, RuleInput{Conditions: []Condition{{Field: "payee", Op: "contains", Value: "continente"}}, SetPayee: "Continente", SetCategoryID: home}))

	changes, err := f.l.RuleChanges(ctx, id)
	if err != nil || len(changes) != 2 {
		t.Fatalf("changes (the locked one skipped): %+v %v", changes, err)
	}
	for _, c := range changes {
		if c.NewPayee != "Continente" || c.NewCategory != "Home" {
			t.Errorf("change: %+v", c)
		}
	}
	if n, err := f.l.ApplyRule(ctx, id); err != nil || n != 2 {
		t.Fatalf("apply: %d %v", n, err)
	}
	for _, tx := range []string{a, b} {
		if got, _ := f.l.Transaction(ctx, tx); got.PayeeName != "Continente" || got.CategoryID != home {
			t.Errorf("%s after apply: %q %q", tx, got.PayeeName, got.CategoryID)
		}
	}
	if changes, _ := f.l.RuleChanges(ctx, id); len(changes) != 0 {
		t.Fatalf("nothing left to change: %+v", changes)
	}
}

func TestRulesKeepTheirPayeesCategoriesAndAccounts(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	for _, in := range []RuleInput{
		{SetCategoryID: f.groceries},
		{Conditions: []Condition{{Field: "payee", Op: "is", Value: " "}}, SetCategoryID: f.groceries},
		{Conditions: []Condition{{Field: "payee", Op: "is", Value: "x"}}},
		{Conditions: []Condition{{Field: "payee", Op: "is", Value: "x"}}, SetCategoryID: "nope"},
		{Conditions: []Condition{{Field: "amount", Op: "is", Value: "x"}}, SetCategoryID: f.groceries},
	} {
		if _, err := f.l.CreateRule(ctx, in); err == nil {
			t.Errorf("%+v saved", in)
		}
	}

	id := must(t)(f.l.CreateRule(ctx, RuleInput{Conditions: []Condition{{Field: "payee", Op: "is", Value: "pingo"}}, SetPayee: "Pingo Doce", SetCategoryID: f.groceries}))
	pd := payeeID(t, f.l, "Pingo Doce")
	wantError(t, f.l.DeletePayee(ctx, pd), "used by 1 rule")
	wantError(t, f.l.DeleteCategory(ctx, f.groceries), "used by 1 rule")

	create(t, f.l, TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -1, PayeeName: "PD"})
	if err := f.l.MergePayee(ctx, pd, payeeID(t, f.l, "PD")); err != nil {
		t.Fatal(err)
	}
	if r, _ := f.l.Rule(ctx, id); r.SetPayeeName != "PD" {
		t.Fatalf("after the merge the rule renames to %q", r.SetPayeeName)
	}
	if err := f.l.UpdateRule(ctx, id, RuleInput{Conditions: []Condition{{Field: "account", AccountID: f.inv}}, SetCategoryID: f.groceries}); err != nil {
		t.Fatal(err)
	}
	if r, _ := f.l.Rule(ctx, id); len(r.Conditions) != 1 || r.Conditions[0].AccountName != "Investments" || r.Conditions[0].Op != "is" || r.SetPayeeID != "" {
		t.Fatalf("updated: %+v", r)
	}

	// Deleting an account deletes the rules matching on it.
	if err := f.l.CloseAccount(ctx, f.inv); err != nil {
		t.Fatal(err)
	}
	if d, err := f.l.AccountDeletion(ctx, f.inv); err != nil || d.Rules != 1 {
		t.Fatalf("preview: %+v %v", d, err)
	}
	if _, err := f.l.DeleteAccount(ctx, f.inv); err != nil {
		t.Fatal(err)
	}
	if rules, _ := f.l.Rules(ctx); len(rules) != 0 {
		t.Fatalf("rules left: %+v", rules)
	}
	if err := f.l.DeleteRule(ctx, id); err != ErrNotFound {
		t.Fatalf("deleting a deleted rule: %v", err)
	}
}

func payeeID(t *testing.T, l *Ledger, name string) string {
	t.Helper()
	payees, err := l.Payees(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range payees {
		if p.Name == name {
			return p.ID
		}
	}
	t.Fatalf("no payee %q", name)
	return ""
}
