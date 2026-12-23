package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

func TestTokensPage(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()
	me, _ := ts.a.UserByName(ctx, "me")
	if _, err := ts.a.AddUser(ctx, "her"); err != nil {
		t.Fatal(err)
	}
	her, _ := ts.a.UserByName(ctx, "her")
	hers, err := ts.a.CreateAPIToken(ctx, her.ID, "her-phone")
	if err != nil {
		t.Fatal(err)
	}
	api := func(token string) int {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/accounts", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		ts.h.ServeHTTP(rec, req)
		return rec.Code
	}

	page := ts.do(t, httptest.NewRequest(http.MethodGet, "/settings/tokens", nil)).Body.String()
	for _, want := range []string{"You have no API tokens.", `hx-post="/settings/tokens"`, `name="password" type="password"`, "mwga create-token me &lt;name&gt;"} {
		if !strings.Contains(page, want) {
			t.Errorf("empty page: missing %s", want)
		}
	}
	if strings.Contains(page, "her-phone") {
		t.Error("another user's token is listed")
	}

	// Each mistake re-shows the form with its message and creates nothing.
	for name, c := range map[string]struct {
		form url.Values
		want string
	}{
		"wrong password": {url.Values{"name": {"iphone"}, "password": {"nope"}}, "The current password is wrong."},
		"no name":        {url.Values{"name": {"  "}, "password": {"correct horse"}}, "Type a name for the token."},
		"long name":      {url.Values{"name": {strings.Repeat("x", 65)}, "password": {"correct horse"}}, "Keep the name to 64 characters."},
	} {
		rec := ts.post(t, "/settings/tokens", c.form)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	if list, _ := ts.a.ListAPITokens(ctx, me.ID); len(list) != 0 {
		t.Fatalf("a failed create left tokens: %+v", list)
	}

	// Creating shows the token once, uncached, and it works as me straight away.
	rec := ts.post(t, "/settings/tokens", url.Values{"name": {" iphone "}, "password": {"correct horse"}})
	body := rec.Body.String()
	token := regexp.MustCompile(`mwga_[A-Za-z0-9_-]{20,}`).FindString(body)
	if rec.Code != http.StatusOK || token == "" || !strings.Contains(body, `<div id="tokens"`) || !strings.Contains(body, `data-copy="new-token"`) {
		t.Fatalf("create: %d %s", rec.Code, body)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("create is cacheable: %q", rec.Header().Get("Cache-Control"))
	}
	if u, err := ts.a.CheckAPIToken(ctx, token); err != nil || u.ID != me.ID {
		t.Fatalf("new token's owner: %+v %v", u, err)
	}
	if code := api(token); code != http.StatusOK {
		t.Fatalf("API with the new token: %d", code)
	}
	page = ts.do(t, httptest.NewRequest(http.MethodGet, "/settings/tokens", nil)).Body.String()
	if strings.Contains(page, token) || !strings.Contains(page, `<p class="truncate font-medium">iphone</p>`) || strings.Contains(page, "her-phone") {
		t.Fatalf("page after create: shows the token, or misses mine, or shows hers: %s", page)
	}

	rec = ts.post(t, "/settings/tokens", url.Values{"name": {"iphone"}, "password": {"correct horse"}})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "You already have a token named iphone.") {
		t.Fatalf("same name again: %d", rec.Code)
	}

	// Revoking reaches only my own tokens.
	for _, name := range []string{"nope", "her-phone"} {
		rec = ts.post(t, "/settings/tokens/revoke", url.Values{"name": {name}})
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "You have no token named "+name+".") {
			t.Fatalf("revoke %s: %d", name, rec.Code)
		}
	}
	if code := api(hers); code != http.StatusOK {
		t.Fatalf("her token after my revokes: %d", code)
	}
	rec = ts.post(t, "/settings/tokens/revoke", url.Values{"name": {"iphone"}})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "You have no API tokens.") {
		t.Fatalf("revoke: %d %s", rec.Code, rec.Body.String())
	}
	if code := api(token); code != http.StatusUnauthorized {
		t.Fatalf("API with the revoked token: %d", code)
	}
}
