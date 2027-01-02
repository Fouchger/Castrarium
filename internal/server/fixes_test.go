package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/cache"
	"castrarium/internal/modules"
	"castrarium/internal/scan"
	"castrarium/internal/secrets"
	"castrarium/internal/tmdb"

	"github.com/redis/go-redis/v9"
)

// stubTMDB answers the paths the review-fix tests use and records every call as "path?query".
type stubTMDB struct {
	mu    sync.Mutex
	calls []string
}

func (s *stubTMDB) asked() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Join(s.calls, "\n")
}

func (s *stubTMDB) reset() { s.mu.Lock(); s.calls = nil; s.mu.Unlock() }

func (s *stubTMDB) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.calls = append(s.calls, r.URL.Path+"?"+r.URL.RawQuery)
	s.mu.Unlock()
	switch r.URL.Path {
	case "/movie/7":
		w.Write([]byte(`{"id":7,"title":"Movie 7","release_date":"2026-01-02","credits":{"cast":[],"crew":[]}}`))
	case "/tv/20":
		w.Write([]byte(`{"id":20,"name":"Show","first_air_date":"2025-01-01","seasons":[{"season_number":0},{"season_number":1},{"season_number":2},{"season_number":3}],"credits":{"cast":[],"crew":[]}}`))
	case "/company/777", "/network/777":
		http.Error(w, "boom", http.StatusInternalServerError)
	case "/genre/movie/list":
		w.Write([]byte(`{"genres":[{"id":28,"name":"Action"}]}`))
	case "/configuration/languages":
		w.Write([]byte(`[{"iso_639_1":"fr","english_name":"French","name":"Français"}]`))
	case "/discover/movie", "/discover/tv":
		w.Write([]byte(`{"page":1,"total_pages":1,"total_results":0,"results":[]}`))
	default:
		http.NotFound(w, r)
	}
}

func setupStub(t *testing.T) (*env, *stubTMDB) {
	e := setup(t)
	st := &stubTMDB{}
	tm := httptest.NewServer(st)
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
	return e, st
}

func (e *env) admin(t *testing.T) *client {
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	return o
}

// 1 and 2: every issue of a title is in mediaInfo, and CreateIssues or ManageIssues may report one.
func TestMediaInfoIssuesAndReportPermission(t *testing.T) {
	e, _ := setupStub(t)
	o := e.admin(t)
	creator, creatorID := e.member(t, o, "c@example.com", auth.Request|auth.CreateIssues)
	manager, _ := e.member(t, o, "m@example.com", auth.Request|auth.ManageIssues)
	viewer, _ := e.member(t, o, "v@example.com", auth.Request|auth.ViewIssues)
	plain, _ := e.member(t, o, "p@example.com", auth.Request)

	body := func(msg string) map[string]any {
		return map[string]any{"issueType": 2, "message": msg, "mediaId": 20, "mediaType": "tv", "problemSeason": 1, "problemEpisode": 2}
	}
	// Only a title that is in the library can be reported, so this series is put there first.
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO media_items(source, external_id, library_id, media_type, title, tmdb_id) VALUES('jellyfin','jf1','1','tv','Show',20)`); err != nil {
		t.Fatal(err)
	}
	code, _ := creator.do("POST", "/api/v1/issue", map[string]any{"issueType": 2, "message": "x", "mediaId": 21, "mediaType": "tv"})
	want(t, "a title with no media record is refused", code, 404)
	code, first := creator.do("POST", "/api/v1/issue", body("No sound"))
	want(t, "CreateIssues reports", code, 201)
	code, _ = manager.do("POST", "/api/v1/issue", body("Wrong audio"))
	want(t, "ManageIssues alone reports", code, 201)
	code, _ = viewer.do("POST", "/api/v1/issue", body("x"))
	want(t, "ViewIssues alone does not", code, 403)
	code, _ = plain.do("POST", "/api/v1/issue", body("x"))
	want(t, "no permission does not", code, 403)
	code, _ = o.do("POST", fmt.Sprintf("/api/v1/issue/%d/resolved", int64(first["id"].(float64))), nil)
	want(t, "resolve", code, 200)

	issues := func(c *client) []any {
		_, show := c.do("GET", "/api/v1/tv/20", nil)
		return show["mediaInfo"].(map[string]any)["issues"].([]any)
	}
	for _, c := range []*client{o, viewer, manager} {
		is := issues(c)
		if len(is) != 2 {
			t.Fatalf("open and resolved issues are both listed: %v", is)
		}
		newest, oldest := is[0].(map[string]any), is[1].(map[string]any)
		if newest["message"] != "Wrong audio" || newest["status"].(float64) != 1 || oldest["message"] != "No sound" || oldest["status"].(float64) != 2 {
			t.Fatalf("issues: %v", is)
		}
		if oldest["issueType"].(float64) != 2 || oldest["problemSeason"].(float64) != 1 || oldest["problemEpisode"].(float64) != 2 || oldest["createdAt"] == nil {
			t.Fatalf("issue fields: %v", oldest)
		}
		cb := oldest["createdBy"].(map[string]any)
		if cb["id"].(float64) != float64(creatorID) || cb["displayName"] != "c" {
			t.Fatalf("createdBy: %v", cb)
		}
	}
	if len(issues(creator)) != 0 || len(issues(plain)) != 0 {
		t.Fatal("people who may not view issues must not see them")
	}
}

// 3: ids that cannot be TMDB ids are 404, a TMDB 404 is 404, and a real failure stays 502.
func TestDiscoverInvalidIDs(t *testing.T) {
	e, _ := setupStub(t)
	o := e.admin(t)
	for _, p := range []string{
		"/api/v1/discover/movies/studio/abc", "/api/v1/discover/movies/studio/-1", "/api/v1/discover/movies/studio/99999999999999999999",
		"/api/v1/discover/tv/network/abc", "/api/v1/discover/tv/network/1e5", "/api/v1/discover/movies/genre/abc", "/api/v1/discover/tv/genre/999999999999",
		"/api/v1/discover/movies/language/abc1", "/api/v1/discover/movies/language/x",
		"/api/v1/discover/movies/studio/555", "/api/v1/discover/tv/network/555", "/api/v1/discover/movies/genre/1", "/api/v1/discover/movies/language/zz",
		"/api/v1/movie/abc", "/api/v1/tv/99999999999999",
	} {
		code, out := o.do("GET", p, nil)
		if code != 404 || out["error"] == nil {
			t.Errorf("%s: got %d %v, want 404 with an error", p, code, out)
		}
	}
	for _, p := range []string{"/api/v1/discover/movies/studio/777", "/api/v1/discover/tv/network/777"} {
		if code, _ := o.do("GET", p, nil); code != 502 {
			t.Errorf("%s: upstream failure must stay 502, got %d", p, code)
		}
	}
	if code, out := o.do("GET", "/api/v1/discover/movies/genre/28", nil); code != 200 || out["genre"].(map[string]any)["name"] != "Action" {
		t.Errorf("a real genre: %d %v", code, out)
	}
	if code, _ := o.do("GET", "/api/v1/discover/movies/language/fr", nil); code != 200 {
		t.Errorf("a real language: %d", code)
	}
}

// 4: Recently Added and the watchlist need RECENT_VIEW and WATCHLIST_VIEW (or Admin).
func TestRecentAndWatchlistPermissions(t *testing.T) {
	e, _ := setupStub(t)
	o := e.admin(t)
	plain, _ := e.member(t, o, "p@example.com", auth.Request)
	recent, _ := e.member(t, o, "r@example.com", auth.Request|auth.RecentView)
	wl, _ := e.member(t, o, "w@example.com", auth.Request|auth.WatchlistView)

	for _, c := range []struct {
		who         *client
		name        string
		recent, wlv int
	}{{plain, "plain", 403, 403}, {recent, "recent", 200, 403}, {wl, "watchlist", 403, 200}, {o, "admin", 200, 200}} {
		code, out := c.who.do("GET", "/api/v1/discover/recentlyadded", nil)
		want(t, c.name+" recentlyadded", code, c.recent)
		if code == 403 && out["error"] != "You do not have permission to view recently added titles." {
			t.Errorf("message: %v", out)
		}
		code, out = c.who.do("GET", "/api/v1/discover/watchlist", nil)
		want(t, c.name+" watchlist", code, c.wlv)
		if code == 403 && out["error"] != "You do not have permission to view the watchlist." {
			t.Errorf("message: %v", out)
		}
	}
}

// 7: language and regions come from the user, then the global settings, then en and US.
func TestLanguageAndRegionSettings(t *testing.T) {
	e, st := setupStub(t)
	o := e.admin(t)
	ann, annID := e.member(t, o, "ann@example.com", auth.Request)
	bob, _ := e.member(t, o, "bob@example.com", auth.Request)
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `UPDATE user_settings SET locale='fr', discover_region='NZ', streaming_region='GB', original_language='ja' WHERE user_id=$1`, annID); err != nil {
		t.Fatal(err)
	}

	region := func(c *client) (string, string, string) {
		code, show := c.do("GET", "/api/v1/movie/7", nil)
		want(t, "title", code, 200)
		return show["locale"].(string), show["discoverRegion"].(string), show["streamingRegion"].(string)
	}
	if l, d, s := region(ann); l != "fr" || d != "NZ" || s != "GB" {
		t.Fatalf("user settings: %s %s %s", l, d, s)
	}
	if got := st.asked(); !strings.Contains(got, "/movie/7?") || !strings.Contains(got, "language=fr") || !strings.Contains(got, "include_video_language=fr%2Cen") {
		t.Fatalf("the title was asked for in the user's language: %s", got)
	}
	if l, d, s := region(bob); l != "en" || d != "US" || s != "US" {
		t.Fatalf("defaults: %s %s %s", l, d, s)
	}
	if !strings.Contains(st.asked(), "language=en") {
		t.Fatalf("a second user must not share the first user's cached title: %s", st.asked())
	}

	// the global settings fill in what the user left empty
	code, _ := o.do("POST", "/api/v1/settings/main", map[string]any{"locale": "de", "discoverRegion": "DE", "streamingRegion": "AT", "originalLanguage": "all"})
	want(t, "save global settings", code, 200)
	if code, _ = o.do("POST", "/api/v1/settings/main", map[string]any{"locale": "not a locale"}); code != 400 {
		t.Fatalf("bad locale: %d", code)
	}
	if l, d, s := region(bob); l != "de" || d != "DE" || s != "AT" {
		t.Fatalf("global settings: %s %s %s", l, d, s)
	}
	if l, d, s := region(ann); l != "fr" || d != "NZ" || s != "GB" {
		t.Fatalf("the user's own settings win: %s %s %s", l, d, s)
	}

	// lists: language, region and the saved original language; per-user cache keys
	st.reset()
	for _, c := range []*client{ann, bob} {
		if code, _ := c.do("GET", "/api/v1/discover/movies", nil); code != 200 {
			t.Fatalf("list: %d", code)
		}
	}
	got := st.asked()
	if !strings.Contains(got, "language=fr") || !strings.Contains(got, "region=NZ") || !strings.Contains(got, "with_original_language=ja") ||
		!strings.Contains(got, "language=de") || !strings.Contains(got, "region=DE") {
		t.Fatalf("discover list calls: %s", got)
	}
	if strings.Contains(got, "language=en") {
		t.Fatalf("nothing hardcodes en any more: %s", got)
	}
	st.reset()
	if code, _ := ann.do("GET", "/api/v1/genres/movie", nil); code != 200 || !strings.Contains(st.asked(), "/genre/movie/list?api_key=k&language=fr") {
		t.Fatalf("genres: %d %s", code, st.asked())
	}
	st.reset()
	ann.do("GET", "/api/v1/watchproviders/movies", nil)
	if !strings.Contains(st.asked(), "watch_region=GB") {
		t.Fatalf("providers default to the streaming region: %s", st.asked())
	}
	st.reset()
	ann.do("GET", "/api/v1/discover/movies?watchProviders=8", nil)
	if !strings.Contains(st.asked(), "watch_region=GB") || !strings.Contains(st.asked(), "with_watch_providers=8") {
		t.Fatalf("discover watch region: %s", st.asked())
	}
}

type fakeSource struct{ items []scan.Item }

func (f fakeSource) Items(ctx context.Context, lib scan.Library, start, size int) ([]scan.Item, int, error) {
	if start > 0 {
		return nil, len(f.items), nil
	}
	return f.items, len(f.items), nil
}

func runScan(t *testing.T, e *env, items []scan.Item) {
	t.Helper()
	sc := scan.New(e.pool)
	sc.Run("jellyfin", fakeSource{items}, []scan.Library{{ID: "1", Name: "TV", Type: "show", Enabled: true}})
	for i := 0; sc.Status().Running; i++ {
		if i > 200 {
			t.Fatal("scan did not finish")
		}
		time.Sleep(25 * time.Millisecond)
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
}

// 8: a series that holds some of its seasons is partially available (4); all of them make it available (5).
func TestPartialAvailability(t *testing.T) {
	e, _ := setupStub(t)
	o := e.admin(t)
	ann, _ := e.member(t, o, "ann@example.com", auth.Request)

	status := func(c *client) (int, map[int]int) {
		_, show := c.do("GET", "/api/v1/tv/20", nil)
		mi := show["mediaInfo"].(map[string]any)
		ss := map[int]int{}
		for _, s := range mi["seasons"].([]any) {
			m := s.(map[string]any)
			ss[int(m["seasonNumber"].(float64))] = int(m["status"].(float64))
		}
		return int(mi["status"].(float64)), ss
	}

	runScan(t, e, []scan.Item{{ExternalID: "jf1", Title: "Show", TMDB: 20, Seasons: []scan.Season{{Number: 0, Episodes: 2}, {Number: 1, Episodes: 8}}}})
	if st, ss := status(ann); st != 4 || len(ss) != 1 || ss[1] != 5 {
		t.Fatalf("one of three seasons: status %d seasons %v", st, ss)
	}
	// the list endpoints use the same rule
	if _, tr := ann.do("GET", "/api/v1/discover/tv", nil); tr == nil {
		t.Fatal("list")
	}

	// the missing seasons can be requested, the held one cannot
	code, _ := ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "tv", "mediaId": 20, "seasons": []int{1}})
	want(t, "held season", code, 409)
	code, rq := o.do("POST", "/api/v1/request", map[string]any{"mediaType": "tv", "mediaId": 20, "seasons": []int{2}})
	want(t, "missing season", code, 201)
	if rq["media"].(map[string]any)["status"].(float64) != 4 {
		t.Fatalf("request media status: %v", rq["media"])
	}
	if st, ss := status(ann); st != 4 || ss[1] != 5 || ss[2] != 3 {
		t.Fatalf("merged seasons: status %d seasons %v", st, ss)
	}
	// SQL filters agree with titleState
	count := func(path string) int { return total(t, o, path) }
	if count("/api/v1/request?filter=processing") != 1 || count("/api/v1/request?filter=available") != 0 {
		t.Fatal("a partially available series still has an open request")
	}
	_, cnt := o.do("GET", "/api/v1/request/count", nil)
	if cnt["processing"].(float64) != 1 || cnt["available"].(float64) != 0 {
		t.Fatalf("count while partial: %v", cnt)
	}

	// a later scan finds the rest
	runScan(t, e, []scan.Item{{ExternalID: "jf1", Title: "Show", TMDB: 20, Seasons: []scan.Season{{Number: 1, Episodes: 8}, {Number: 2, Episodes: 8}, {Number: 3, Episodes: 4}}}})
	if st, ss := status(ann); st != 5 || len(ss) != 3 {
		t.Fatalf("all seasons: status %d seasons %v", st, ss)
	}
	_, cnt = o.do("GET", "/api/v1/request/count", nil)
	if cnt["processing"].(float64) != 0 || cnt["available"].(float64) != 1 {
		t.Fatalf("count when complete: %v", cnt)
	}
	code, _ = ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "tv", "mediaId": 20, "seasons": []int{3}})
	want(t, "complete series", code, 409)

	// an item whose seasons are unknown (nil) leaves what is stored; a series with no seasons stored counts as complete
	runScan(t, e, []scan.Item{{ExternalID: "jf1", Title: "Show", TMDB: 20}})
	if st, _ := status(ann); st != 5 {
		t.Fatalf("unknown seasons keep the stored ones: %d", st)
	}
	// (a title the server no longer lists is dropped with its seasons, so the scan lists both)
	runScan(t, e, []scan.Item{{ExternalID: "jf1", Title: "Show", TMDB: 20}, {ExternalID: "jf2", Title: "Other", TMDB: 21}})
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM media_item_seasons`).Scan(&n); err != nil || n != 3 {
		t.Fatalf("stored seasons: %d %v", n, err)
	}
}

func TestPartialStatusUnit(t *testing.T) {
	lib := &libRef{"plex", "1"}
	cases := []struct {
		name string
		s    *titleState
		want int
	}{
		{"some", &titleState{lib: lib, libSeasons: []int32{1}, totalSeasons: []int32{1, 2}}, 4},
		{"all", &titleState{lib: lib, libSeasons: []int32{1, 2}, totalSeasons: []int32{1, 2}}, 5},
		{"extra", &titleState{lib: lib, libSeasons: []int32{1, 2, 3}, totalSeasons: []int32{1, 2}}, 5},
		{"totals unknown", &titleState{lib: lib, libSeasons: []int32{1}}, 5},
		{"no seasons recorded", &titleState{lib: lib, totalSeasons: []int32{1, 2}}, 5},
		{"no overlap", &titleState{lib: lib, libSeasons: []int32{7}, totalSeasons: []int32{1, 2}}, 5},
		{"override wins", &titleState{lib: lib, override: []int32{2}, libSeasons: []int32{1}, totalSeasons: []int32{1, 2}}, 5},
	}
	for _, c := range cases {
		if got := c.s.status(); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
}

func TestFillSeasons(t *testing.T) {
	items := []scan.Item{{ExternalID: "a"}, {ExternalID: "b"}, {ExternalID: "bad"}}
	fillSeasons(t.Context(), items, func(ctx context.Context, id string) ([]scan.Season, error) {
		if id == "bad" {
			return nil, fmt.Errorf("down")
		}
		return []scan.Season{{Number: 1, Episodes: len(id)}}, nil
	})
	if len(items[0].Seasons) != 1 || len(items[1].Seasons) != 1 || items[2].Seasons != nil {
		t.Fatalf("seasons: %+v", items)
	}
}
