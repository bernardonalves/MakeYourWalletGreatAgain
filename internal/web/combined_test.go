package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"mwga/internal/ledger"
)

func TestCombinedView(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	id := func(s string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	tx := func(in ledger.TxInput) string {
		t.Helper()
		s, _, err := ts.l.CreateTransaction(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	get := func(path string, headers ...string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		for i := 0; i+1 < len(headers); i += 2 {
			req.Header.Set(headers[i], headers[i+1])
		}
		return ts.do(t, req)
	}
	checking := id(ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", OnBudget: true}))
	card := id(ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Card", OnBudget: true}))
	broker := id(ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Broker", OnBudget: false}))
	food := id(ts.l.CreateCategoryGroup(ctx, "Food", false))
	groceries := id(ts.l.CreateCategory(ctx, food, "Groceries"))
	home := id(ts.l.CreateCategoryGroup(ctx, "Home", false))
	rent := id(ts.l.CreateCategory(ctx, home, "Rent"))
	shop := tx(ledger.TxInput{AccountID: checking, Date: "2026-12-01", Amount: -5000, PayeeName: "Shop", CategoryID: groceries})
	tx(ledger.TxInput{AccountID: card, Date: "2026-12-02", Amount: -2000, PayeeName: "Landlord", CategoryID: rent})
	tx(ledger.TxInput{AccountID: checking, Date: "2026-12-03", Amount: -1000, TransferAccountID: broker})
	tx(ledger.TxInput{AccountID: broker, Date: "2026-12-04", Amount: 700, PayeeName: "Dividend"})

	// Links: the sidebar (highlighted here) and the phone's Accounts page.
	body := get("/accounts/on-budget").Body.String()
	for _, want := range []string{"<title>Combined view", `href="/accounts/on-budget" class="flex items-center gap-2 rounded-md px-3 py-2 bg-navy-800`,
		"<span>Account</span>", `<span class="truncate">Checking</span>`, `<span class="truncate">Card</span>`, "Shop", "Landlord", "Transfer: Broker",
		"3 transactions, ", `name="category"`, `value="group:` + home + `"`} {
		if !strings.Contains(body, want) {
			t.Errorf("combined view: missing %s", want)
		}
	}
	if strings.Contains(body, "Dividend") || strings.Contains(body, `name="who"`) {
		t.Error("an off-budget row, or a Who filter for a one-user household")
	}
	if !strings.Contains(get("/accounts").Body.String(), `<a href="/accounts/on-budget" class="flex items-center gap-2 px-4 py-3">`) {
		t.Error("no Combined view on the Accounts page")
	}

	// Filters narrow it, and a filter change swaps only the list.
	for path, c := range map[string]struct{ in, out string }{
		"?category=" + groceries:    {"1 transaction, ", "Landlord"},
		"?category=group:" + home:   {"Landlord", "Shop"},
		"?category=none":            {"Transfer: Broker", "Shop"},
		"?category=none&who=shared": {"No transactions match.", "Shop"},
	} {
		rec := get("/accounts/on-budget"+path, "HX-Request", "true", "HX-Request-Type", "partial")
		b := rec.Body.String()
		if rec.Code != http.StatusOK || !strings.HasPrefix(b, `<div id="register">`) || !strings.Contains(b, c.in) || strings.Contains(b, c.out) {
			t.Errorf("%s: %d, want %q and no %q: %s", path, rec.Code, c.in, c.out, b)
		}
	}
	// The back button restores a pushed URL with a full-page request: sidebar included.
	if b := get("/accounts/on-budget?category=none", "HX-Request", "true", "HX-Request-Type", "full").Body.String(); !strings.Contains(b, `id="sidebar-accounts"`) {
		t.Fatal("history restore without the sidebar")
	}

	// A second user brings the Who filter.
	if _, err := ts.a.AddUser(ctx, "her"); err != nil {
		t.Fatal(err)
	}
	her, _ := ts.a.UserByName(ctx, "her")
	tx(ledger.TxInput{AccountID: card, Date: "2026-12-05", Amount: -300, PayeeName: "Bakery", CategoryID: groceries, ForUserID: her.ID})
	hers := strconv.FormatInt(her.ID, 10)
	if b := get("/accounts/on-budget?who=" + hers).Body.String(); !strings.Contains(b, `name="who"`) || !strings.Contains(b, `<option value="`+hers+`" selected>her</option>`) ||
		!strings.Contains(b, "Bakery") || strings.Contains(b, "Shop") {
		t.Fatalf("who filter: %s", b)
	}

	// Page links keep the filters.
	for i := range 100 {
		tx(ledger.TxInput{AccountID: checking, Date: "2026-11-01", Amount: -int64(i + 1), PayeeName: "Cafe", CategoryID: groceries})
	}
	if b := get("/accounts/on-budget?category=" + groceries).Body.String(); !strings.Contains(b, `href="/accounts/on-budget?category=`+groceries+`&amp;page=2"`) || !strings.Contains(b, "Page 1 of 2") {
		t.Fatalf("paging: %s", b)
	}

	// Editing and the cleared check come back to the same filtered list.
	from := combinedFrom(1, url.Values{"category": {groceries}}.Encode())
	if rec := get("/transactions/" + shop + "/edit?from=" + url.QueryEscape(from)); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `name="from" value="`+from+`"`) {
		t.Fatalf("editor: %d", rec.Code)
	}
	rec := ts.post(t, "/transactions/"+shop, url.Values{"from": {from}, "account_id": {checking}, "date": {"2026-12-01"},
		"amount": {"55"}, "kind": {"expense"}, "payee": {"Shop"}, "category_id": {groceries}})
	b := rec.Body.String()
	if rec.Code != http.StatusOK || rec.Header().Get("HX-Retarget") != "#register" || !strings.Contains(b, "-55.00") ||
		!strings.Contains(b, `id="sidebar-accounts"`) || strings.Contains(b, "Landlord") {
		t.Fatalf("save: %d %v %s", rec.Code, rec.Header(), b)
	}
	rec = ts.post(t, "/transactions/"+shop+"/cleared?from="+url.QueryEscape(from), url.Values{"cleared": {"0"}})
	if b := rec.Body.String(); rec.Code != http.StatusOK || !strings.Contains(b, `<span class="truncate">Checking</span>`) || strings.Contains(b, "cleared-balance") {
		t.Fatalf("cleared: %d %s", rec.Code, b)
	}
}
