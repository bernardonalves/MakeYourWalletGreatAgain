package web

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"mwga/internal/auth"
	"mwga/internal/ledger"
)

// loginAs logs in with a fresh client and returns its session cookie, or nil.
func loginAs(t *testing.T, ts testServer, username, password string) *http.Cookie {
	t.Helper()
	anon := ts
	anon.cookie = nil
	for _, c := range anon.post(t, "/login", url.Values{"username": {username}, "password": {password}}).Result().Cookies() {
		if c.Name == sessionCookie && c.Value != "" {
			return c
		}
	}
	return nil
}

func getAs(ts testServer, cookie *http.Cookie, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	ts.h.ServeHTTP(rec, req)
	return rec
}

var shownPassword = regexp.MustCompile(`<code[^>]*>([A-Za-z0-9_-]{16})</code>`)

func TestPeopleAreUsersManagedByTheAdmin(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	me, _ := ts.a.UserByName(ctx, "me")

	body := getAs(ts, ts.cookie, "/people").Body.String()
	row := body[strings.Index(body, `<li class="space-y-2 px-4 py-3">`):]
	row = row[:strings.Index(row, "</li>")]
	if !strings.Contains(row, ">me<") || !strings.Contains(row, ">admin<") || !strings.Contains(row, ">current<") || strings.Contains(row, "<input") || strings.Contains(row, "<button") {
		t.Fatalf("admin row should be read-only with admin and current tags: %s", row)
	}

	rec := ts.post(t, "/people", url.Values{"name": {"her"}})
	m := shownPassword.FindStringSubmatch(rec.Body.String())
	if rec.Code != http.StatusOK || m == nil || !strings.Contains(rec.Body.String(), "Password for <strong>her</strong>") {
		t.Fatalf("add user: %d %s", rec.Code, rec.Body.String())
	}
	if rec := ts.post(t, "/people", url.Values{"name": {"HER"}}); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "already a user") {
		t.Fatalf("duplicate user: %d", rec.Code)
	}
	her, _ := ts.a.UserByName(ctx, "her")
	herPath := "/people/" + strconv.FormatInt(her.ID, 10)

	// Not the admin: no People link, and 403 on its routes.
	cookie := loginAs(t, ts, "her", m[1])
	if cookie == nil {
		t.Fatal("the shown password doesn't log in")
	}
	if rec := getAs(ts, cookie, "/people"); rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin People: %d", rec.Code)
	}
	for _, path := range []string{"/settings", "/budget/2026-01"} {
		if strings.Contains(getAs(ts, cookie, path).Body.String(), `href="/people"`) {
			t.Errorf("non-admin sees a People link on %s", path)
		}
	}

	// Reset: new password shown, old session gone, API tokens kept unless the box is ticked.
	if !strings.Contains(getAs(ts, ts.cookie, "/people").Body.String(), `name="tokens" value="revoke"`) {
		t.Fatal("no box to revoke API tokens on reset")
	}
	token, _ := ts.a.CreateAPIToken(ctx, her.ID, "phone")
	rec = ts.post(t, herPath+"/reset", nil)
	m = shownPassword.FindStringSubmatch(rec.Body.String())
	if rec.Code != http.StatusOK || m == nil || !strings.Contains(rec.Body.String(), "Password for <strong>her</strong>") {
		t.Fatalf("reset: %d", rec.Code)
	}
	if rec := getAs(ts, cookie, "/accounts"); rec.Code != http.StatusSeeOther {
		t.Fatalf("still signed in after a reset: %d", rec.Code)
	}
	if _, err := ts.a.CheckAPIToken(ctx, token); err != nil || strings.Contains(rec.Body.String(), "Their API tokens were revoked.") {
		t.Fatalf("a reset without the box revoked the token: %v", err)
	}
	rec = ts.post(t, herPath+"/reset", url.Values{"tokens": {"revoke"}})
	m = shownPassword.FindStringSubmatch(rec.Body.String())
	if rec.Code != http.StatusOK || m == nil || !strings.Contains(rec.Body.String(), "Their API tokens were revoked.") {
		t.Fatalf("reset and revoke: %d", rec.Code)
	}
	if _, err := ts.a.CheckAPIToken(ctx, token); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("token after reset and revoke: %v", err)
	}

	// Deactivate: signed out and can't log in; activate undoes it.
	cookie = loginAs(t, ts, "her", m[1])
	if rec := ts.post(t, herPath+"/deactivate", nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), ">deactivated<") {
		t.Fatalf("deactivate: %d", rec.Code)
	}
	if rec := getAs(ts, cookie, "/accounts"); rec.Code != http.StatusSeeOther {
		t.Fatalf("still signed in after deactivation: %d", rec.Code)
	}
	if loginAs(t, ts, "her", m[1]) != nil {
		t.Fatal("deactivated user logged in")
	}
	ts.post(t, herPath+"/activate", nil)
	ts.post(t, herPath, url.Values{"name": {"ana"}})
	if loginAs(t, ts, "ana", m[1]) == nil {
		t.Fatal("activated and renamed user can't log in")
	}

	// The admin's account is protected on the server too.
	mePath := "/people/" + strconv.FormatInt(me.ID, 10)
	for _, path := range []string{mePath, mePath + "/reset", mePath + "/deactivate"} {
		if rec := ts.post(t, path, url.Values{"name": {"boss"}}); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "can&#39;t be changed here") {
			t.Errorf("%s on the admin: %d", path, rec.Code)
		}
	}
	if rec := ts.post(t, "/people/999/deactivate", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown user: %d", rec.Code)
	}
}

func TestWhoAndAddedBy(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	chk, _ := ts.l.CreateAccount(ctx, ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget})
	me, _ := ts.a.UserByName(ctx, "me")
	meID := strconv.FormatInt(me.ID, 10)

	// One person: no Who select, but new transactions are still theirs, and an
	// edit keeps whatever the transaction had.
	page := getAs(ts, ts.cookie, "/accounts/"+chk).Body.String()
	if strings.Contains(page, `<select id="who-`) || !strings.Contains(page, `<input type="hidden" name="for_user_id" value="`+meID+`">`) {
		t.Fatal("one-person household: Who should be a hidden field set to me")
	}
	mine := ledger.NewID()
	ts.post(t, "/transactions", url.Values{"id": {mine}, "account_id": {chk}, "date": {"2026-12-12"}, "kind": {"expense"}, "amount": {"1"}, "for_user_id": {meID}})
	if tx, _ := ts.l.Transaction(ctx, mine); tx.ForUserID != me.ID {
		t.Fatalf("new transaction for %d, want me", tx.ForUserID)
	}
	shared, _, _ := ts.l.CreateTransaction(ctx, ledger.TxInput{AccountID: chk, Date: "2026-12-01", Amount: -2})
	if editor := getAs(ts, ts.cookie, "/transactions/"+shared+"/edit?from=register:"+chk+":1").Body.String(); !strings.Contains(editor, `<input type="hidden" name="for_user_id" value="">`) {
		t.Fatal("editing a shared transaction should keep it shared")
	}

	ts.a.AddUser(ctx, "her")
	her, _ := ts.a.UserByName(ctx, "her")
	herID := strconv.FormatInt(her.ID, 10)
	page = getAs(ts, ts.cookie, "/accounts/"+chk).Body.String()
	if !strings.Contains(page, `<option value="">Shared</option>`) || !strings.Contains(page, `<option value="`+herID+`">her</option>`) ||
		!strings.Contains(page, `<option value="`+meID+`" selected>me</option>`) {
		t.Fatal("Who field lists Shared and the users, with me picked")
	}

	id := ledger.NewID()
	ts.post(t, "/transactions", url.Values{
		"id": {id}, "account_id": {chk}, "date": {"2026-12-12"}, "kind": {"expense"}, "amount": {"9"}, "payee": {"Shop"}, "for_user_id": {herID},
	})
	page = getAs(ts, ts.cookie, "/accounts/"+chk).Body.String()
	row := page[strings.Index(page, `id="tx-`+id):]
	if row = row[:strings.Index(row, "</li>")]; !strings.Contains(row, "her") {
		t.Fatalf("row without its who: %s", row)
	}

	// A deactivated user isn't offered for new transactions, but stays on old ones.
	ts.a.SetActive(ctx, her.ID, false)
	if strings.Contains(getAs(ts, ts.cookie, "/accounts/"+chk).Body.String(), `<option value="`+herID+`">`) {
		t.Fatal("deactivated user offered for a new transaction")
	}
	editor := getAs(ts, ts.cookie, "/transactions/"+id+"/edit?from=register:"+chk+":1").Body.String()
	if !strings.Contains(editor, `<option value="`+herID+`" selected>her</option>`) || !strings.Contains(editor, "Added by me") {
		t.Fatal("editor: the old who or added by missing")
	}

	// A CSV import is added by the user too.
	ts.postFile(t, "/accounts/import", map[string]string{"budget": ledger.DefaultBudget}, "Account,Date,Amount\nCard,2026-12-01,-3\n", false)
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
