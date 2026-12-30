package server

import (
	"fmt"
	"testing"

	"castrarium/internal/auth"
)

// The user pages: search, sort, the email rules, the permissions routes and unlinking.
func TestUsersPagesAPI(t *testing.T) {
	e := setup(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)

	mk := func(email, name string) int {
		code, out := o.do("POST", "/api/v1/user", map[string]string{"email": email, "username": name, "password": "password-123"})
		want(t, "create "+email, code, 201)
		return int(out["id"].(float64))
	}
	ann := mk("ann@example.com", "Ann")
	bob := mk("bob@example.com", "Bob")
	mk("zed@example.com", "")

	names := func(path string) []string {
		code, out := o.do("GET", path, nil)
		want(t, path, code, 200)
		var got []string
		for _, r := range out["results"].([]any) {
			got = append(got, r.(map[string]any)["displayName"].(string))
		}
		return got
	}
	eq := func(what string, got []string, exp ...string) {
		t.Helper()
		if fmt.Sprint(got) != fmt.Sprint(exp) {
			t.Fatalf("%s: got %v, want %v", what, got, exp)
		}
	}

	eq("name asc", names("/api/v1/user?sort=displayname"), "Ann", "Bob", "owner@example.com", "zed@example.com")
	eq("name desc", names("/api/v1/user?sort=displayname&sortDirection=desc"), "zed@example.com", "owner@example.com", "Bob", "Ann")
	eq("search by email", names("/api/v1/user?q=BOB@"), "Bob")
	eq("search by name", names("/api/v1/user?q=ann"), "Ann")
	eq("search treats % literally", names("/api/v1/user?q=%25"))
	eq("role puts the owner first", names("/api/v1/user?sort=role")[:1], "owner@example.com")
	eq("created is oldest first", names("/api/v1/user?sort=created")[:1], "owner@example.com")
	code, out := o.do("GET", "/api/v1/user?take=2&skip=2", nil)
	want(t, "page 2", code, 200)
	pi := out["pageInfo"].(map[string]any)
	if pi["pages"].(float64) != 2 || pi["page"].(float64) != 2 || pi["results"].(float64) != 4 {
		t.Fatalf("page info: %v", pi)
	}
	if out["results"].([]any)[0].(map[string]any)["requestCount"].(float64) != 0 {
		t.Fatal("requestCount should be 0")
	}

	// email rules on the settings route
	path := fmt.Sprintf("/api/v1/user/%d/settings/main", ann)
	code, res := o.do("POST", path, map[string]any{"username": "Annie", "email": "bob@example.com"})
	want(t, "email taken", code, 400)
	if res["error"] != "INVALID_EMAIL" {
		t.Fatalf("want INVALID_EMAIL, got %v", res)
	}
	_, kept := o.do("GET", fmt.Sprintf("/api/v1/user/%d", ann), nil)
	if kept["displayName"] != "Ann" {
		t.Fatalf("a refused address must not change the name, got %v", kept["displayName"])
	}
	code, _ = o.do("POST", path, map[string]any{"username": "Annie", "email": "not-an-email"})
	want(t, "bad email", code, 400)
	code, res = o.do("POST", path, map[string]any{"username": "Annie", "email": "Annie@Example.com", "watchlistSyncMovies": true})
	want(t, "save", code, 200)
	if res["watchlistSyncMovies"] != true {
		t.Fatalf("watchlist flag not saved: %v", res)
	}
	_, got := o.do("GET", fmt.Sprintf("/api/v1/user/%d", ann), nil)
	if got["email"] != "annie@example.com" || got["displayName"] != "Annie" {
		t.Fatalf("saved user: %v", got)
	}
	code, _ = o.do("POST", path, map[string]any{"username": "Annie", "email": ""})
	want(t, "empty email keeps the old one", code, 200)
	_, got = o.do("GET", fmt.Sprintf("/api/v1/user/%d", ann), nil)
	if got["email"] != "annie@example.com" {
		t.Fatalf("empty email changed the address: %v", got["email"])
	}

	// permissions routes
	pp := fmt.Sprintf("/api/v1/user/%d/settings/permissions", bob)
	code, res = o.do("POST", pp, map[string]any{"permissions": int64(auth.Request | auth.RequestMovie), "bogus": 1})
	want(t, "set permissions", code, 200)
	code, res = o.do("GET", pp, nil)
	want(t, "get permissions", code, 200)
	if int64(res["permissions"].(float64)) != int64(auth.Request|auth.RequestMovie) {
		t.Fatalf("permissions: %v", res)
	}
	code, _ = o.do("POST", "/api/v1/user/1/settings/permissions", map[string]any{"permissions": 32})
	want(t, "the owner's permissions are fixed", code, 403)
	b := e.client()
	want(t, "bob login", b.login("bob@example.com", "password-123"), 200)
	code, _ = b.do("GET", pp, nil)
	want(t, "plain user cannot read permissions", code, 403)
	code, _ = b.do("POST", fmt.Sprintf("/api/v1/user/%d/settings/permissions", ann), map[string]any{"permissions": 2})
	want(t, "plain user cannot grant", code, 403)

	// unlinking: the owner cannot, a user without a password cannot, a user with one can
	code, _ = o.do("DELETE", "/api/v1/user/1/settings/linked-accounts/plex", nil)
	want(t, "owner unlink", code, 400)
	code, _ = o.do("DELETE", fmt.Sprintf("/api/v1/user/%d/settings/linked-accounts/nope", bob), nil)
	want(t, "unknown provider", code, 404)
	code, _ = o.do("DELETE", fmt.Sprintf("/api/v1/user/%d/settings/linked-accounts/plex", bob), nil)
	want(t, "unlink", code, 204)
}
