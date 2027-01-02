package server

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"castrarium/internal/auth"
)

// Wanted: Missing lists monitored movies without a file and aired monitored episodes without one; Cutoff Unmet lists files below
// their profile's cutoff; the filters, the type and Unmonitor Selected work. #428
func TestWanted(t *testing.T) {
	e := setup(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	viewer, _ := e.member(t, o, "viewer@example.com", auth.Vote)
	ctx := context.Background()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := e.pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	// a profile whose cutoff is Bluray-1080p (stock "HD - 720p/1080p" shape)
	items, cut := stockItems("movie", qids("movie", "HDTV-720p", "WEBDL-1080p", "Bluray-1080p"), qids("movie", "Bluray-1080p")[0])
	raw, _ := json.Marshal(items)
	var prof int64
	if err := e.pool.QueryRow(ctx, `INSERT INTO quality_profiles(media_type, name, is_default, upgrade_allowed, cutoff, items) VALUES('movie','T',false,true,$1,$2) RETURNING id`, cut, raw).Scan(&prof); err != nil {
		t.Fatal(err)
	}
	var none, low, good, off int64
	ins := func(tmdb int, title string, monitored bool, p any) int64 {
		var id int64
		if err := e.pool.QueryRow(ctx, `INSERT INTO library_movies(tmdb_id, title, year, monitored, profile_id) VALUES($1,$2,2020,$3,$4) RETURNING id`, tmdb, title, monitored, p).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	none, low, good, off = ins(1, "No File", true, prof), ins(2, "Low Quality", true, prof), ins(3, "Good Quality", true, prof), ins(4, "Unmonitored", false, prof)
	file := func(id int64, q string) {
		exec(`INSERT INTO library_movie_files(movie_id, relative_path, quality) VALUES($1,$2,$3)`, id, fmt.Sprintf("f%d.mkv", id), q)
	}
	file(low, "HDTV-720p")
	file(good, "Bluray-1080p")
	_ = none
	// a series: one aired episode without a file, one with a file, a special, a future one
	var sid int64
	if err := e.pool.QueryRow(ctx, `INSERT INTO library_series(tmdb_id, title, year) VALUES(100,'Show',2020) RETURNING id`).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	for _, r := range []struct {
		s, n int
		air  string
	}{{1, 1, "2020-01-01"}, {1, 2, "2020-01-08"}, {0, 1, "2020-01-01"}, {1, 3, "2999-01-01"}} {
		exec(`INSERT INTO library_episodes(series_id, season_number, episode_number, title, air_date) VALUES($1,$2,$3,'Ep',$4)`, sid, r.s, r.n, r.air)
	}
	exec(`INSERT INTO library_episode_files(series_id, season_number, episode_numbers, relative_path, quality) VALUES($1,1,'{2}','s.mkv','Unknown')`, sid)

	get := func(q string) map[string]any {
		t.Helper()
		code, out := o.do("GET", "/api/v1/wanted?"+q, nil)
		want(t, q, code, 200)
		return out
	}
	titles := func(out map[string]any) string {
		s := ""
		for _, x := range out["items"].([]any) {
			m := x.(map[string]any)
			s += m["key"].(string)[:1] + ":" + m["title"].(string) + ";"
		}
		return s
	}
	if got := get("tab=missing&type=movie"); got["total"].(float64) != 1 || titles(got) != "m:No File;" {
		t.Fatalf("missing movies: %v", titles(got))
	}
	if got := get("tab=missing&type=tv"); got["total"].(float64) != 2 { // episode 1 and the special; the future one is not wanted yet
		t.Fatalf("missing episodes: %v", titles(got))
	}
	if got := get("tab=missing&type=tv&excludeSpecials=1"); got["total"].(float64) != 1 {
		t.Fatalf("without specials: %v", got["total"])
	}
	if got := get("tab=missing"); got["total"].(float64) != 3 {
		t.Fatalf("missing all: %v", got["total"])
	}
	if got := get("tab=missing&type=movie&monitored=unmonitored"); titles(got) != "m:Unmonitored;" {
		t.Fatalf("unmonitored: %v", titles(got))
	}
	// cutoff: the 720p movie and the episode whose quality is Unknown (no profile cutoff for tv here, so only the movie counts)
	got := get("tab=cutoff")
	if titles(got) != "m:Low Quality;" {
		t.Fatalf("cutoff unmet: %v", titles(got))
	}
	first := got["items"].([]any)[0].(map[string]any)
	if first["quality"] != "HDTV-720p" || first["cutoff"] != "Bluray-1080p" {
		t.Fatalf("cutoff row: %v", first)
	}
	// paging
	if got := get("tab=missing&pageSize=2&page=2"); len(got["items"].([]any)) != 1 || got["total"].(float64) != 3 {
		t.Fatalf("page 2: %v", got)
	}
	code, _ := o.do("GET", "/api/v1/wanted?monitored=maybe", nil)
	want(t, "bad filter", code, 400)

	// Unmonitor Selected
	code, _ = viewer.do("POST", "/api/v1/wanted/unmonitor", map[string]any{"movieIds": []int64{none}})
	want(t, "viewer", code, 403)
	code, _ = o.do("POST", "/api/v1/wanted/unmonitor", map[string]any{})
	want(t, "nothing chosen", code, 400)
	var ep int64
	e.pool.QueryRow(ctx, `SELECT id FROM library_episodes WHERE series_id=$1 AND season_number=1 AND episode_number=1`, sid).Scan(&ep)
	code, _ = o.do("POST", "/api/v1/wanted/unmonitor", map[string]any{"movieIds": []int64{none}, "episodeIds": []int64{ep}})
	want(t, "unmonitor", code, 200)
	if got := get("tab=missing&monitored=monitored"); got["total"].(float64) != 1 { // only the special is left monitored and missing
		t.Fatalf("after unmonitor: %v", titles(got))
	}
	_ = off
}
