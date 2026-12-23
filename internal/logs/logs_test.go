package logs

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"testing/slogtest"
	"time"
)

// The handler keeps slog's rules for attributes, groups and levels.
func TestHandlerFollowsSlog(t *testing.T) {
	var buf bytes.Buffer
	slogtest.Run(t, func(*testing.T) slog.Handler {
		buf.Reset()
		return NewHandler(&buf, slog.LevelInfo, nil)
	}, func(t *testing.T) map[string]any {
		var r struct {
			Timestamp    string         `json:"timestamp"`
			SeverityText string         `json:"severity_text"`
			Body         string         `json:"body"`
			Attributes   map[string]any `json:"attributes"`
		}
		if err := json.Unmarshal(buf.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		// slogtest wants slog's names, and groups as nested maps.
		m := map[string]any{slog.LevelKey: r.SeverityText, slog.MessageKey: r.Body}
		if r.Timestamp != "" {
			m[slog.TimeKey] = r.Timestamp
		}
		for k, v := range r.Attributes {
			parts := strings.Split(k, ".")
			at := m
			for _, p := range parts[:len(parts)-1] {
				next, ok := at[p].(map[string]any)
				if !ok {
					next = map[string]any{}
					at[p] = next
				}
				at = next
			}
			at[parts[len(parts)-1]] = v
		}
		return m
	})
}

func TestRecordShape(t *testing.T) {
	var buf bytes.Buffer
	l := slog.New(NewHandler(&buf, slog.LevelInfo, map[string]string{"service.name": "mwga", "service.version": "v1"}))
	l.Debug("dropped")
	l.Warn("login failed", "user.name", "me", "mwga.retry_after", 90*time.Second, "exception.message", errors.New("boom"))
	l.Error("x")
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("want 2 lines, got %q", buf.String())
	}
	var r map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &r); err != nil {
		t.Fatal(err)
	}
	if _, err := time.Parse(time.RFC3339Nano, r["timestamp"].(string)); err != nil {
		t.Errorf("timestamp: %v", err)
	}
	delete(r, "timestamp")
	want := `{"attributes":{"exception.message":"boom","mwga.retry_after":"1m30s","user.name":"me"},"body":"login failed","resource":{"service.name":"mwga","service.version":"v1"},"severity_number":13,"severity_text":"WARN"}`
	if got, _ := json.Marshal(r); string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if !strings.Contains(lines[1], `"severity_text":"ERROR","severity_number":17`) {
		t.Errorf("error line: %s", lines[1])
	}
	for l, n := range map[slog.Level]int{slog.LevelDebug: 5, slog.LevelInfo: 9, slog.LevelWarn: 13, slog.LevelError: 17, slog.LevelError + 20: 24, slog.LevelDebug - 20: 1} {
		if got := severity(l); got != n {
			t.Errorf("severity(%v) = %d, want %d", l, got, n)
		}
	}
}
