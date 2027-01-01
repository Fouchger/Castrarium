package server

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"castrarium/internal/auth"
)

func TestParseReleaseAndNewer(t *testing.T) {
	for body, want := range map[string]string{"version=0.0.3\nsource=abc\n": "0.0.3", "source=x\r\nversion=1.20.3\r\n": "1.20.3"} {
		if v, err := parseRelease(body); err != nil || v != want {
			t.Fatalf("%q: %q %v", body, v, err)
		}
	}
	for _, bad := range []string{"", "source=abc", "version=latest", "version=1.2", "version=1.2.3; rm -rf /", "version=1.2.3-rc1", "version=v1.2.3", "version=1.2.3.4"} {
		if v, err := parseRelease(bad); err == nil {
			t.Fatalf("%q must be refused, got %q", bad, v)
		}
	}
	for _, c := range []struct {
		cur, latest string
		want        bool
	}{{"0.0.3", "0.0.4", true}, {"0.0.9", "0.0.10", true}, {"0.9.0", "1.0.0", true}, {"0.0.3", "0.0.3", false}, {"0.1.0", "0.0.9", false},
		{"dev", "9.9.9", false}, {"dev-abc1234", "9.9.9", false}, {"0.0.3", "latest", false}} {
		if got := newerVersion(c.cur, c.latest); got != c.want {
			t.Fatalf("%s vs %s: %v", c.cur, c.latest, got)
		}
	}
}

func TestUpdateNotice(t *testing.T) {
	var hits atomic.Int32
	var ua atomic.Value
	answer := atomic.Value{}
	answer.Store("version=0.2.0\nsource=abc\n")
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		ua.Store(r.Header.Get("User-Agent"))
		if answer.Load().(string) == "down" {
			http.Error(w, "no", http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(answer.Load().(string)))
	}))
	defer up.Close()

	e := setupWith(t, func(o *Options) { o.UpdateURL = up.URL; o.CurrentVersion = "0.1.0" })
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	viewer, _ := e.member(t, o, "viewer@example.com", auth.Vote)

	code, _ := viewer.do("GET", "/api/v1/system/update", nil)
	want(t, "a member without ManageSettings sees nothing", code, 403)
	code, _ = viewer.do("PUT", "/api/v1/system/update", map[string]any{"enabled": false})
	want(t, "and cannot change it", code, 403)
	if hits.Load() != 0 {
		t.Fatal("a refused request must not reach GitHub")
	}

	code, d := o.do("GET", "/api/v1/system/update", nil)
	want(t, "get", code, 200)
	if d["available"] != true || d["latest"] != "0.2.0" || d["current"] != "0.1.0" || d["enabled"] != true ||
		d["notesUrl"] != "https://github.com/Fouchger/Castrarium/releases/tag/0.2.0" {
		t.Fatalf("notice: %v", d)
	}
	if ua.Load() != "Castrarium/0.1.0" {
		t.Fatalf("user agent: %v", ua.Load())
	}
	// cached: asking again, even with refresh, inside the retry time does not ask GitHub again
	o.do("GET", "/api/v1/system/update?refresh=1", nil)
	o.do("GET", "/api/v1/system/update", nil)
	if hits.Load() != 1 {
		t.Fatalf("requests: %d", hits.Load())
	}

	// turned off in the setting: nothing shown, and the answer is still a normal one
	code, d = o.do("PUT", "/api/v1/system/update", map[string]any{"enabled": false})
	want(t, "off", code, 200)
	if d["enabled"] != false || d["available"] != nil || d["latest"] != nil {
		t.Fatalf("off: %v", d)
	}
	code, d = o.do("PUT", "/api/v1/system/update", map[string]any{"enabled": true})
	want(t, "on", code, 200)
	if d["enabled"] != true || d["available"] != true {
		t.Fatalf("on: %v", d)
	}
	code, _ = o.do("PUT", "/api/v1/system/update", map[string]any{})
	want(t, "needs enabled", code, 400)
}

func TestUpdateNoticeQuiet(t *testing.T) {
	var hits atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Error(w, "down", http.StatusBadGateway)
	}))
	defer up.Close()
	cases := []struct {
		name    string
		tweak   func(*Options)
		enabled bool
		asks    bool
	}{
		{"a dev build asks nothing and shows nothing", func(o *Options) { o.CurrentVersion = "dev-abc1234" }, true, false},
		{"turned off by the environment", func(o *Options) { o.CurrentVersion = "0.1.0"; o.UpdateCheckOff = true }, false, false},
		{"GitHub unreachable shows nothing and does not fail", func(o *Options) { o.CurrentVersion = "0.1.0" }, true, true},
	}
	for _, c := range cases {
		hits.Store(0)
		e := setupWith(t, func(o *Options) { o.UpdateURL = up.URL; c.tweak(o) })
		e.owner("owner@example.com", "owner-password")
		o := e.client()
		want(t, "login", o.login("owner@example.com", "owner-password"), 200)
		code, d := o.do("GET", "/api/v1/system/update?refresh=1", nil)
		want(t, c.name, code, 200)
		if d["enabled"] != c.enabled || d["available"] != nil || d["latest"] != nil {
			t.Fatalf("%s: %v", c.name, d)
		}
		if (hits.Load() > 0) != c.asks {
			t.Fatalf("%s: requests %d", c.name, hits.Load())
		}
		if c.asks && d["failed"] != true {
			t.Fatalf("%s: failure not reported: %v", c.name, d)
		}
	}
}
