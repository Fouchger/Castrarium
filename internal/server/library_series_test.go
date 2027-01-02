package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"castrarium/internal/auth"
	"castrarium/internal/cache"
	"castrarium/internal/modules"
	"castrarium/internal/secrets"
	"castrarium/internal/tmdb"

	"github.com/redis/go-redis/v9"
)

func TestParseEpisodes(t *testing.T) {
	cases := []struct {
		name      string
		dirSeason int
		season    int
		eps       []int
		ok        bool
	}{
		{"Show.S01E02.1080p.WEB-DL.mkv", -1, 1, []int{2}, true},
		{"Show - s02e10 - Title.mkv", -1, 2, []int{10}, true},
		{"Show.S01E02E03.mkv", -1, 1, []int{2, 3}, true},
		{"Show.S01E02-E04.mkv", -1, 1, []int{2, 3, 4}, true},
		{"Show.S01E02-03.mkv", -1, 1, []int{2, 3}, true},
		{"Show 3x07.mkv", -1, 3, []int{7}, true},
		{"E05.mkv", 2, 2, []int{5}, true},
		{"Episode 05.mkv", 2, 2, []int{5}, true},
		{"E05.mkv", -1, 0, nil, false},
		{"Show.mkv", -1, 0, nil, false},
		{"Show.2020.1080p.mkv", -1, 0, nil, false},
	}
	for _, c := range cases {
		s, e, ok := parseEpisodes(c.name, c.dirSeason)
		if ok != c.ok || (ok && (s != c.season || !reflect.DeepEqual(e, c.eps))) {
			t.Errorf("%q (dir %d): got %d %v %v, want %d %v %v", c.name, c.dirSeason, s, e, ok, c.season, c.eps, c.ok)
		}
	}
	for name, want := range map[string]int{"Season 1": 1, "season 02": 2, "Series 3": 3, "S4": 4, "Specials": 0, "Extras": -1, "Show": -1} {
		if got := seasonOfDir(name); got != want {
			t.Errorf("seasonOfDir(%q) = %d, want %d", name, got, want)
		}
	}
}

// setupSeriesLibrary is setup plus a TMDB stub that knows two series.
func setupSeriesLibrary(t *testing.T) *env {
	e := setup(t)
	tm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		series := func(id int, name, first, status, imdb string, seasons string) {
			fmt.Fprintf(w, `{"id":%d,"name":%q,"overview":"About %s","status":%q,"first_air_date":%q,"last_air_date":"2019-05-19","episode_run_time":[60],
				"original_language":"en","origin_country":["US"],"vote_average":8.4,"poster_path":"/p%d.jpg","backdrop_path":null,
				"genres":[{"name":"Drama"}],"networks":[{"name":"HBO"}],"seasons":%s,
				"external_ids":{"imdb_id":%q,"tvdb_id":121361},"content_ratings":{"results":[{"iso_3166_1":"US","rating":"TV-MA"}]},
				"alternative_titles":{"results":[{"title":%q},{"title":"Throne Games"},{"title":"throne games"},{"title":""}]}}`,
				id, name, name, status, first, id, seasons, imdb, name)
		}
		switch r.URL.Path {
		case "/tv/1399":
			series(1399, "Game Show", "2011-04-17", "Ended", "tt0944947", `[{"season_number":0},{"season_number":1},{"season_number":2}]`)
		case "/tv/1399/season/0":
			w.Write([]byte(`{"episodes":[{"episode_number":1,"name":"Special","air_date":"2010-01-01","runtime":20}]}`))
		case "/tv/1399/season/1":
			w.Write([]byte(`{"episodes":[{"episode_number":1,"name":"One","air_date":"2011-04-17","runtime":60},
				{"episode_number":2,"name":"Two","air_date":"2011-04-24","runtime":60},
				{"episode_number":3,"name":"Three","air_date":"2011-05-01","runtime":60,"episode_type":"finale"}]}`))
		case "/tv/1399/season/2":
			w.Write([]byte(`{"episodes":[{"episode_number":1,"name":"Four","air_date":"2012-04-01","runtime":60},
				{"episode_number":2,"name":"Five","air_date":"2099-01-01","runtime":60,"episode_type":"finale"}]}`))
		case "/tv/1399/episode_groups":
			w.Write([]byte(`{"results":[{"id":"5e0000000000000000000002","name":"Absolute Order","type":2,"episode_count":5,"group_count":1},
				{"id":"5e0000000000000000000003","name":"DVD Order","type":3,"episode_count":5,"group_count":2}]}`))
		case "/tv/episode_group/5e0000000000000000000003":
			w.Write([]byte(`{"groups":[{"name":"Season 1","order":1,"episodes":[
				{"name":"Two","air_date":"2011-04-24","runtime":60,"order":1},{"name":"One","air_date":"2011-04-17","runtime":60,"order":0},
				{"name":"Three","air_date":"2011-05-01","runtime":60,"order":2},{"name":"Four","air_date":"2012-04-01","runtime":60,"order":3}]},
				{"name":"Season 2","order":2,"episodes":[{"name":"Five","air_date":"2099-01-01","runtime":60,"order":0}]}]}`))
		case "/tv/2000":
			series(2000, "Other Show", "2020-01-01", "Returning Series", "tt0000002", `[{"season_number":1}]`)
		case "/tv/2000/season/1":
			w.Write([]byte(`{"episodes":[{"episode_number":1,"name":"Pilot","air_date":"2020-01-01"}]}`))
		case "/search/tv":
			switch r.URL.Query().Get("query") {
			case "Game Show":
				w.Write([]byte(`{"results":[{"id":1399,"name":"Game Show","first_air_date":"2011-04-17","poster_path":"/g.jpg","overview":"o"},{"id":1400,"name":"Game Show 2","first_air_date":"2030-01-01"}]}`))
			default:
				w.Write([]byte(`{"results":[]}`))
			}
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(tm.Close)
	ro, err := redis.ParseURL(os.Getenv("CASTRARIUM_TEST_REDIS_URL"))
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(ro)
	t.Cleanup(func() { rdb.Close() })
	s := New(modules.Deps{DB: e.pool, Redis: rdb, TMDB: tmdb.New("k", tm.URL), Blobs: &cache.MemBlobs{}}, nil,
		fstest.MapFS{"index.html": {Data: []byte("x")}}, quiet, Options{Mailer: e.mailer, Secrets: secrets.NewRandom()})
	e.srv.Close()
	e.srv = httptest.NewServer(s.Handler())
	t.Cleanup(e.srv.Close)
	return e
}

func (e *env) addTVRoot(t *testing.T, path string) int64 {
	t.Helper()
	var id int64
	if err := e.pool.QueryRow(context.Background(), `INSERT INTO root_folders(path, media_type) VALUES($1,'tv') RETURNING id`, path).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestSeriesLibraryImportEditDelete(t *testing.T) {
	e := setupSeriesLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	viewer, _ := e.member(t, o, "viewer@example.com", auth.Vote)

	root := t.TempDir()
	rootID := e.addTVRoot(t, root)
	show := filepath.Join(root, "Game Show (2011)")
	writeFile(t, filepath.Join(show, "Season 1", "Game.Show.S01E01.1080p.WEB-DL.mkv"), 1000)
	writeFile(t, filepath.Join(show, "Season 1", "Game.Show.S01E02-E03.1080p.WEB-DL.mkv"), 2000)
	writeFile(t, filepath.Join(show, "Season 2", "Game.Show.S02E01.720p.HDTV.mkv"), 500)
	writeFile(t, filepath.Join(show, "Season 2", "sample.mkv"), 5)
	writeFile(t, filepath.Join(show, "Extras", "Game.Show.S01E01.behind.mkv"), 5)
	writeFile(t, filepath.Join(show, "readme.mkv"), 5)
	writeFile(t, filepath.Join(root, "Unknown Thing", "a.S01E01.mkv"), 10)
	writeFile(t, filepath.Join(root, ".hidden", "a.mkv"), 10)

	// permissions
	code, _ := viewer.do("GET", "/api/v1/library/series", nil)
	want(t, "any signed-in user reads", code, 200)
	code, _ = viewer.do("POST", "/api/v1/library/series/refresh", nil)
	want(t, "refresh needs ManageSettings", code, 403)
	code, _ = viewer.do("POST", "/api/v1/libraryimport/series", []map[string]any{{"path": show, "tmdbId": 1399}})
	want(t, "import needs ManageSettings", code, 403)
	code, _ = viewer.do("GET", fmt.Sprintf("/api/v1/libraryimport/series/folders/%d/series", rootID), nil)
	want(t, "import list needs ManageSettings", code, 403)
	code, _ = viewer.do("PUT", "/api/v1/library/series/editor", map[string]any{"seriesIds": []int64{1}, "monitored": false})
	want(t, "editor needs ManageSettings", code, 403)

	// root folders and the list of folders
	code, folders := o.doList("GET", "/api/v1/libraryimport/series/folders")
	want(t, "folders", code, 200)
	if len(folders) != 1 || folders[0]["unmappedFolders"].(float64) != 2 || folders[0]["mediaType"] != "tv" {
		t.Fatalf("folders: %v", folders)
	}
	code, all := o.do("GET", fmt.Sprintf("/api/v1/libraryimport/series/folders/%d/series", rootID), nil)
	want(t, "list all", code, 200)
	if res := all["results"].([]any); len(res) != 2 || all["total"].(float64) != 2 {
		t.Fatalf("list all: %v", all)
	}
	code, one := o.do("GET", fmt.Sprintf("/api/v1/libraryimport/series/folders/%d/lookup?name=Game%%20Show%%20(2011)", rootID), nil)
	want(t, "folder lookup", code, 200)
	if one["fileCount"].(float64) != 3 || one["seasonCount"].(float64) != 2 || one["quality"] != "WEBDL-1080p" || one["size"].(float64) != 3500 ||
		one["selected"].(map[string]any)["tmdbId"].(float64) != 1399 || len(one["candidates"].([]any)) != 2 {
		t.Fatalf("folder lookup: %v", one)
	}
	for _, bad := range []string{"", "..", "a%2Fb"} {
		code, _ = o.do("GET", fmt.Sprintf("/api/v1/libraryimport/series/folders/%d/lookup?name=%s", rootID, bad), nil)
		want(t, "bad name "+bad, code, 400)
	}
	code, _ = o.do("GET", fmt.Sprintf("/api/v1/libraryimport/series/folders/%d/lookup?name=Nope", rootID), nil)
	want(t, "missing folder", code, 404)
	code, found := o.doList("GET", "/api/v1/libraryimport/series/lookup?term=Game%20Show")
	want(t, "search", code, 200)
	if len(found) != 2 {
		t.Fatalf("search: %v", found)
	}

	// import: only the episodes that have a file are monitored
	code, res := o.do("POST", "/api/v1/libraryimport/series", []map[string]any{
		{"path": show, "tmdbId": 1399, "monitor": "existing"},
		{"path": filepath.Join(root, "Unknown Thing"), "tmdbId": 1399},
		{"path": "/etc", "tmdbId": 1399},
		{"path": filepath.Join(root, "Unknown Thing"), "tmdbId": 1399, "monitor": "bogus"},
	})
	want(t, "import", code, 200)
	rs := res["results"].([]any)
	for i, wantCode := range []float64{201, 409, 400, 400} {
		if rs[i].(map[string]any)["status"].(float64) != wantCode {
			t.Fatalf("import result %d: %v", i, rs[i])
		}
	}
	id := int64(rs[0].(map[string]any)["id"].(float64))

	code, list := o.do("GET", "/api/v1/library/series", nil)
	want(t, "list", code, 200)
	items := list["results"].([]any)
	if len(items) != 1 {
		t.Fatalf("list: %v", list)
	}
	s := items[0].(map[string]any)
	if s["title"] != "Game Show" || s["totalEpisodeCount"].(float64) != 6 || s["episodeFileCount"].(float64) != 4 || s["sizeOnDisk"].(float64) != 3500 ||
		s["seasonCount"].(float64) != 2 || s["status"] != "ended" || s["network"] != "HBO" || s["quality"] != "WEBDL-1080p" || s["nextAiring"] != "2099-01-01" {
		t.Fatalf("series: %v", s)
	}
	// "existing" monitors the episodes that have files: S01E01 S01E02 S01E03 S02E01
	if s["episodeCount"].(float64) != 4 || s["monitored"] != true {
		t.Fatalf("existing monitoring: %v", s)
	}

	code, d := o.do("GET", fmt.Sprintf("/api/v1/library/series/%d", id), nil)
	want(t, "detail", code, 200)
	seasons, eps := d["seasons"].([]any), d["episodes"].([]any)
	if len(seasons) != 3 || len(eps) != 6 || len(d["files"].([]any)) != 3 {
		t.Fatalf("detail: %d seasons, %d episodes, %d files", len(seasons), len(eps), len(d["files"].([]any)))
	}
	ep := func(season, number int) map[string]any {
		for _, x := range eps {
			m := x.(map[string]any)
			if int(m["seasonNumber"].(float64)) == season && int(m["episodeNumber"].(float64)) == number {
				return m
			}
		}
		t.Fatalf("no episode S%dE%d", season, number)
		return nil
	}
	if ep(1, 3)["hasFile"] != true || ep(1, 3)["finale"] != "season" || ep(2, 2)["finale"] != "series" || ep(2, 2)["hasFile"] != false ||
		ep(0, 1)["monitored"] != false || ep(1, 1)["monitored"] != true || ep(2, 2)["monitored"] != false {
		t.Fatalf("episodes: %v", eps)
	}
	if sm := seasons[1].(map[string]any); sm["seasonNumber"].(float64) != 1 || sm["monitored"] != true || sm["episodeFileCount"].(float64) != 3 || sm["totalEpisodeCount"].(float64) != 3 {
		t.Fatalf("season 1: %v", sm)
	}

	// Episode Monitoring
	mon := func(mode string) map[string]any {
		code, d := o.do("PUT", fmt.Sprintf("/api/v1/library/series/%d/monitoring", id), map[string]any{"monitor": mode})
		want(t, "monitoring "+mode, code, 200)
		return d
	}
	count := func(d map[string]any) (n int) {
		for _, x := range d["episodes"].([]any) {
			if x.(map[string]any)["monitored"] == true {
				n++
			}
		}
		return
	}
	for _, c := range []struct {
		mode string
		n    int
	}{{"all", 5}, {"future", 1}, {"missing", 1}, {"existing", 4}, {"monitorSpecials", 5}, {"unmonitorSpecials", 4}, {"pilot", 1}, {"firstSeason", 3}, {"lastSeason", 2}, {"recent", 1}} {
		if got := count(mon(c.mode)); got != c.n {
			t.Errorf("monitor %s: %d monitored, want %d", c.mode, got, c.n)
		}
	}
	d = mon("none")
	if count(d) != 0 || d["monitored"] != false {
		t.Fatalf("none: %v", d["monitored"])
	}
	d = mon("noChange")
	if d["monitored"] != false {
		t.Fatal("noChange changed something")
	}
	code, _ = o.do("PUT", fmt.Sprintf("/api/v1/library/series/%d/monitoring", id), map[string]any{"monitor": "bogus"})
	want(t, "bad monitoring", code, 400)

	// one episode, one season
	code, d = o.do("PUT", fmt.Sprintf("/api/v1/library/series/%d/episodes/monitor", id), map[string]any{"episodeIds": []any{ep(2, 1)["id"]}, "monitored": true})
	want(t, "monitor an episode", code, 200)
	if count(d) != 1 || d["seasons"].([]any)[2].(map[string]any)["monitored"] != true {
		t.Fatalf("episode monitoring: %v", d["seasons"])
	}
	code, d = o.do("PUT", fmt.Sprintf("/api/v1/library/series/%d/seasons/1/monitor", id), map[string]any{"monitored": true})
	want(t, "monitor a season", code, 200)
	if count(d) != 4 || d["monitored"] != true {
		t.Fatalf("season monitoring: %d monitored, series %v", count(d), d["monitored"])
	}

	// edit
	code, d = o.do("PUT", fmt.Sprintf("/api/v1/library/series/%d", id), map[string]any{"tags": []string{"B", " a", "b"}, "seriesType": "anime", "seasonFolder": false, "monitorNewSeasons": "none", "language": "fr"})
	want(t, "edit", code, 200)
	if !reflect.DeepEqual(d["tags"], []any{"a", "b"}) || d["seriesType"] != "anime" || d["seasonFolder"] != false || d["monitorNewSeasons"] != "none" || d["language"] != "fr" {
		t.Fatalf("edit: %v", d)
	}
	for _, bad := range []map[string]any{{"seriesType": "x"}, {"monitorNewSeasons": "x"}, {"language": "xx-yy"}, {"episodeOrder": "dvd"}, {"rootFolderId": 9999}, {"path": "/etc"}, {"path": filepath.Join(root, "..", "x")}} {
		code, _ = o.do("PUT", fmt.Sprintf("/api/v1/library/series/%d", id), bad)
		want(t, fmt.Sprintf("bad edit %v", bad), code, 400)
	}
	code, _ = o.do("PUT", fmt.Sprintf("/api/v1/library/series/%d", id), map[string]any{"monitored": false})
	want(t, "unmonitor", code, 200)
	code, d = o.do("GET", fmt.Sprintf("/api/v1/library/series/%d", id), nil)
	want(t, "detail again", code, 200)
	if count(d) != 0 {
		t.Fatal("an unmonitored series keeps monitored episodes")
	}
	code, upd := o.do("PUT", "/api/v1/library/series/editor", map[string]any{"seriesIds": []int64{id}, "monitored": true, "tags": []string{"c"}, "applyTags": "add"})
	want(t, "editor", code, 200)
	if upd["updated"].(float64) != 1 {
		t.Fatal(upd)
	}
	code, d = o.do("GET", fmt.Sprintf("/api/v1/library/series/%d", id), nil)
	want(t, "detail after editor", code, 200)
	if !reflect.DeepEqual(d["tags"], []any{"a", "b", "c"}) || d["monitored"] != true {
		t.Fatalf("editor: %v", d["tags"])
	}
	code, _ = o.do("PUT", "/api/v1/library/series/editor", map[string]any{"seriesIds": []int64{}, "monitored": true})
	want(t, "editor needs ids", code, 400)

	// refresh keeps the monitoring and picks up a new file
	writeFile(t, filepath.Join(show, "Season 2", "Game.Show.S02E02.1080p.WEB-DL.mkv"), 700)
	code, d = o.do("POST", fmt.Sprintf("/api/v1/library/series/%d/refresh", id), nil)
	want(t, "refresh", code, 200)
	if d["episodeFileCount"].(float64) != 5 || d["totalEpisodeCount"].(float64) != 6 || d["sizeOnDisk"].(float64) != 4200 {
		t.Fatalf("refresh: %v", d)
	}
	code, _ = o.do("POST", "/api/v1/library/series/99999/refresh", nil)
	want(t, "refresh missing", code, 404)

	// the same series cannot be imported twice, and a lookup finds it
	code, res = o.do("POST", "/api/v1/libraryimport/series", []map[string]any{{"path": show, "tmdbId": 1399}})
	want(t, "import again", code, 200)
	if res["results"].([]any)[0].(map[string]any)["status"].(float64) != 409 {
		t.Fatalf("import again: %v", res)
	}
	code, lk := o.do("GET", "/api/v1/library/series/lookup?tmdbId=1399", nil)
	want(t, "lookup", code, 200)
	if int64(lk["id"].(float64)) != id {
		t.Fatal(lk)
	}
	code, _ = o.do("GET", "/api/v1/library/series/lookup?tmdbId=5", nil)
	want(t, "lookup missing", code, 404)
	code, found = o.doList("GET", "/api/v1/libraryimport/series/lookup?term=Game%20Show")
	want(t, "search marks the library", code, 200)
	if found[0]["inLibrary"] != true || found[1]["inLibrary"] != false {
		t.Fatalf("inLibrary: %v", found)
	}

	// a root folder with a series cannot be removed
	code, _ = o.do("DELETE", fmt.Sprintf("/api/v1/rootfolder/%d", rootID), nil)
	want(t, "root folder in use", code, 409)

	// delete: the folder goes only when asked
	code, _ = o.do("DELETE", fmt.Sprintf("/api/v1/library/series/%d", id), nil)
	want(t, "delete", code, 204)
	if _, err := os.Stat(show); err != nil {
		t.Fatal("the folder must stay:", err)
	}
	code, res = o.do("POST", "/api/v1/libraryimport/series", []map[string]any{{"path": show, "tmdbId": 1399}})
	want(t, "import after delete", code, 200)
	id = int64(res["results"].([]any)[0].(map[string]any)["id"].(float64))
	code, del := o.do("POST", "/api/v1/library/series/editor/delete", map[string]any{"seriesIds": []int64{id, 424242}, "deleteFiles": true})
	want(t, "editor delete", code, 200)
	if del["removed"].(float64) != 1 || len(del["errors"].([]any)) != 1 {
		t.Fatalf("editor delete: %v", del)
	}
	if _, err := os.Stat(show); !os.IsNotExist(err) {
		t.Fatal("the folder should be gone")
	}
	if _, err := os.Stat(filepath.Join(root, "Unknown Thing")); err != nil {
		t.Fatal("another folder was touched:", err)
	}
}

// monitoredEpisodes counts the monitored episodes of a series and says whether the specials are among them.
func monitoredEpisodes(t *testing.T, o *client, id int64) (n int, specials bool) {
	t.Helper()
	code, d := o.do("GET", fmt.Sprintf("/api/v1/library/series/%d", id), nil)
	want(t, "detail", code, 200)
	for _, e := range d["episodes"].([]any) {
		ep := e.(map[string]any)
		if ep["monitored"].(bool) {
			n++
			if ep["seasonNumber"].(float64) == 0 {
				specials = true
			}
		}
	}
	return n, specials
}

// The gaps the docs review found in the Series library: Specials, the Edit dialog, deleting a requested series,
// the bulk editor and requested series without episodes.
func TestSeriesLibraryGaps(t *testing.T) {
	e := setupSeriesLibrary(t)
	owner := e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)

	root := t.TempDir()
	e.addTVRoot(t, root)
	show := filepath.Join(root, "Game Show (2011)")
	writeFile(t, filepath.Join(show, "Season 1", "Game.Show.S01E01.1080p.WEB-DL.mkv"), 100)
	code, res := o.do("POST", "/api/v1/libraryimport/series", []map[string]any{{"path": show, "tmdbId": 1399, "monitor": "all"}})
	want(t, "import", code, 200)
	id := int64(res["results"].([]any)[0].(map[string]any)["id"].(float64))
	base := fmt.Sprintf("/api/v1/library/series/%d", id)

	// 1. the Specials season can be monitored and unmonitored
	code, _ = o.do("PUT", base+"/seasons/0/monitor", map[string]any{"monitored": true})
	want(t, "season 0 monitor", code, 200)
	if _, sp := monitoredEpisodes(t, o, id); !sp {
		t.Fatal("specials should be monitored")
	}
	code, _ = o.do("PUT", base+"/seasons/0/monitor", map[string]any{"monitored": false})
	want(t, "season 0 unmonitor", code, 200)
	code, _ = o.do("PUT", base+"/seasons/-1/monitor", map[string]any{"monitored": true})
	want(t, "negative season", code, 404)

	// 2. saving an edit that leaves Monitored alone keeps the episodes; turning it off and on again restores them
	before, _ := monitoredEpisodes(t, o, id)
	code, _ = o.do("PUT", base, map[string]any{"tags": []string{"a"}})
	want(t, "tags only", code, 200)
	if n, _ := monitoredEpisodes(t, o, id); n != before {
		t.Fatalf("a tags-only edit changed the episodes: %d -> %d", before, n)
	}
	code, _ = o.do("PUT", base, map[string]any{"monitored": true, "seriesType": "standard"})
	want(t, "monitored unchanged", code, 200)
	if n, _ := monitoredEpisodes(t, o, id); n != before {
		t.Fatalf("saving with Monitored unchanged changed the episodes: %d -> %d", before, n)
	}
	code, _ = o.do("PUT", base, map[string]any{"monitored": false})
	want(t, "unmonitor", code, 200)
	if n, _ := monitoredEpisodes(t, o, id); n != 0 {
		t.Fatalf("unmonitored series still has %d monitored episodes", n)
	}
	code, _ = o.do("PUT", base, map[string]any{"monitored": true})
	want(t, "monitor again", code, 200)
	if n, sp := monitoredEpisodes(t, o, id); n != before || sp {
		t.Fatalf("monitoring again: %d episodes (want %d), specials %v", n, before, sp)
	}

	// 4. the bulk editor counts what it changed and changes nothing when part of the request is bad
	code, d := o.do("PUT", "/api/v1/library/series/editor", map[string]any{"seriesIds": []int64{id, 987654}, "monitored": true})
	want(t, "editor", code, 200)
	if d["updated"].(float64) != 1 {
		t.Fatalf("editor updated %v, want 1", d["updated"])
	}
	code, _ = o.do("PUT", "/api/v1/library/series/editor", map[string]any{"seriesIds": []int64{id}, "monitorNewSeasons": "none", "seriesType": "bogus"})
	want(t, "editor bad", code, 400)
	_, dd := o.do("GET", base, nil)
	if dd["monitorNewSeasons"] != "all" {
		t.Fatalf("a refused editor request changed the series: %v", dd["monitorNewSeasons"])
	}

	// 3. a series from a request can be deleted and stays deleted until its request is touched again
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO media_requests(media_type, tmdb_id, requested_by, status) VALUES('tv', 2000, $1, 2)`, owner.ID); err != nil {
		t.Fatal(err)
	}
	requested := func() (int64, bool) {
		code, l := o.do("GET", "/api/v1/library/series", nil)
		want(t, "list", code, 200)
		for _, it := range l["results"].([]any) {
			if m := it.(map[string]any); m["tmdbId"].(float64) == 2000 {
				return int64(m["id"].(float64)), true
			}
		}
		return 0, false
	}
	rid, ok := requested()
	if !ok {
		t.Fatal("the approved request should add its series")
	}
	code, _ = o.do("DELETE", fmt.Sprintf("/api/v1/library/series/%d", rid), nil)
	want(t, "delete requested", code, 204)
	if _, ok := requested(); ok {
		t.Fatal("a deleted requested series came back")
	}
	if _, err := e.pool.Exec(context.Background(), `UPDATE media_requests SET updated_at = now() + interval '1 minute' WHERE tmdb_id = 2000`); err != nil {
		t.Fatal(err)
	}
	rid, ok = requested()
	if !ok {
		t.Fatal("a request touched again should add its series again")
	}

	// 5. a requested series without episodes gets them when it is imported
	if _, err := e.pool.Exec(context.Background(), `DELETE FROM library_episodes WHERE series_id=$1`, rid); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(root, "Other Show (2020)")
	writeFile(t, filepath.Join(other, "Season 1", "Other.Show.S01E01.720p.HDTV.mkv"), 50)
	code, res = o.do("POST", "/api/v1/libraryimport/series", []map[string]any{{"path": other, "tmdbId": 2000}})
	want(t, "import requested", code, 200)
	if st := res["results"].([]any)[0].(map[string]any)["status"].(float64); st != 201 {
		t.Fatalf("import requested: %v", res)
	}
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM library_episodes WHERE series_id=$1`, rid).Scan(&n); err != nil || n == 0 {
		t.Fatalf("the imported requested series has %d episodes (%v)", n, err)
	}
	// and a list read fills them in for one that was never imported
	if _, err := e.pool.Exec(context.Background(), `DELETE FROM library_episodes WHERE series_id=$1`, rid); err != nil {
		t.Fatal(err)
	}
	o.do("GET", "/api/v1/library/series", nil)
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM library_episodes WHERE series_id=$1`, rid).Scan(&n); err != nil || n == 0 {
		t.Fatalf("a list read left the series with %d episodes (%v)", n, err)
	}
}

// Series gaps 12-14 of the docs review: the root folder, a season that does not exist, paging and the bulk limit.
func TestSeriesLibraryGapsTwo(t *testing.T) {
	e := setupSeriesLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)

	root := t.TempDir()
	e.addTVRoot(t, root)
	otherID := e.addTVRoot(t, t.TempDir())
	show := filepath.Join(root, "Game Show (2011)")
	writeFile(t, filepath.Join(show, "Season 1", "Game.Show.S01E01.1080p.WEB-DL.mkv"), 100)
	other := filepath.Join(root, "Other Show (2020)")
	writeFile(t, filepath.Join(other, "Season 1", "Other.Show.S01E01.mkv"), 100)
	code, res := o.do("POST", "/api/v1/libraryimport/series", []map[string]any{
		{"path": show, "tmdbId": 1399, "monitor": "all"}, {"path": other, "tmdbId": 2000, "monitor": "all"}})
	want(t, "import", code, 200)
	rs := res["results"].([]any)
	id1, id2 := int64(rs[0].(map[string]any)["id"].(float64)), int64(rs[1].(map[string]any)["id"].(float64))
	base := fmt.Sprintf("/api/v1/library/series/%d", id1)

	// 13. a season the series does not have is a 404, not a quiet 200
	code, _ = o.do("PUT", base+"/seasons/9/monitor", map[string]any{"monitored": true})
	want(t, "season that does not exist", code, 404)
	code, _ = o.do("PUT", base+"/seasons/2/monitor", map[string]any{"monitored": true})
	want(t, "season that exists", code, 200)

	// 12. changing only the root must not leave the folder outside it, for one series and for the bulk editor
	code, _ = o.do("PUT", base, map[string]any{"rootFolderId": otherID})
	want(t, "root without a path", code, 400)
	code, _ = o.do("PUT", "/api/v1/library/series/editor", map[string]any{"seriesIds": []int64{id1, id2}, "rootFolderId": otherID})
	want(t, "editor root without a path", code, 400)
	var rid int64
	if err := e.pool.QueryRow(context.Background(), `SELECT root_folder_id FROM library_series WHERE id=$1`, id1).Scan(&rid); err != nil || rid == otherID {
		t.Fatalf("the root changed although it was refused: %d %v", rid, err)
	}

	// 14. the list can be paged; without limit it is all of it
	code, d := o.do("GET", "/api/v1/library/series", nil)
	want(t, "list", code, 200)
	if len(d["results"].([]any)) != 2 || d["total"].(float64) != 2 {
		t.Fatalf("list: %v", d)
	}
	code, d = o.do("GET", "/api/v1/library/series?limit=1&offset=1", nil)
	want(t, "page", code, 200)
	if r := d["results"].([]any); len(r) != 1 || d["total"].(float64) != 2 || int64(r[0].(map[string]any)["id"].(float64)) != id2 {
		t.Fatalf("page 2: %v", d)
	}
	for _, q := range []string{"limit=0", "limit=5001", "limit=x", "offset=-1"} {
		if code, _ := o.do("GET", "/api/v1/library/series?"+q, nil); code != 400 {
			t.Errorf("%s: %d", q, code)
		}
	}

	// the bulk limit fits the request body; the page sends a bigger selection in pieces
	ids := make([]int64, maxSeriesIDs+1)
	code, _ = o.do("PUT", "/api/v1/library/series/editor", map[string]any{"seriesIds": ids, "monitored": true})
	want(t, "too many ids", code, 400)
	code, _ = o.do("POST", "/api/v1/library/series/editor/delete", map[string]any{"seriesIds": ids})
	want(t, "too many ids to delete", code, 400)
	ids = ids[:maxSeriesIDs]
	code, _ = o.do("PUT", "/api/v1/library/series/editor", map[string]any{"seriesIds": ids, "monitored": true})
	want(t, "the most ids that fit", code, 200)
}

func TestNumberingParsers(t *testing.T) {
	for in, want := range map[string]string{"Show.2024.03.15.1080p": "2024-03-15", "Show 2011-04-24 HDTV": "2011-04-24", "Show.2024.13.45": "", "Show.S01E01.2011": "", "Show.20240315": ""} {
		got, ok := parseAirDate(in)
		if got != want || ok != (want != "") {
			t.Errorf("parseAirDate(%q) = %q %v, want %q", in, got, ok, want)
		}
	}
	for in, want := range map[string][]int{"[Group] Show - 012 [1080p]": {12}, "Show - 012v2": {12}, "[Group] Show - 012-014 [x264]": {12, 13, 14}, "Show EP015": {15}, "Show 1080p": nil, "Show.mkv": nil} {
		if got := parseAbsolute(in); !reflect.DeepEqual(got, want) {
			t.Errorf("parseAbsolute(%q) = %v, want %v", in, got, want)
		}
	}
}

// A request names seasons: the series added from it monitors those seasons only. Daily and anime series read
// their files by air date and by absolute number.
func TestSeriesRequestSeasonsAndNumbering(t *testing.T) {
	e := setupSeriesLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	root := t.TempDir()
	e.addTVRoot(t, root)
	var owner struct{ ID int64 }
	if err := e.pool.QueryRow(context.Background(), `SELECT id FROM users ORDER BY id LIMIT 1`).Scan(&owner.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO media_requests(media_type, tmdb_id, requested_by, status, seasons) VALUES('tv', 1399, $1, 2, '{2}')`, owner.ID); err != nil {
		t.Fatal(err)
	}
	code, l := o.do("GET", "/api/v1/library/series", nil)
	want(t, "list", code, 200)
	res := l["results"].([]any)
	if len(res) != 1 {
		t.Fatalf("the approved request should add its series: %v", l)
	}
	id := int64(res[0].(map[string]any)["id"].(float64))
	base := fmt.Sprintf("/api/v1/library/series/%d", id)
	if n, sp := monitoredEpisodes(t, o, id); n != 2 || sp {
		t.Fatalf("requested season 2 only: %d episodes monitored (want 2), specials %v", n, sp)
	}

	// daily: files named by air date
	show := filepath.Join(root, "Game Show (2011)")
	writeFile(t, filepath.Join(show, "Game.Show.2011.04.24.720p.HDTV.mkv"), 100)
	writeFile(t, filepath.Join(show, "Game.Show.2012.04.01.720p.HDTV.mkv"), 100)
	writeFile(t, filepath.Join(show, "Game.Show.2013.01.01.720p.HDTV.mkv"), 100) // no such episode
	code, _ = o.do("PUT", base, map[string]any{"path": show})
	want(t, "set path", code, 200)
	files := func() (n int, seasons map[float64]bool) {
		code, d := o.do("POST", base+"/refresh", nil)
		want(t, "refresh", code, 200)
		code, d = o.do("GET", base, nil)
		want(t, "detail", code, 200)
		seasons = map[float64]bool{}
		for _, f := range d["files"].([]any) {
			seasons[f.(map[string]any)["seasonNumber"].(float64)] = true
		}
		return len(d["files"].([]any)), seasons
	}
	if n, _ := files(); n != 0 {
		t.Fatalf("a standard series cannot read air dates: %d files", n)
	}
	code, _ = o.do("PUT", base, map[string]any{"seriesType": "daily"})
	want(t, "daily", code, 200)
	if n, s := files(); n != 2 || !s[1] || !s[2] {
		t.Fatalf("daily series: %d files, seasons %v", n, s)
	}

	// anime: absolute numbers count the regular seasons in order (season 1 has 3 episodes, season 2 has 2)
	for _, n := range []string{"Game.Show.2011.04.24.720p.HDTV.mkv", "Game.Show.2012.04.01.720p.HDTV.mkv", "Game.Show.2013.01.01.720p.HDTV.mkv"} {
		os.Remove(filepath.Join(show, n))
	}
	writeFile(t, filepath.Join(show, "[Group] Game Show - 002 [1080p].mkv"), 100)
	writeFile(t, filepath.Join(show, "[Group] Game Show - 004 [1080p].mkv"), 100)
	writeFile(t, filepath.Join(show, "[Group] Game Show - 099 [1080p].mkv"), 100) // beyond the last episode
	code, _ = o.do("PUT", base, map[string]any{"seriesType": "anime"})
	want(t, "anime", code, 200)
	if n, s := files(); n != 2 || !s[1] || !s[2] {
		t.Fatalf("anime series: %d files, seasons %v", n, s)
	}
}

// Rename files: preview shows the new names, apply renames the ticked ones inside the series folder, the season
// folder follows the series' setting, nothing is overwritten, and a refresh afterwards keeps the files and their quality.
func TestSeriesRenameFiles(t *testing.T) {
	e := setupSeriesLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	viewer, _ := e.member(t, o, "viewer@example.com", auth.Vote)
	root := t.TempDir()
	e.addTVRoot(t, root)
	show := filepath.Join(root, "Game Show (2011)")
	writeFile(t, filepath.Join(show, "Season 1", "Game.Show.S01E01.1080p.WEB-DL.mkv"), 100)
	writeFile(t, filepath.Join(show, "Season 1", "Game.Show.S01E02-E03.1080p.WEB-DL.mkv"), 100)
	writeFile(t, filepath.Join(show, "Game.Show.S02E01.720p.HDTV.x264-GRP.mkv"), 100)
	code, res := o.do("POST", "/api/v1/libraryimport/series", []map[string]any{{"path": show, "tmdbId": 1399}})
	want(t, "import", code, 200)
	id := int64(res["results"].([]any)[0].(map[string]any)["id"].(float64))
	base := fmt.Sprintf("/api/v1/library/series/%d/rename", id)

	code, _ = viewer.do("POST", base, map[string]any{"fileIds": []int64{1}})
	want(t, "apply needs ManageSettings", code, 403)
	preview := func() []any {
		code, d := o.do("GET", base, nil)
		want(t, "preview", code, 200)
		return d["items"].([]any)
	}
	items := preview()
	if len(items) != 3 {
		t.Fatalf("preview: %v", items)
	}
	toOf := map[string]string{}
	var ids []int64
	for _, it := range items {
		m := it.(map[string]any)
		toOf[m["from"].(string)] = m["to"].(string)
		ids = append(ids, int64(m["fileId"].(float64)))
		if m["status"] != "rename" {
			t.Fatalf("status: %v", m)
		}
	}
	for from, to := range map[string]string{
		"Season 1/Game.Show.S01E01.1080p.WEB-DL.mkv":     "Season 1/Game Show - S01E01 - One WEBDL-1080p.mkv",
		"Season 1/Game.Show.S01E02-E03.1080p.WEB-DL.mkv": "Season 1/Game Show - S01E02-E03 - Two + Three WEBDL-1080p.mkv",
		"Game.Show.S02E01.720p.HDTV.x264-GRP.mkv":        "Season 2/Game Show - S02E01 - Four HDTV-720p.mkv",
	} {
		if toOf[from] != to {
			t.Fatalf("%s -> %q, want %q", from, toOf[from], to)
		}
	}
	// a taken name is not overwritten
	writeFile(t, filepath.Join(show, "Season 2", "Game Show - S02E01 - Four HDTV-720p.mkv"), 5)
	for _, it := range preview() {
		if m := it.(map[string]any); m["from"] == "Game.Show.S02E01.720p.HDTV.x264-GRP.mkv" && m["status"] != "exists" {
			t.Fatalf("a taken name: %v", m)
		}
	}
	if err := os.Remove(filepath.Join(show, "Season 2", "Game Show - S02E01 - Four HDTV-720p.mkv")); err != nil {
		t.Fatal(err)
	}
	os.Remove(filepath.Join(show, "Season 2"))

	code, out := o.do("POST", base, map[string]any{"fileIds": ids})
	want(t, "apply", code, 200)
	if out["renamed"].(float64) != 3 {
		t.Fatalf("apply: %v", out)
	}
	for _, p := range toOf {
		if _, err := os.Stat(filepath.Join(show, filepath.FromSlash(p))); err != nil {
			t.Fatalf("missing after rename: %s", p)
		}
	}
	if n := len(preview()); n != 0 {
		t.Fatalf("after renaming there is nothing left to rename: %d", n)
	}
	// a refresh finds the same three files with their quality (and keeps what the old name said about the codec)
	code, d := o.do("POST", fmt.Sprintf("/api/v1/library/series/%d/refresh", id), nil)
	want(t, "refresh", code, 200)
	if d["episodeFileCount"].(float64) != 4 {
		t.Fatalf("refresh after rename: %v", d["episodeFileCount"])
	}
	var codec string
	if err := e.pool.QueryRow(context.Background(), `SELECT video_codec FROM library_episode_files WHERE series_id=$1 AND season_number=2`, id).Scan(&codec); err != nil || codec != "x264" {
		t.Fatalf("codec after rename and refresh: %q (%v)", codec, err)
	}

	// Season Folder off: the files move up into the series folder and the empty season folders go
	code, _ = o.do("PUT", fmt.Sprintf("/api/v1/library/series/%d", id), map[string]any{"seasonFolder": false})
	want(t, "season folder off", code, 200)
	items = preview()
	ids = ids[:0]
	for _, it := range items {
		ids = append(ids, int64(it.(map[string]any)["fileId"].(float64)))
		if to := it.(map[string]any)["to"].(string); strings.Contains(to, "/") {
			t.Fatalf("flat name expected: %s", to)
		}
	}
	code, out = o.do("POST", base, map[string]any{"fileIds": ids})
	want(t, "apply flat", code, 200)
	if out["renamed"].(float64) != float64(len(ids)) {
		t.Fatalf("apply flat: %v", out)
	}
	for _, d := range []string{"Season 1", "Season 2"} {
		if _, err := os.Stat(filepath.Join(show, d)); !os.IsNotExist(err) {
			t.Fatalf("%s should be gone", d)
		}
	}
}

// Naming settings: saved per app, validated, and the rename uses them.
func TestNamingSettings(t *testing.T) {
	e := setupSeriesLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	viewer, _ := e.member(t, o, "viewer@example.com", auth.Vote)
	code, d := viewer.do("GET", "/api/v1/settings/naming", nil)
	want(t, "anyone signed in reads", code, 200)
	st := d["settings"].(map[string]any)["series"].(map[string]any)
	if st["standardEpisodeFormat"] != "{Series Title} - S{season:00}E{episode:00} - {Episode Title} {Quality Full}" || st["colonReplacement"] != "smart" || st["multiEpisodeStyle"] != "prefixedRange" {
		t.Fatalf("defaults: %v", st)
	}
	code, _ = viewer.do("PUT", "/api/v1/settings/naming/series", st)
	want(t, "saving needs ManageSettings", code, 403)
	code, _ = o.do("PUT", "/api/v1/settings/naming/bogus", st)
	want(t, "unknown media", code, 404)
	bad := map[string]any{}
	for k, v := range st {
		bad[k] = v
	}
	bad["standardEpisodeFormat"] = "{Series Title}"
	code, r := o.do("PUT", "/api/v1/settings/naming/series", bad)
	want(t, "format that cannot be read back", code, 400)
	if !strings.Contains(r["error"].(string), "season") {
		t.Fatalf("message: %v", r)
	}
	code, ex := o.do("POST", "/api/v1/settings/naming/series/example", st)
	want(t, "example", code, 200)
	if len(ex["examples"].([]any)) != 5 {
		t.Fatalf("examples: %v", ex)
	}

	root := t.TempDir()
	e.addTVRoot(t, root)
	show := filepath.Join(root, "Game Show (2011)")
	writeFile(t, filepath.Join(show, "Season 1", "Game.Show.S01E01.1080p.WEB-DL.mkv"), 100)
	writeFile(t, filepath.Join(show, "Season 1", "Game.Show.S01E02-E03.1080p.WEB-DL.mkv"), 100)
	code, res := o.do("POST", "/api/v1/libraryimport/series", []map[string]any{{"path": show, "tmdbId": 1399}})
	want(t, "import", code, 200)
	id := int64(res["results"].([]any)[0].(map[string]any)["id"].(float64))
	st["standardEpisodeFormat"] = "{Series Title} {season}x{episode:00} {Episode Title}"
	st["multiEpisodeStyle"] = "extend"
	code, _ = o.do("PUT", "/api/v1/settings/naming/series", st)
	want(t, "save", code, 200)
	code, d = o.do("GET", fmt.Sprintf("/api/v1/library/series/%d/rename", id), nil)
	want(t, "preview", code, 200)
	got := map[string]string{}
	for _, it := range d["items"].([]any) {
		m := it.(map[string]any)
		got[m["from"].(string)] = m["to"].(string)
	}
	if got["Season 1/Game.Show.S01E01.1080p.WEB-DL.mkv"] != "Season 1/Game Show 1x01 One.mkv" {
		t.Fatalf("custom format: %v", got)
	}
	code, d = o.do("GET", "/api/v1/settings/naming", nil)
	want(t, "read back", code, 200)
	if d["settings"].(map[string]any)["series"].(map[string]any)["multiEpisodeStyle"] != "extend" {
		t.Fatalf("saved: %v", d["settings"])
	}
}

// Episode order: TMDB's episode groups can be chosen per series; the episodes are then numbered the way the group does,
// files are matched by those numbers, and an order that cannot be read is not saved.
func TestSeriesEpisodeOrder(t *testing.T) {
	e := setupSeriesLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	viewer, _ := e.member(t, o, "viewer@example.com", auth.Vote)
	root := t.TempDir()
	e.addTVRoot(t, root)
	show := filepath.Join(root, "Game Show (2011)")
	writeFile(t, filepath.Join(show, "Season 1", "Game.Show.S01E04.720p.HDTV.mkv"), 100)
	writeFile(t, filepath.Join(show, "Season 2", "Game.Show.S02E01.720p.HDTV.mkv"), 100)
	code, res := o.do("POST", "/api/v1/libraryimport/series", []map[string]any{{"path": show, "tmdbId": 1399}})
	want(t, "import", code, 200)
	id := int64(res["results"].([]any)[0].(map[string]any)["id"].(float64))
	one := fmt.Sprintf("/api/v1/library/series/%d", id)

	code, d := viewer.do("GET", one+"/episode-orders", nil)
	want(t, "orders", code, 200)
	orders := d["orders"].([]any)
	if len(orders) != 3 || orders[0].(map[string]any)["id"] != "aired" || orders[2].(map[string]any)["id"] != "group:5e0000000000000000000003" ||
		orders[2].(map[string]any)["name"] != "DVD Order" || orders[1].(map[string]any)["name"] != "Absolute Order" {
		t.Fatalf("orders: %v", orders)
	}
	counts := func() (s1, s2 int) {
		code, s := o.do("GET", one, nil)
		want(t, "get", code, 200)
		for _, x := range s["seasons"].([]any) {
			m := x.(map[string]any)
			switch m["seasonNumber"].(float64) {
			case 1:
				s1 = int(m["totalEpisodeCount"].(float64))
			case 2:
				s2 = int(m["totalEpisodeCount"].(float64))
			}
		}
		return
	}
	if s1, s2 := counts(); s1 != 3 || s2 != 2 {
		t.Fatalf("aired order: %d %d", s1, s2)
	}
	// bad values
	for _, bad := range []string{"dvd", "group:", "group:zz", "group:../x"} {
		code, _ = o.do("PUT", one, map[string]any{"episodeOrder": bad})
		want(t, "bad order "+bad, code, 400)
	}
	code, _ = viewer.do("PUT", one, map[string]any{"episodeOrder": "group:5e0000000000000000000003"})
	want(t, "needs ManageSettings", code, 403)
	// a group TMDB does not have is not saved
	code, _ = o.do("PUT", one, map[string]any{"episodeOrder": "group:5e0000000000000000000099"})
	want(t, "unreadable order", code, 502)
	code, s := o.do("GET", one, nil)
	want(t, "get", code, 200)
	if s["episodeOrder"] != "aired" {
		t.Fatalf("order after a failed change: %v", s["episodeOrder"])
	}
	// the DVD order: season 1 has four episodes, season 2 one, and the files are matched by the new numbers
	code, s = o.do("PUT", one, map[string]any{"episodeOrder": "group:5e0000000000000000000003"})
	want(t, "choose DVD order", code, 200)
	if s["episodeOrder"] != "group:5e0000000000000000000003" {
		t.Fatalf("order: %v", s["episodeOrder"])
	}
	if s1, s2 := counts(); s1 != 4 || s2 != 1 {
		t.Fatalf("DVD order: %d %d", s1, s2)
	}
	var title string
	if err := e.pool.QueryRow(context.Background(), `SELECT title FROM library_episodes WHERE series_id=$1 AND season_number=1 AND episode_number=1`, id).Scan(&title); err != nil || title != "One" {
		t.Fatalf("episode 1 of season 1: %q %v", title, err)
	}
	var files int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM library_episode_files WHERE series_id=$1`, id).Scan(&files); err != nil || files != 2 {
		t.Fatalf("files after the change: %d %v", files, err)
	}
	// a refresh keeps the order, and going back restores the aired numbering
	code, _ = o.do("POST", one+"/refresh", nil)
	want(t, "refresh", code, 200)
	if s1, s2 := counts(); s1 != 4 || s2 != 1 {
		t.Fatalf("after a refresh: %d %d", s1, s2)
	}
	code, _ = o.do("PUT", one, map[string]any{"episodeOrder": "aired"})
	want(t, "back to aired", code, 200)
	if s1, s2 := counts(); s1 != 3 || s2 != 2 {
		t.Fatalf("aired order again: %d %d", s1, s2)
	}
}

// Manage Episodes' Delete: the ticked episode files go from disk and from the library, only inside the series
// folder; a link is never followed; another series' file id is refused; viewers cannot.
func TestSeriesDeleteFiles(t *testing.T) {
	e := setupSeriesLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	viewer, _ := e.member(t, o, "viewer@example.com", auth.Vote)
	root := t.TempDir()
	e.addTVRoot(t, root)
	show := filepath.Join(root, "Game Show (2011)")
	outside := t.TempDir()
	writeFile(t, filepath.Join(show, "Season 1", "Game.Show.S01E01.1080p.WEB-DL.mkv"), 100)
	writeFile(t, filepath.Join(show, "Season 1", "Game.Show.S01E02.1080p.WEB-DL.mkv"), 100)
	writeFile(t, filepath.Join(show, "Game.Show.S02E01.720p.HDTV.x264-GRP.mkv"), 100)
	writeFile(t, filepath.Join(outside, "keep.mkv"), 100)
	code, res := o.do("POST", "/api/v1/libraryimport/series", []map[string]any{{"path": show, "tmdbId": 1399}})
	want(t, "import", code, 200)
	id := int64(res["results"].([]any)[0].(map[string]any)["id"].(float64))
	url := fmt.Sprintf("/api/v1/library/series/%d/files/delete", id)
	files := func() map[string]int64 {
		code, d := o.do("GET", fmt.Sprintf("/api/v1/library/series/%d", id), nil)
		want(t, "detail", code, 200)
		m := map[string]int64{}
		for _, f := range d["files"].([]any) {
			fm := f.(map[string]any)
			m[fm["relativePath"].(string)] = int64(fm["id"].(float64))
		}
		return m
	}
	before := files()
	if len(before) != 3 {
		t.Fatalf("files: %v", before)
	}
	one, two, three := before["Season 1/Game.Show.S01E01.1080p.WEB-DL.mkv"], before["Season 1/Game.Show.S01E02.1080p.WEB-DL.mkv"], before["Game.Show.S02E01.720p.HDTV.x264-GRP.mkv"]

	code, _ = viewer.do("POST", url, map[string]any{"fileIds": []int64{one}})
	want(t, "viewer cannot delete", code, 403)
	code, _ = o.do("POST", url, map[string]any{"fileIds": []int64{}})
	want(t, "no ids", code, 400)

	// a file that is really a link to something outside is never followed, and one that is not this series' is unknown
	link := filepath.Join(show, "Season 1", "Game.Show.S01E03.1080p.WEB-DL.mkv")
	if err := os.Symlink(filepath.Join(outside, "keep.mkv"), link); err == nil {
		if _, err := e.pool.Exec(context.Background(), `INSERT INTO library_episode_files(series_id, season_number, episode_numbers, relative_path, size, quality) VALUES($1,1,'{3}','Season 1/Game.Show.S01E03.1080p.WEB-DL.mkv',100,'WEBDL-1080p')`, id); err != nil {
			t.Fatal(err)
		}
		var linkID int64
		if err := e.pool.QueryRow(context.Background(), `SELECT id FROM library_episode_files WHERE series_id=$1 AND episode_numbers='{3}'`, id).Scan(&linkID); err != nil {
			t.Fatal(err)
		}
		_, d := o.do("POST", url, map[string]any{"fileIds": []int64{linkID}})
		if d["deleted"].(float64) != 0 {
			t.Fatalf("a link must not be deleted: %v", d)
		}
		if _, err := os.Stat(filepath.Join(outside, "keep.mkv")); err != nil {
			t.Fatal("the target of the link must stay")
		}
		if _, err := e.pool.Exec(context.Background(), `DELETE FROM library_episode_files WHERE id=$1`, linkID); err != nil {
			t.Fatal(err)
		}
		os.Remove(link)
	}
	_, d := o.do("POST", url, map[string]any{"fileIds": []int64{999999}})
	if d["deleted"].(float64) != 0 || d["results"].([]any)[0].(map[string]any)["status"] != "unknown" {
		t.Fatalf("an unknown id: %v", d)
	}

	code, d = o.do("POST", url, map[string]any{"fileIds": []int64{one, three}})
	want(t, "delete", code, 200)
	if d["deleted"].(float64) != 2 {
		t.Fatalf("deleted: %v", d)
	}
	for _, p := range []string{"Season 1/Game.Show.S01E01.1080p.WEB-DL.mkv", "Game.Show.S02E01.720p.HDTV.x264-GRP.mkv"} {
		if _, err := os.Stat(filepath.Join(show, p)); !os.IsNotExist(err) {
			t.Fatalf("%s should be gone", p)
		}
	}
	if _, err := os.Stat(filepath.Join(show, "Season 1", "Game.Show.S01E02.1080p.WEB-DL.mkv")); err != nil {
		t.Fatal("a file that was not ticked must stay")
	}
	after := files()
	if len(after) != 1 || after["Season 1/Game.Show.S01E02.1080p.WEB-DL.mkv"] != two {
		t.Fatalf("library files after: %v", after)
	}
}

// Subtitle files beside an episode are renamed with it, shown in the preview, and a subtitle file that cannot
// be renamed is reported (the video is still renamed, and the person is told which file kept its name).
func TestSeriesRenameExtras(t *testing.T) {
	e := setupSeriesLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	root := t.TempDir()
	e.addTVRoot(t, root)
	show := filepath.Join(root, "Game Show (2011)")
	writeFile(t, filepath.Join(show, "Season 1", "Game.Show.S01E01.1080p.WEB-DL.mkv"), 100)
	writeFile(t, filepath.Join(show, "Season 1", "Game.Show.S01E01.1080p.WEB-DL.en.srt"), 10)
	writeFile(t, filepath.Join(show, "Season 1", "Game.Show.S01E01.1080p.WEB-DL.de.forced.srt"), 10)
	writeFile(t, filepath.Join(show, "Season 1", "Game.Show.S01E02.1080p.WEB-DL.mkv"), 100)
	writeFile(t, filepath.Join(show, "Season 1", "Game.Show.S01E02.1080p.WEB-DL.en.srt"), 10)
	code, res := o.do("POST", "/api/v1/libraryimport/series", []map[string]any{{"path": show, "tmdbId": 1399}})
	want(t, "import", code, 200)
	id := int64(res["results"].([]any)[0].(map[string]any)["id"].(float64))
	base := fmt.Sprintf("/api/v1/library/series/%d/rename", id)
	code, d := o.do("GET", base, nil)
	want(t, "preview", code, 200)
	var ids []int64
	byFrom := map[string]map[string]any{}
	for _, it := range d["items"].([]any) {
		m := it.(map[string]any)
		ids = append(ids, int64(m["fileId"].(float64)))
		byFrom[m["from"].(string)] = m
	}
	first := byFrom["Season 1/Game.Show.S01E01.1080p.WEB-DL.mkv"]
	ex, _ := first["extras"].([]any)
	if len(ex) != 2 {
		t.Fatalf("preview extras of episode 1: %v", first)
	}
	stem := strings.TrimSuffix(first["to"].(string), ".mkv")
	// a file is already at the new name of episode 2's subtitle file: that one keeps its name, and it is said so
	second := byFrom["Season 1/Game.Show.S01E02.1080p.WEB-DL.mkv"]
	stem2 := strings.TrimSuffix(second["to"].(string), ".mkv")
	writeFile(t, filepath.Join(show, filepath.FromSlash(stem2)+".en.srt"), 5)

	code, res = o.do("POST", base, map[string]any{"fileIds": ids})
	want(t, "apply", code, 200)
	if res["renamed"].(float64) != 2 || res["extrasRenamed"].(float64) != 2 || res["extrasNotRenamed"].(float64) != 1 {
		t.Fatalf("apply: %v", res)
	}
	for _, p := range []string{stem + ".en.srt", stem + ".de.forced.srt"} {
		if _, err := os.Stat(filepath.Join(show, filepath.FromSlash(p))); err != nil {
			t.Fatalf("%s: %v", p, err)
		}
	}
	if _, err := os.Stat(filepath.Join(show, "Season 1", "Game.Show.S01E02.1080p.WEB-DL.en.srt")); err != nil {
		t.Fatal("the subtitle file that could not be renamed keeps its name")
	}
	if b, _ := os.ReadFile(filepath.Join(show, filepath.FromSlash(stem2)+".en.srt")); len(b) != 5 {
		t.Fatal("a file at the new name is never overwritten")
	}
	said := false
	for _, r := range res["results"].([]any) {
		if x, ok := r.(map[string]any)["extrasNotRenamed"].([]any); ok && len(x) == 1 && x[0] == "Season 1/Game.Show.S01E02.1080p.WEB-DL.en.srt" {
			said = true
		}
	}
	if !said {
		t.Fatalf("the result must name the subtitle file that kept its name: %v", res["results"])
	}
}

// A series keeps TMDB's other names (once each, without its own title) so the Series page search can find it by them.
func TestSeriesAlternateTitles(t *testing.T) {
	e := setupSeriesLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	root := t.TempDir()
	e.addTVRoot(t, root)
	show := filepath.Join(root, "Game Show (2011)")
	writeFile(t, filepath.Join(show, "Season 1", "Game.Show.S01E01.1080p.WEB-DL.mkv"), 1000)
	code, _ := o.do("POST", "/api/v1/libraryimport/series", []map[string]any{{"path": show, "tmdbId": 1399}})
	want(t, "import", code, 200)
	code, body := o.do("GET", "/api/v1/library/series", nil)
	want(t, "list", code, 200)
	list, _ := body["results"].([]any)
	if len(list) != 1 {
		t.Fatalf("list: %v", body)
	}
	alt, _ := list[0].(map[string]any)["alternateTitles"].([]any)
	if len(alt) != 1 || alt[0] != "Throne Games" {
		t.Fatalf("alternateTitles = %v, want [Throne Games]", alt)
	}
}

// A request approved later for more seasons of a series that is already in the library monitors those seasons and
// leaves the others as they were; a request that names no seasons monitors them all (#100).
func TestSeriesLaterRequestAddsSeasons(t *testing.T) {
	e := setupSeriesLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	e.addTVRoot(t, t.TempDir())
	var owner int64
	if err := e.pool.QueryRow(context.Background(), `SELECT id FROM users ORDER BY id LIMIT 1`).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO media_requests(media_type, tmdb_id, requested_by, status, seasons) VALUES('tv', 1399, $1, 2, '{2}')`, owner); err != nil {
		t.Fatal(err)
	}
	code, l := o.do("GET", "/api/v1/library/series", nil)
	want(t, "list", code, 200)
	id := int64(l["results"].([]any)[0].(map[string]any)["id"].(float64))
	if n, _ := monitoredEpisodes(t, o, id); n != 2 {
		t.Fatalf("season 2 only: %d episodes monitored (want 2)", n)
	}
	var rid int64
	if err := e.pool.QueryRow(context.Background(), `INSERT INTO media_requests(media_type, tmdb_id, requested_by, status, seasons) VALUES('tv', 1399, $1, 1, '{1}') RETURNING id`, owner).Scan(&rid); err != nil {
		t.Fatal(err)
	}
	code, _ = o.do("POST", fmt.Sprintf("/api/v1/request/%d/approve", rid), nil)
	want(t, "approve", code, 200)
	if n, sp := monitoredEpisodes(t, o, id); n != 5 || sp {
		t.Fatalf("seasons 1 and 2 after the later request: %d episodes monitored (want 5), specials %v", n, sp)
	}
	// Stopping season 1 again and listing the library must not bring it back: only an approval adds.
	code, _ = o.do("PUT", fmt.Sprintf("/api/v1/library/series/%d/seasons/1/monitor", id), map[string]any{"monitored": false})
	want(t, "unmonitor season 1", code, 200)
	code, _ = o.do("GET", "/api/v1/library/series", nil)
	want(t, "list again", code, 200)
	if n, _ := monitoredEpisodes(t, o, id); n != 2 {
		t.Fatalf("season 1 must stay unmonitored: %d episodes monitored (want 2)", n)
	}
}

// Series Update Monitoring: many series in one request, like Music (#98).
func TestSeriesEditorMonitoring(t *testing.T) {
	e := setupSeriesLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	e.addTVRoot(t, t.TempDir())
	var owner int64
	if err := e.pool.QueryRow(context.Background(), `SELECT id FROM users ORDER BY id LIMIT 1`).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO media_requests(media_type, tmdb_id, requested_by, status, seasons) VALUES('tv', 1399, $1, 2, '{2}')`, owner); err != nil {
		t.Fatal(err)
	}
	code, l := o.do("GET", "/api/v1/library/series", nil)
	want(t, "list", code, 200)
	id := int64(l["results"].([]any)[0].(map[string]any)["id"].(float64))
	const path = "/api/v1/library/series/editor/monitoring"
	code, _ = o.do("PUT", path, map[string]any{"seriesIds": []int64{}, "monitor": "all"})
	want(t, "no series", code, 400)
	code, _ = o.do("PUT", path, map[string]any{"seriesIds": []int64{id}, "monitor": "bogus"})
	want(t, "bad option", code, 400)
	code, d := o.do("PUT", path, map[string]any{"seriesIds": []int64{id, 999999}, "monitor": "all"})
	want(t, "bulk monitoring", code, 200)
	if d["updated"].(float64) != 1 {
		t.Fatalf("updated %v", d["updated"])
	}
	if n, _ := monitoredEpisodes(t, o, id); n < 5 {
		t.Fatalf("all episodes should be monitored: %d", n)
	}
	code, d = o.do("PUT", path, map[string]any{"seriesIds": []int64{id}, "monitor": "noChange"})
	if code != 200 || d["updated"].(float64) != 0 {
		t.Fatalf("noChange: %d %v", code, d)
	}
}

// A series page finds the series before and after it with one small request, not by reading the library (#492).
func TestSeriesNeighbors(t *testing.T) {
	e := setupSeriesLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	e.addTVRoot(t, t.TempDir())
	var owner int64
	if err := e.pool.QueryRow(context.Background(), `SELECT id FROM users ORDER BY id LIMIT 1`).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	for _, tmdb := range []int{1399, 2000} {
		if _, err := e.pool.Exec(context.Background(), `INSERT INTO media_requests(media_type, tmdb_id, requested_by, status, seasons) VALUES('tv', $1, $2, 2, '{}')`, tmdb, owner); err != nil {
			t.Fatal(err)
		}
	}
	code, l := o.do("GET", "/api/v1/library/series", nil)
	want(t, "list", code, 200)
	res := l["results"].([]any)
	if len(res) != 2 {
		t.Fatalf("two series expected: %v", l)
	}
	first := int64(res[0].(map[string]any)["id"].(float64))
	second := int64(res[1].(map[string]any)["id"].(float64))
	code, d := o.do("GET", fmt.Sprintf("/api/v1/library/series/%d/neighbors", first), nil)
	want(t, "neighbors of the first", code, 200)
	if d["previous"] != nil || d["next"].(map[string]any)["id"].(float64) != float64(second) {
		t.Fatalf("first series: %v", d)
	}
	code, d = o.do("GET", fmt.Sprintf("/api/v1/library/series/%d/neighbors", second), nil)
	want(t, "neighbors of the second", code, 200)
	if d["next"] != nil || d["previous"].(map[string]any)["id"].(float64) != float64(first) {
		t.Fatalf("second series: %v", d)
	}
	code, _ = o.do("GET", "/api/v1/library/series/999999/neighbors", nil)
	want(t, "unknown series", code, 404)
}
