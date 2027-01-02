package server

import (
	"net/http"
	"testing"

	"castrarium/internal/netcfg"
)

func TestNetworkSettings(t *testing.T) {
	e := setup(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "login", o.login("owner@example.com", "owner-password"), 200)
	defer netcfg.Set(netcfg.Config{TimeoutMs: 10000, MaxTTLms: -1})
	code, got := o.do("GET", "/api/v1/settings/network", nil)
	want(t, "get", code, 200)
	if got["apiRequestTimeout"] != float64(10000) || got["csrfProtection"] != false {
		t.Fatalf("defaults: %v", got)
	}
	body := map[string]any{"trustProxy": true, "csrfProtection": true, "forceIpv4First": true, "apiRequestTimeout": 5000,
		"dnsCache": map[string]any{"enabled": true, "forceMinTtl": 2000, "forceMaxTtl": 9000},
		"proxy": map[string]any{"enabled": true, "hostname": "px.example", "port": 3128, "useSsl": false, "user": "bob", "password": "s3cret",
			"bypassFilter": "*.corp.test", "bypassLocalAddresses": true}}
	code, got = o.do("POST", "/api/v1/settings/network", body)
	want(t, "save", code, 200)
	px, _ := got["proxy"].(map[string]any)
	if px["password"] != "" || px["passwordSet"] != true || got["trustProxy"] != true {
		t.Fatalf("saved view: %v", got)
	}
	r, _ := http.NewRequest("GET", "https://example.com/", nil)
	if u, _ := netcfg.ProxyFunc(r); u == nil || u.String() != "http://bob:s3cret@px.example:3128" {
		t.Fatalf("proxy not applied: %v", u)
	}
	// saving again without a password keeps the stored one
	body["proxy"].(map[string]any)["password"] = ""
	want(t, "resave", firstOf(o.do("POST", "/api/v1/settings/network", body)), 200)
	if u, _ := netcfg.ProxyFunc(r); u == nil || u.User.String() != "bob:s3cret" {
		t.Fatalf("password lost: %v", u)
	}
	// bad input
	body["proxy"].(map[string]any)["port"] = 70000
	want(t, "bad port", firstOf(o.do("POST", "/api/v1/settings/network", body)), 400)
	body["proxy"].(map[string]any)["port"] = 3128
	body["apiRequestTimeout"] = -1
	want(t, "bad timeout", firstOf(o.do("POST", "/api/v1/settings/network", body)), 400)
	// not for people without the settings permission
	u := e.client()
	code, _ = u.do("GET", "/api/v1/settings/network", nil)
	if code != 401 && code != 403 {
		t.Fatalf("anonymous read: %d", code)
	}
}

func firstOf(code int, _ map[string]any) int { return code }

// CSRF Protection makes API-key access read-only.
func TestCSRFProtectionKeyReadOnly(t *testing.T) {
	e := setup(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "login", o.login("owner@example.com", "owner-password"), 200)
	_, out := o.do("POST", "/api/v1/settings/main/regenerate", nil)
	key := out["apiKey"].(string)
	anon := e.client()
	n := map[string]any{"apiRequestTimeout": 10000, "csrfProtection": true, "dnsCache": map[string]any{"enabled": false},
		"proxy": map[string]any{"port": 8080, "bypassLocalAddresses": true}}
	want(t, "save", firstOf(o.do("POST", "/api/v1/settings/network", n)), 200)
	want(t, "key read", firstOf(anon.do("GET", "/api/v1/settings/network", nil, "X-API-Key", key)), 200)
	want(t, "key write refused", firstOf(anon.do("POST", "/api/v1/settings/network", n, "X-API-Key", key)), 403)
	n["csrfProtection"] = false
	want(t, "off again", firstOf(o.do("POST", "/api/v1/settings/network", n)), 200)
	want(t, "key write allowed", firstOf(anon.do("POST", "/api/v1/settings/network", n, "X-API-Key", key)), 200)
}
