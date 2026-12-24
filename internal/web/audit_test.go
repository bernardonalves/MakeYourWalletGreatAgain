package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"mwga/internal/logs"
)

// Security events are logged with who did them and from where, and no password or
// token ever reaches the log.
func TestAuditLog(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(logs.NewHandler(&buf, slog.LevelInfo, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	ts := newTestServer(t)
	anon := ts
	anon.cookie = nil
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(url.Values{"username": {"me"}, "password": {"typo horse"}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Forwarded-For", "203.0.113.7")
	anon.do(t, req)
	for range 6 {
		anon.post(t, "/login", url.Values{"username": {"nobody"}, "password": {"typo horse"}})
	}
	ts.post(t, "/settings/password", url.Values{"current": {"not it"}, "new": {"new password"}, "confirm": {"new password"}})
	ts.post(t, "/settings/password", url.Values{"current": {"correct horse"}, "new": {"new password"}, "confirm": {"new password"}})
	secret := regexp.MustCompile(`select-all[^>]*>([^<]+)<`)
	secrets := []string{"correct horse", "typo horse", "not it", "new password"}
	ts.post(t, "/settings/tokens", url.Values{"name": {"phone"}, "password": {"not it"}})
	body := ts.post(t, "/settings/tokens", url.Values{"name": {"phone"}, "password": {"new password"}}).Body.String()
	secrets = append(secrets, secret.FindStringSubmatch(body)[1])
	ts.post(t, "/settings/tokens/revoke", url.Values{"name": {"phone"}})
	body = ts.post(t, "/people", url.Values{"name": {"her"}}).Body.String()
	secrets = append(secrets, secret.FindStringSubmatch(body)[1])
	her, _ := ts.a.UserByName(t.Context(), "her")
	herPath := "/people/" + strconv.FormatInt(her.ID, 10)
	body = ts.post(t, herPath+"/reset", nil).Body.String()
	secrets = append(secrets, secret.FindStringSubmatch(body)[1])
	ts.post(t, herPath, url.Values{"name": {"hers"}})
	ts.post(t, herPath+"/deactivate", nil)
	ts.post(t, herPath+"/activate", nil)

	type rec struct {
		SeverityText string         `json:"severity_text"`
		Body         string         `json:"body"`
		Attributes   map[string]any `json:"attributes"`
	}
	var recs []rec
	for line := range strings.Lines(buf.String()) {
		var r rec
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatalf("not JSON: %s", line)
		}
		recs = append(recs, r)
	}
	id := strconv.FormatInt(her.ID, 10)
	peer := map[string]string{"network.peer.address": "192.0.2.1", "network.peer.port": "1234"}
	for _, want := range []struct {
		severity, body string
		attrs          map[string]string
	}{
		{"INFO", "login", map[string]string{"user.name": "me"}},
		{"WARN", "login failed", map[string]string{"user.name": "me", "http.request.header.x-forwarded-for": "[203.0.113.7]"}},
		{"WARN", "login refused: too many failures", map[string]string{"user.name": "nobody", "mwga.retry_after_seconds": "60"}},
		{"WARN", "password change refused: wrong current password", map[string]string{"user.name": "me"}},
		{"INFO", "password changed", map[string]string{"user.name": "me"}},
		{"WARN", "api token refused: wrong password", map[string]string{"mwga.api_token.name": "phone", "user.name": "me"}},
		{"INFO", "api token created", map[string]string{"mwga.api_token.name": "phone", "user.name": "me"}},
		{"INFO", "api token revoked", map[string]string{"mwga.api_token.name": "phone", "user.name": "me"}},
		{"INFO", "user added", map[string]string{"mwga.target_user.name": "her", "user.name": "me"}},
		{"INFO", "password reset", map[string]string{"mwga.target_user.name": "her", "mwga.api_tokens_revoked": "false", "user.name": "me"}},
		{"INFO", "user renamed", map[string]string{"mwga.target_user.id": id, "mwga.target_user.new_name": "hers", "user.name": "me"}},
		{"INFO", "user deactivated", map[string]string{"mwga.target_user.id": id, "user.name": "me"}},
		{"INFO", "user activated", map[string]string{"mwga.target_user.id": id, "user.name": "me"}},
	} {
		maps.Copy(want.attrs, peer)
		found := false
		for _, r := range recs {
			if r.Body != want.body || r.SeverityText != want.severity {
				continue
			}
			found = true
			for k, v := range want.attrs {
				if got := fmt.Sprint(r.Attributes[k]); got != v {
					t.Errorf("%s: %s = %s, want %s", want.body, k, got, v)
				}
			}
			break
		}
		if !found {
			t.Errorf("no %s %q", want.severity, want.body)
		}
	}
	log := buf.String()
	for _, s := range secrets {
		if strings.Contains(log, s) {
			t.Errorf("the log holds the secret %q", s)
		}
	}
	if t.Failed() {
		t.Log(log)
	}
}

// What the audit log takes from a request is cut short, so a huge header or name
// can't fill the disk one log line at a time.
func TestAuditLogBounded(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(logs.NewHandler(&buf, slog.LevelInfo, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	ts := newTestServer(t)
	anon := ts
	anon.cookie = nil
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(url.Values{"username": {"nobody"}, "password": {"typo horse"}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for range 5000 {
		req.Header.Add("X-Forwarded-For", "")
	}
	req.Header.Add("X-Forwarded-For", strings.Repeat("a", 900<<10)+", 203.0.113.7") // the proxy's address comes last
	if rec := anon.do(t, req); rec.Code != http.StatusUnauthorized {
		t.Fatalf("login: %d", rec.Code)
	}
	if n := buf.Len(); n > 1024 || !strings.Contains(buf.String(), "203.0.113.7") {
		t.Fatalf("a failed login with a 900 KB X-Forwarded-For logged %d bytes", n)
	}

	buf.Reset()
	ts.post(t, "/settings/tokens", url.Values{"name": {strings.Repeat("n", 100<<10)}, "password": {"not it"}})
	if n := buf.Len(); n > 1024 || !strings.Contains(buf.String(), "api token refused") {
		t.Fatalf("a refused token with a 100 KB name logged %d bytes", n)
	}
}
