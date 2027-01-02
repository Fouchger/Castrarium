package server

import (
	"context"
	"testing"

	"castrarium/internal/auth"
)

// Tags are one shared list with usage counts; renaming and deleting reach every item; Auto Tagging rules tag the matching movies
// and series. #451
func TestTagsAndAutoTagging(t *testing.T) {
	e := setup(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	viewer, _ := e.member(t, o, "viewer@example.com", auth.Vote)
	ctx := context.Background()
	var movie, show int64
	if err := e.pool.QueryRow(ctx, `INSERT INTO library_movies(tmdb_id, title, year, genres, tags) VALUES(1,'Funny',2014,'{Comedy}','{kids}') RETURNING id`).Scan(&movie); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO library_movies(tmdb_id, title, year, genres) VALUES(2,'Grim',1999,'{Drama}')`); err != nil {
		t.Fatal(err)
	}
	if err := e.pool.QueryRow(ctx, `INSERT INTO library_series(tmdb_id, title, year, network, genres, tags) VALUES(10,'Show',2014,'HBO','{Drama}','{kids}') RETURNING id`).Scan(&show); err != nil {
		t.Fatal(err)
	}
	usage := func(label string) map[string]any {
		_, out := viewer.do("GET", "/api/v1/tags", nil)
		for _, x := range out["tags"].([]any) {
			if m := x.(map[string]any); m["label"] == label {
				return m["usage"].(map[string]any)
			}
		}
		return nil
	}
	if u := usage("kids"); u["movies"] != float64(1) || u["series"] != float64(1) {
		t.Fatalf("usage: %v", u)
	}
	code, _ := viewer.do("POST", "/api/v1/tags", map[string]any{"label": "x"})
	want(t, "viewer adds", code, 403)
	code, _ = o.do("POST", "/api/v1/tags", map[string]any{"label": "Spare, Tag"})
	want(t, "comma", code, 400)
	code, _ = o.do("POST", "/api/v1/tags", map[string]any{"label": " Spare "})
	want(t, "add", code, 201)
	if u := usage("spare"); u == nil {
		t.Fatal("a tag nothing uses is listed")
	}
	code, _ = o.do("PUT", "/api/v1/tags/kids", map[string]any{"label": "family"})
	want(t, "rename", code, 200)
	if usage("kids") != nil || usage("family")["movies"] != float64(1) || usage("family")["series"] != float64(1) {
		t.Fatalf("after rename: %v", usage("family"))
	}

	// a rule: comedies get "funny", and lose it when they stop being comedies
	rule := map[string]any{"name": "Comedies", "mediaType": "movie", "removeTagsAutomatically": true, "tags": []string{"Funny"},
		"conditions": []map[string]string{{"type": "genre", "op": "is", "value": "comedy"}, {"type": "year", "op": "gte", "value": "2000"}}}
	code, out := o.do("POST", "/api/v1/autotagging", rule)
	want(t, "rule", code, 200)
	if u := usage("funny"); u["movies"] != float64(1) {
		t.Fatalf("rule applied: %v", u)
	}
	bad := map[string]any{"name": "N", "mediaType": "movie", "tags": []string{"a"}, "conditions": []map[string]string{{"type": "network", "op": "is", "value": "HBO"}}}
	code, _ = o.do("POST", "/api/v1/autotagging", bad)
	want(t, "network on movies", code, 400)
	tv := map[string]any{"name": "HBO", "mediaType": "tv", "tags": []string{"premium"}, "conditions": []map[string]string{{"type": "network", "op": "is", "value": "hbo"}}}
	code, _ = o.do("POST", "/api/v1/autotagging", tv)
	want(t, "tv rule", code, 200)
	if usage("premium")["series"] != float64(1) {
		t.Fatal("series rule")
	}
	if _, err := e.pool.Exec(ctx, `UPDATE library_movies SET genres='{Drama}' WHERE id=$1`, movie); err != nil {
		t.Fatal(err)
	}
	code, out = o.do("POST", "/api/v1/autotagging/apply", nil)
	want(t, "apply", code, 200)
	if out["changed"] != float64(1) || usage("funny")["movies"] != nil {
		t.Fatalf("removed when no longer matching: %v %v", out, usage("funny"))
	}
	code, _ = o.do("DELETE", "/api/v1/tags/family", nil)
	want(t, "delete", code, 204)
	if usage("family") != nil {
		t.Fatal("deleted tag still listed")
	}
}
