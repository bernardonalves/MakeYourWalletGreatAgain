package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"mwga/internal/ledger"
)

func TestCardsOnTheAccountPage(t *testing.T) {
	const notice = "Check that all of this account's transactions are registered."
	ts := newTestServer(t)
	ctx := context.Background()
	chk, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget, StartingBalance: 10000})
	sav, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Savings", BudgetID: ledger.DefaultBudget})
	get := func(path string) string {
		t.Helper()
		rec := ts.do(t, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: %d", path, rec.Code)
		}
		return rec.Body.String()
	}
	post := func(path string, form url.Values, code int, want string) string {
		t.Helper()
		rec := ts.post(t, path, form)
		if rec.Code != code || !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("POST %s: %d, want %d with %q:\n%s", path, rec.Code, code, want, rec.Body.String())
		}
		return rec.Body.String()
	}

	page := get("/accounts/" + chk)
	if strings.Contains(page, `id="cards"`) || strings.Contains(page, `name="card_id"`) {
		t.Fatal("cards section or card select without cards")
	}

	post("/accounts/"+chk+"/cards", url.Values{"name": {"Visa"}}, http.StatusOK, `aria-label="Card name"`)
	post("/accounts/"+chk+"/cards", url.Values{"name": {"Meal"}}, http.StatusOK, "Meal")
	post("/accounts/"+chk+"/cards", url.Values{"name": {"visa"}}, http.StatusUnprocessableEntity, "already exists")
	cards, _ := ts.l.Cards(ctx, chk)
	meal, visa := cards[0].ID, cards[1].ID

	page = get("/accounts/" + chk)
	if !strings.Contains(page, `id="cards"`) || !strings.Contains(page, notice) || !strings.Contains(page, `name="card_id"`) {
		t.Fatal("cards section with the notice and the card select")
	}
	if !strings.Contains(get("/accounts/"+chk+"/cards/edit"), `name="balance_`+visa+`"`) {
		t.Fatal("balances form")
	}
	balances := url.Values{"balance_" + visa: {"60"}, "balance_" + meal: {"30"}}
	post("/accounts/"+chk+"/cards/balances", balances, http.StatusOK, notice)
	if b, _ := ts.l.Cards(ctx, chk); b[1].Balance != 6000 {
		t.Fatalf("balances not saved: %+v", b)
	}
	balances.Set("balance_"+visa, "abc")
	post("/accounts/"+chk+"/cards/balances", balances, http.StatusUnprocessableEntity, "Visa: ")
	balances.Set("balance_"+visa, "70")
	if body := post("/accounts/"+chk+"/cards/balances", balances, http.StatusOK, `id="cards"`); strings.Contains(body, notice) {
		t.Fatal("notice after the balances match")
	}

	id := ledger.NewID()
	post("/transactions", url.Values{
		"id": {id}, "account_id": {chk}, "date": {"2026-12-06"}, "kind": {"expense"},
		"amount": {"12,50"}, "payee": {"Cafe"}, "card_id": {visa},
	}, http.StatusOK, `id="register"`)
	page = get("/accounts/" + chk)
	row := page[strings.Index(page, `id="tx-`+id):]
	if row = row[:strings.Index(row, "</li>")]; !strings.Contains(row, "Visa") {
		t.Fatalf("row without its card: %s", row)
	}
	if strings.Contains(page, notice) {
		t.Fatal("a card payment put the cards off")
	}
	if !strings.Contains(get("/transactions/"+id+"/edit"), `value="`+visa+`" selected`) {
		t.Fatal("editor selects the transaction's card")
	}

	post("/transactions", url.Values{
		"id": {ledger.NewID()}, "account_id": {chk}, "date": {"2026-12-06"}, "kind": {"expense"}, "amount": {"1"},
	}, http.StatusOK, notice)

	post("/cards/"+visa, url.Values{"name": {"Debit"}}, http.StatusOK, `value="Debit"`)
	post("/cards/"+visa+"/delete", nil, http.StatusUnprocessableEntity, "move the remaining")
	if strings.Contains(get("/transactions/fields?id=x&account_id="+sav), `name="card_id"`) {
		t.Fatal("card select for an account without cards")
	}
}
