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

func TestMoveMoneyBetweenCards(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	meal, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Meal Card", BudgetID: ledger.DefaultBudget, StartingBalance: 10000})
	mine, _ := ts.l.CreateCard(ctx, meal, "Mine")
	page := "/accounts/" + meal
	get := func(path string) string {
		t.Helper()
		return ts.do(t, httptest.NewRequest(http.MethodGet, path, nil)).Body.String()
	}
	if strings.Contains(get(page), "Move money") {
		t.Fatal("Move money with a single card")
	}
	hers, _ := ts.l.CreateCard(ctx, meal, "Hers")
	ts.l.SetCardBalances(ctx, meal, map[string]int64{mine: 6000, hers: 4000})
	if b := get(page); !strings.Contains(b, `hx-get="`+page+`/cards/move"`) {
		t.Fatalf("no Move money button: %s", b)
	}
	if b := get(page + "/cards/move"); !strings.Contains(b, `name="from"`) || !strings.Contains(b, `name="to"`) || strings.Contains(b, " selected") {
		t.Fatalf("form: %s", b)
	}

	for name, c := range map[string]struct{ from, to, amount, want string }{
		"same card":     {mine, mine, "5", "two different cards"},
		"not an amount": {mine, hers, "x", "not a valid amount"},
		"zero":          {mine, hers, "0", "above zero"},
		"no card":       {"", hers, "5", "two cards of this account"},
	} {
		rec := ts.post(t, page+"/cards/move", url.Values{"from": {c.from}, "to": {c.to}, "amount": {c.amount}})
		if b := rec.Body.String(); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(b, c.want) || !strings.Contains(b, `value="`+c.amount+`"`) || !strings.Contains(b, `value="`+c.to+`" selected`) {
			t.Errorf("%s: %d, want %q and the typed values: %s", name, rec.Code, c.want, b)
		}
	}

	rec := ts.post(t, page+"/cards/move", url.Values{"from": {mine}, "to": {hers}, "amount": {"12,50"}})
	if b := rec.Body.String(); rec.Code != http.StatusOK || !strings.Contains(b, "47.50") || !strings.Contains(b, "52.50") || strings.Contains(b, "The cards add up to") || !strings.Contains(b, "Edit balances") {
		t.Fatalf("moved: %d %s", rec.Code, b)
	}
}
