package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mwga/internal/auth"
	"mwga/internal/db"
	"mwga/internal/ledger"
)

type apiTest struct {
	h     http.Handler
	l     *ledger.Ledger
	a     *auth.Service
	user  auth.User
	token string
	acct  string
}

func setup(t *testing.T) apiTest {
	t.Helper()
	ctx := context.Background()
	conn := db.OpenTest(t)
	x := apiTest{l: ledger.New(conn), a: auth.New(conn)}
	x.h = New(x.l, x.a).Handler()
	if err := x.a.CreateUser(ctx, "me", "correct horse"); err != nil {
		t.Fatal(err)
	}
	var err error
	if x.user, err = x.a.UserByName(ctx, "me"); err != nil {
		t.Fatal(err)
	}
	if x.token, err = x.a.CreateAPIToken(ctx, x.user.ID, "test"); err != nil {
		t.Fatal(err)
	}
	if x.acct, err = x.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget}); err != nil {
		t.Fatal(err)
	}
	return x
}

func (x apiTest) call(t *testing.T, method, path, body, token string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	x.h.ServeHTTP(rec, req)
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestAuth(t *testing.T) {
	x := setup(t)
	if code, _ := x.call(t, "GET", "/accounts", "", ""); code != http.StatusUnauthorized {
		t.Fatalf("no token: %d", code)
	}
	if code, _ := x.call(t, "GET", "/accounts", "", "mwga_wrong"); code != http.StatusUnauthorized {
		t.Fatalf("bad token: %d", code)
	}
	// A browser session cookie alone must not work.
	req := httptest.NewRequest("GET", "/accounts", nil)
	req.AddCookie(&http.Cookie{Name: "__Host-mwga_session", Value: "anything"})
	rec := httptest.NewRecorder()
	x.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("cookie only: %d", rec.Code)
	}

	x.a.RevokeAPIToken(context.Background(), x.user.ID, "test")
	if code, _ := x.call(t, "GET", "/accounts", "", x.token); code != http.StatusUnauthorized {
		t.Fatalf("revoked token: %d", code)
	}
}

func TestCreateTransaction(t *testing.T) {
	x := setup(t)
	id := ledger.NewID()
	body := `{"id":"` + id + `","account":"checking","amount":-12.500000000000002,"payee":"Coffee Shop","notes":" latte "}`
	code, out := x.call(t, "POST", "/transactions", body, x.token)
	if code != http.StatusCreated {
		t.Fatalf("create: %d %v", code, out)
	}
	if out["account"] != "Checking" || out["amount"] != -12.5 || out["payee"] != "Coffee Shop" || out["notes"] != "latte" || out["cleared"] != true {
		t.Fatalf("response: %v", out)
	}

	code, _ = x.call(t, "POST", "/transactions", body, x.token)
	if code != http.StatusOK {
		t.Fatalf("retry: %d", code)
	}
	a, _ := x.l.Account(context.Background(), x.acct)
	if a.Balance != -1250 {
		t.Fatalf("balance = %d", a.Balance)
	}
	if tx, err := x.l.Transaction(context.Background(), id); err != nil || tx.CreatedByName != "me" || tx.ForUserID != x.user.ID {
		t.Fatalf("added by %q for user %d, want the token's owner for both: %v", tx.CreatedByName, tx.ForUserID, err)
	}

	code, out = x.call(t, "POST", "/transactions", `{"account":"Checking","amount":"1.234,56","date":"2026-11-30"}`, x.token)
	if code != http.StatusCreated || out["amount"] != 1234.56 || out["date"] != "2026-11-30" {
		t.Fatalf("string amount: %d %v", code, out)
	}
}

func TestCreateTransactionErrors(t *testing.T) {
	x := setup(t)
	ctx := context.Background()
	g1, _ := x.l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Food", false)
	g2, _ := x.l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Kids", false)
	x.l.CreateCategory(ctx, g1, "Snacks")
	x.l.CreateCategory(ctx, g2, "Snacks")

	cases := []struct {
		body  string
		code  int
		field string
	}{
		{`{"account":"Nope","amount":1}`, 422, "account"},
		{`{"account":"Checking"}`, 422, "amount"},
		{`{"account":"Checking","amount":1,"category":"snacks"}`, 422, "category"},
		{`{"account":"Checking","amount":1,"category":"Missing"}`, 422, "category"},
		{`{"account":"Checking","amount":1,"date":"06/12/2026"}`, 422, "date"},
		{`{"account":"Checking","amount":1,"id":"not-a-uuid"}`, 422, "id"},
		{`{"account":"Checking","ammount":1}`, 400, ""}, //nolint:misspell // a deliberately unknown field
		{`{`, 400, ""},
	}
	for _, c := range cases {
		code, out := x.call(t, "POST", "/transactions", c.body, x.token)
		field, _ := out["field"].(string)
		if code != c.code || field != c.field {
			t.Errorf("%s: got %d %v", c.body, code, out)
		}
	}
}

func TestLists(t *testing.T) {
	x := setup(t)
	req := httptest.NewRequest("GET", "/accounts", nil)
	req.Header.Set("Authorization", "Bearer "+x.token)
	rec := httptest.NewRecorder()
	x.h.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"name":"Checking"`) || !strings.Contains(rec.Body.String(), `"balance":0.00`) {
		t.Fatalf("accounts: %d %s", rec.Code, rec.Body.String())
	}
	for _, path := range []string{"/categories", "/payees"} {
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("Authorization", "Bearer "+x.token)
		rec := httptest.NewRecorder()
		x.h.ServeHTTP(rec, req)
		if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != "[]" {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
	}
}

func TestVisibleCategories(t *testing.T) {
	x := setup(t)
	ctx := context.Background()
	food, _ := x.l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Food", false)
	x.l.CreateCategory(ctx, food, "Groceries")
	old, _ := x.l.CreateCategory(ctx, food, "Old")
	x.l.UpdateCategory(ctx, old, "Old", food, true, false)
	gone, _ := x.l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Gone", false)
	x.l.CreateCategory(ctx, gone, "Misc")
	x.l.UpdateCategoryGroup(ctx, gone, "Gone", true)

	names := func(path string) []string {
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("Authorization", "Bearer "+x.token)
		rec := httptest.NewRecorder()
		x.h.ServeHTTP(rec, req)
		var out []struct{ Name string }
		json.Unmarshal(rec.Body.Bytes(), &out)
		var n []string
		for _, c := range out {
			n = append(n, c.Name)
		}
		return n
	}
	if got := names("/categories"); len(got) != 3 {
		t.Fatalf("all categories: %v", got)
	}
	if got := names("/categories?visible=true"); len(got) != 1 || got[0] != "Groceries" {
		t.Fatalf("visible categories: %v", got)
	}
}

// Categories come from the account's budget; without one, from the Default budget,
// which is what Shortcuts from before budgets ask for. Transactions look the
// category up in their account's budget.
func TestCategoriesPerBudget(t *testing.T) {
	x := setup(t)
	ctx := context.Background()
	side, _ := x.l.CreateBudget(ctx, "Side")
	x.l.CreateAccount(ctx, ledger.NewAccount{Name: "Side bank", BudgetID: side})
	x.l.CreateAccount(ctx, ledger.NewAccount{Name: "Broker"})
	food, _ := x.l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Food", false)
	x.l.CreateCategory(ctx, food, "Groceries")
	sideFood, _ := x.l.CreateCategoryGroup(ctx, side, "Food", false)
	x.l.CreateCategory(ctx, sideFood, "Groceries")
	x.l.CreateCategory(ctx, sideFood, "Tools")

	list := func(path string) (int, []string) {
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("Authorization", "Bearer "+x.token)
		rec := httptest.NewRecorder()
		x.h.ServeHTTP(rec, req)
		var out []struct{ Name string }
		json.Unmarshal(rec.Body.Bytes(), &out)
		var n []string
		for _, c := range out {
			n = append(n, c.Name)
		}
		return rec.Code, n
	}
	for path, want := range map[string]string{
		"/categories":                     "Groceries",
		"/categories?account=Checking":    "Groceries",
		"/categories?account=side%20bank": "Groceries,Tools",
		"/categories?account=Broker":      "",
	} {
		if code, got := list(path); code != http.StatusOK || strings.Join(got, ",") != want {
			t.Errorf("%s: %d %v, want %q", path, code, got, want)
		}
	}
	if code, _ := list("/categories?account=nope"); code != http.StatusUnprocessableEntity {
		t.Errorf("unknown account: %d", code)
	}

	code, out := x.call(t, "POST", "/transactions", `{"account":"Side bank","amount":-5,"category":"Tools"}`, x.token)
	if code != http.StatusCreated || out["category"] == "" {
		t.Fatalf("Tools in Side: %d %v", code, out)
	}
	if code, out := x.call(t, "POST", "/transactions", `{"account":"Checking","amount":-5,"category":"Tools"}`, x.token); code != http.StatusUnprocessableEntity {
		t.Fatalf("Side's category for a Default account: %d %v", code, out)
	}
	req := httptest.NewRequest("GET", "/accounts", nil)
	req.Header.Set("Authorization", "Bearer "+x.token)
	rec := httptest.NewRecorder()
	x.h.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), `"name":"Side bank","on_budget":true,"budget":"Side"`) || strings.Contains(rec.Body.String(), `"name":"Broker","on_budget":false,"budget"`) {
		t.Fatalf("accounts: %s", rec.Body.String())
	}
}

func TestRulesRunOnAPITransactions(t *testing.T) {
	x := setup(t)
	ctx := context.Background()
	g, _ := x.l.CreateCategoryGroup(ctx, ledger.DefaultBudget, "Food", false)
	groceries, _ := x.l.CreateCategory(ctx, g, "Groceries")
	if _, err := x.l.CreateRule(ctx, ledger.RuleInput{BudgetID: ledger.DefaultBudget, Conditions: []ledger.Condition{{Field: "payee", Op: "contains", Value: "continente"}}, SetPayee: "Continente", SetCategoryID: groceries}); err != nil {
		t.Fatal(err)
	}
	code, out := x.call(t, "POST", "/transactions", `{"account":"Checking","amount":-3.4,"payee":"CONTINENTE BATALHA"}`, x.token)
	if code != http.StatusCreated || out["payee"] != "Continente" || out["category"] != "Groceries" {
		t.Fatalf("%d %v", code, out)
	}
}
