package netcfg

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func req(u string) *http.Request { r, _ := http.NewRequest("GET", u, nil); return r }

func TestProxyFuncBypass(t *testing.T) {
	Set(Config{Proxy: Proxy{Enabled: true, Host: "px.example", Port: 3128, User: "u", Password: "p", Bypass: "internal.test, *.corp.test", BypassLocal: true}})
	defer Set(Config{TimeoutMs: 10000, MaxTTLms: -1})
	cases := map[string]bool{ // true = goes through the proxy
		"https://api.themoviedb.org/3/x": true,
		"http://192.168.1.5/x":           false,
		"http://localhost:8096/x":        false,
		"http://jellyfin/x":              false,
		"http://internal.test/x":         false,
		"http://a.corp.test/x":           false,
		"http://corp.test/x":             true,
		"http://8.8.8.8/x":               true,
	}
	for u, via := range cases {
		p, _ := ProxyFunc(req(u))
		if (p != nil) != via {
			t.Errorf("%s: proxy=%v want %v", u, p != nil, via)
		}
	}
	p, _ := ProxyFunc(req("https://example.com/"))
	if p.String() != "http://u:p@px.example:3128" {
		t.Fatalf("got %s", p)
	}
	Set(Config{Proxy: Proxy{Enabled: false, Host: "px.example", Port: 3128}})
	if p, _ := ProxyFunc(req("https://example.com/")); p != nil {
		t.Fatal("proxy used while off")
	}
}

func TestTTL(t *testing.T) {
	if ttl(Config{MaxTTLms: -1}) != 60*time.Second {
		t.Fatal("default")
	}
	if ttl(Config{MinTTLms: 5000, MaxTTLms: -1}) != 5*time.Second {
		t.Fatal("min")
	}
	if ttl(Config{MinTTLms: 5000, MaxTTLms: 1000}) != time.Second {
		t.Fatal("max cap")
	}
}

func TestWithTimeout(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(2 * time.Second):
		case <-r.Context().Done():
		}
	}))
	defer slow.Close()
	defer Set(Config{TimeoutMs: 10000, MaxTTLms: -1})
	c := &http.Client{Transport: WithTimeout(http.DefaultTransport)}
	Set(Config{TimeoutMs: 100, MaxTTLms: -1})
	start := time.Now()
	if _, err := c.Get(slow.URL); err == nil || time.Since(start) > time.Second {
		t.Fatalf("not cut off: %v after %v", err, time.Since(start))
	}
}
