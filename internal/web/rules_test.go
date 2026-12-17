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

	if b := getAs(ts, ts.cookie, "/rules").Body.String(); !strings.Contains(b, "No rules yet") || !strings.Contains(b, `href="/rules"`) {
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
	if !strings.Contains(editor, `href="/rules/new?category=`+groceries+`&amp;payee=Cafe"`) {
		t.Fatalf("Make a rule: %s", editor)
	}
	if b := getAs(ts, ts.cookie, "/rules/new?payee=Cafe&category="+groceries).Body.String(); !strings.Contains(b, `value="Cafe"`) || !strings.Contains(b, `<option value="`+groceries+`" selected>`) {
		t.Fatalf("prefilled: %s", b)
	}

	if rec := ts.post(t, "/rules/"+id+"/move", url.Values{"dir": {"up"}}); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `id="rules"`) {
		t.Fatalf("move: %d", rec.Code)
	}
	if rec := ts.post(t, "/rules/"+id+"/delete", nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "No rules yet") {
		t.Fatalf("delete: %d", rec.Code)
	}
}
