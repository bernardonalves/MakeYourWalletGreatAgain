package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"mwga/internal/ledger"
)

func TestRulesPages(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	chk, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget})
	g, _ := ts.l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Food", false)
	groceries, _ := ts.l.CreateCategory(ctx, g, "Groceries")
	old, _, _ := ts.l.CreateTransaction(ctx, ledger.TxInput{AccountID: chk, Date: "2026-12-01", Amount: -100, PayeeName: "CONTINENTE 1"})

	if b := getAs(ts, ts.cookie, "/rules").Body.String(); !strings.Contains(b, "No rules here yet") || !strings.Contains(b, `href="/rules"`) || !strings.Contains(b, `href="/rules?list=off"`) {
		t.Fatalf("empty list: %s", b)
	}
	if b := getAs(ts, ts.cookie, "/rules/new").Body.String(); !strings.Contains(b, `name="field"`) || !strings.Contains(b, `name="set_payee"`) || !strings.Contains(b, ">Groceries</option>") {
		t.Fatalf("new rule: %s", b)
	}
	// The conditions re-render on the server: one more row, and an account row.
	rec := ts.post(t, "/rules/form", url.Values{"field": {"payee"}, "op": {"contains"}, "value": {"x"}, "account": {""}, "add": {"1"}})
	if b := rec.Body.String(); strings.Count(b, `name="field"`) != 2 || !strings.Contains(b, `value="x"`) {
		t.Fatalf("add a condition: %s", b)
	}
	if b := ts.post(t, "/rules/form", url.Values{"field": {"account"}, "op": {"contains"}, "value": {""}, "account": {""}}).Body.String(); !strings.Contains(b, `name="account" aria-label="Account"`) || !strings.Contains(b, ">Checking</option>") {
		t.Fatalf("an account condition: %s", b)
	}

	if rec := ts.post(t, "/rules", url.Values{"field": {"payee"}, "op": {"contains"}, "value": {" "}, "account": {""}, "set_category": {groceries}}); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "add a condition") {
		t.Fatalf("no condition: %d", rec.Code)
	}
	rec = ts.post(t, "/rules", url.Values{"field": {"payee"}, "op": {"contains"}, "value": {"continente"}, "account": {""}, "set_payee": {"Continente"}, "set_category": {groceries}})
	loc := rec.Header().Get("Location")
	if rec.Code != http.StatusSeeOther || !strings.HasPrefix(loc, "/rules/") {
		t.Fatalf("save: %d %s", rec.Code, rec.Body.String())
	}
	id := strings.TrimSuffix(strings.TrimPrefix(loc, "/rules/"), "?done=saved")
	b := getAs(ts, ts.cookie, loc).Body.String()
	if !strings.Contains(b, "Saved.") || !strings.Contains(b, "Changes 1 transaction,") || !strings.Contains(b, "Apply to 1 transaction") {
		t.Fatalf("saved rule: %s", b)
	}
	if b := getAs(ts, ts.cookie, "/rules").Body.String(); !strings.Contains(b, `If payee contains &#34;continente&#34; -&gt; payee Continente, category Groceries`) {
		t.Fatalf("list: %s", b)
	}

	// A new transaction from the form gets the rule.
	newID := ledger.NewID()
	ts.post(t, "/transactions", url.Values{"id": {newID}, "account_id": {chk}, "date": {"2026-12-02"}, "kind": {"expense"}, "amount": {"3.40"}, "payee": {"CONTINENTE BATALHA"}})
	if tx, _ := ts.l.Transaction(ctx, newID); tx.PayeeName != "Continente" || tx.CategoryID != groceries {
		t.Fatalf("from the form: %q %q", tx.PayeeName, tx.CategoryID)
	}

	if rec := ts.post(t, "/rules/"+id+"/apply", nil); rec.Code != http.StatusSeeOther || !strings.Contains(rec.Header().Get("Location"), "n=1") {
		t.Fatalf("apply: %d %v", rec.Code, rec.Header())
	}
	if tx, _ := ts.l.Transaction(ctx, old); tx.PayeeName != "Continente" || tx.CategoryID != groceries {
		t.Fatalf("applied: %q %q", tx.PayeeName, tx.CategoryID)
	}
	if b := getAs(ts, ts.cookie, "/rules/"+id+"?done=applied&n=1").Body.String(); !strings.Contains(b, "Applied to 1 transaction.") || !strings.Contains(b, "No existing transaction would change") {
		t.Fatalf("after applying: %s", b)
	}

	// Make a rule from a transaction's editor.
	other, _, _ := ts.l.CreateTransaction(ctx, ledger.TxInput{AccountID: chk, Date: "2026-12-03", Amount: -5, PayeeName: "Cafe", CategoryID: groceries})
	editor := getAs(ts, ts.cookie, "/transactions/"+other+"/edit?from="+url.QueryEscape("register:"+chk+":1")).Body.String()
	if !strings.Contains(editor, `href="/rules/new?category=`+groceries+`&amp;list=default&amp;payee=Cafe"`) {
		t.Fatalf("Make a rule: %s", editor)
	}
	if b := getAs(ts, ts.cookie, "/rules/new?payee=Cafe&category="+groceries).Body.String(); !strings.Contains(b, `value="Cafe"`) || !strings.Contains(b, `<option value="`+groceries+`" selected>`) {
		t.Fatalf("prefilled: %s", b)
	}

	if rec := ts.post(t, "/rules/"+id+"/move", url.Values{"dir": {"up"}}); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `id="rules"`) {
		t.Fatalf("move: %d", rec.Code)
	}
	if rec := ts.post(t, "/rules/"+id+"/delete", url.Values{"list": {"default"}}); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "No rules here yet") {
		t.Fatalf("delete: %d", rec.Code)
	}
}

func TestRuleListsCardsAndCopies(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	chk, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget})
	ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Broker"})
	visa, _ := ts.l.CreateCard(ctx, chk, "Visa")
	bills, _ := ts.l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Bills", false)
	power, _ := ts.l.CreateCategory(ctx, bills, "Electricity")

	b := getAs(ts, ts.cookie, "/rules/new?list=default").Body.String()
	for _, want := range []string{`<option value="category">Category</option>`, `name="set_category"`, `name="set_card"`, `<optgroup label="Checking"><option value="` + visa + `">Visa</option>`, `name="list" value="default"`} {
		if !strings.Contains(b, want) {
			t.Errorf("Default's editor lacks %s", want)
		}
	}
	if b := getAs(ts, ts.cookie, "/rules/new?list=off").Body.String(); strings.Contains(b, `value="category"`) || strings.Contains(b, `name="set_category"`) || strings.Contains(b, `name="set_card"`) || !strings.Contains(b, "Off budget") {
		t.Fatalf("Off budget's editor: no categories, and Broker has no cards: %s", b)
	}
	if rec := getAs(ts, ts.cookie, "/rules?list=nope"); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown list: %d", rec.Code)
	}
	b = ts.post(t, "/rules/form", url.Values{"list": {"default"}, "field": {"category"}, "op": {"contains"}, "value": {""}, "account": {""}, "category": {""}}).Body.String()
	if !strings.Contains(b, `name="category" aria-label="Category"`) || !strings.Contains(b, ">Electricity</option>") {
		t.Fatalf("a category condition: %s", b)
	}

	// Category is Electricity -> payee and card, from the form.
	rec := ts.post(t, "/rules", url.Values{"list": {"default"}, "field": {"category"}, "op": {"is"}, "value": {""}, "account": {""}, "category": {power}, "set_payee": {"Electricity Company"}, "set_card": {visa}})
	loc := rec.Header().Get("Location")
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("save: %d %s", rec.Code, rec.Body.String())
	}
	id := strings.TrimSuffix(strings.TrimPrefix(loc, "/rules/"), "?done=saved")
	if b := getAs(ts, ts.cookie, "/rules?list=default").Body.String(); !strings.Contains(b, "If category is Electricity -&gt; payee Electricity Company, card Visa (Checking)") {
		t.Fatalf("list: %s", b)
	}
	newID := ledger.NewID()
	ts.post(t, "/transactions", url.Values{"id": {newID}, "account_id": {chk}, "date": {"2026-12-02"}, "kind": {"expense"}, "amount": {"40.00"}, "payee": {"EDP"}, "category_id": {power}})
	if tx, _ := ts.l.Transaction(ctx, newID); tx.PayeeName != "Electricity Company" || tx.CardID != visa {
		t.Fatalf("from the form: %q %q", tx.PayeeName, tx.CardID)
	}

	// Copy to Off budget: the category condition can't come.
	rec = ts.post(t, "/rules/"+id+"/copy", url.Values{"to": {"off"}})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Off budget has no category Electricity") {
		t.Fatalf("copy refused: %d %s", rec.Code, rec.Body.String())
	}
	// A payee rule copies, leaving its card behind, and moves.
	rec = ts.post(t, "/rules", url.Values{"list": {"default"}, "field": {"payee"}, "op": {"contains"}, "value": {"continente"}, "account": {""}, "category": {""}, "set_payee": {"Continente"}, "set_card": {visa}})
	shop := strings.TrimSuffix(strings.TrimPrefix(rec.Header().Get("Location"), "/rules/"), "?done=saved")
	rec = ts.post(t, "/rules/"+shop+"/copy", url.Values{"to": {"off"}})
	if rec.Code != http.StatusSeeOther || strings.HasPrefix(rec.Header().Get("Location"), "/rules/"+shop) {
		t.Fatalf("copy: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	if b := getAs(ts, ts.cookie, rec.Header().Get("Location")).Body.String(); !strings.Contains(b, "Copied to Off budget, without its card.") || !strings.Contains(b, `name="list" value="off"`) {
		t.Fatalf("the copy's page: %s", b)
	}
	// The notice is made of fixed words and a number, never of text from the link.
	for _, q := range []string{"?done=applied&n=free+money", "?done=copied&dropped=free+money", "?done=moved&dropped=free+money&dropped=card"} {
		if b := getAs(ts, ts.cookie, "/rules/"+shop+q).Body.String(); strings.Contains(b, "free money") {
			t.Errorf("%s: the page shows text from its link", q)
		}
	}
	if b := getAs(ts, ts.cookie, "/rules/"+shop+"?done=applied&n=3").Body.String(); !strings.Contains(b, "Applied to 3 transactions.") {
		t.Error("applied notice without its count")
	}
	rec = ts.post(t, "/rules/"+shop+"/move-to", url.Values{"to": {"off"}})
	if loc := rec.Header().Get("Location"); rec.Code != http.StatusSeeOther || !strings.HasPrefix(loc, "/rules/"+shop+"?") || !strings.Contains(loc, "done=moved") {
		t.Fatalf("move: %d %s", rec.Code, loc)
	}
	if rules, _ := ts.l.Rules(ctx, ledger.OffBudget); len(rules) != 2 {
		t.Fatalf("Off budget's rules: %+v", rules)
	}
	if b := getAs(ts, ts.cookie, "/rules?list=off").Body.String(); strings.Count(b, "If payee contains") != 2 || !strings.Contains(b, `hx-vals:inherited="{&#34;list&#34;:&#34;off&#34;}"`) {
		t.Fatalf("Off budget's list: %s", b)
	}
}

func TestRuleTransfersInTheEditor(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	chk, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget})
	savings, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Savings", BudgetID: ledger.DefaultBudget})
	if b := getAs(ts, ts.cookie, "/rules/new?list=default").Body.String(); !strings.Contains(b, "Transfer to or from") || !strings.Contains(b, `data-value="Transfer: Savings"`) {
		t.Fatalf("the picker lacks the accounts: %s", b)
	}
	form := func(payee string) url.Values {
		return url.Values{"list": {"default"}, "field": {"payee"}, "op": {"contains"}, "value": {"poupanca"}, "account": {""}, "category": {""}, "set_payee": {payee}}
	}
	if rec := ts.post(t, "/rules", form("Transfer: Nope")); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "no open account named Nope") {
		t.Fatalf("an unknown account: %d %s", rec.Code, rec.Body.String())
	}
	rec := ts.post(t, "/rules", form("Transfer: savings"))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("save: %d %s", rec.Code, rec.Body.String())
	}
	page := strings.TrimSuffix(rec.Header().Get("Location"), "?done=saved")
	if b := getAs(ts, ts.cookie, "/rules?list=default").Body.String(); !strings.Contains(b, "If payee contains &#34;poupanca&#34; -&gt; transfer to Savings") {
		t.Fatalf("list: %s", b)
	}
	if b := getAs(ts, ts.cookie, page).Body.String(); !strings.Contains(b, `value="Transfer: Savings"`) || !strings.Contains(b, "Transfers only happen on new transactions") {
		t.Fatalf("the rule's page: %s", b)
	}
	id := ledger.NewID()
	ts.post(t, "/transactions", url.Values{"id": {id}, "account_id": {chk}, "date": {"2026-12-02"}, "kind": {"expense"}, "amount": {"40.00"}, "payee": {"Poupanca"}})
	if tx, _ := ts.l.Transaction(ctx, id); tx.TransferAccountID != savings {
		t.Fatalf("from the form: %+v", tx)
	}
}
