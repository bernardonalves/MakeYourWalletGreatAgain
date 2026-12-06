package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"mwga/internal/auth"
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
	ts := testServer{h: New(ledger.New(conn), a).Handler(), l: ledger.New(conn)}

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
		if rec := ts.post(t, "/transactions", form); rec.Code != http.StatusSeeOther {
			t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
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
	if rec := ts.post(t, "/transactions", form); rec.Code != http.StatusSeeOther {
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
		"/accounts", "/accounts/new", "/accounts/" + acct, "/accounts/" + acct + "/edit",
		"/transactions/" + tx + "/edit", "/categories", "/categories/" + cat + "/edit", "/groups/" + g + "/edit",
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
