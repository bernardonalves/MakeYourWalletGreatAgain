package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestChangePasswordPage(t *testing.T) {
	ts := newTestServer(t)
	get := func(cookie *http.Cookie, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		ts.h.ServeHTTP(rec, req)
		return rec
	}

	// A second device, logged in before the change.
	other := ts
	other.cookie = nil
	var phone *http.Cookie
	for _, c := range other.post(t, "/login", url.Values{"username": {"me"}, "password": {"pw"}}).Result().Cookies() {
		if c.Name == sessionCookie {
			phone = c
		}
	}

	for _, path := range []string{"/settings", "/budget/2026-01"} {
		if !strings.Contains(get(ts.cookie, path).Body.String(), `href="/settings/password"`) {
			t.Errorf("%s has no link to the password page", path)
		}
	}
	if body := get(ts.cookie, "/settings/password").Body.String(); !strings.Contains(body, `autocomplete="current-password"`) || strings.Count(body, `autocomplete="new-password"`) != 2 {
		t.Fatal("password form")
	}

	for name, c := range map[string]struct {
		form url.Values
		want string
	}{
		"mismatch":      {url.Values{"current": {"pw"}, "new": {"a"}, "confirm": {"b"}}, "match."},
		"wrong current": {url.Values{"current": {"nope"}, "new": {"a"}, "confirm": {"a"}}, "The current password is wrong."},
		"empty new":     {url.Values{"current": {"pw"}, "new": {""}, "confirm": {""}}, "Type a new password."},
	} {
		rec := ts.post(t, "/settings/password", c.form)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: %d", name, rec.Code)
		}
	}
	if get(phone, "/accounts").Code != http.StatusOK {
		t.Fatal("a refused change signed the other device out")
	}

	rec := ts.post(t, "/settings/password", url.Values{"current": {"pw"}, "new": {"n3w"}, "confirm": {"n3w"}})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Password changed.") {
		t.Fatalf("change: %d", rec.Code)
	}
	if get(ts.cookie, "/accounts").Code != http.StatusOK {
		t.Fatal("this device was signed out")
	}
	if rec := get(phone, "/accounts"); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
		t.Fatalf("other device still signed in: %d", rec.Code)
	}
	other.cookie = nil
	if rec := other.post(t, "/login", url.Values{"username": {"me"}, "password": {"pw"}}); rec.Code == http.StatusSeeOther {
		t.Fatal("old password still logs in")
	}
	if rec := other.post(t, "/login", url.Values{"username": {"me"}, "password": {"n3w"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("new password: %d", rec.Code)
	}
}
