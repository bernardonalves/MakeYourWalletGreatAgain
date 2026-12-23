package ledger

import (
	"context"
	"slices"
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
		{Condition{Field: "category", Op: "is", CategoryID: "c"}, "", true},
		{Condition{Field: "category", Op: "is", CategoryID: "d"}, "", false},
	} {
		if got := c.cond.matches(c.payee, "", "a", "c"); got != c.want {
			t.Errorf("%+v on %q = %v", c.cond, c.payee, got)
		}
	}
	all := Rule{Conditions: []Condition{{Field: "payee", Op: "is", Value: "x"}, {Field: "notes", Op: "is", Value: "y"}}}
	anyRule := all
	anyRule.MatchAny = true
	if all.matches("x", "z", "", "") || !all.matches("x", "y", "", "") || !anyRule.matches("x", "z", "", "") || anyRule.matches("w", "z", "", "") {
		t.Fatal("all and any")
	}
	if (Rule{MatchAny: true}).matches("x", "y", "", "") {
		t.Fatal("a rule without conditions matched")
	}
}

func payeeIs(v string) []Condition { return []Condition{{Field: "payee", Op: "is", Value: v}} }

func categoryIs(id string) []Condition { return []Condition{{Field: "category", CategoryID: id}} }

func TestRulesFillNewTransactions(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	g := must(t)(f.l.CreateCategoryGroup(ctx, DefaultBudget, "Car", false))
	fuel := must(t)(f.l.CreateCategory(ctx, g, "Fuel"))
	side := must(t)(f.l.CreateBudget(ctx, "Side"))
	tools := must(t)(f.l.CreateCategory(ctx, must(t)(f.l.CreateCategoryGroup(ctx, side, "Biz", false)), "Tools"))
	sideBank := must(t)(f.l.CreateAccount(ctx, NewAccount{Name: "Side bank", BudgetID: side}))

	// The category rule comes first in the list, but renames run first, so it sees "Continente".
	must(t)(f.l.CreateRule(ctx, RuleInput{BudgetID: DefaultBudget, Conditions: payeeIs("continente"), SetCategoryID: f.groceries}))
	must(t)(f.l.CreateRule(ctx, RuleInput{BudgetID: DefaultBudget, Conditions: []Condition{{Field: "payee", Op: "contains", Value: "CONTINENTE"}}, SetPayee: "Continente"}))
	must(t)(f.l.CreateRule(ctx, RuleInput{BudgetID: DefaultBudget, Conditions: []Condition{{Field: "notes", Op: "contains", Value: "gasolina"}}, SetCategoryID: fuel}))
	must(t)(f.l.CreateRule(ctx, RuleInput{BudgetID: side, Conditions: []Condition{{Field: "notes", Op: "contains", Value: "gas"}}, SetCategoryID: tools}))
	must(t)(f.l.CreateRule(ctx, RuleInput{BudgetID: OffBudget, Conditions: []Condition{{Field: "payee", Op: "contains", Value: "continente"}}, SetPayee: "Continente off"}))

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
	// Each list's rules run only in its accounts.
	check(TxInput{AccountID: f.inv, Date: day, Amount: -100, PayeeName: "continente porto", Notes: "gasolina"}, "Continente off", "")
	check(TxInput{AccountID: sideBank, Date: day, Amount: -100, PayeeName: "CONTINENTE 1", Notes: "gasolina"}, "CONTINENTE 1", tools)
	// Transfers are left alone.
	check(TxInput{AccountID: f.checking, Date: day, Amount: -100, TransferAccountID: f.savings, Notes: "gasolina"}, "", "")
}

func TestRulesMatchCategoriesAndSetCards(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	bills := must(t)(f.l.CreateCategoryGroup(ctx, DefaultBudget, "Bills", false))
	power := must(t)(f.l.CreateCategory(ctx, bills, "Electricity"))
	visa := must(t)(f.l.CreateCard(ctx, f.checking, "Visa"))
	master := must(t)(f.l.CreateCard(ctx, f.checking, "Master"))
	// The rename on the category is listed first and runs first, so it only sees the
	// category the second rule sets in the next round.
	must(t)(f.l.CreateRule(ctx, RuleInput{BudgetID: DefaultBudget, Conditions: categoryIs(power), SetPayee: "Electricity Company", SetCardID: visa}))
	must(t)(f.l.CreateRule(ctx, RuleInput{BudgetID: DefaultBudget, Conditions: []Condition{{Field: "notes", Op: "contains", Value: "edp"}}, SetCategoryID: power}))
	must(t)(f.l.CreateRule(ctx, RuleInput{BudgetID: DefaultBudget, Conditions: payeeIs("galp"), SetCardID: master}))

	check := func(in TxInput, payee, category, card string) {
		t.Helper()
		tx, err := f.l.Transaction(ctx, create(t, f.l, in))
		if err != nil {
			t.Fatal(err)
		}
		if tx.PayeeName != payee || tx.CategoryID != category || tx.CardID != card {
			t.Errorf("%+v: payee %q category %q card %q, want %q %q %q", in, tx.PayeeName, tx.CategoryID, tx.CardID, payee, category, card)
		}
	}
	day := "2026-12-01"
	check(TxInput{AccountID: f.checking, Date: day, Amount: -1000, PayeeName: "EDP", CategoryID: power}, "Electricity Company", power, visa)
	check(TxInput{AccountID: f.checking, Date: day, Amount: -2000, Notes: "EDP fatura"}, "Electricity Company", power, visa)
	// A picked card stays; a card of another account doesn't apply.
	check(TxInput{AccountID: f.checking, Date: day, Amount: -300, CategoryID: power, CardID: master}, "Electricity Company", power, master)
	check(TxInput{AccountID: f.savings, Date: day, Amount: -400, CategoryID: power}, "Electricity Company", power, "")
	// A rule with only a card.
	check(TxInput{AccountID: f.checking, Date: day, Amount: -500, PayeeName: "Galp"}, "Galp", "", master)

	if c, _ := f.l.Card(ctx, visa); c.Balance != -3000 {
		t.Errorf("visa balance %d, want the two payments it got", c.Balance)
	}
	if c, _ := f.l.Card(ctx, master); c.Balance != -800 {
		t.Errorf("master balance %d", c.Balance)
	}
}

func TestRulesInCSVImports(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	visa := must(t)(f.l.CreateCard(ctx, f.checking, "Visa"))
	must(t)(f.l.CreateRule(ctx, RuleInput{BudgetID: DefaultBudget, Conditions: []Condition{{Field: "payee", Op: "starts_with", Value: "continente"}}, SetPayee: "Continente", SetCategoryID: f.groceries, SetCardID: visa}))
	res, err := f.l.ImportTransactions(ctx, f.checking, 0, []ImportRow{
		{Line: 2, Date: "2026-12-01", Amount: -100, Payee: "CONTINENTE BATALHA", Group: "Food", Category: "Unknown"},
		{Line: 3, Date: "2026-12-02", Amount: -200, Payee: "Other", Group: "Food", Category: "Unknown"},
	})
	if err != nil || res.Imported != 2 || len(res.Uncategorized) != 1 {
		t.Fatalf("import: %+v %v", res, err)
	}
	rows, _, _ := f.l.Register(ctx, f.checking, 1)
	for _, r := range rows {
		if r.Amount == -100 && (r.Payee != "Continente" || r.Category != "Groceries" || r.CardName != "Visa") {
			t.Fatalf("the rule's row: %+v", r)
		}
	}
	if c, _ := f.l.Card(ctx, visa); c.Balance != -100 {
		t.Fatalf("visa balance %d", c.Balance)
	}
}

func TestApplyRuleToExisting(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	day := "2026-12-01"
	visa := must(t)(f.l.CreateCard(ctx, f.checking, "Visa"))
	master := must(t)(f.l.CreateCard(ctx, f.checking, "Master"))
	a := create(t, f.l, TxInput{AccountID: f.checking, Date: day, Amount: -100, PayeeName: "CONTINENTE 1"})
	b := create(t, f.l, TxInput{AccountID: f.checking, Date: day, Amount: -200, PayeeName: "Continente 2", CategoryID: f.groceries, CardID: master})
	create(t, f.l, TxInput{AccountID: f.savings, Date: day, Amount: -300, PayeeName: "continente 3"})
	create(t, f.l, TxInput{AccountID: f.inv, Date: day, Amount: -300, PayeeName: "continente 4"}) // another list
	create(t, f.l, TxInput{AccountID: f.checking, Date: day, Amount: -400, PayeeName: "Lidl"})
	if c, err := f.l.Reconcile(ctx, f.savings, map[string]int64{"": -300}, 0); err != nil || !c.Matched {
		t.Fatalf("lock Savings: %+v %v", c, err)
	}
	g := must(t)(f.l.CreateCategoryGroup(ctx, DefaultBudget, "Home", false))
	home := must(t)(f.l.CreateCategory(ctx, g, "Home"))
	id := must(t)(f.l.CreateRule(ctx, RuleInput{BudgetID: DefaultBudget, Conditions: []Condition{{Field: "payee", Op: "contains", Value: "continente"}}, SetPayee: "Continente", SetCategoryID: home, SetCardID: visa}))

	changes, err := f.l.RuleChanges(ctx, id)
	if err != nil || len(changes) != 2 {
		t.Fatalf("changes (the locked one and the off-budget one skipped): %+v %v", changes, err)
	}
	for _, c := range changes {
		if c.NewPayee != "Continente" || c.NewCategory != "Home" || c.NewCard != "Visa" {
			t.Errorf("change: %+v", c)
		}
	}
	if n, err := f.l.ApplyRule(ctx, id); err != nil || n != 2 {
		t.Fatalf("apply: %d %v", n, err)
	}
	for _, tx := range []string{a, b} {
		if got, _ := f.l.Transaction(ctx, tx); got.PayeeName != "Continente" || got.CategoryID != home || got.CardID != visa {
			t.Errorf("%s after apply: %q %q %q", tx, got.PayeeName, got.CategoryID, got.CardID)
		}
	}
	if v, _ := f.l.Card(ctx, visa); v.Balance != -300 {
		t.Errorf("visa %d, want both payments", v.Balance)
	}
	if m, _ := f.l.Card(ctx, master); m.Balance != 0 {
		t.Errorf("master %d, want its payment moved to visa", m.Balance)
	}
	if changes, _ := f.l.RuleChanges(ctx, id); len(changes) != 0 {
		t.Fatalf("nothing left to change: %+v", changes)
	}
}

func TestRulesStayInTheirList(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	side := must(t)(f.l.CreateBudget(ctx, "Side"))
	tools := must(t)(f.l.CreateCategory(ctx, must(t)(f.l.CreateCategoryGroup(ctx, side, "Biz", false)), "Tools"))
	invCard := must(t)(f.l.CreateCard(ctx, f.inv, "Broker card"))
	for name, in := range map[string]RuleInput{
		"no condition":                 {BudgetID: DefaultBudget, SetCategoryID: f.groceries},
		"a blank condition":            {BudgetID: DefaultBudget, Conditions: payeeIs(" "), SetCategoryID: f.groceries},
		"no action":                    {BudgetID: DefaultBudget, Conditions: payeeIs("x")},
		"unknown category":             {BudgetID: DefaultBudget, Conditions: payeeIs("x"), SetCategoryID: "nope"},
		"unknown field":                {BudgetID: DefaultBudget, Conditions: []Condition{{Field: "amount", Op: "is", Value: "x"}}, SetCategoryID: f.groceries},
		"unknown budget":               {BudgetID: "nope", Conditions: payeeIs("x"), SetPayee: "X"},
		"another budget's category":    {BudgetID: DefaultBudget, Conditions: payeeIs("x"), SetCategoryID: tools},
		"off budget, a category":       {BudgetID: OffBudget, Conditions: payeeIs("x"), SetCategoryID: f.groceries},
		"off budget, on a category":    {BudgetID: OffBudget, Conditions: categoryIs(f.groceries), SetPayee: "X"},
		"another list's account":       {BudgetID: DefaultBudget, Conditions: []Condition{{Field: "account", AccountID: f.inv}}, SetPayee: "X"},
		"another list's card":          {BudgetID: DefaultBudget, Conditions: payeeIs("x"), SetCardID: invCard},
		"on another budget's category": {BudgetID: DefaultBudget, Conditions: categoryIs(tools), SetPayee: "X"},
	} {
		if _, err := f.l.CreateRule(ctx, in); err == nil {
			t.Errorf("%s: saved", name)
		}
	}
	// Editing keeps the rule in its list.
	id := must(t)(f.l.CreateRule(ctx, RuleInput{BudgetID: OffBudget, Conditions: payeeIs("x"), SetPayee: "X"}))
	if err := f.l.UpdateRule(ctx, id, RuleInput{BudgetID: DefaultBudget, Conditions: payeeIs("y"), SetPayee: "Y"}); err != nil {
		t.Fatal(err)
	}
	if r, _ := f.l.Rule(ctx, id); r.BudgetID != OffBudget || r.Conditions[0].Value != "y" {
		t.Fatalf("updated: %+v", r)
	}
}

func TestRulesKeepTheirPayeesCategoriesCardsAndAccounts(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	id := must(t)(f.l.CreateRule(ctx, RuleInput{BudgetID: DefaultBudget, Conditions: payeeIs("pingo"), SetPayee: "Pingo Doce", SetCategoryID: f.groceries}))
	pd := payeeID(t, f.l, "Pingo Doce")
	wantError(t, f.l.DeletePayee(ctx, pd), "used by 1 rule")
	wantError(t, f.l.DeleteCategory(ctx, f.groceries), "used by 1 rule")
	g := must(t)(f.l.CreateCategoryGroup(ctx, DefaultBudget, "Bills", false))
	power := must(t)(f.l.CreateCategory(ctx, g, "Electricity"))
	visa := must(t)(f.l.CreateCard(ctx, f.checking, "Visa"))
	must(t)(f.l.CreateRule(ctx, RuleInput{BudgetID: DefaultBudget, Conditions: categoryIs(power), SetCardID: visa}))
	wantError(t, f.l.DeleteCategory(ctx, power), "used by 1 rule")
	wantError(t, f.l.DeleteCard(ctx, visa), "used by 1 rule")

	create(t, f.l, TxInput{AccountID: f.checking, Date: "2026-12-01", Amount: -1, PayeeName: "PD"})
	if err := f.l.MergePayee(ctx, pd, payeeID(t, f.l, "PD")); err != nil {
		t.Fatal(err)
	}
	if r, _ := f.l.Rule(ctx, id); r.SetPayeeName != "PD" {
		t.Fatalf("after the merge the rule renames to %q", r.SetPayeeName)
	}
	if err := f.l.UpdateRule(ctx, id, RuleInput{Conditions: []Condition{{Field: "account", AccountID: f.savings}}, SetCategoryID: f.groceries}); err != nil {
		t.Fatal(err)
	}
	if r, _ := f.l.Rule(ctx, id); len(r.Conditions) != 1 || r.Conditions[0].AccountName != "Savings" || r.Conditions[0].Op != "is" || r.SetPayeeID != "" {
		t.Fatalf("updated: %+v", r)
	}

	// Deleting an account deletes the rules matching on it and those setting its cards.
	invCard := must(t)(f.l.CreateCard(ctx, f.inv, "Broker card"))
	must(t)(f.l.CreateRule(ctx, RuleInput{BudgetID: OffBudget, Conditions: []Condition{{Field: "account", AccountID: f.inv}}, SetPayee: "Broker"}))
	must(t)(f.l.CreateRule(ctx, RuleInput{BudgetID: OffBudget, Conditions: payeeIs("x"), SetCardID: invCard}))
	kept := must(t)(f.l.CreateRule(ctx, RuleInput{BudgetID: OffBudget, Conditions: payeeIs("y"), SetPayee: "Y"}))
	if err := f.l.CloseAccount(ctx, f.inv); err != nil {
		t.Fatal(err)
	}
	if d, err := f.l.AccountDeletion(ctx, f.inv); err != nil || d.Rules != 2 {
		t.Fatalf("preview: %+v %v", d, err)
	}
	if _, err := f.l.DeleteAccount(ctx, f.inv); err != nil {
		t.Fatal(err)
	}
	if rules, _ := f.l.Rules(ctx, OffBudget); len(rules) != 1 || rules[0].ID != kept {
		t.Fatalf("off-budget rules left: %+v", rules)
	}
	if err := f.l.DeleteRule(ctx, kept); err != nil {
		t.Fatal(err)
	}
	if err := f.l.DeleteRule(ctx, kept); err != ErrNotFound {
		t.Fatalf("deleting a deleted rule: %v", err)
	}
}

func TestCopyAndMoveRules(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	bills := must(t)(f.l.CreateCategoryGroup(ctx, DefaultBudget, "Bills", false))
	power := must(t)(f.l.CreateCategory(ctx, bills, "Electricity"))
	rent := must(t)(f.l.CreateCategory(ctx, bills, "Rent"))
	visa := must(t)(f.l.CreateCard(ctx, f.checking, "Visa"))
	side := must(t)(f.l.CreateBudget(ctx, "Side"))
	// Side has Groceries twice: the one in a group named Food is the match.
	must(t)(f.l.CreateCategory(ctx, must(t)(f.l.CreateCategoryGroup(ctx, side, "Shops", false)), "groceries"))
	sideGroceries := must(t)(f.l.CreateCategory(ctx, must(t)(f.l.CreateCategoryGroup(ctx, side, "FOOD", false)), "Groceries"))
	sidePower := must(t)(f.l.CreateCategory(ctx, must(t)(f.l.CreateCategoryGroup(ctx, side, "Home", false)), "ELECTRICITY"))
	sideBank := must(t)(f.l.CreateAccount(ctx, NewAccount{Name: "Side bank", BudgetID: side}))

	shop := must(t)(f.l.CreateRule(ctx, RuleInput{BudgetID: DefaultBudget, Conditions: []Condition{{Field: "payee", Op: "contains", Value: "continente"}}, SetPayee: "Continente", SetCategoryID: f.groceries, SetCardID: visa}))
	copied, dropped, err := f.l.CopyRuleTo(ctx, shop, side)
	if err != nil || !slices.Equal(dropped, []string{"the card Visa"}) {
		t.Fatalf("copy to Side: %v %v", dropped, err)
	}
	if r, _ := f.l.Rule(ctx, copied); r.BudgetID != side || r.SetCategoryID != sideGroceries || r.SetCardID != "" || r.SetPayeeName != "Continente" {
		t.Fatalf("the copy: %+v", r)
	}
	if r, _ := f.l.Rule(ctx, shop); r.BudgetID != DefaultBudget || r.SetCardID != visa {
		t.Fatalf("the original changed: %+v", r)
	}
	if tx, _ := f.l.Transaction(ctx, create(t, f.l, TxInput{AccountID: sideBank, Date: "2026-12-01", Amount: -1, PayeeName: "CONTINENTE 9"})); tx.PayeeName != "Continente" || tx.CategoryID != sideGroceries {
		t.Fatalf("the copy doesn't run in Side: %+v", tx)
	}
	if _, dropped, err := f.l.CopyRuleTo(ctx, shop, OffBudget); err != nil || !slices.Equal(dropped, []string{"the category Groceries", "the card Visa"}) {
		t.Fatalf("copy to Off budget: %v %v", dropped, err)
	}

	cardOnly := must(t)(f.l.CreateRule(ctx, RuleInput{BudgetID: DefaultBudget, Conditions: categoryIs(power), SetCardID: visa}))
	byAccount := must(t)(f.l.CreateRule(ctx, RuleInput{BudgetID: DefaultBudget, Conditions: []Condition{{Field: "account", AccountID: f.checking}}, SetPayee: "X"}))
	onRent := must(t)(f.l.CreateRule(ctx, RuleInput{BudgetID: DefaultBudget, Conditions: categoryIs(rent), SetPayee: "Landlord"}))
	for name, c := range map[string]struct {
		id, to, want string
	}{
		"nothing left to do":   {cardOnly, side, "nothing would be left"},
		"an account condition": {byAccount, side, "can't come along"},
		"no such category":     {onRent, side, "Side has no category Rent"},
		"off budget, category": {onRent, OffBudget, "Off budget has no category Rent"},
		"the same list":        {onRent, DefaultBudget, "pick another list"},
	} {
		_, _, err := f.l.CopyRuleTo(ctx, c.id, c.to)
		wantError(t, err, c.want)
		if _, err := f.l.MoveRuleTo(ctx, c.id, c.to); err == nil {
			t.Errorf("%s: moved", name)
		}
	}

	bill := must(t)(f.l.CreateRule(ctx, RuleInput{BudgetID: DefaultBudget, Conditions: categoryIs(power), SetPayee: "EDP", SetCardID: visa}))
	if dropped, err := f.l.MoveRuleTo(ctx, bill, side); err != nil || !slices.Equal(dropped, []string{"the card Visa"}) {
		t.Fatalf("move to Side: %v %v", dropped, err)
	}
	if rules, _ := f.l.Rules(ctx, side); len(rules) != 2 || rules[1].ID != bill || rules[1].Conditions[0].CategoryID != sidePower {
		t.Fatalf("Side's rules: %+v", rules)
	}
	if rules, _ := f.l.Rules(ctx, DefaultBudget); slices.ContainsFunc(rules, func(r Rule) bool { return r.ID == bill }) {
		t.Fatal("the moved rule is still in Default")
	}
	if _, err := f.l.MoveRuleTo(ctx, bill, DefaultBudget); err != nil {
		t.Fatalf("move back: %v", err)
	}
	if r, _ := f.l.Rule(ctx, bill); r.BudgetID != DefaultBudget || r.Conditions[0].CategoryID != power {
		t.Fatalf("moved back: %+v", r)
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
