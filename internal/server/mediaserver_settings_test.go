package server

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"castrarium/internal/auth"
)

// The extra Jellyfin/Emby fields, renewing the sign-in, and Tautulli: admin only, and keys are only ever written.
func TestJellyfinSettingsExtrasAndResignin(t *testing.T) {
	e := setup(t)
	jf := newStub(t)
	owner := firstRun(t, e, jf)

	b := jf.addr()
	b["externalUrl"], b["forgotPasswordUrl"] = "https://jf.example.com/", "https://jf.example.com/web/#/forgotpassword"
	code, s := owner.do("POST", "/api/v1/settings/jellyfin", b)
	want(t, "save extras", code, 200)
	if s["externalUrl"] != "https://jf.example.com" || s["forgotPasswordUrl"] != "https://jf.example.com/web/#/forgotpassword" {
		t.Fatalf("saved = %v", s)
	}
	// a field that is left out keeps its value; an address that is not http(s) is refused
	code, s = owner.do("POST", "/api/v1/settings/jellyfin", jf.addr())
	want(t, "save without extras", code, 200)
	if s["externalUrl"] != "https://jf.example.com" {
		t.Fatalf("external URL lost: %v", s)
	}
	b = jf.addr()
	b["externalUrl"] = "ftp://x"
	code, _ = owner.do("POST", "/api/v1/settings/jellyfin", b)
	want(t, "bad external url", code, 400)
	b["externalUrl"] = ""
	code, s = owner.do("POST", "/api/v1/settings/jellyfin", b)
	want(t, "clear", code, 200)
	if s["externalUrl"] != "" {
		t.Fatalf("not cleared: %v", s)
	}

	// a replacement API key is proven before it is kept, and never sent back
	b = jf.addr()
	b["apiKey"] = "not-the-right-key-1234"
	code, _ = owner.do("POST", "/api/v1/settings/jellyfin", b)
	if code != 403 {
		t.Fatalf("a key the server does not accept must be refused with 403, got %d", code)
	}
	b["apiKey"] = stubAPIKey
	code, s = owner.do("POST", "/api/v1/settings/jellyfin", b)
	want(t, "good key", code, 200)
	if strings.Contains(toJSON(s), stubAPIKey) {
		t.Fatal("the API key must never be returned")
	}
	code, s = owner.do("GET", "/api/v1/settings/jellyfin", nil)
	want(t, "get", code, 200)
	if strings.Contains(toJSON(s), stubAPIKey) || s["apiKeySet"] != true {
		t.Fatalf("get = %v", s)
	}

	// signing in again: an administrator is needed, the password must be right
	code, m := owner.do("POST", "/api/v1/settings/jellyfin/signin", map[string]any{"username": "bob", "password": "bobpw1234"})
	want(t, "not an admin", code, 403)
	if errOf(m) != "NOT_ADMIN" {
		t.Fatalf("error = %v", m)
	}
	code, _ = owner.do("POST", "/api/v1/settings/jellyfin/signin", map[string]any{"username": "admin", "password": "wrong"})
	want(t, "wrong password", code, 403)
	code, s = owner.do("POST", "/api/v1/settings/jellyfin/signin", map[string]any{"username": "admin", "password": "adminpw"})
	want(t, "sign in again", code, 200)
	if strings.Contains(toJSON(s), stubAPIKey) || s["apiKeySet"] != true {
		t.Fatalf("signin = %v", s)
	}

	// people who are not administrators cannot use any of it
	bob := e.client()
	want(t, "bob signs in", firstCode(bob.do("POST", "/api/v1/auth/jellyfin", map[string]any{"username": "bob", "password": "bobpw1234"})), 200)
	for _, p := range []string{"/api/v1/settings/jellyfin/signin"} {
		code, _ = bob.do("POST", p, map[string]any{"username": "admin", "password": "adminpw"})
		want(t, "plain user "+p, code, 403)
	}
	code, _ = bob.do("GET", "/api/v1/settings/tautulli", nil)
	want(t, "plain user tautulli", code, 403)
	code, _ = bob.do("POST", "/api/v1/settings/tautulli", map[string]any{})
	want(t, "plain user tautulli save", code, 403)
}

func TestTautulliSettings(t *testing.T) {
	e := setup(t)
	jf := newStub(t)
	owner := firstRun(t, e, jf)

	var calls int
	taut := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/tautulli/api/v2" || r.URL.Query().Get("cmd") != "get_server_info" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("apikey") != "taut-key-1234" {
			_ = json.NewEncoder(w).Encode(map[string]any{"response": map[string]any{"result": "error", "message": "Invalid apikey"}})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"response": map[string]any{"result": "success"}})
	}))
	defer taut.Close()
	host, port, _ := net.SplitHostPort(strings.TrimPrefix(taut.URL, "http://"))
	p, _ := strconv.Atoi(port)
	body := func(key string) map[string]any {
		return map[string]any{"hostname": host, "port": p, "useSsl": false, "urlBase": "/tautulli", "externalUrl": "https://t.example.com/", "apiKey": key}
	}

	code, s := owner.do("GET", "/api/v1/settings/tautulli", nil)
	want(t, "empty", code, 200)
	if s["hostname"] != "" || s["apiKeySet"] != false {
		t.Fatalf("empty = %v", s)
	}
	code, m := owner.do("POST", "/api/v1/settings/tautulli", body("wrong-key-1234"))
	want(t, "wrong key", code, 403)
	if errOf(m) != "INVALID_AUTH_TOKEN" {
		t.Fatalf("error = %v", m)
	}
	bad := body("taut-key-1234")
	bad["urlBase"] = "tautulli"
	code, _ = owner.do("POST", "/api/v1/settings/tautulli", bad)
	want(t, "url base needs a slash", code, 400)
	bad = body("taut-key-1234")
	bad["port"] = 0
	code, _ = owner.do("POST", "/api/v1/settings/tautulli", bad)
	want(t, "port", code, 400)
	code, _ = owner.do("POST", "/api/v1/settings/tautulli", body(""))
	want(t, "a key is needed the first time", code, 400)

	code, s = owner.do("POST", "/api/v1/settings/tautulli", body("taut-key-1234"))
	want(t, "save", code, 200)
	if s["externalUrl"] != "https://t.example.com" || s["apiKeySet"] != true || strings.Contains(toJSON(s), "taut-key-1234") {
		t.Fatalf("saved = %v", s)
	}
	// with no new key the stored one is used (and proven again)
	code, s = owner.do("POST", "/api/v1/settings/tautulli", body(""))
	want(t, "keep key", code, 200)
	if s["apiKeySet"] != true {
		t.Fatalf("key lost: %v", s)
	}
	// a server that is not there
	gone := body("taut-key-1234")
	gone["port"] = 1
	code, m = owner.do("POST", "/api/v1/settings/tautulli", gone)
	want(t, "unreachable", code, 502)
	if errOf(m) != "CONNECTION_ERROR" {
		t.Fatalf("error = %v", m)
	}
	code, _ = owner.do("DELETE", "/api/v1/settings/tautulli", nil)
	want(t, "remove", code, 200)
	code, s = owner.do("GET", "/api/v1/settings/tautulli", nil)
	if code != 200 || s["hostname"] != "" || s["apiKeySet"] != false {
		t.Fatalf("after remove = %v", s)
	}
	_ = auth.Admin
}

func toJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

func firstCode(code int, _ map[string]any) int { return code }
