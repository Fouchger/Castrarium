package server

import (
	"testing"

	"castrarium/internal/auth"
)

// Request limits: the global limit, a user's own override, the quota route and who is exempt.
func TestRequestQuota(t *testing.T) {
	e := setupTitles(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	ann, annID := e.member(t, o, "ann@example.com", auth.Request)
	mgr, _ := e.member(t, o, "mgr@example.com", auth.Request|auth.ManageRequests)

	num := func(m map[string]any, path ...string) float64 {
		t.Helper()
		var cur any = m
		for _, p := range path {
			cur = cur.(map[string]any)[p]
		}
		if cur == nil {
			return -1
		}
		return cur.(float64)
	}

	// No limit to begin with.
	code, q := ann.do("GET", "/api/v1/user/"+itoa(int(annID))+"/quota", nil)
	want(t, "quota", code, 200)
	if num(q, "movie", "limit") != 0 || q["movie"].(map[string]any)["restricted"] != false {
		t.Fatalf("expected no limit: %v", q)
	}

	// Global limit: 1 movie per 7 days, 2 seasons.
	code, _ = o.do("POST", "/api/v1/settings/main", map[string]any{"defaultQuotas": map[string]any{"movie": map[string]int{"limit": 1, "days": 7}, "tv": map[string]int{"limit": 2, "days": 7}}})
	want(t, "save global limits", code, 200)
	code, _ = o.do("POST", "/api/v1/settings/main", map[string]any{"defaultQuotas": map[string]any{"movie": map[string]int{"limit": 101, "days": 7}}})
	want(t, "limit above 100", code, 400)

	code, _ = ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 7})
	want(t, "first movie", code, 201)
	code, q = ann.do("GET", "/api/v1/user/"+itoa(int(annID))+"/quota", nil)
	want(t, "quota after one", code, 200)
	if num(q, "movie", "remaining") != 0 || q["movie"].(map[string]any)["restricted"] != true || num(q, "movie", "used") != 1 {
		t.Fatalf("movie quota: %v", q)
	}
	code, out := ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 8})
	want(t, "second movie is refused", code, 403)
	if out["message"] != "Movie Quota exceeded." && out["error"] != "Movie Quota exceeded." {
		t.Fatalf("message: %v", out)
	}
	// Someone who manages requests may bypass, but the bypass is refused for a user who may not.
	code, _ = ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 8, "ignoreQuota": true})
	want(t, "bypass without permission", code, 403)

	// Series: three seasons do not fit in two; two do.
	code, _ = ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "tv", "mediaId": 20, "seasons": []int{1, 2, 3}})
	want(t, "three seasons over the limit", code, 403)
	code, _ = ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "tv", "mediaId": 20, "seasons": []int{1, 2}})
	want(t, "two seasons", code, 201)

	// A declined request stops counting.
	code, list := o.do("GET", "/api/v1/request?filter=all&take=50", nil)
	want(t, "list", code, 200)
	for _, r := range list["results"].([]any) {
		m := r.(map[string]any)
		if m["type"] == "movie" {
			code, _ = o.do("POST", "/api/v1/request/"+itoa(int(m["id"].(float64)))+"/decline", nil)
			want(t, "decline", code, 200)
		}
	}
	code, _ = ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 8})
	want(t, "movie after decline", code, 201)

	// The user's own override: 5 movies. Only someone who manages users may set it.
	code, _ = ann.do("POST", "/api/v1/user/"+itoa(int(annID))+"/settings/main", map[string]any{"email": "ann@example.com", "movieQuotaLimit": 5, "movieQuotaDays": 3})
	want(t, "own save", code, 200)
	code, s := o.do("GET", "/api/v1/user/"+itoa(int(annID))+"/settings/main", nil)
	want(t, "settings", code, 200)
	if s["movieQuotaLimit"] != nil {
		t.Fatalf("a user must not set their own limit: %v", s)
	}
	code, s = o.do("POST", "/api/v1/user/"+itoa(int(annID))+"/settings/main", map[string]any{"email": "ann@example.com", "movieQuotaLimit": 5, "movieQuotaDays": 3})
	want(t, "admin save", code, 200)
	if num(s, "movieQuotaLimit") != 5 || num(s, "globalMovieQuotaLimit") != 1 || num(s, "globalMovieQuotaDays") != 7 {
		t.Fatalf("settings after admin save: %v", s)
	}
	code, q = ann.do("GET", "/api/v1/user/"+itoa(int(annID))+"/quota", nil)
	want(t, "quota override", code, 200)
	if num(q, "movie", "limit") != 5 || num(q, "movie", "days") != 3 || num(q, "movie", "remaining") != 4 {
		t.Fatalf("override quota: %v", q)
	}

	// Someone who manages users has no limit, and the quota of another user is for managers only.
	code, q = o.do("GET", "/api/v1/user/1/quota", nil)
	want(t, "owner quota", code, 200)
	if num(q, "movie", "limit") != 0 {
		t.Fatalf("admin is limited: %v", q)
	}
	code, _ = mgr.do("GET", "/api/v1/user/"+itoa(int(annID))+"/quota", nil)
	want(t, "manager of requests only", code, 403)
}
