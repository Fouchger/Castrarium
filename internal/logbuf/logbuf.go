// Package logbuf keeps the most recent log entries in memory so System > Logs can show them (issue #360). It wraps the
// real slog handler: everything still goes to standard output (the container log) as before. Secrets never get in: values
// under secret-looking keys, and passwords, tokens and keys inside strings, are replaced before an entry is stored.
package logbuf

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Entry is one log line as the page shows it.
type Entry struct {
	Time    time.Time
	Level   string // debug, info, warn, error
	Label   string
	Message string
	Data    map[string]any
}

// Buffer is a fixed-size ring of entries, safe for concurrent use.
type Buffer struct {
	mu      sync.Mutex
	entries []Entry
	next    int
	full    bool
}

// New makes a buffer that keeps the last size entries (at least 100).
func New(size int) *Buffer {
	if size < 100 {
		size = 100
	}
	return &Buffer{entries: make([]Entry, size)}
}

func (b *Buffer) add(e Entry) {
	b.mu.Lock()
	b.entries[b.next] = e
	b.next++
	if b.next == len(b.entries) {
		b.next, b.full = 0, true
	}
	b.mu.Unlock()
}

// Entries returns the stored entries newest first, for a level ("" or "all" for every level) and a search text (case
// insensitive, matched in the message and the label).
func (b *Buffer) Entries(level, search string) []Entry {
	level = strings.ToLower(level)
	search = strings.ToLower(strings.TrimSpace(search))
	b.mu.Lock()
	n := b.next
	if b.full {
		n = len(b.entries)
	}
	all := make([]Entry, 0, n)
	for i := 1; i <= n; i++ {
		idx := (b.next - i + len(b.entries)) % len(b.entries)
		all = append(all, b.entries[idx])
	}
	b.mu.Unlock()
	out := all[:0]
	for _, e := range all {
		if level != "" && level != "all" && e.Level != level {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(e.Message), search) && !strings.Contains(strings.ToLower(e.Label), search) {
			continue
		}
		out = append(out, e)
	}
	return out
}

var (
	secretKey = regexp.MustCompile(`(?i)pass|secret|token|key|cookie|authorization|credential|session|csrf|private`)
	// name=value pairs and user:password@host inside a string
	secretPair = regexp.MustCompile(`(?i)\b(api[-_]?key|apikey|token|password|passwd|passkey|secret|authorization|cookie|sid)(["']?\s*[=:]\s*)("[^"]*"|'[^']*'|[^&\s,;"']+)`)
	urlAuth    = regexp.MustCompile(`(://[^/\s:@]+:)[^@\s/]+@`)
)

const redacted = "[redacted]"

// Clean removes secrets from a string.
func Clean(s string) string {
	s = secretPair.ReplaceAllString(s, "${1}${2}"+redacted)
	return urlAuth.ReplaceAllString(s, "${1}"+redacted+"@")
}

func cleanValue(key string, v slog.Value) any {
	if secretKey.MatchString(key) {
		return redacted
	}
	v = v.Resolve()
	switch v.Kind() {
	case slog.KindString:
		return Clean(v.String())
	case slog.KindInt64:
		return v.Int64()
	case slog.KindUint64:
		return v.Uint64()
	case slog.KindFloat64:
		return v.Float64()
	case slog.KindBool:
		return v.Bool()
	case slog.KindDuration:
		return v.Duration().String()
	case slog.KindTime:
		return v.Time().Format(time.RFC3339)
	case slog.KindGroup:
		m := map[string]any{}
		for _, a := range v.Group() {
			m[a.Key] = cleanValue(a.Key, a.Value)
		}
		return m
	}
	return Clean(fmt.Sprint(v.Any()))
}

type handler struct {
	next  slog.Handler
	buf   *Buffer
	attrs []slog.Attr
	group string
}

// Handler wraps next: every record is stored in the buffer and then passed on.
func (b *Buffer) Handler(next slog.Handler) slog.Handler { return &handler{next: next, buf: b} }

func (h *handler) Enabled(ctx context.Context, l slog.Level) bool { return h.next.Enabled(ctx, l) }

func (h *handler) Handle(ctx context.Context, r slog.Record) error {
	data := map[string]any{}
	label := ""
	put := func(a slog.Attr) {
		key := a.Key
		if h.group != "" {
			key = h.group + "." + key
		}
		if (a.Key == "label" || a.Key == "component") && a.Value.Kind() == slog.KindString {
			label = a.Value.String()
			return
		}
		data[key] = cleanValue(a.Key, a.Value)
	}
	for _, a := range h.attrs {
		put(a)
	}
	r.Attrs(func(a slog.Attr) bool { put(a); return true })
	msg := r.Message
	if label == "" {
		// "downloads: could not write history" is labelled "downloads"
		if i := strings.Index(msg, ": "); i > 0 && i <= 24 && !strings.Contains(msg[:i], " ") {
			label, msg = msg[:i], msg[i+2:]
		} else {
			label = "App"
		}
	}
	level := strings.ToLower(r.Level.String())
	switch {
	case r.Level < slog.LevelInfo:
		level = "debug"
	case r.Level < slog.LevelWarn:
		level = "info"
	case r.Level < slog.LevelError:
		level = "warn"
	default:
		level = "error"
	}
	h.buf.add(Entry{Time: r.Time, Level: level, Label: label, Message: Clean(msg), Data: data})
	return h.next.Handle(ctx, r)
}

func (h *handler) WithAttrs(as []slog.Attr) slog.Handler {
	c := *h
	c.next = h.next.WithAttrs(as)
	c.attrs = append(append([]slog.Attr{}, h.attrs...), as...)
	return &c
}

func (h *handler) WithGroup(name string) slog.Handler {
	c := *h
	c.next = h.next.WithGroup(name)
	if c.group != "" {
		name = c.group + "." + name
	}
	c.group = name
	return &c
}
