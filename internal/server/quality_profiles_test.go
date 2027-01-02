package server

import (
	"fmt"
	"testing"

	"castrarium/internal/auth"
)

// Quality profiles: managing them, the default, who may choose one and what a request keeps.
func TestQualityProfiles(t *testing.T) {
	e := setupTitles(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	ann, _ := e.member(t, o, "ann@example.com", auth.Request)
	adv, _ := e.member(t, o, "adv@example.com", auth.Request|auth.RequestAdvanced)

	code, _ := ann.do("POST", "/api/v1/qualityprofile", map[string]any{"mediaType": "movie", "name": "HD"})
	want(t, "member cannot create", code, 403)
	code, _ = ann.do("GET", "/api/v1/qualityprofile", nil)
	want(t, "plain member cannot list", code, 403)
	code, _ = o.do("POST", "/api/v1/qualityprofile", map[string]any{"mediaType": "movie", "name": "  "})
	want(t, "empty name", code, 400)
	code, hd := o.do("POST", "/api/v1/qualityprofile", map[string]any{"mediaType": "movie", "name": "HD"})
	want(t, "create HD", code, 201)
	code, _ = o.do("POST", "/api/v1/qualityprofile", map[string]any{"mediaType": "movie", "name": "hd"})
	want(t, "same name", code, 409)
	code, uhd := o.do("POST", "/api/v1/qualityprofile", map[string]any{"mediaType": "movie", "name": "Ultra HD"})
	want(t, "create Ultra HD", code, 201)
	code, tvp := o.do("POST", "/api/v1/qualityprofile", map[string]any{"mediaType": "tv", "name": "Series HD"})
	want(t, "create tv profile", code, 201)
	hdID, uhdID, tvID := int(hd["id"].(float64)), int(uhd["id"].(float64)), int(tvp["id"].(float64))

	// The first profile of a kind is its default, and a request without a choice gets it.
	code, r1 := ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 7})
	want(t, "default request", code, 201)
	if r1["profileName"] != "HD" {
		t.Fatalf("default profile: %v", r1)
	}
	// Choosing needs the advanced permission, and the profile must be of the request's kind.
	code, _ = ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 8, "profileId": uhdID})
	want(t, "member chooses", code, 403)
	code, _ = adv.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 8, "profileId": tvID})
	want(t, "wrong kind", code, 400)
	code, r2 := adv.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 8, "profileId": uhdID})
	want(t, "chosen profile", code, 201)
	if r2["profileName"] != "Ultra HD" {
		t.Fatalf("chosen profile: %v", r2)
	}

	// Changing a pending request's profile.
	id2 := itoa(int(r2["id"].(float64)))
	code, _ = ann.do("PUT", "/api/v1/request/"+itoa(int(r1["id"].(float64))), map[string]any{"mediaType": "movie", "profileId": uhdID})
	want(t, "member changes profile", code, 403)
	code, r3 := adv.do("PUT", "/api/v1/request/"+id2, map[string]any{"mediaType": "movie", "profileId": hdID})
	want(t, "change profile", code, 200)
	if r3["profileName"] != "HD" {
		t.Fatalf("changed profile: %v", r3)
	}

	// Default moves; deleting the default hands it on; deleting a profile leaves requests without one.
	code, _ = o.do("POST", "/api/v1/qualityprofile/"+itoa(uhdID)+"/default", nil)
	want(t, "set default", code, 200)
	code, r4 := ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 9})
	want(t, "new default", code, 201)
	if r4["profileName"] != "Ultra HD" {
		t.Fatalf("new default: %v", r4)
	}
	code, _ = o.do("DELETE", "/api/v1/qualityprofile/"+itoa(uhdID), nil)
	want(t, "delete default", code, 200)
	code, g := o.do("GET", "/api/v1/request/"+itoa(int(r4["id"].(float64))), nil)
	want(t, "read request", code, 200)
	if g["profileName"] != nil {
		t.Fatalf("a deleted profile stays on the request: %v", g)
	}
	code, _ = o.do("DELETE", "/api/v1/request/"+itoa(int(r4["id"].(float64))), nil)
	want(t, "remove request", code, 204)
	code, r5 := ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 9})
	want(t, "default after delete", code, 201)
	if r5["profileName"] != "HD" {
		t.Fatalf("default after delete: %v", r5)
	}
	code, _ = o.do("PUT", "/api/v1/qualityprofile/"+itoa(hdID), map[string]any{"name": "High"})
	want(t, "rename", code, 200)
}

// A profile's rules: a new one starts as "Any", its own rules are saved and read back, and bad rules are refused.
func TestQualityProfileRules(t *testing.T) {
	e := setupTitles(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)

	code, created := o.do("POST", "/api/v1/qualityprofile", map[string]any{"mediaType": "tv", "name": "Just a name"})
	want(t, "create", code, 201)
	id := int(created["id"].(float64))
	code, list := o.doList("GET", "/api/v1/qualityprofile?mediaType=tv")
	want(t, "list", code, 200)
	p := list[0]
	items := p["items"].([]any)
	if p["upgradeAllowed"] != false || len(items) != 22-4 { // 22 qualities, four WEB pairs as groups
		t.Fatalf("name-only profile: %v", p)
	}

	// save rules: HD-1080p only, upgrades on, cutoff Bluray-1080p (id 7)
	its, cutoff := stockItems("tv", qids("tv", "HDTV-1080p", "WEBRip-1080p", "WEBDL-1080p", "Bluray-1080p"), 7)
	code, _ = o.do("PUT", "/api/v1/qualityprofile/"+fmt.Sprint(id), map[string]any{"name": "Just a name", "upgradeAllowed": true, "cutoff": cutoff, "items": its})
	want(t, "save rules", code, 200)
	_, list = o.doList("GET", "/api/v1/qualityprofile?mediaType=tv")
	if list[0]["upgradeAllowed"] != true || int(list[0]["cutoff"].(float64)) != 7 {
		t.Fatalf("saved rules: %v", list[0])
	}

	// refused: nothing allowed, cutoff not allowed, and a rename alone keeps the rules
	bad := make([]qitem, len(its))
	copy(bad, its)
	for i := range bad {
		bad[i].Allowed = false
	}
	code, _ = o.do("PUT", "/api/v1/qualityprofile/"+fmt.Sprint(id), map[string]any{"name": "x", "cutoff": 7, "items": bad})
	want(t, "none allowed", code, 400)
	code, _ = o.do("PUT", "/api/v1/qualityprofile/"+fmt.Sprint(id), map[string]any{"name": "x", "cutoff": 1, "items": its})
	want(t, "cutoff not allowed", code, 400)
	code, _ = o.do("PUT", "/api/v1/qualityprofile/"+fmt.Sprint(id), map[string]any{"name": "Renamed"})
	want(t, "rename", code, 200)
	_, list = o.doList("GET", "/api/v1/qualityprofile?mediaType=tv")
	if list[0]["name"] != "Renamed" || list[0]["upgradeAllowed"] != true {
		t.Fatalf("rename must keep the rules: %v", list[0])
	}
}
