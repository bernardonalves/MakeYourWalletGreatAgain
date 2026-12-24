package web

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"mwga/internal/ledger"
)

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

// A multipart body sent to /login, which needs no session, is read only up to the
// limit, and nothing of it reaches the temp directory.
func TestLoginBodyLimit(t *testing.T) {
	ts := newTestServer(t)
	ts.cookie = nil
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)

	head := "--b\r\nContent-Disposition: form-data; name=\"junk\"; filename=\"junk\"\r\n\r\n"
	body := &countingReader{r: io.MultiReader(strings.NewReader(head), io.LimitReader(zeros{}, 40<<20), strings.NewReader("\r\n--b--\r\n"))}
	req := httptest.NewRequest(http.MethodPost, "/login", body)
	req.Header.Set("Content-Type", "multipart/form-data; boundary=b")
	rec := ts.do(t, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status %d", rec.Code)
	}
	if body.n > 2<<20 {
		t.Fatalf("read %d bytes of the body, want at most about 1 MB", body.n)
	}
	if files, _ := os.ReadDir(tmp); len(files) != 0 {
		t.Fatalf("%d files spooled to the temp directory", len(files))
	}
}

// Import routes keep their own, larger limits.
func TestImportBodyOverDefaultLimit(t *testing.T) {
	ts := newTestServer(t)
	pad := strings.Repeat("x", 3<<20)
	rec := ts.postFile(t, "/accounts/import", map[string]string{"budget": ledger.DefaultBudget, "pad": pad}, actualExport, false)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Imported 3 transactions.") {
		t.Fatalf("import: %d %s", rec.Code, rec.Body.String())
	}
}

// After auth's free attempts, the login page says how long to wait, with 429.
func TestLoginThrottled(t *testing.T) {
	ts := newTestServer(t)
	ts.cookie = nil
	var rec *httptest.ResponseRecorder
	for range 6 {
		rec = ts.post(t, "/login", url.Values{"username": {"me"}, "password": {"wrong"}})
	}
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "60" ||
		!strings.Contains(rec.Body.String(), "Too many failed logins. Try again in 1 minute.") {
		t.Fatalf("got %d Retry-After=%q %s", rec.Code, rec.Header().Get("Retry-After"), rec.Body.String())
	}
}

// The current password asked for again is throttled too: with a stolen session,
// the sixth guess waits, on Change password and on a new API token alike.
func TestCurrentPasswordThrottled(t *testing.T) {
	ts := newTestServer(t)
	for i := range 5 {
		rec := ts.post(t, "/settings/password", url.Values{"current": {"a guess"}, "new": {"new password"}, "confirm": {"new password"}})
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "The current password is wrong.") {
			t.Fatalf("guess %d: %d", i+1, rec.Code)
		}
	}
	for path, form := range map[string]url.Values{
		"/settings/password": {"current": {"correct horse"}, "new": {"new password"}, "confirm": {"new password"}},
		"/settings/tokens":   {"name": {"phone"}, "password": {"correct horse"}},
	} {
		rec := ts.post(t, path, form)
		if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "60" ||
			!strings.Contains(rec.Body.String(), "Too many wrong passwords. Try again in 1 minute.") {
			t.Errorf("%s: %d Retry-After=%q", path, rec.Code, rec.Header().Get("Retry-After"))
		}
	}
}

func TestMinutes(t *testing.T) {
	for d, want := range map[time.Duration]string{time.Second: "1 minute", time.Minute: "1 minute", 61 * time.Second: "2 minutes", time.Hour: "60 minutes"} {
		if got := minutes(d); got != want {
			t.Errorf("minutes(%s) = %q, want %q", d, got, want)
		}
	}
}

// A crafted transaction id from the form is refused, so it can't end up in the
// register's hx-post URLs.
func TestTransactionFormRefusesCraftedID(t *testing.T) {
	ts := newTestServer(t)
	acct, err := ts.l.CreateAccount(context.Background(), ledger.NewAccount{Name: "Checking", BudgetID: ledger.DefaultBudget})
	if err != nil {
		t.Fatal(err)
	}
	rec := ts.post(t, "/transactions", url.Values{
		"id": {"../people/2/deactivate?x="}, "account_id": {acct}, "date": {"2026-12-06"}, "kind": {"expense"},
		"amount": {"1"}, "payee": {"Cafe"},
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("create: %d", rec.Code)
	}
	if a, _ := ts.l.Account(context.Background(), acct); a.Balance != 0 {
		t.Fatalf("balance %d: the transaction was stored", a.Balance)
	}
}

// Every response carries the security headers, not only rendered pages, and HSTS
// is left out in dev mode, which serves plain http.
func TestSecurityHeaders(t *testing.T) {
	ts := newTestServer(t)
	for name, req := range map[string]*http.Request{
		"page":     httptest.NewRequest(http.MethodGet, "/login", nil),
		"redirect": httptest.NewRequest(http.MethodGet, "/", nil),
		"api":      httptest.NewRequest(http.MethodGet, "/api/v1/accounts", nil),
		"static":   httptest.NewRequest(http.MethodGet, "/sw.js", nil),
	} {
		h := httptest.NewRecorder()
		ts.h.ServeHTTP(h, req)
		for k, want := range map[string]string{
			"X-Content-Type-Options":    "nosniff",
			"Content-Security-Policy":   "default-src 'self'; frame-ancestors 'none'; form-action 'self'; base-uri 'none'",
			"Referrer-Policy":           "same-origin",
			"Strict-Transport-Security": "max-age=31536000",
		} {
			if got := h.Header().Get(k); got != want {
				t.Errorf("%s (%d): %s = %q", name, h.Code, k, got)
			}
		}
	}

	dev := New(ts.l, ts.a, ts.b, nil)
	dev.Dev = true
	rec := httptest.NewRecorder()
	dev.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/login", nil))
	if got := rec.Header().Get("Strict-Transport-Security"); got != "" || rec.Code != http.StatusOK {
		t.Fatalf("dev mode: %d, HSTS %q", rec.Code, got)
	}
}

// The session cookie has the __Host- prefix outside dev mode: Secure, Path=/ and no
// Domain, so a sibling subdomain can't set or overwrite it. Dev mode, on plain http,
// keeps the plain name.
func TestSessionCookieName(t *testing.T) {
	ts := newTestServer(t)
	if ts.cookie.Name != "__Host-mwga_session" || !ts.cookie.Secure || ts.cookie.Path != "/" || ts.cookie.Domain != "" {
		t.Fatalf("session cookie: %+v", ts.cookie)
	}
	if rec := getAs(ts, ts.cookie, "/accounts"); rec.Code != http.StatusOK {
		t.Fatalf("with the __Host- cookie: %d", rec.Code)
	}
	old := &http.Cookie{Name: "mwga_session", Value: ts.cookie.Value}
	if rec := getAs(ts, old, "/accounts"); rec.Code != http.StatusSeeOther {
		t.Fatalf("the old name still signs in: %d", rec.Code)
	}
	logout := httptest.NewRequest(http.MethodPost, "/logout", nil)
	logout.AddCookie(ts.cookie)
	rec := httptest.NewRecorder()
	ts.h.ServeHTTP(rec, logout)
	if c := rec.Result().Cookies(); len(c) != 1 || c[0].Name != "__Host-mwga_session" || c[0].MaxAge >= 0 {
		t.Fatalf("logout clears: %+v", c)
	}

	dev := New(ts.l, ts.a, ts.b, nil)
	dev.Dev = true
	rec = httptest.NewRecorder()
	login := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(url.Values{"username": {"me"}, "password": {"correct horse"}}.Encode()))
	login.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	dev.Handler().ServeHTTP(rec, login)
	if c := rec.Result().Cookies(); rec.Code != http.StatusSeeOther || len(c) != 1 || c[0].Name != "mwga_session" || c[0].Secure {
		t.Fatalf("dev login: %d %+v", rec.Code, c)
	}
}

// A failed login is remembered by the throttle, whatever the length of the name
// typed, for the same few bytes: huge usernames can't fill the server's memory.
func TestLoginThrottleMemory(t *testing.T) {
	ts := newTestServer(t)
	ts.cookie = nil
	pad := strings.Repeat("a", 900<<10)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for i := range 40 {
		if rec := ts.post(t, "/login", url.Values{"username": {pad + strconv.Itoa(i)}, "password": {"x"}}); rec.Code != http.StatusUnauthorized {
			t.Fatalf("login %d: %d", i, rec.Code)
		}
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	if kept := (int64(after.HeapAlloc) - int64(before.HeapAlloc)) >> 20; kept > 8 {
		t.Fatalf("40 failed logins with 900 KB usernames kept %d MiB", kept)
	}
}
