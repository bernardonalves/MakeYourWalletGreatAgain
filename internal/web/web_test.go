package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"mwga/internal/auth"
	"mwga/internal/budget"
	"mwga/internal/db"
	"mwga/internal/ledger"
)

type testServer struct {
	h      http.Handler
	l      *ledger.Ledger
	cookie *http.Cookie
}

func newTestServer(t *testing.T) testServer {
	t.Helper()
	conn := db.OpenTest(t)
	a := auth.New(conn)
	if err := a.CreateUser(context.Background(), "me", "pw"); err != nil {
		t.Fatal(err)
	}
	ts := testServer{h: New(ledger.New(conn), a, budget.New(conn)).Handler(), l: ledger.New(conn)}

	rec := ts.post(t, "/login", url.Values{"username": {"me"}, "password": {"pw"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("login: %d", rec.Code)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookie {
			ts.cookie = c
		}
	}
	if ts.cookie == nil || !ts.cookie.Secure || !ts.cookie.HttpOnly {
		t.Fatalf("session cookie: %+v", ts.cookie)
	}
	return ts
}

func (ts testServer) do(t *testing.T, req *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	if ts.cookie != nil {
		req.AddCookie(ts.cookie)
	}
	rec := httptest.NewRecorder()
	ts.h.ServeHTTP(rec, req)
	return rec
}

func (ts testServer) post(t *testing.T, path string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return ts.do(t, req)
}

func TestLoginRequired(t *testing.T) {
	ts := newTestServer(t)
	ts.cookie = nil
	rec := ts.do(t, httptest.NewRequest(http.MethodGet, "/accounts", nil))
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
		t.Fatalf("got %d %s", rec.Code, rec.Header().Get("Location"))
	}
}

func TestDoubleSubmitCreatesOneTransaction(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	acct, err := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", OnBudget: true})
	if err != nil {
		t.Fatal(err)
	}
	form := url.Values{
		"id": {ledger.NewID()}, "account_id": {acct}, "date": {"2026-12-06"}, "kind": {"expense"},
		"amount": {"12,50"}, "payee": {"Cafe"}, "cleared": {"1"},
	}
	for range 2 {
		rec := ts.post(t, "/transactions", form)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `id="register"`) {
			t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
		}
		// The fresh form keeps the date and gets a new id.
		if !strings.Contains(rec.Body.String(), `value="2026-12-06"`) || strings.Contains(rec.Body.String(), `name="id" value="`+form.Get("id")) {
			t.Fatal("fresh add form after create")
		}
	}
	a, _ := ts.l.Account(ctx, acct)
	if a.Balance != -1250 {
		t.Fatalf("balance = %d, want -1250", a.Balance)
	}
}

func TestTransferFromForm(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	chk, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", OnBudget: true})
	sav, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Savings", OnBudget: true})
	form := url.Values{
		"id": {ledger.NewID()}, "account_id": {chk}, "date": {"2026-12-06"}, "kind": {"expense"},
		"amount": {"100"}, "payee": {"Transfer: Savings"},
	}
	if rec := ts.post(t, "/transactions", form); rec.Code != http.StatusOK {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	a, _ := ts.l.Account(ctx, sav)
	if a.Balance != 10000 {
		t.Fatalf("savings = %d", a.Balance)
	}
	rec := ts.do(t, httptest.NewRequest(http.MethodGet, "/accounts/"+sav, nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Transfer: Checking") {
		t.Fatalf("savings register: %d", rec.Code)
	}
}

func TestValidationErrorKeepsForm(t *testing.T) {
	ts := newTestServer(t)
	acct, _ := ts.l.CreateAccount(context.Background(), ledger.NewAccount{Name: "Checking", OnBudget: true})
	form := url.Values{"id": {ledger.NewID()}, "account_id": {acct}, "date": {"2026-12-06"}, "amount": {"abc"}, "notes": {"keep me"}}
	rec := ts.post(t, "/transactions", form)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "keep me") {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestCrossSitePostRejected(t *testing.T) {
	ts := newTestServer(t)
	req := httptest.NewRequest(http.MethodPost, "/accounts", strings.NewReader("name=Evil"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	if rec := ts.do(t, req); rec.Code != http.StatusForbidden {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestPagesRender(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	acct, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", OnBudget: true, StartingBalance: 100})
	g, _ := ts.l.CreateCategoryGroup(ctx, "Food", false)
	cat, _ := ts.l.CreateCategory(ctx, g, "Groceries")
	tx, _, _ := ts.l.CreateTransaction(ctx, ledger.TxInput{AccountID: acct, Date: "2026-12-01", Amount: -5, PayeeName: "Shop", CategoryID: cat})
	payees, _ := ts.l.Payees(ctx)
	for _, path := range []string{
		"/accounts", "/accounts/new", "/accounts/" + acct,
		"/transactions/" + tx + "/edit?from=register:" + acct + ":1", "/categories", "/categories/" + cat + "/edit", "/groups/" + g + "/edit",
		"/payees", "/payees/" + payees[0].ID + "/edit", "/sw.js", "/manifest.webmanifest",
	} {
		rec := ts.do(t, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s: %d", path, rec.Code)
		}
	}
	rec := ts.do(t, httptest.NewRequest(http.MethodGet, "/accounts/nope", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("missing account: %d", rec.Code)
	}
}

func TestBudgetPages(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	acct, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", OnBudget: true})
	g, _ := ts.l.CreateCategoryGroup(ctx, "Food", false)
	groc, _ := ts.l.CreateCategory(ctx, g, "Groceries")
	ts.l.CreateTransaction(ctx, ledger.TxInput{AccountID: acct, Date: "2026-03-10", Amount: -4550, PayeeName: "Shop", CategoryID: groc})

	rec := ts.do(t, httptest.NewRequest(http.MethodGet, "/budget", nil))
	if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "/budget/") {
		t.Fatalf("budget home: %d %s", rec.Code, rec.Header().Get("Location"))
	}

	// Save the month's budget from the edit form.
	if rec := ts.post(t, "/budget/2026-03", url.Values{"b_" + groc: {"100,00"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("save: %d %s", rec.Code, rec.Body.String())
	}
	rec = ts.do(t, httptest.NewRequest(http.MethodGet, "/budget/2026-03", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Spent 45.50 of 100.00") || !strings.Contains(rec.Body.String(), "54.50") {
		t.Fatalf("month page: %d", rec.Code)
	}

	// Invalid amount keeps the typed value.
	rec = ts.post(t, "/budget/2026-03", url.Values{"b_" + groc: {"12x"}})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "12x") {
		t.Fatalf("invalid amount: %d", rec.Code)
	}

	// Bulk action, then the edit page shows the copied amount.
	if rec := ts.post(t, "/budget/2026-04/actions/copy-last-month", nil); rec.Code != http.StatusSeeOther {
		t.Fatalf("copy last month: %d", rec.Code)
	}
	rec = ts.do(t, httptest.NewRequest(http.MethodGet, "/budget/2026-04/edit", nil))
	if !strings.Contains(rec.Body.String(), `value="100.00"`) {
		t.Fatal("edit page after copy-last-month")
	}

	// Category page: rollover on from March carries 54.50 into April.
	if rec := ts.post(t, "/budget/2026-03/categories/"+groc, url.Values{"op": {"rollover-on"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("rollover: %d", rec.Code)
	}
	rec = ts.do(t, httptest.NewRequest(http.MethodGet, "/budget/2026-04/categories/"+groc, nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "154.50") || !strings.Contains(rec.Body.String(), "Rollover is <strong>on</strong>") {
		t.Fatalf("category page: %d", rec.Code)
	}
	rec = ts.do(t, httptest.NewRequest(http.MethodGet, "/budget/2026-03/categories/"+groc, nil))
	if !strings.Contains(rec.Body.String(), "Shop") {
		t.Fatal("category page lists the month's transactions")
	}

	// Bad amount on the category page redirects back with an error.
	rec = ts.post(t, "/budget/2026-03/categories/"+groc, url.Values{"op": {"save"}, "amount": {"nope"}})
	if rec.Code != http.StatusSeeOther || !strings.Contains(rec.Header().Get("Location"), "error=") {
		t.Fatalf("bad category amount: %d %s", rec.Code, rec.Header().Get("Location"))
	}

	for _, path := range []string{"/budget/2026-13", "/budget/26-03", "/budget/2026-03/categories/nope"} {
		if rec := ts.do(t, httptest.NewRequest(http.MethodGet, path, nil)); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s: %d", path, rec.Code)
		}
	}
}

func TestInlineTransactionEditing(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	chk, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", OnBudget: true})
	sav, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Savings", OnBudget: true})
	tx, _, _ := ts.l.CreateTransaction(ctx, ledger.TxInput{AccountID: chk, Date: "2026-12-01", Amount: -500, PayeeName: "Cafe"})
	from := "register:" + chk + ":1"

	rec := ts.do(t, httptest.NewRequest(http.MethodGet, "/transactions/"+tx+"/edit?from="+url.QueryEscape(from), nil))
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, `id="tx-`+tx+`"`) || !strings.Contains(body, `value="5.00"`) || !strings.Contains(body, from) {
		t.Fatalf("editor: %d %s", rec.Code, body)
	}

	// A validation error re-renders the editor in place.
	rec = ts.post(t, "/transactions/"+tx, url.Values{"from": {from}, "account_id": {chk}, "date": {"bad"}, "amount": {"5"}})
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "" || !strings.Contains(rec.Body.String(), `id="tx-`+tx+`"`) {
		t.Fatalf("editor error: %d %v", rec.Code, rec.Header())
	}

	// Saving re-renders the whole register, retargeted there.
	rec = ts.post(t, "/transactions/"+tx, url.Values{"from": {from}, "account_id": {chk}, "date": {"2026-12-01"}, "amount": {"7"}, "kind": {"expense"}, "payee": {"Cafe"}})
	if rec.Code != http.StatusOK || rec.Header().Get("HX-Retarget") != "#register" || !strings.Contains(rec.Body.String(), "-7.00") {
		t.Fatalf("save: %d %v", rec.Code, rec.Header())
	}

	// Cancel is a plain refresh of the section.
	rec = ts.do(t, httptest.NewRequest(http.MethodGet, "/refresh?from="+url.QueryEscape(from), nil))
	if rec.Code != http.StatusOK || rec.Header().Get("HX-Retarget") != "#register" {
		t.Fatalf("refresh: %d", rec.Code)
	}

	rec = ts.post(t, "/transactions/"+tx+"/delete?from="+url.QueryEscape(from), nil)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `id="tx-`+tx+`"`) {
		t.Fatalf("delete: %d", rec.Code)
	}

	// Account settings: closing with money fails in place; renaming works.
	ts.l.CreateTransaction(ctx, ledger.TxInput{AccountID: sav, Date: "2026-12-01", Amount: 100})
	rec = ts.post(t, "/accounts/"+sav+"/close", nil)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "before closing") {
		t.Fatalf("close with balance: %d", rec.Code)
	}
	rec = ts.post(t, "/accounts/"+sav, url.Values{"name": {"Rainy day"}})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Rainy day") {
		t.Fatalf("rename: %d", rec.Code)
	}
}
