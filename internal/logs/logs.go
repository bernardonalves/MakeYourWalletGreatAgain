// Package logs writes the server's log as one JSON object a line, in the shape of
// the OpenTelemetry log data model, so a collector's filelog receiver can read it.
package logs

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"maps"
	"sync"
	"time"
)

type record struct {
	Timestamp      time.Time         `json:"timestamp,omitzero"`
	SeverityText   string            `json:"severity_text"`
	SeverityNumber int               `json:"severity_number"`
	Body           string            `json:"body"`
	Attributes     map[string]any    `json:"attributes,omitempty"`
	Resource       map[string]string `json:"resource,omitempty"`
}

// Handler is a slog.Handler. Attribute keys are written as given, so callers use
// OpenTelemetry's semantic convention names (user.name, url.path) or mwga.*; a group
// joins its name to its keys with a dot.
type Handler struct {
	mu       *sync.Mutex
	w        io.Writer
	level    slog.Leveler
	resource map[string]string
	attrs    map[string]any
	prefix   string
}

// NewHandler writes records at level and above to w. resource describes the
// process, such as service.name and service.version.
func NewHandler(w io.Writer, level slog.Leveler, resource map[string]string) *Handler {
	return &Handler{mu: new(sync.Mutex), w: w, level: level, resource: resource}
}

func (h *Handler) Enabled(_ context.Context, l slog.Level) bool { return l >= h.level.Level() }

func (h *Handler) Handle(_ context.Context, r slog.Record) error {
	attrs := maps.Clone(h.attrs)
	if attrs == nil {
		attrs = map[string]any{}
	}
	r.Attrs(func(a slog.Attr) bool {
		add(attrs, h.prefix, a)
		return true
	})
	b, err := json.Marshal(record{
		Timestamp: r.Time.UTC(), SeverityText: r.Level.String(), SeverityNumber: severity(r.Level),
		Body: r.Message, Attributes: attrs, Resource: h.resource,
	})
	if err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	_, err = h.w.Write(append(b, '\n'))
	return err
}

func (h *Handler) WithAttrs(as []slog.Attr) slog.Handler {
	c := *h
	c.attrs = maps.Clone(h.attrs)
	if c.attrs == nil {
		c.attrs = map[string]any{}
	}
	for _, a := range as {
		add(c.attrs, h.prefix, a)
	}
	return &c
}

func (h *Handler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	c := *h
	c.prefix += name + "."
	return &c
}

// severity is OpenTelemetry's SeverityNumber: slog's levels are 4 apart, like
// OpenTelemetry's, with DEBUG at 5, INFO 9, WARN 13 and ERROR 17.
func severity(l slog.Level) int {
	return min(max(int(l)+9, 1), 24)
}

func add(m map[string]any, prefix string, a slog.Attr) {
	a.Value = a.Value.Resolve()
	if a.Equal(slog.Attr{}) {
		return
	}
	if a.Value.Kind() == slog.KindGroup {
		if a.Key != "" {
			prefix += a.Key + "."
		}
		for _, g := range a.Value.Group() {
			add(m, prefix, g)
		}
		return
	}
	switch v := a.Value; v.Kind() {
	case slog.KindDuration:
		m[prefix+a.Key] = v.Duration().String()
	case slog.KindTime:
		m[prefix+a.Key] = v.Time().UTC().Format(time.RFC3339Nano)
	default:
		if err, ok := v.Any().(error); ok {
			m[prefix+a.Key] = err.Error()
		} else {
			m[prefix+a.Key] = v.Any()
		}
	}
}
