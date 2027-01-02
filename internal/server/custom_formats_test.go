package server

import (
	"encoding/json"
	"strings"
	"testing"

	"castrarium/internal/auth"
)

func TestCustomFormatMatching(t *testing.T) {
	rel := releaseInfo{Title: "The.Movie.2020.2160p.BluRay.REMUX.HEVC.DTS-HD.MA-FraMeSToR", Indexer: "Tracker One", Size: 60 << 30}
	cases := []struct {
		name string
		f    customFormat
		want bool
	}{
		{"title", customFormat{Specs: []formatSpec{{Type: specTitle, Value: `remux`}}}, true},
		{"title negated", customFormat{Specs: []formatSpec{{Type: specTitle, Value: `remux`, Negate: true}}}, false},
		{"group", customFormat{Specs: []formatSpec{{Type: specGroup, Value: `^framestor$`}}}, true},
		{"indexer", customFormat{Specs: []formatSpec{{Type: specIndexer, Value: `one$`}}}, true},
		{"size in range", customFormat{Specs: []formatSpec{{Type: specSize, Min: 50, Max: 70}}}, true},
		{"size too big", customFormat{Specs: []formatSpec{{Type: specSize, Max: 40}}}, false},
		{"source", customFormat{Specs: []formatSpec{{Type: specSource, Value: "Remux"}}}, true},
		{"resolution", customFormat{Specs: []formatSpec{{Type: specResolution, Value: "2160p"}}}, true},
		{"modifier", customFormat{Specs: []formatSpec{{Type: specModifier, Value: "Remux"}}}, true},
		{"english when no language is named", customFormat{Specs: []formatSpec{{Type: specLanguage, Value: "English"}}}, true},
		{"german", customFormat{Specs: []formatSpec{{Type: specLanguage, Value: "German"}}}, false},
		// required ones must all match; of the others one is enough
		{"required fails", customFormat{Specs: []formatSpec{{Type: specTitle, Value: "remux", Required: true}, {Type: specResolution, Value: "720p", Required: true}}}, false},
		{"required and an optional that fails", customFormat{Specs: []formatSpec{{Type: specTitle, Value: "remux", Required: true}, {Type: specResolution, Value: "720p"}}}, false},
		{"one optional is enough", customFormat{Specs: []formatSpec{{Type: specResolution, Value: "720p"}, {Type: specResolution, Value: "2160p"}}}, true},
		{"no specifications never matches", customFormat{}, false},
	}
	for _, c := range cases {
		if got := c.f.matches(rel); got != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}

func TestCustomFormatsAPI(t *testing.T) {
	e := setup(t)
	o := e.admin(t)
	plain, _ := e.member(t, o, "cf@example.com", auth.Request)
	code, _ := plain.do("GET", "/api/v1/customformat", nil)
	want(t, "needs Manage Settings", code, 403)

	code, res := o.do("GET", "/api/v1/customformat", nil)
	want(t, "none by default", code, 200)
	if len(res["formats"].([]any)) != 0 || len(res["specificationTypes"].([]any)) < 8 {
		t.Fatalf("list: %v", res)
	}

	for body, frag := range map[string]string{
		`{"name":"","specifications":[{"type":"releaseTitle","value":"x"}]}`: "name",
		`{"name":"A"}`: "at least one specification",
		`{"name":"A","specifications":[{"type":"nope","value":"x"}]}`:           "unknown type",
		`{"name":"A","specifications":[{"type":"releaseTitle","value":"("}]}`:   "not valid",
		`{"name":"A","specifications":[{"type":"source","value":"Laserdisc"}]}`: "listed values",
		`{"name":"A","specifications":[{"type":"size","min":5,"max":2}]}`:       "larger maximum",
	} {
		code, r := o.do("POST", "/api/v1/customformat", json.RawMessage(body))
		want(t, "refused "+body, code, 400)
		if m, _ := r["error"].(string); !strings.Contains(m, frag) {
			t.Fatalf("%s: %v", body, r)
		}
	}

	code, r := o.do("POST", "/api/v1/customformat", json.RawMessage(`{"name":"Remux","includeWhenRenaming":true,"specifications":[{"type":"releaseTitle","value":"remux"}]}`))
	want(t, "create", code, 200)
	id := int64(r["id"].(float64))
	code, _ = o.do("POST", "/api/v1/customformat", json.RawMessage(`{"name":"REMUX","specifications":[{"type":"releaseTitle","value":"x"}]}`))
	want(t, "the same name twice", code, 409)
	code, _ = o.do("PUT", "/api/v1/customformat/999999", json.RawMessage(`{"name":"Z","specifications":[{"type":"releaseTitle","value":"x"}]}`))
	want(t, "update a missing one", code, 404)

	code, r = o.do("POST", "/api/v1/customformat/test", json.RawMessage(`{"title":"A.Film.2021.1080p.BluRay.REMUX-GRP"}`))
	want(t, "test a title", code, 200)
	if f := r["formats"].([]any); len(f) != 1 || f[0] != "Remux" {
		t.Fatalf("test: %v", r)
	}

	// a profile scores the format; the scores come back and are checked
	code, r = o.do("POST", "/api/v1/qualityprofile", map[string]any{"mediaType": "movie", "name": "Scored"})
	want(t, "profile", code, 201)
	pid := int64(r["id"].(float64))
	key := "999"
	code, _ = o.do("PUT", "/api/v1/qualityprofile/"+cfID(pid), map[string]any{"name": "Scored", "formatScores": map[string]int{key: 5}})
	want(t, "a score for a format that does not exist", code, 400)
	code, _ = o.do("PUT", "/api/v1/qualityprofile/"+cfID(pid), map[string]any{"name": "Scored", "formatScores": map[string]int{cfID(id): 1500}, "minFormatScore": -10, "cutoffFormatScore": 3000})
	want(t, "scores", code, 200)
	p := profileNamed(t, o, "Scored")
	if p["formatScores"].(map[string]any)[cfID(id)].(float64) != 1500 || p["minFormatScore"].(float64) != -10 || p["cutoffFormatScore"].(float64) != 3000 {
		t.Fatalf("profile: %v", p)
	}
	// a rename alone leaves the scores
	o.do("PUT", "/api/v1/qualityprofile/"+cfID(pid), map[string]any{"name": "Scored"})
	if profileNamed(t, o, "Scored")["formatScores"].(map[string]any)[cfID(id)] == nil {
		t.Fatal("a rename lost the scores")
	}
	if n := score([]customFormat{{ID: id, Name: "Remux", Specs: []formatSpec{{Type: specTitle, Value: "remux"}}}}, map[string]int{cfID(id): 1500}, releaseInfo{Title: "x.REMUX"}); n != 1500 {
		t.Fatalf("score %d", n)
	}

	code, _ = o.do("DELETE", "/api/v1/customformat/"+cfID(id), nil)
	want(t, "delete", code, 200)
	if len(profileNamed(t, o, "Scored")["formatScores"].(map[string]any)) != 0 {
		t.Fatal("a deleted format must leave the profiles")
	}
	code, _ = o.do("DELETE", "/api/v1/customformat/"+cfID(id), nil)
	want(t, "delete again", code, 404)
}

func cfID(n int64) string { b, _ := json.Marshal(n); return string(b) }

func profileNamed(t *testing.T, c *client, name string) map[string]any {
	t.Helper()
	_, list := c.doList("GET", "/api/v1/qualityprofile")
	for _, p := range list {
		if m := p; m["name"] == name {
			return m
		}
	}
	t.Fatalf("profile %s not listed", name)
	return nil
}
