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

func TestBudgetsPages(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	id := func(s string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	// get and post send the budget cookie when budget isn't "".
	get := func(path, budget string) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if budget != "" {
			req.AddCookie(&http.Cookie{Name: budgetCookie, Value: budget})
		}
		return ts.do(t, req).Body.String()
	}
	post := func(path, budget string, form url.Values) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if budget != "" {
			req.AddCookie(&http.Cookie{Name: budgetCookie, Value: budget})
		}
		return ts.do(t, req)
	}
	checking := id(ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget}))
	food := id(ts.l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Food", false))
	groceries := id(ts.l.CreateCategory(ctx, food, "Groceries"))

	// One budget: no selector anywhere.
	if b := get("/budget/2026-12", ""); strings.Contains(b, `action="/budgets/current"`) || !strings.Contains(b, "<h3>Default</h3>") {
		t.Fatalf("one budget: %s", b)
	}

	// The admin adds a budget on Settings > Budgets; others get 403.
	if b := get("/budgets", ""); !strings.Contains(b, `value="Default"`) || !strings.Contains(b, `hx-post="/budgets"`) {
		t.Fatalf("budgets page: %s", b)
	}
	rec := post("/budgets", "", url.Values{"name": {"Side"}})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `value="Side"`) {
		t.Fatalf("add: %d %s", rec.Code, rec.Body.String())
	}
	if rec := post("/budgets", "", url.Values{"name": {"side"}}); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "already exists") {
		t.Fatalf("same name: %d", rec.Code)
	}
	pw, _ := ts.a.AddUser(ctx, "her")
	if rec := getAs(ts, loginAs(t, ts, "her", pw), "/budgets"); rec.Code != http.StatusForbidden {
		t.Fatalf("not the admin: %d", rec.Code)
	}
	var side string
	budgets, _ := ts.l.Budgets(ctx)
	for _, b := range budgets {
		if b.Name == "Side" {
			side = b.ID
		}
	}

	// New accounts pick their budget.
	if b := get("/accounts/new", ""); !strings.Contains(b, `<option value="default" selected>Default</option>`) ||
		!strings.Contains(b, `<option value="`+side+`">Side</option>`) || !strings.Contains(b, `<option value="">Off budget</option>`) {
		t.Fatalf("new account form: %s", b)
	}
	if rec := post("/accounts", "", url.Values{"name": {"Side bank"}, "budget": {side}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("create in Side: %d %s", rec.Code, rec.Body.String())
	}
	var sideBank string
	accounts, _ := ts.l.Accounts(ctx)
	for _, a := range accounts {
		if a.Name == "Side bank" {
			sideBank = a.ID
			if a.BudgetID != side {
				t.Fatalf("Side bank's budget: %q", a.BudgetID)
			}
		}
	}
	business := id(ts.l.CreateCategoryGroup(ctx, side, "Business", false))
	id(ts.l.CreateCategory(ctx, business, "Tools"))

	// Two budgets: the selector shows, and picking one is remembered in a cookie.
	b := get("/budget/2026-12", "")
	if !strings.Contains(b, `action="/budgets/current"`) || !strings.Contains(b, `value="default" aria-current="page"`) || !strings.Contains(b, "Groceries") || strings.Contains(b, "Tools") {
		t.Fatalf("Default's month with the selector: %s", b)
	}
	rec = post("/budgets/current", "", url.Values{"budget": {side}, "back": {"/budget/2026-12"}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/budget/2026-12" || !strings.Contains(rec.Header().Get("Set-Cookie"), budgetCookie+"="+side) {
		t.Fatalf("pick: %d %v", rec.Code, rec.Header())
	}
	// Browsers read "\" as "/" and drop tabs and newlines, so each of these is //evil.example.
	for _, back := range []string{"//evil.example", `/\evil.example`, "/\t/evil.example", "/\n/evil.example", "https://evil.example"} {
		if rec := post("/budgets/current", "", url.Values{"budget": {side}, "back": {back}}); rec.Header().Get("Location") != "/budget" {
			t.Errorf("back %q: Location %q", back, rec.Header().Get("Location"))
		}
	}
	b = get("/budget/2026-12", side)
	if !strings.Contains(b, "Tools") || strings.Contains(b, "Groceries") || !strings.Contains(b, `hx-vals:inherited="{&#34;budget&#34;:&#34;`+side+`&#34;}"`) {
		t.Fatalf("Side's month: %s", b)
	}
	// A request names its budget, so an old tab acts on the budget it shows.
	if rec := post("/budget/2026-12/budgeting", side, url.Values{"on": {"0"}, "budget": {ledger.DefaultBudget}}); rec.Code != http.StatusOK {
		t.Fatalf("budgeting: %d", rec.Code)
	}
	if def, _ := ts.l.Budget(ctx, ledger.DefaultBudget); def.Budgeting {
		t.Fatal("the request's budget wasn't the one switched")
	}
	if s, _ := ts.l.Budget(ctx, side); !s.Budgeting {
		t.Fatal("the cookie's budget was switched instead")
	}
	if b := get("/categories", side); !strings.Contains(b, `value="Business"`) || strings.Contains(b, `value="Food"`) {
		t.Fatalf("Side's categories: %s", b)
	}
	if rec := post("/groups", side, url.Values{"name": {"Travel"}}); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `value="Travel"`) {
		t.Fatalf("a group in Side: %d", rec.Code)
	}
	if b := get("/stats/2026-12", side); !strings.Contains(b, `value="`+side+`" aria-current="page"`) {
		t.Fatalf("statistics: %s", b)
	}

	// Opening a budget's Rules list or Combined view picks it for every page; Off
	// budget and a view that names no budget leave the pick as it is.
	picks := func(path string) string {
		t.Helper()
		for _, c := range ts.do(t, httptest.NewRequest(http.MethodGet, path, nil)).Result().Cookies() {
			if c.Name == budgetCookie {
				return c.Value
			}
		}
		return ""
	}
	for path, want := range map[string]string{
		"/rules?list=" + side: side, "/accounts/on-budget?budget=" + side: side,
		"/rules?list=off": "", "/rules": "", "/accounts/on-budget": "",
	} {
		if got := picks(path); got != want {
			t.Errorf("%s picks %q, want %q", path, got, want)
		}
	}
	if b := get("/rules", side); !strings.Contains(b, `href="/rules?list=`+side+`" aria-current="page"`) {
		t.Fatalf("Rules doesn't open on the picked budget: %s", b)
	}

	// The sidebar has a section per budget, each with its combined view.
	b = get("/accounts/on-budget?budget="+side, "")
	for _, want := range []string{"<h3>Default</h3>", "<h3>Side</h3>", `href="/accounts/on-budget?budget=default"`, `href="/accounts/on-budget?budget=` + side + `" class="flex items-center gap-2 rounded-md px-3 py-2 bg-navy-800`} {
		if !strings.Contains(b, want) {
			t.Errorf("sidebar: missing %s", want)
		}
	}
	// Transaction forms list the account's budget's categories.
	if b := get("/transactions/new?account="+sideBank, ""); !strings.Contains(b, "Tools") || strings.Contains(b, "Groceries") {
		t.Fatalf("form for a Side account: %s", b)
	}
	if b := get("/transactions/new?account="+checking, ""); !strings.Contains(b, "Groceries") || strings.Contains(b, "Tools") {
		t.Fatalf("form for a Default account: %s", b)
	}
	if rec := ts.post(t, "/transactions", url.Values{"id": {ledger.NewID()}, "account_id": {sideBank}, "date": {"2026-12-01"}, "kind": {"expense"}, "amount": {"5"}, "category_id": {groceries}}); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "another budget") {
		t.Fatalf("another budget's category from the form: %d", rec.Code)
	}

	// Copy categories: from Default into Side, then back on Settings > Budgets.
	if b := get("/budgets/"+side+"/copy", ""); !strings.Contains(b, `data-check-group="`+food+`"`) || !strings.Contains(b, `name="category" value="`+groceries+`" data-group="`+food+`"`) {
		t.Fatalf("copy page: %s", b)
	}
	if rec := post("/budgets/"+side+"/copy", "", url.Values{"from": {ledger.DefaultBudget}}); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Tick the categories") {
		t.Fatalf("nothing ticked: %d", rec.Code)
	}
	rec = post("/budgets/"+side+"/copy", "", url.Values{"from": {ledger.DefaultBudget}, "category": {groceries}})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Copied 1 group and 1 category.") {
		t.Fatalf("copy: %d %s", rec.Code, rec.Body.String())
	}

	// Closing: refused with open accounts, then done; a closed budget leaves the menus.
	if rec := post("/budgets/"+side+"/close", "", nil); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "open accounts") {
		t.Fatalf("close with an account: %d", rec.Code)
	}
	if err := ts.l.CloseAccount(ctx, sideBank); err != nil {
		t.Fatal(err)
	}
	if rec := post("/budgets/"+side+"/close", "", nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Reopen") {
		t.Fatalf("close: %d", rec.Code)
	}
	if b := get("/budget/2026-12", side); strings.Contains(b, `action="/budgets/current"`) || strings.Contains(b, "<h3>Side</h3>") || !strings.Contains(b, "Groceries") {
		t.Fatalf("after closing, the closed budget's cookie falls back to Default: %s", b)
	}
	if b := get("/accounts/new", ""); strings.Contains(b, ">Side</option>") {
		t.Fatal("a closed budget offered for new accounts")
	}
}
