package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"mwga/internal/ledger"
)

func TestReconcileLocksAndUnlocks(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	chk, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget, StartingBalance: 10000})
	id, _, _ := ts.l.CreateTransaction(ctx, ledger.TxInput{AccountID: chk, Date: "2026-12-01", Amount: -500, PayeeName: "Cafe"})
	page := "/accounts/" + chk
	from := url.QueryEscape("register:" + chk + ":1")

	if b := getAs(ts, ts.cookie, page).Body.String(); !strings.Contains(b, `href="/accounts/`+chk+`/reconcile"`) || strings.Contains(b, "Reconciled ") {
		t.Fatalf("account page before: %s", b)
	}
	if b := getAs(ts, ts.cookie, page+"/reconcile").Body.String(); !strings.Contains(b, `name="balance"`) {
		t.Fatalf("form: %s", b)
	}
	if rec := ts.post(t, page+"/reconcile", url.Values{"balance": {"abc"}}); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Type every balance") {
		t.Fatalf("not an amount: %d", rec.Code)
	}
	rec := ts.post(t, page+"/reconcile", url.Values{"balance": {"100"}})
	if b := rec.Body.String(); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(b, "match mwga, so nothing was locked") || !strings.Contains(b, ">5.00</td>") || !strings.Contains(b, `value="100"`) {
		t.Fatalf("off by 5: %d %s", rec.Code, b)
	}
	if rec := ts.post(t, page+"/reconcile", url.Values{"balance": {"95"}}); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != page {
		t.Fatalf("match: %d %v", rec.Code, rec.Header())
	}

	b := getAs(ts, ts.cookie, page).Body.String()
	if !strings.Contains(b, "Reconciled "+ts.l.Today()+` at <span class="money">95.00</span>`) || !strings.Contains(b, `hx-post="/transactions/`+id+`/unlock?from=`) || !strings.Contains(b, "Cleared, locked") {
		t.Fatalf("account page after: %s", b)
	}
	// A locked row doesn't open the editor, and its check doesn't change.
	if b := getAs(ts, ts.cookie, "/transactions/"+id+"/edit?from="+from).Body.String(); !strings.Contains(b, "Unlock and edit") || strings.Contains(b, ">Save<") {
		t.Fatalf("tapping a locked row: %s", b)
	}
	if rec := ts.post(t, "/transactions/"+id+"/cleared?from="+from, url.Values{"cleared": {"0"}}); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("clearing a locked row: %d", rec.Code)
	}
	rec = ts.post(t, "/transactions/"+id+"/unlock?edit=1&from="+from, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), ">Save<") {
		t.Fatalf("unlock and edit: %d %s", rec.Code, rec.Body.String())
	}
	if tx, _ := ts.l.Transaction(ctx, id); tx.Reconciled || !tx.Cleared {
		t.Fatalf("after unlocking: locked %v, cleared %v", tx.Reconciled, tx.Cleared)
	}
}

func TestReconcileWithCards(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	meal, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Meal Card", BudgetID: ledger.DefaultBudget, StartingBalance: 10000})
	a, _ := ts.l.CreateCard(ctx, meal, "Mine")
	b, _ := ts.l.CreateCard(ctx, meal, "Hers")
	ts.l.SetCardBalances(ctx, meal, map[string]int64{a: 6000, b: 4000})
	ts.l.CreateTransaction(ctx, ledger.TxInput{AccountID: meal, Date: "2026-12-01", Amount: -500, PayeeName: "Cafe"})
	page := "/accounts/" + meal + "/reconcile"

	if body := getAs(ts, ts.cookie, page).Body.String(); !strings.Contains(body, `name="card_`+a+`"`) || !strings.Contains(body, `name="card_`+b+`"`) || strings.Contains(body, `name="balance"`) {
		t.Fatalf("form with cards: %s", body)
	}
	rec := ts.post(t, page, url.Values{"card_" + a: {"60"}, "card_" + b: {"40"}})
	if body := rec.Body.String(); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(body, "a transaction has no card") {
		t.Fatalf("cards match, account doesn't: %d %s", rec.Code, body)
	}
}
