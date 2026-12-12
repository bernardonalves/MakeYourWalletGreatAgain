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

func TestWhoAndAddedBy(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	chk, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", OnBudget: true})
	get := func(path string) string {
		t.Helper()
		rec := ts.do(t, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: %d", path, rec.Code)
		}
		return rec.Body.String()
	}

	if strings.Contains(get("/accounts/"+chk), `name="person_id"`) {
		t.Fatal("Who field without people")
	}
	if !strings.Contains(get("/budget/2026-01"), `href="/people"`) || !strings.Contains(get("/settings"), `href="/people"`) {
		t.Fatal("no link to the People page")
	}
	rec := ts.post(t, "/people", url.Values{"name": {"Eu"}})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `value="Eu"`) {
		t.Fatalf("add person: %d", rec.Code)
	}
	ts.post(t, "/people", url.Values{"name": {"Namorada"}})
	if rec := ts.post(t, "/people", url.Values{"name": {"eu"}}); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "already on the list") {
		t.Fatalf("duplicate person: %d", rec.Code)
	}
	people, _ := ts.l.People(ctx)
	eu, namorada := people[0].ID, people[1].ID

	id := ledger.NewID()
	ts.post(t, "/transactions", url.Values{
		"id": {id}, "account_id": {chk}, "date": {"2026-12-12"}, "kind": {"expense"}, "amount": {"9"}, "payee": {"Shop"}, "person_id": {eu},
	})
	page := get("/accounts/" + chk)
	row := page[strings.Index(page, `id="tx-`+id):]
	if row = row[:strings.Index(row, "</li>")]; !strings.Contains(row, "Eu") || !strings.Contains(page, `name="person_id"`) {
		t.Fatalf("row without its who, or no Who field: %s", row)
	}
	editor := get("/transactions/" + id + "/edit?from=register:" + chk + ":1")
	if !strings.Contains(editor, `value="`+eu+`" selected`) || !strings.Contains(editor, "Added by me") {
		t.Fatalf("editor: who or added by missing")
	}

	if rec := ts.post(t, "/people/"+eu+"/delete", nil); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "used by 1 transactions") {
		t.Fatalf("delete person in use: %d", rec.Code)
	}
	ts.post(t, "/people/"+namorada, url.Values{"name": {"Ambos"}})
	ts.post(t, "/people/"+namorada+"/delete", nil)
	if people, _ := ts.l.People(ctx); len(people) != 1 || people[0].Name != "Eu" {
		t.Fatalf("people after rename and delete: %+v", people)
	}

	// A CSV import is added by the user too.
	ts.postFile(t, "/accounts/import", map[string]string{"on_budget": "1"}, "Account,Date,Amount\nCard,2026-12-01,-3\n", false)
	accounts, _ := ts.l.Accounts(ctx)
	for _, a := range accounts {
		if a.Name == "Card" {
			rows, _, _ := ts.l.Register(ctx, a.ID, 1)
			if tx, _ := ts.l.Transaction(ctx, rows[0].ID); tx.CreatedByName != "me" {
				t.Fatalf("imported transaction added by %q", tx.CreatedByName)
			}
		}
	}
}

func TestTokensPageShowsOnlyMine(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	ts.a.CreateUser(ctx, "her", "pw")
	me, _ := ts.a.UserByName(ctx, "me")
	her, _ := ts.a.UserByName(ctx, "her")
	ts.a.CreateAPIToken(ctx, me.ID, "iphone")
	ts.a.CreateAPIToken(ctx, her.ID, "her-laptop")

	rec := ts.do(t, httptest.NewRequest(http.MethodGet, "/settings/tokens", nil))
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "iphone") || strings.Contains(body, "her-laptop") || !strings.Contains(body, "last used never") ||
		!strings.Contains(body, "mwga create-token me &lt;name&gt;") {
		t.Fatalf("tokens page: %d %s", rec.Code, body)
	}
	if !strings.Contains(ts.do(t, httptest.NewRequest(http.MethodGet, "/settings", nil)).Body.String(), `href="/settings/tokens"`) {
		t.Fatal("no link to the tokens page")
	}
}
