package web

import (
	"context"
	"database/sql"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"mwga/internal/auth"
	"mwga/internal/budget"
	"mwga/internal/db"
	"mwga/internal/ledger"
	"mwga/internal/stats"
	"mwga/internal/web/views"
)

type testServer struct {
	db     *sql.DB
	h      http.Handler
	l      *ledger.Ledger
	b      *budget.Budget
	a      *auth.Service
	cookie *http.Cookie
}

func newTestServer(t *testing.T) testServer {
	t.Helper()
	conn := db.OpenTest(t)
	a := auth.New(conn)
	if err := a.CreateUser(context.Background(), "me", "correct horse"); err != nil {
		t.Fatal(err)
	}
	srv := New(ledger.New(conn), a, budget.New(conn), stats.New(conn))
	srv.Version = "v9.9.9-test"
	srv.DB = conn
	ts := testServer{db: conn, h: srv.Handler(), l: ledger.New(conn), b: budget.New(conn), a: a}

	rec := ts.post(t, "/login", url.Values{"username": {"me"}, "password": {"correct horse"}})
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
	acct, err := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget})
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
	chk, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget})
	sav, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Savings", BudgetID: ledger.DefaultBudget})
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

func TestPayeePicker(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	chk, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget})
	ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Savings", BudgetID: ledger.DefaultBudget})
	id := ledger.NewID()
	form := url.Values{
		"id": {id}, "account_id": {chk}, "date": {"2026-12-06"}, "kind": {"expense"},
		"amount": {"12"}, "payee": {"Corner Shop"},
	}
	if rec := ts.post(t, "/transactions", form); rec.Code != http.StatusOK {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	for _, path := range []string{"/accounts/" + chk, "/transactions/new?account=" + chk, "/transactions/" + id + "/edit"} {
		body := ts.do(t, httptest.NewRequest(http.MethodGet, path, nil)).Body.String()
		for _, want := range []string{
			`role="combobox" aria-autocomplete="list" aria-expanded="false" aria-controls="payees-`,
			`role="listbox" aria-label="Payees" hidden`,
			`>Transfer to or from</li>`, `data-value="Transfer: Savings" class=`, `>Savings</li>`,
			`>Payees</li>`, `data-value="Corner Shop" class=`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("%s: missing %s", path, want)
			}
		}
		if strings.Contains(body, `data-value="Transfer: Checking"`) || strings.Contains(body, "<datalist") {
			t.Errorf("%s: offers a transfer to its own account, or still has a datalist", path)
		}
	}
}

func TestValidationErrorKeepsForm(t *testing.T) {
	ts := newTestServer(t)
	acct, _ := ts.l.CreateAccount(context.Background(), ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget})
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
	acct, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget, StartingBalance: 100})
	g, _ := ts.l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Food", false)
	cat, _ := ts.l.CreateCategory(ctx, g, "Groceries")
	tx, _, _ := ts.l.CreateTransaction(ctx, ledger.TxInput{AccountID: acct, Date: "2026-12-01", Amount: -5, PayeeName: "Shop", CategoryID: cat})
	for _, path := range []string{
		"/accounts", "/accounts/new", "/accounts/" + acct,
		"/transactions/" + tx + "/edit?from=register:" + acct + ":1", "/categories",
		"/payees", "/sw.js", "/manifest.webmanifest",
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

// TestOfflinePage covers the page the service worker shows when mwga can't be reached:
// styled from the same origin (the CSP blocks inline styles), and Retry reloads the failed address.
func TestOfflinePage(t *testing.T) {
	ts := newTestServer(t)
	body := func(path string, want ...string) string {
		t.Helper()
		rec := ts.do(t, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: %d", path, rec.Code)
		}
		b := rec.Body.String()
		for _, w := range want {
			if !strings.Contains(b, w) {
				t.Errorf("GET %s lacks %s", path, w)
			}
		}
		return rec.Header().Get("Content-Type") + "\n" + b
	}
	if b := body("/static/offline.css", "prefers-color-scheme: dark"); !strings.HasPrefix(b, "text/css") {
		t.Errorf("offline.css content type: %s", strings.SplitN(b, "\n", 2)[0])
	}
	if b := body("/static/offline.html", `href="/static/offline.css"`, `<a href="">Retry</a>`); strings.Contains(b, "<style") {
		t.Error("offline.html still has an inline style, which the CSP blocks")
	}
	body("/sw.js", `"/static/offline.css"`, `"mwga-v2"`)
}

func TestBudgetPages(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	acct, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget})
	g, _ := ts.l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Food", false)
	groc, _ := ts.l.CreateCategory(ctx, g, "Groceries")
	tx, _, _ := ts.l.CreateTransaction(ctx, ledger.TxInput{AccountID: acct, Date: "2026-03-10", Amount: -4550, PayeeName: "Shop", CategoryID: groc})
	cat := "/budget/2026-03/categories/" + groc

	rec := ts.do(t, httptest.NewRequest(http.MethodGet, "/budget", nil))
	if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "/budget/") {
		t.Fatalf("budget home: %d %s", rec.Code, rec.Header().Get("Location"))
	}

	// Typing an amount answers with out-of-band updates only.
	rec = ts.post(t, cat, url.Values{"op": {"save"}, "amount": {"100,00"}})
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, `id="cat-`+groc+`-stats" hx-swap-oob="true"`) ||
		!strings.Contains(body, `id="group-`+g+`-total" hx-swap-oob="true"`) || !strings.Contains(body, `id="budget-summary" hx-swap-oob="true"`) ||
		!strings.Contains(body, "54.50") || strings.Contains(body, `name="amount"`) {
		t.Fatalf("save: %d %s", rec.Code, body)
	}
	rec = ts.post(t, cat, url.Values{"op": {"save"}, "amount": {"12x"}})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `role="alert"`) {
		t.Fatalf("invalid amount: %d", rec.Code)
	}

	rec = ts.do(t, httptest.NewRequest(http.MethodGet, "/budget/2026-03", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `value="100.00"`) || !strings.Contains(rec.Body.String(), `Spent <span class="money">45.50</span>`) {
		t.Fatalf("month page: %d", rec.Code)
	}

	// Bulk action re-renders the month body.
	rec = ts.post(t, "/budget/2026-04/actions/copy-last-month", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `id="budget"`) || !strings.Contains(rec.Body.String(), `value="100.00"`) {
		t.Fatalf("copy last month: %d", rec.Code)
	}

	// Details open in place, with the month's transactions.
	rec = ts.do(t, httptest.NewRequest(http.MethodGet, cat+"?open=true", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Shop") || !strings.Contains(rec.Body.String(), "Rollover is <strong>off</strong>") {
		t.Fatalf("details: %d", rec.Code)
	}

	// Rollover from March carries 54.50 into April; the body keeps the details open.
	rec = ts.post(t, cat, url.Values{"op": {"rollover-on"}})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Rollover is <strong>on</strong>") {
		t.Fatalf("rollover: %d", rec.Code)
	}
	rec = ts.do(t, httptest.NewRequest(http.MethodGet, "/budget/2026-04", nil))
	if !strings.Contains(rec.Body.String(), "154.50") {
		t.Fatal("April balance after rollover")
	}

	// Editing a transaction from the details re-renders the budget.
	from := "budget:2026-03:" + groc
	rec = ts.post(t, "/transactions/"+tx, url.Values{"from": {from}, "account_id": {acct}, "date": {"2026-03-10"}, "amount": {"10"}, "kind": {"expense"}, "category_id": {groc}})
	if rec.Code != http.StatusOK || rec.Header().Get("HX-Retarget") != "#budget" || !strings.Contains(rec.Body.String(), `Spent <span class="money">10.00</span>`) {
		t.Fatalf("edit from budget: %d %v", rec.Code, rec.Header())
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
	chk, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget})
	sav, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Savings", BudgetID: ledger.DefaultBudget})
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

func TestCategoriesAndPayeesInline(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	acct, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget})
	g, _ := ts.l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Food", false)
	groc, _ := ts.l.CreateCategory(ctx, g, "Groceries")
	ts.l.CreateCategory(ctx, g, "Restaurants")
	ts.l.CreateTransaction(ctx, ledger.TxInput{AccountID: acct, Date: "2026-12-01", Amount: -1, PayeeName: "Amazon", CategoryID: groc})
	ts.l.CreateTransaction(ctx, ledger.TxInput{AccountID: acct, Date: "2026-12-01", Amount: -1, PayeeName: "AMZN"})

	rec := ts.post(t, "/categories/"+groc, url.Values{"name": {"Food shopping"}, "group_id": {g}})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `id="categories"`) || !strings.Contains(rec.Body.String(), "Food shopping") {
		t.Fatalf("rename category: %d", rec.Code)
	}
	rec = ts.post(t, "/categories/"+groc, url.Values{"name": {"restaurants"}, "group_id": {g}})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "already exists") {
		t.Fatalf("duplicate name: %d", rec.Code)
	}
	rec = ts.post(t, "/categories/"+groc, url.Values{"name": {"Food shopping"}, "group_id": {g}, "hidden": {"1"}})
	if c, _ := ts.l.Category(ctx, groc); rec.Code != http.StatusOK || !c.Hidden {
		t.Fatalf("hide: %d %+v", rec.Code, c)
	}
	rec = ts.post(t, "/categories/"+groc, url.Values{"name": {"Food shopping"}, "group_id": {g}, "hidden": {"1"}, "savings": {"1"}})
	if c, _ := ts.l.Category(ctx, groc); rec.Code != http.StatusOK || !c.Savings || !strings.Contains(rec.Body.String(), "Hidden, savings") {
		t.Fatalf("savings: %d %+v", rec.Code, c)
	}
	// Income categories have no Savings box.
	income, _ := ts.l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Income", true)
	ts.l.CreateCategory(ctx, income, "Salary")
	if body := getAs(ts, ts.cookie, "/categories").Body.String(); strings.Count(body, `name="savings"`) != 2 {
		t.Fatalf("savings boxes: %d, want one per expense category", strings.Count(body, `name="savings"`))
	}
	rec = ts.post(t, "/categories/"+groc+"/delete", nil)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "hide it instead") {
		t.Fatalf("delete used category: %d", rec.Code)
	}
	if rec := ts.post(t, "/groups/"+g+"/move", url.Values{"dir": {"up"}}); rec.Code != http.StatusOK {
		t.Fatalf("move group: %d", rec.Code)
	}

	var amazon, amzn string
	payees, _ := ts.l.Payees(ctx)
	for _, p := range payees {
		switch p.Name {
		case "Amazon":
			amazon = p.ID
		case "AMZN":
			amzn = p.ID
		}
	}
	// Every "Merge into" field is a picker over one shared list of the payees.
	body := ts.do(t, httptest.NewRequest(http.MethodGet, "/payees", nil)).Body.String()
	if strings.Count(body, `role="listbox"`) != 1 || strings.Count(body, `aria-controls="merge-targets" data-exclude=`) != 2 ||
		!strings.Contains(body, `data-exclude="AMZN"`) || !strings.Contains(body, `<li role="option" data-value="Amazon" class=`) || strings.Contains(body, "<datalist") {
		t.Fatalf("merge pickers: %s", body)
	}
	rec = ts.post(t, "/payees/"+amzn+"/merge", url.Values{"target": {"nobody"}})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "no payee named") {
		t.Fatalf("merge into unknown: %d", rec.Code)
	}
	rec = ts.post(t, "/payees/"+amzn+"/merge", url.Values{"target": {"amazon"}})
	if p, _ := ts.l.Payee(ctx, amazon); rec.Code != http.StatusOK || p.TransactionCount != 2 {
		t.Fatalf("merge: %d %+v", rec.Code, p)
	}
	rec = ts.post(t, "/payees/"+amazon, url.Values{"name": {"Amazon EU"}})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Amazon EU") {
		t.Fatalf("rename payee: %d", rec.Code)
	}

	// htmx requests that fail get a banner, not a whole page.
	req := httptest.NewRequest(http.MethodGet, "/transactions/nope/edit", nil)
	req.Header.Set("HX-Request", "true")
	rec = ts.do(t, req)
	if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "<html") {
		t.Fatalf("htmx 404: %d %s", rec.Code, rec.Body.String())
	}
}

func TestSidebar(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	chk, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget, StartingBalance: 12345})
	old, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Old card", BudgetID: ledger.DefaultBudget})
	ts.l.CloseAccount(ctx, old)
	ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Brokerage", StartingBalance: 99900})

	rec := ts.do(t, httptest.NewRequest(http.MethodGet, "/budget/2026-01", nil))
	body := rec.Body.String()
	if !strings.Contains(body, `id="sidebar-accounts"`) || !strings.Contains(body, "Checking") || !strings.Contains(body, "123.45") ||
		strings.Contains(body, "Old card") || !strings.Contains(body, ">me<") || !strings.Contains(body, `action="/logout"`) {
		t.Fatalf("sidebar on full page: %s", body)
	}
	on, off := strings.Index(body, "<h3>Default</h3>"), strings.Index(body, "<h3>Off budget</h3>")
	if on < 0 || off < on || strings.Index(body, "Checking") > off || strings.Index(body, "Brokerage") < off || !strings.Contains(body, "999.00") {
		t.Fatal("sidebar groups: Checking under the Default budget, Brokerage under Off budget")
	}

	// Adding a transaction sends the account balances out of band.
	form := url.Values{"id": {ledger.NewID()}, "account_id": {chk}, "date": {"2026-12-06"}, "kind": {"expense"}, "amount": {"0.45"}}
	rec = ts.post(t, "/transactions", form)
	if !strings.Contains(rec.Body.String(), `id="sidebar-accounts" hx-swap-oob="true"`) || !strings.Contains(rec.Body.String(), "123.00") {
		t.Fatalf("sidebar update: %s", rec.Body.String())
	}

	// htmx fragments don't render the layout.
	req := httptest.NewRequest(http.MethodGet, "/budget/2026-01/categories/x?open=true", nil)
	req.Header.Set("HX-Request", "true")
	if rec := ts.do(t, req); strings.Contains(rec.Body.String(), "<aside") {
		t.Fatal("fragment rendered the sidebar")
	}
}

func TestLoginPageBranding(t *testing.T) {
	ts := newTestServer(t)
	ts.cookie = nil
	rec := ts.do(t, httptest.NewRequest(http.MethodGet, "/login", nil))
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "/static/logo.png?v=") || !strings.Contains(body, "Make ur Wallet Great Again") || !strings.Contains(body, "<blockquote") {
		t.Fatalf("login page: %d %s", rec.Code, body)
	}
}

func TestPreferences(t *testing.T) {
	ts := newTestServer(t)
	rec := ts.post(t, "/preferences", url.Values{"theme": {"dark"}, "privacy": {"1"}})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("save: %d", rec.Code)
	}
	req := httptest.NewRequest(http.MethodGet, "/accounts", nil)
	for _, c := range rec.Result().Cookies() {
		if !c.HttpOnly || c.MaxAge <= 0 {
			t.Fatalf("cookie %+v", c)
		}
		req.AddCookie(c)
	}
	body := ts.do(t, req).Body.String()
	if !strings.Contains(body, `<html lang="en" class="dark privacy">`) || !strings.Contains(body, `data-toggle="theme"`) || !strings.Contains(body, `data-toggle="privacy"`) {
		t.Fatalf("page with preferences: %s", body[:min(len(body), 300)])
	}

	// Unknown values are ignored; no cookies means follow the system.
	rec = ts.post(t, "/preferences", url.Values{"theme": {"purple"}})
	if len(rec.Result().Cookies()) != 0 {
		t.Fatal("stored an unknown theme")
	}
	body = ts.do(t, httptest.NewRequest(http.MethodGet, "/accounts", nil)).Body.String()
	if !strings.Contains(body, `<html lang="en" class="">`) {
		t.Fatal("default html class")
	}
}

func TestOffBudgetFormHasNoCategory(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	on, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget})
	off, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Brokerage"})
	g, _ := ts.l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Food", false)
	cat, _ := ts.l.CreateCategory(ctx, g, "Groceries")

	if body := ts.do(t, httptest.NewRequest(http.MethodGet, "/accounts/"+on, nil)).Body.String(); !strings.Contains(body, `name="category_id"`) {
		t.Error("on-budget add form lacks the category field")
	}
	body := ts.do(t, httptest.NewRequest(http.MethodGet, "/accounts/"+off, nil)).Body.String()
	if strings.Contains(body, `name="category_id"`) || !strings.Contains(body, "don't use categories") {
		t.Error("off-budget add form offers a category")
	}

	// A category sent anyway (stale form, API) is dropped, never stored.
	form := url.Values{"id": {ledger.NewID()}, "account_id": {off}, "date": {"2026-12-06"}, "kind": {"income"}, "amount": {"5"}, "category_id": {cat}}
	if rec := ts.post(t, "/transactions", form); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `name="category_id"`) {
		t.Fatalf("create: %d", rec.Code)
	}
	tx, _ := ts.l.Transaction(ctx, form.Get("id"))
	if tx.CategoryID != "" {
		t.Fatalf("stored category %q on an off-budget transaction", tx.CategoryID)
	}

	// The inline editor of an off-budget transaction has no category either.
	rec := ts.do(t, httptest.NewRequest(http.MethodGet, "/transactions/"+tx.ID+"/edit?from="+url.QueryEscape("register:"+off+":1"), nil))
	if strings.Contains(rec.Body.String(), `name="category_id"`) {
		t.Error("off-budget editor offers a category")
	}
}

func TestOffBudgetRows(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	off, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Brokerage"})
	chk, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget})
	noted, _, _ := ts.l.CreateTransaction(ctx, ledger.TxInput{AccountID: off, Date: "2026-03-01", Amount: 100, Notes: "dividend", PayeeName: "Broker"})
	bare, _, _ := ts.l.CreateTransaction(ctx, ledger.TxInput{AccountID: off, Date: "2026-03-02", Amount: 200})
	ts.l.CreateTransaction(ctx, ledger.TxInput{AccountID: chk, Date: "2026-03-03", Amount: -300, TransferAccountID: off})

	body := ts.do(t, httptest.NewRequest(http.MethodGet, "/accounts/"+off, nil)).Body.String()
	if strings.Contains(body, "Uncategorized") {
		t.Error("off-budget rows say Uncategorized")
	}
	row := func(id string) string {
		i := strings.Index(body, `id="tx-`+id+`"`)
		return body[i : i+strings.Index(body[i:], "</li>")]
	}
	if r := row(noted); !strings.Contains(r, `<p class="truncate">dividend</p>`) || !strings.Contains(r, "2026-03-01 - Broker") {
		t.Errorf("row with notes: %s", r)
	}
	if r := row(bare); !strings.Contains(r, `<p class="truncate">2026-03-02</p>`) || strings.Contains(r, "text-sm text-navy-500") {
		t.Errorf("row without notes: %s", r)
	}
	if !strings.Contains(body, "Transfer: Checking") {
		t.Error("transfer row")
	}
	// On-budget rows still lead with the category.
	if !strings.Contains(ts.do(t, httptest.NewRequest(http.MethodGet, "/accounts/"+chk, nil)).Body.String(), "Transfer: Brokerage") {
		t.Error("on-budget transfer row")
	}
}

func TestMobileNavSettingsAndAdd(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	off, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Brokerage"})
	chk, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget})
	g, _ := ts.l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Food", false)
	ts.l.CreateCategory(ctx, g, "Groceries")

	body := ts.do(t, httptest.NewRequest(http.MethodGet, "/settings", nil)).Body.String()
	for _, want := range []string{`href="/accounts"`, `href="/budget"`, `href="/transactions/new"`, `href="/" aria-current="page"`, `href="/stats"`,
		`href="/categories"`, `href="/payees"`, `data-toggle="theme"`, `data-toggle="privacy"`, ">me<", `action="/logout"`} {
		if !strings.Contains(body, want) {
			t.Errorf("settings page lacks %s", want)
		}
	}

	// The Add tab defaults to the first on-budget account.
	body = ts.do(t, httptest.NewRequest(http.MethodGet, "/transactions/new", nil)).Body.String()
	if !strings.Contains(body, `<option value="`+chk+`" selected>`) || !strings.Contains(body, `name="category_id"`) {
		t.Fatalf("add page: %s", body)
	}

	// Switching to the off-budget account re-renders the fields without a category, keeping the amount.
	q := url.Values{"id": {"x"}, "account_id": {off}, "amount": {"12.34"}, "kind": {"income"}, "date": {"2026-12-06"}}
	body = ts.do(t, httptest.NewRequest(http.MethodGet, "/transactions/fields?"+q.Encode(), nil)).Body.String()
	if strings.Contains(body, `name="category_id"`) || !strings.Contains(body, `value="12.34"`) || !strings.Contains(body, `id="fields-x"`) {
		t.Fatalf("fields refresh: %s", body)
	}

	form := url.Values{"id": {ledger.NewID()}, "account_id": {off}, "date": {"2026-12-06"}, "kind": {"income"}, "amount": {"12.34"}}
	for i, want := range []string{"Added ", "Already added "} {
		rec := ts.post(t, "/transactions/new", form)
		if b := rec.Body.String(); rec.Code != http.StatusOK || !strings.Contains(b, want+`<span class="money">12.34</span> to Brokerage`) ||
			!strings.Contains(b, `<option value="`+off+`" selected>`) || (i == 0) == strings.Contains(b, "Already") {
			t.Fatalf("add %d: %d %s", i, rec.Code, b)
		}
	}
	if a, _ := ts.l.Account(ctx, off); a.Balance != 1234 {
		t.Fatalf("balance %d after a double submit", a.Balance)
	}
	rec := ts.post(t, "/transactions/new", url.Values{"id": {ledger.NewID()}, "account_id": {chk}, "date": {"2026-12-06"}, "amount": {"x"}})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "not a valid amount") {
		t.Fatalf("add error: %d", rec.Code)
	}
}

// TestAddPageFillsFromTheURL covers the Android app's payment prompts, which open the Add
// page with the payment in the query.
func TestAddPageFillsFromTheURL(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	chk, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget})
	page := func(q url.Values) string {
		t.Helper()
		rec := ts.do(t, httptest.NewRequest(http.MethodGet, "/transactions/new?"+q.Encode(), nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("add page: %d", rec.Code)
		}
		return rec.Body.String()
	}
	id := ledger.NewID()
	body := page(url.Values{"id": {"{" + strings.ToUpper(id) + "}"}, "amount": {"34.62"}, "payee": {" TRADER JOE S "},
		"date": {"2026-12-20"}, "cleared": {"0"}})
	for _, want := range []string{`name="id" value="` + id + `"`, `name="amount" value="34.62"`, `name="payee" value="TRADER JOE S"`,
		`name="date" type="date" value="2026-12-20"`, `<option value="` + chk + `" selected>`} {
		if !strings.Contains(body, want) {
			t.Errorf("filled add page lacks %s", want)
		}
	}
	if strings.Contains(body, `name="cleared" value="1" checked`) {
		t.Error("cleared=0 left Cleared ticked")
	}

	// Values that don't fit fall back to the defaults.
	body = page(url.Values{"id": {"x"}, "date": {"20/12/2026"}, "cleared": {"1"}})
	if strings.Contains(body, `name="id" value="x"`) || !strings.Contains(body, `name="date" type="date" value="`+ts.l.Today()+`"`) ||
		!strings.Contains(body, `name="cleared" value="1" checked`) || !strings.Contains(body, `name="amount" value=""`) {
		t.Fatalf("defaults: %s", body)
	}

	// An id saved before answers with what was saved under it, and adds nothing.
	first := url.Values{"id": {id}, "account_id": {chk}, "date": {"2026-12-20"}, "kind": {"expense"}, "amount": {"34.62"}, "payee": {"TRADER JOE S"}}
	if rec := ts.post(t, "/transactions/new", first); !strings.Contains(rec.Body.String(), `Added <span class="money">-34.62</span> to Checking`) {
		t.Fatalf("first save: %d %s", rec.Code, rec.Body.String())
	}
	other, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Savings", BudgetID: ledger.DefaultBudget})
	again := url.Values{"id": {id}, "account_id": {other}, "date": {"2026-12-20"}, "kind": {"expense"}, "amount": {"1"}}
	rec := ts.post(t, "/transactions/new", again)
	if b := rec.Body.String(); rec.Code != http.StatusOK || !strings.Contains(b, `Already added <span class="money">-34.62</span> to Checking; nothing changed.`) ||
		strings.Contains(b, `name="id" value="`+id+`"`) {
		t.Fatalf("second save: %d %s", rec.Code, b)
	}
	for acc, want := range map[string]int64{chk: -3462, other: 0} {
		if a, _ := ts.l.Account(ctx, acc); a.Balance != want {
			t.Errorf("%s balance %d, want %d", a.Name, a.Balance, want)
		}
	}
}

func TestHomePage(t *testing.T) {
	ts := newTestServer(t)
	rec := ts.do(t, httptest.NewRequest(http.MethodGet, "/", nil))
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, `alt="mwga logo"`) || !strings.Contains(body, `<a href="/settings" class=`) {
		t.Fatalf("home (logo and the phone's Settings button): %d %s", rec.Code, body)
	}
	shown := 0
	for _, line := range views.Taglines() {
		if strings.Contains(body, html.EscapeString(line)) {
			shown++
		}
	}
	if shown != 1 {
		t.Fatalf("home shows %d taglines, want 1", shown)
	}

	// Home is the first sidebar item and the middle of the five phone tabs.
	nav := body[strings.Index(body, `<nav class="space-y-1`):]
	if !strings.HasPrefix(nav[strings.Index(nav, "<a "):], `<a href="/" class=`) {
		t.Fatal("Home is not the first sidebar item")
	}
	tabs := body[strings.Index(body, "grid-cols-5"):]
	var hrefs []string
	for _, part := range strings.Split(tabs, `<a href="`)[1:6] {
		hrefs = append(hrefs, part[:strings.Index(part, `"`)])
	}
	if strings.Join(hrefs, " ") != "/accounts /budget / /transactions/new /stats" || !strings.Contains(tabs, `href="/" aria-current="page"`) {
		t.Fatalf("phone tabs: %v", hrefs)
	}
}

func TestRegisterTableOnDesktop(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	chk, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget})
	inv, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Brokerage"})
	g, _ := ts.l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Food", false)
	cat, _ := ts.l.CreateCategory(ctx, g, "Groceries")
	visa, _ := ts.l.CreateCard(ctx, chk, "Visa")
	ts.l.CreateTransaction(ctx, ledger.TxInput{AccountID: chk, Date: "2026-12-09", Amount: -1250, PayeeName: "Market", CategoryID: cat, CardID: visa, Notes: "weekly shop"})
	ts.l.CreateTransaction(ctx, ledger.TxInput{AccountID: inv, Date: "2026-12-09", Amount: 500, Notes: "dividend"})

	body := ts.do(t, httptest.NewRequest(http.MethodGet, "/accounts/"+chk, nil)).Body.String()
	header := body[strings.Index(body, "<span>Date</span>"):]
	header = header[:strings.Index(header, "</li>")]
	if !strings.Contains(header, "<span>Payee</span>") || !strings.Contains(header, "<span>Category</span>") || !strings.Contains(header, "<span>Notes</span>") || !strings.Contains(header, "Amount") {
		t.Fatalf("on-budget header: %s", header)
	}
	cells := body[strings.Index(body, `tabular-nums">2026-12-09</span>`):]
	cells = cells[:strings.Index(cells, "</li>")]
	for _, want := range []string{">Market<", ">Visa<", ">Groceries<", `title="weekly shop"`, "-12.50"} {
		if !strings.Contains(cells, want) {
			t.Errorf("row cells lack %s: %s", want, cells)
		}
	}

	body = ts.do(t, httptest.NewRequest(http.MethodGet, "/accounts/"+inv, nil)).Body.String()
	if strings.Contains(body, "<span>Category</span>") || !strings.Contains(body, `title="dividend"`) {
		t.Fatal("off-budget table has a Category column or lacks the notes")
	}
}

func TestAccountToolbar(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	chk, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget, StartingBalance: 1000})
	empty, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Savings", BudgetID: ledger.DefaultBudget})
	get := func(path string, cookies ...*http.Cookie) string {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		for _, c := range cookies {
			req.AddCookie(c)
		}
		return ts.do(t, req).Body.String()
	}

	body := get("/accounts/" + chk)
	for _, want := range []string{`data-show="add-row"`, `data-toggle="cards"`, `data-dialog="account-settings"`, `id="add-row" hidden`, `<dialog id="account-settings" aria-labelledby`, "No cards yet"} {
		if !strings.Contains(body, want) {
			t.Errorf("account page lacks %s", want)
		}
	}
	if strings.Index(body, `id="add-row"`) > strings.Index(body, `id="tx-`) {
		t.Error("the add row is not above the transactions")
	}
	if strings.Contains(body, `class="cards-open`) || strings.Contains(body, " cards-open\"") {
		t.Error("cards panel open without the preference")
	}
	if !strings.Contains(get("/accounts/"+empty), `<li id="add-row" class=`) {
		t.Error("add row hidden on an account without transactions")
	}

	// After adding, the row stays open for the next transaction.
	rec := ts.post(t, "/transactions", url.Values{"id": {ledger.NewID()}, "account_id": {chk}, "date": {"2026-12-09"}, "kind": {"expense"}, "amount": {"1"}})
	if !strings.Contains(rec.Body.String(), `<li id="add-row" class=`) {
		t.Error("add row closed after adding")
	}

	// The Cards toggle is a preference, rendered as a class on <html>.
	rec = ts.post(t, "/preferences", url.Values{"cards": {"1"}})
	var cards *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == cardsCookie {
			cards = c
		}
	}
	if cards == nil || cards.Value != "1" || !strings.Contains(get("/accounts/"+chk, cards), "cards-open") {
		t.Fatal("cards preference not stored or not rendered")
	}

	// A mismatch puts a dot on the Cards button.
	visa, _ := ts.l.CreateCard(ctx, chk, "Visa")
	ts.l.SetCardBalances(ctx, chk, map[string]int64{visa: 1})
	if !strings.Contains(get("/accounts/"+chk), `title="The cards don't add up`) {
		t.Error("no dot on the Cards button when the cards don't add up")
	}

	// A settings error comes back with the modal set to open itself.
	rec = ts.post(t, "/accounts/"+chk, url.Values{"name": {"Savings"}})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `<dialog id="account-settings" data-open`) || !strings.Contains(rec.Body.String(), "already exists") {
		t.Fatalf("settings error: %d", rec.Code)
	}
}

func TestClearedCheck(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	chk, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget})
	id, _, _ := ts.l.CreateTransaction(ctx, ledger.TxInput{AccountID: chk, Date: "2026-12-09", Amount: -1250, PayeeName: "Market", Cleared: true})
	from := "register:" + chk + ":1"

	body := ts.do(t, httptest.NewRequest(http.MethodGet, "/accounts/"+chk, nil)).Body.String()
	if !strings.Contains(body, `hx-post="/transactions/`+id+`/cleared?from=`) || !strings.Contains(body, `aria-pressed="true"`) || !strings.Contains(body, `Cleared <span id="cleared-balance" class="money">-12.50</span>`) {
		t.Fatalf("cleared check or total missing: %s", body)
	}

	for _, c := range []struct{ value, pressed, total string }{{"0", "false", "0.00"}, {"1", "true", "-12.50"}} {
		rec := ts.post(t, "/transactions/"+id+"/cleared?from="+url.QueryEscape(from), url.Values{"cleared": {c.value}})
		got := rec.Body.String()
		if rec.Code != http.StatusOK || !strings.HasPrefix(got, `<li id="tx-`+id+`"`) || !strings.Contains(got, `aria-pressed="`+c.pressed+`"`) ||
			!strings.Contains(got, `<span id="cleared-balance" hx-swap-oob="true" class="money">`+c.total+`</span>`) {
			t.Fatalf("cleared=%s: %d %s", c.value, rec.Code, got)
		}
	}
	if rec := ts.post(t, "/transactions/nope/cleared", url.Values{"cleared": {"1"}}); rec.Code != http.StatusNotFound {
		t.Fatalf("missing transaction: %d", rec.Code)
	}
}

func TestBudgetingSwitch(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	b := ts.b
	chk, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget})
	g, _ := ts.l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Food", false)
	cat, _ := ts.l.CreateCategory(ctx, g, "Groceries")
	ts.l.CreateTransaction(ctx, ledger.TxInput{AccountID: chk, Date: "2026-01-10", Amount: -1250, PayeeName: "Market", CategoryID: cat})
	if err := b.SetBudgets(ctx, ledger.DefaultBudget, "2026-01", map[string]int64{cat: 10000}); err != nil {
		t.Fatal(err)
	}
	get := func(path string) string {
		t.Helper()
		rec := ts.do(t, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: %d", path, rec.Code)
		}
		return rec.Body.String()
	}

	body := get("/budget/2026-01")
	if !strings.Contains(body, `name="amount" value="100.00"`) || !strings.Contains(body, "Projected savings") || !strings.Contains(body, `name="on" value="1" checked`) {
		t.Fatal("budgeting view")
	}

	rec := ts.post(t, "/budget/2026-01/budgeting", url.Values{})
	body = rec.Body.String()
	row := body[strings.Index(body, `id="cat-`+cat+`"`):]
	if rec.Code != http.StatusOK || strings.Contains(body, `name="amount"`) || strings.Contains(body, "Projected savings") ||
		strings.Contains(body, "copy-last-month") || !strings.Contains(row[:strings.Index(row, "</li>")], `<span class="money">12.50</span>`) ||
		!strings.Contains(body, `<details class="mb-4" open>`) || strings.Contains(body, `value="1" checked`) {
		t.Fatalf("spending view: %d %s", rec.Code, body)
	}
	if body := get("/budget/2026-01"); strings.Contains(body, `name="amount"`) {
		t.Fatal("the setting wasn't kept")
	}
	if body := get("/budget/2026-01/categories/" + cat + "?open=true"); strings.Contains(body, "Rollover is") || !strings.Contains(body, "Market") {
		t.Fatal("spending view details: budget tools shown or transactions missing")
	}

	ts.post(t, "/budget/2026-01/budgeting", url.Values{"on": {"1"}})
	if body := get("/budget/2026-01"); !strings.Contains(body, `name="amount" value="100.00"`) {
		t.Fatal("budget amount not back after turning budgeting on")
	}
}

func TestVersionUnderProfile(t *testing.T) {
	ts := newTestServer(t)
	// The sidebar on every page, and the profile card on the phone's Settings page.
	body := ts.do(t, httptest.NewRequest(http.MethodGet, "/settings", nil)).Body.String()
	if n := strings.Count(body, ">mwga v9.9.9-test</p>"); n != 2 {
		t.Fatalf("version shown %d times on Settings, want 2", n)
	}
	if !strings.Contains(ts.do(t, httptest.NewRequest(http.MethodGet, "/budget/2026-12", nil)).Body.String(), ">mwga v9.9.9-test</p>") {
		t.Fatal("no version in the sidebar")
	}
}
