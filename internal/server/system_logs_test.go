package server

import (
	"log/slog"
	"strings"
	"testing"

	"castrarium/internal/auth"
	"castrarium/internal/logbuf"
)

func TestSystemLogs(t *testing.T) {
	buf := logbuf.New(200)
	l := slog.New(buf.Handler(slog.NewJSONHandler(&strings.Builder{}, nil)))
	for i := 0; i < 30; i++ {
		l.Info("scan: finished a folder", "n", i)
	}
	l.Warn("downloads: the downloader did not answer", "password", "hunter2", "url", "http://h/?apikey=SECRET")
	l.Error("boom")
	e := setupWith(t, func(o *Options) { o.Logs = buf })
	o := e.admin(t)
	plain, _ := e.member(t, o, "logplain@example.com", auth.Request|auth.ManageSettings)

	code, _ := plain.do("GET", "/api/v1/system/logs", nil)
	want(t, "only admins read the log", code, 403)
	code, page := o.do("GET", "/api/v1/system/logs", nil)
	want(t, "logs", code, 200)
	res := page["results"].([]any)
	pi := page["pageInfo"].(map[string]any)
	if len(res) != 25 || pi["results"].(float64) != 32 || pi["pages"].(float64) != 2 || pi["pageSize"].(float64) != 25 || pi["page"].(float64) != 1 {
		t.Fatalf("page 1: %d %v", len(res), pi)
	}
	first := res[0].(map[string]any)
	if first["level"] != "error" || first["message"] != "boom" || first["label"] != "App" || first["timestamp"] == "" {
		t.Fatalf("newest first: %v", first)
	}
	_, p2 := o.do("GET", "/api/v1/system/logs?take=25&skip=25", nil)
	if len(p2["results"].([]any)) != 7 || p2["pageInfo"].(map[string]any)["page"].(float64) != 2 {
		t.Fatalf("page 2: %v", p2["pageInfo"])
	}
	_, warns := o.do("GET", "/api/v1/system/logs?filter=warn", nil)
	w := warns["results"].([]any)
	if len(w) != 1 {
		t.Fatalf("warn filter: %v", warns)
	}
	wm := w[0].(map[string]any)
	dump := wm["message"].(string) + strings.ReplaceAll(strings.TrimSpace(toJSON(wm["data"])), "\n", "")
	if strings.Contains(dump, "hunter2") || strings.Contains(dump, "SECRET") || wm["label"] != "downloads" {
		t.Fatalf("secrets or label: %v", wm)
	}
	_, found := o.do("GET", "/api/v1/system/logs?search=boom", nil)
	if found["pageInfo"].(map[string]any)["results"].(float64) != 1 {
		t.Fatalf("search: %v", found["pageInfo"])
	}
	code, _ = o.do("GET", "/api/v1/system/logs?filter=loud", nil)
	want(t, "unknown filter", code, 400)
}
