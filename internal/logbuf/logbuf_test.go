package logbuf

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

func TestBufferKeepsTheLastEntriesNewestFirst(t *testing.T) {
	b := New(100)
	l := slog.New(b.Handler(slog.NewJSONHandler(&bytes.Buffer{}, nil)))
	for i := 0; i < 130; i++ {
		l.Info(fmt.Sprintf("line %d", i))
	}
	all := b.Entries("all", "")
	if len(all) != 100 || all[0].Message != "line 129" || all[99].Message != "line 30" {
		t.Fatalf("ring: %d first %q last %q", len(all), all[0].Message, all[len(all)-1].Message)
	}
}

func TestLevelsLabelsAndSearch(t *testing.T) {
	var out bytes.Buffer
	b := New(100)
	l := slog.New(b.Handler(slog.NewJSONHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug})))
	l.Debug("scan: started")
	l.Warn("downloads: could not write history", "id", 7)
	l.Error("something broke", "label", "Jobs")
	if n := len(b.Entries("warn", "")); n != 1 {
		t.Fatalf("warn: %d", n)
	}
	e := b.Entries("all", "history")
	if len(e) != 1 || e[0].Label != "downloads" || e[0].Message != "could not write history" || e[0].Data["id"] != int64(7) {
		t.Fatalf("label: %+v", e)
	}
	if e := b.Entries("error", ""); len(e) != 1 || e[0].Label != "Jobs" {
		t.Fatalf("explicit label: %+v", e)
	}
	if !strings.Contains(out.String(), "could not write history") {
		t.Fatal("the entry must still reach the real handler")
	}
}

func TestSecretsNeverGetIn(t *testing.T) {
	b := New(100)
	l := slog.New(b.Handler(slog.NewJSONHandler(&bytes.Buffer{}, nil))).With("apiKey", "abc123")
	l.Info("request to http://user:hunter2@host/x?apikey=SECRET1&q=1 failed", "password", "p", "url", "https://h/?token=T0K&x=1", "n", 3)
	e := b.Entries("all", "")[0]
	dump := e.Message + fmt.Sprint(e.Data)
	for _, s := range []string{"hunter2", "SECRET1", "abc123", "T0K"} {
		if strings.Contains(dump, s) {
			t.Fatalf("%q leaked: %s", s, dump)
		}
	}
	if e.Data["password"] != redacted || e.Data["apiKey"] != redacted || e.Data["n"] != int64(3) || !strings.Contains(e.Message, "q=1") {
		t.Fatalf("data: %+v %q", e.Data, e.Message)
	}
}
