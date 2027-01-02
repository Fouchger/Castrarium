package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"castrarium/internal/auth"
	"castrarium/internal/cache"
	"castrarium/internal/modules"
	"castrarium/internal/secrets"
	"castrarium/internal/store"
	"castrarium/internal/tmdb"

	"github.com/redis/go-redis/v9"
)

// ---- unit tests (no database) ----

func TestTitleStatus(t *testing.T) {
	req := func(st int) reqRow { return reqRow{Status: st} }
	cases := []struct {
		name string
		s    *titleState
		want int
	}{
		{"nothing", nil, 0},
		{"empty", &titleState{}, 0},
		{"library wins", &titleState{lib: &libRef{"plex", "1"}, blocked: true, reqs: []reqRow{req(reqPending)}}, 5},
		{"blocked", &titleState{blocked: true, reqs: []reqRow{req(reqPending)}}, 6},
		{"pending", &titleState{reqs: []reqRow{req(reqPending)}}, 2},
		{"approved", &titleState{reqs: []reqRow{req(reqPending), req(reqApproved)}}, 3},
		{"declined only", &titleState{reqs: []reqRow{req(reqDeclined)}}, 0},
	}
	for _, c := range cases {
		if got := c.s.status(); got != c.want {
			t.Errorf("%s: status %d, want %d", c.name, got, c.want)
		}
	}
}

func TestMediaLink(t *testing.T) {
	pl := store.Plex{MachineID: "abc123"}
	link, srv, ok := mediaLink(&libRef{"plex", "4242"}, pl, store.Jellyfin{})
	if !ok || srv != "plex" || link != "https://app.plex.tv/desktop#!/server/abc123/details?key=%2Flibrary%2Fmetadata%2F4242" {
		t.Fatalf("plex link: %v %q %q", ok, srv, link)
	}
	pl.WebAppURL = "http://nas:32400/web/"
	if link, _, _ = mediaLink(&libRef{"plex", "7"}, pl, store.Jellyfin{}); !strings.HasPrefix(link, "http://nas:32400/web#!/server/abc123/") {
		t.Fatalf("plex web app url: %q", link)
	}
	jf := store.Jellyfin{Host: "jf.lan", Port: 8096, ServerID: "srv1", URLBase: "jelly"}
	link, srv, ok = mediaLink(&libRef{"jellyfin", "ff00"}, store.Plex{}, jf)
	if !ok || srv != "jellyfin" || link != "http://jf.lan:8096/jelly/web/index.html#!/details?id=ff00&serverId=srv1" {
		t.Fatalf("jellyfin link: %v %q %q", ok, srv, link)
	}
	// missing settings: no invented link
	if _, _, ok = mediaLink(&libRef{"plex", "1"}, store.Plex{}, jf); ok {
		t.Error("plex link without a machine id")
	}
	if _, _, ok = mediaLink(&libRef{"jellyfin", "1"}, pl, store.Jellyfin{Host: "h"}); ok {
		t.Error("jellyfin link without a server id")
	}
	if _, _, ok = mediaLink(nil, pl, jf); ok {
		t.Error("link without a library item")
	}
}

func TestParseSeasons(t *testing.T) {
	if l, all, ok := parseSeasons(json.RawMessage(`[1,2]`)); !ok || all || len(l) != 2 {
		t.Errorf("list: %v %v %v", l, all, ok)
	}
	if _, all, ok := parseSeasons(json.RawMessage(`"all"`)); !ok || !all {
		t.Error(`"all"`)
	}
	if _, _, ok := parseSeasons(json.RawMessage(`"some"`)); ok {
		t.Error(`"some" must be refused`)
	}
	if _, _, ok := parseSeasons(json.RawMessage(`{"a":1}`)); ok {
		t.Error("an object must be refused")
	}
}

func TestRatingMatching(t *testing.T) {
	if j := jaro("martha", "marhta"); j < 0.944 || j > 0.945 {
		t.Errorf("jaro(martha, marhta) = %v", j)
	}
	if jaro("abc", "xyz") != 0 || jaro("", "") != 1 {
		t.Error("jaro edge cases")
	}
	hits := []rtHit{
		{Title: "Dune: Part Two", ReleaseYear: 2024, RT: &struct {
			AudienceScore  int  `json:"audienceScore"`
			CriticsScore   int  `json:"criticsScore"`
			CertifiedFresh bool `json:"certifiedFresh"`
		}{95, 92, true}},
		{Title: "Dune", ReleaseYear: 1984},
	}
	if h := bestHit(hits, "Dune: Part Two", 2024); h == nil || h.ReleaseYear != 2024 {
		t.Fatalf("best hit: %v", h)
	}
	if h := bestHit(hits, "Something Else Entirely", 1950); h != nil {
		t.Fatalf("a poor match must be dropped, got %v", h)
	}
}

// stubRatings serves the two outside services.
func stubRatings(t *testing.T, calls *[]string) *ratingClient {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*calls = append(*calls, r.Method+" "+r.URL.Path+" "+r.Header.Get("x-algolia-application-id"))
		switch {
		case strings.HasPrefix(r.URL.Path, "/1/indexes/"):
			w.Write([]byte(`{"results":[{"index":"content_rt","hits":[{"title":"Seven","releaseYear":2026,"vanity":"seven","rottenTomatoes":{"audienceScore":80,"criticsScore":90,"certifiedFresh":true}}]}]}`))
		case r.URL.Path == "/v1/movie/imdb/tt0000007":
			w.Write([]byte(`[{"ImdbId":"tt0000007","Title":"Seven","MovieRatings":{"Imdb":{"Count":1234,"Value":7.7}}}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return &ratingClient{hc: srv.Client(), algoliaBase: srv.URL, radarrBase: srv.URL}
}

func TestRatingsEndpoints(t *testing.T) {
	tm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/movie/7":
			w.Write([]byte(`{"id":7,"title":"Seven","release_date":"2026-01-02","imdb_id":"tt0000007"}`))
		case "/movie/8":
			w.Write([]byte(`{"id":8,"title":"Zzzz Qqqq","release_date":"1950-01-02","imdb_id":"tt0000008"}`))
		case "/tv/9":
			w.Write([]byte(`{"id":9,"name":"Seven","first_air_date":"2026-05-05"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer tm.Close()
	var calls []string
	d := &discoverAPI{tm: tmdb.New("k", tm.URL), blobs: &cache.MemBlobs{}, log: quiet, rat: stubRatings(t, &calls)}
	get := func(h http.HandlerFunc, id string) (int, map[string]any) {
		r := httptest.NewRequest("GET", "/x", nil)
		r.SetPathValue("id", id)
		w := httptest.NewRecorder()
		h(w, r)
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	code, out := get(d.movieRatings, "7")
	if code != 200 {
		t.Fatalf("combined: %d %v", code, out)
	}
	rt, im := out["rt"].(map[string]any), out["imdb"].(map[string]any)
	if rt["criticsRating"] != "Certified Fresh" || rt["criticsScore"].(float64) != 90 || rt["url"] != "https://www.rottentomatoes.com/m/seven" || rt["audienceRating"] != "Upright" {
		t.Fatalf("rt: %v", rt)
	}
	if im["criticsScore"].(float64) != 7.7 || im["criticsScoreCount"].(float64) != 1234 || im["url"] != "https://www.imdb.com/title/tt0000007" {
		t.Fatalf("imdb: %v", im)
	}
	if !strings.Contains(strings.Join(calls, "|"), "POST /1/indexes/*/queries 79FRDP12PN") {
		t.Fatalf("algolia call: %v", calls)
	}
	n := len(calls)
	if code, _ = get(d.movieRatings, "7"); code != 200 || len(calls) != n {
		t.Fatalf("second call must come from the cache: %d, %d calls", code, len(calls)-n)
	}
	if code, out = get(d.movieRatings, "8"); code != 404 || out["message"] != "No ratings found." {
		t.Fatalf("no ratings: %d %v", code, out)
	}
	code, out = get(d.tvRatings, "9")
	if code != 200 || out["criticsRating"] != "Fresh" || out["url"] != "https://www.rottentomatoes.com/tv/seven" {
		t.Fatalf("tv ratings: %d %v", code, out)
	}
	if code, _ = get(d.movieRatings, "999"); code != 404 {
		t.Fatalf("unknown movie: %d", code)
	}
}

// ---- integration tests (PostgreSQL and Redis) ----

// setupTitles is setup plus a TMDB stub and the title routes' dependencies.
func setupTitles(t *testing.T) *env {
	e := setup(t)
	tm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/movie/7", "/movie/8", "/movie/9":
			id := r.URL.Path[len("/movie/"):]
			fmt.Fprintf(w, `{"id":%s,"title":"Movie %s","release_date":"2026-01-02","poster_path":"/p.jpg","overview":"o","genre_ids":[],"credits":{"cast":[],"crew":[]}}`, id, id)
		case "/tv/20":
			w.Write([]byte(`{"id":20,"name":"Show","first_air_date":"2025-01-01","seasons":[{"season_number":0},{"season_number":1},{"season_number":2},{"season_number":3}],"credits":{"cast":[],"crew":[]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(tm.Close)
	e.tmdbURL = tm.URL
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

// member makes a local user with exactly the given permissions and returns a client signed in as them.
func (e *env) member(t *testing.T, owner *client, email string, perms auth.Permission) (*client, int64) {
	t.Helper()
	code, out := owner.do("POST", "/api/v1/user", map[string]string{"email": email, "username": strings.Split(email, "@")[0], "password": "password-123"})
	want(t, "create "+email, code, 201)
	id := int64(out["id"].(float64))
	if _, err := e.pool.Exec(context.Background(), `UPDATE users SET permissions=$1 WHERE id=$2`, int64(perms), id); err != nil {
		t.Fatal(err)
	}
	c := e.client()
	want(t, "login "+email, c.login(email, "password-123"), 200)
	return c, id
}

func TestRequestsLifecycle(t *testing.T) {
	e := setupTitles(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	ann, annID := e.member(t, o, "ann@example.com", auth.Request)
	bob, _ := e.member(t, o, "bob@example.com", auth.Request|auth.RequestView)
	nobody, _ := e.member(t, o, "nobody@example.com", auth.Vote)
	auto, _ := e.member(t, o, "auto@example.com", auth.Request|auth.AutoApproveMovie)

	// permissions
	code, _ := nobody.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 7})
	want(t, "no request permission", code, 403)
	code, _ = ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "book", "mediaId": 7})
	want(t, "bad type", code, 400)
	code, _ = ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 404})
	want(t, "unknown title", code, 404)
	code, _ = (&client{e: e, http: &http.Client{}}).do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 7})
	want(t, "signed out", code, 401)

	// a plain user's request is pending; a duplicate is refused
	code, req := ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 7})
	want(t, "request", code, 201)
	if req["status"].(float64) != 1 || req["media"].(map[string]any)["status"].(float64) != 2 || req["requestedBy"].(map[string]any)["id"].(float64) != float64(annID) {
		t.Fatalf("request: %v", req)
	}
	code, dup := bob.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 7})
	want(t, "duplicate", code, 409)
	if dup["error"] != "Request for this media already exists." {
		t.Fatalf("duplicate message: %v", dup)
	}
	// an auto-approver's request is approved at once
	code, req2 := auto.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 8})
	want(t, "auto request", code, 201)
	if req2["status"].(float64) != 2 || req2["media"].(map[string]any)["status"].(float64) != 3 {
		t.Fatalf("auto-approved: %v", req2)
	}
	// 4K is not supported
	code, _ = o.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 9, "is4k": true})
	want(t, "4k", code, 400)

	// tv: seasons
	code, _ = ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "tv", "mediaId": 20})
	want(t, "no seasons", code, 400)
	code, _ = ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "tv", "mediaId": 20, "seasons": []int{9}})
	want(t, "bad season", code, 400)
	code, tv := ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "tv", "mediaId": 20, "seasons": []int{1}})
	want(t, "tv request", code, 201)
	if s := tv["seasons"].([]any); len(s) != 1 || s[0].(map[string]any)["seasonNumber"].(float64) != 1 {
		t.Fatalf("tv seasons: %v", tv)
	}
	code, _ = bob.do("POST", "/api/v1/request", map[string]any{"mediaType": "tv", "mediaId": 20, "seasons": []int{1}})
	want(t, "tv duplicate season", code, 409)
	code, tv2 := bob.do("POST", "/api/v1/request", map[string]any{"mediaType": "tv", "mediaId": 20, "seasons": "all"})
	want(t, "tv all keeps the free seasons", code, 201)
	if s := tv2["seasons"].([]any); len(s) != 2 {
		t.Fatalf("all minus requested: %v", tv2["seasons"])
	}

	// title pages carry mediaInfo
	code, m7 := ann.do("GET", "/api/v1/movie/7", nil)
	want(t, "movie page", code, 200)
	mi := m7["mediaInfo"].(map[string]any)
	if mi["status"].(float64) != 2 || len(mi["requests"].([]any)) != 1 || mi["tmdbId"].(float64) != 7 || m7["onUserWatchlist"] != false {
		t.Fatalf("movie mediaInfo: %v", m7)
	}
	_, show := ann.do("GET", "/api/v1/tv/20", nil)
	if seasons := show["mediaInfo"].(map[string]any)["seasons"].([]any); len(seasons) != 3 {
		t.Fatalf("tv mediaInfo seasons: %v", seasons)
	}
	if _, m9 := ann.do("GET", "/api/v1/movie/9", nil); m9["mediaInfo"] != nil {
		t.Fatalf("unknown title must have no mediaInfo: %v", m9["mediaInfo"])
	}

	// listing: owners see their own, RequestView sees all
	code, list := ann.do("GET", "/api/v1/request", nil)
	want(t, "ann list", code, 200)
	if list["pageInfo"].(map[string]any)["results"].(float64) != 2 { // movie 7 and tv season 1
		t.Fatalf("ann sees her own only: %v", list["pageInfo"])
	}
	_, list = bob.do("GET", "/api/v1/request?take=2&skip=2&sort=added", nil)
	pi := list["pageInfo"].(map[string]any)
	if pi["results"].(float64) != 4 || pi["pages"].(float64) != 2 || pi["page"].(float64) != 2 || len(list["results"].([]any)) != 2 {
		t.Fatalf("bob page 2: %v", list)
	}
	_, list = o.do("GET", "/api/v1/request?filter=pending", nil)
	if list["pageInfo"].(map[string]any)["results"].(float64) != 3 {
		t.Fatalf("pending: %v", list["pageInfo"])
	}
	_, list = o.do("GET", fmt.Sprintf("/api/v1/request?requestedBy=%d", annID), nil)
	if list["pageInfo"].(map[string]any)["results"].(float64) != 2 {
		t.Fatalf("requestedBy: %v", list["pageInfo"])
	}
	_, cnt := o.do("GET", "/api/v1/request/count", nil)
	if cnt["total"].(float64) != 4 || cnt["pending"].(float64) != 3 || cnt["approved"].(float64) != 1 || cnt["movie"].(float64) != 2 || cnt["tv"].(float64) != 2 {
		t.Fatalf("count: %v", cnt)
	}

	// one request, approve/decline, delete
	id := fmt.Sprint(int64(req["id"].(float64)))
	code, _ = bob.do("GET", "/api/v1/request/"+id, nil)
	want(t, "bob may view (RequestView)", code, 200)
	code, _ = nobody.do("GET", "/api/v1/request/"+id, nil)
	want(t, "stranger may not view", code, 403)
	code, _ = ann.do("POST", "/api/v1/request/"+id+"/approve", nil)
	want(t, "approve needs ManageRequests", code, 403)
	code, ok := o.do("POST", "/api/v1/request/"+id+"/approve", nil)
	want(t, "approve", code, 200)
	if ok["status"].(float64) != 2 || ok["modifiedBy"] == nil {
		t.Fatalf("approved: %v", ok)
	}
	code, again := o.do("POST", "/api/v1/request/"+id+"/decline", nil)
	want(t, "handled request cannot be declined", code, 409)
	if again["error"] != "Only pending requests can be approved or declined." {
		t.Fatalf("decline message: %v", again)
	}
	code, no := o.do("POST", "/api/v1/request/"+fmt.Sprint(int64(tv2["id"].(float64)))+"/decline", nil)
	want(t, "decline", code, 200)
	if no["status"].(float64) != 3 {
		t.Fatalf("declined: %v", no)
	}
	code, _ = o.do("GET", "/api/v1/request/99999", nil)
	want(t, "missing", code, 404)
	code, _ = ann.do("DELETE", "/api/v1/request/"+id, nil)
	want(t, "owner cannot delete a handled request", code, 401)
	code, _ = o.do("DELETE", "/api/v1/request/"+id, nil)
	want(t, "admin delete", code, 204)
	tvID := fmt.Sprint(int64(tv["id"].(float64)))
	code, _ = bob.do("DELETE", "/api/v1/request/"+tvID, nil)
	want(t, "other user cannot delete", code, 401)
	code, _ = ann.do("DELETE", "/api/v1/request/"+tvID, nil)
	want(t, "owner deletes own pending request", code, 204)

	// a library title cannot be requested, and carries the play link
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `INSERT INTO media_items(source, external_id, library_id, media_type, title, tmdb_id) VALUES('plex','5551','1','movie','Movie 9',9)`); err != nil {
		t.Fatal(err)
	}
	code, _ = ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 9})
	want(t, "already available", code, 409)
	_, m9 := ann.do("GET", "/api/v1/movie/9", nil)
	mi = m9["mediaInfo"].(map[string]any)
	if mi["status"].(float64) != 5 || mi["mediaUrl"] != nil {
		t.Fatalf("library mediaInfo without Plex settings must not invent a link: %v", mi)
	}
	if err := store.NewSettings(e.pool).SavePlex(ctx, store.Plex{Name: "P", MachineID: "mach1", Port: 32400}); err != nil {
		t.Fatal(err)
	}
	_, m9 = ann.do("GET", "/api/v1/movie/9", nil)
	mi = m9["mediaInfo"].(map[string]any)
	if mi["mediaUrl"] != "https://app.plex.tv/desktop#!/server/mach1/details?key=%2Flibrary%2Fmetadata%2F5551" || mi["mediaServer"] != "plex" {
		t.Fatalf("play link: %v", mi)
	}
}

func TestIssuesWatchlistBlocklist(t *testing.T) {
	e := setupTitles(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	ann, annID := e.member(t, o, "ann@example.com", auth.Request|auth.CreateIssues|auth.WatchlistView)
	bob, _ := e.member(t, o, "bob@example.com", auth.Request|auth.CreateIssues|auth.WatchlistView)
	viewer, _ := e.member(t, o, "viewer@example.com", auth.Request|auth.ViewIssues)
	nobody, _ := e.member(t, o, "nobody@example.com", auth.Request)

	// issues
	// Only a title that is in the library can be reported: series 20 is in the library, movie 7 is not.
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO media_items(source, external_id, library_id, media_type, title, tmdb_id) VALUES('jellyfin','jf1','1','tv','Show',20)`); err != nil {
		t.Fatal(err)
	}
	code, _ := nobody.do("POST", "/api/v1/issue", map[string]any{"issueType": 1, "message": "x", "mediaId": 7, "mediaType": "movie"})
	want(t, "no CreateIssues", code, 403)
	code, _ = ann.do("POST", "/api/v1/issue", map[string]any{"issueType": 9, "message": "x", "mediaId": 7, "mediaType": "movie"})
	want(t, "bad type", code, 400)
	code, _ = ann.do("POST", "/api/v1/issue", map[string]any{"issueType": 1, "message": "  ", "mediaId": 7, "mediaType": "movie"})
	want(t, "empty message", code, 400)
	code, _ = ann.do("POST", "/api/v1/issue", map[string]any{"issueType": 1, "message": "x", "mediaId": 7})
	want(t, "unknown media without mediaType", code, 404)
	code, _ = ann.do("POST", "/api/v1/issue", map[string]any{"issueType": 1, "message": "x", "mediaId": 7, "mediaType": "movie"})
	want(t, "movie that is not in the library", code, 404)
	code, iss := ann.do("POST", "/api/v1/issue", map[string]any{"issueType": 2, "message": "No sound", "mediaId": 20, "mediaType": "tv", "problemSeason": 1, "problemEpisode": 3})
	want(t, "issue", code, 201)
	if iss["status"].(float64) != 1 || iss["problemSeason"].(float64) != 1 || iss["createdBy"].(map[string]any)["id"].(float64) != float64(annID) ||
		len(iss["comments"].([]any)) != 1 || iss["media"].(map[string]any)["tmdbId"].(float64) != 20 {
		t.Fatalf("issue: %v", iss)
	}
	id := fmt.Sprint(int64(iss["id"].(float64)))
	code, _ = bob.do("GET", "/api/v1/issue/"+id, nil)
	want(t, "stranger cannot view", code, 403)
	code, _ = viewer.do("GET", "/api/v1/issue/"+id, nil)
	want(t, "viewer can view", code, 200)
	code, _ = bob.do("POST", "/api/v1/issue/"+id+"/comment", map[string]string{"message": "me too"})
	want(t, "stranger cannot comment", code, 403)
	code, c := ann.do("POST", "/api/v1/issue/"+id+"/comment", map[string]string{"message": "still broken"})
	want(t, "owner comments", code, 200)
	if len(c["comments"].([]any)) != 2 {
		t.Fatalf("comments: %v", c["comments"])
	}
	code, _ = o.do("POST", "/api/v1/issue/"+id+"/comment", map[string]string{"message": "looking"})
	want(t, "admin comments", code, 200)
	code, _ = bob.do("POST", "/api/v1/issue/"+id+"/resolved", nil)
	want(t, "stranger cannot resolve", code, 403)
	code, _ = o.do("POST", "/api/v1/issue/"+id+"/bogus", nil)
	want(t, "bad status", code, 400)

	// open issues show on the title page, only to those who may view them
	_, show := o.do("GET", "/api/v1/tv/20", nil)
	if len(show["mediaInfo"].(map[string]any)["issues"].([]any)) != 1 {
		t.Fatalf("admin sees the open issue: %v", show["mediaInfo"])
	}
	_, show = nobody.do("GET", "/api/v1/tv/20", nil)
	if len(show["mediaInfo"].(map[string]any)["issues"].([]any)) != 0 {
		t.Fatalf("a user without view rights must not: %v", show["mediaInfo"])
	}

	code, res := ann.do("POST", "/api/v1/issue/"+id+"/resolved", nil)
	want(t, "owner resolves", code, 200)
	if res["status"].(float64) != 2 || res["modifiedBy"] == nil {
		t.Fatalf("resolved: %v", res)
	}
	_, list := o.do("GET", "/api/v1/issue?filter=open", nil)
	if list["pageInfo"].(map[string]any)["results"].(float64) != 0 {
		t.Fatalf("open: %v", list["pageInfo"])
	}
	_, list = o.do("GET", "/api/v1/issue?filter=resolved&sort=modified", nil)
	if list["pageInfo"].(map[string]any)["results"].(float64) != 1 {
		t.Fatalf("resolved: %v", list["pageInfo"])
	}
	_, list = bob.do("GET", "/api/v1/issue", nil)
	if list["pageInfo"].(map[string]any)["results"].(float64) != 0 {
		t.Fatalf("bob sees only his own: %v", list["pageInfo"])
	}
	_, cnt := o.do("GET", "/api/v1/issue/count", nil)
	if cnt["total"].(float64) != 1 || cnt["audio"].(float64) != 1 || cnt["closed"].(float64) != 1 || cnt["open"].(float64) != 0 {
		t.Fatalf("count: %v", cnt)
	}
	code, _ = o.do("POST", "/api/v1/issue/"+id+"/open", nil)
	want(t, "reopen", code, 200)
	code, _ = bob.do("DELETE", "/api/v1/issue/"+id, nil)
	want(t, "stranger cannot delete", code, 403)
	code, _ = o.do("DELETE", "/api/v1/issue/"+id, nil)
	want(t, "delete", code, 204)
	code, _ = o.do("GET", "/api/v1/issue/"+id, nil)
	want(t, "gone", code, 404)

	// watchlist
	code, _ = ann.do("POST", "/api/v1/watchlist", map[string]any{"tmdbId": 7, "mediaType": "movie", "title": "Movie 7"})
	want(t, "watchlist add", code, 201)
	code, _ = ann.do("POST", "/api/v1/watchlist", map[string]any{"tmdbId": 7, "mediaType": "movie", "title": "Movie 7"})
	want(t, "watchlist duplicate", code, 409)
	code, _ = ann.do("POST", "/api/v1/watchlist", map[string]any{"tmdbId": 0, "mediaType": "movie"})
	want(t, "watchlist invalid", code, 400)
	_, m7 := ann.do("GET", "/api/v1/movie/7", nil)
	if m7["onUserWatchlist"] != true {
		t.Fatalf("onUserWatchlist: %v", m7["onUserWatchlist"])
	}
	if _, m := bob.do("GET", "/api/v1/movie/7", nil); m["onUserWatchlist"] != false {
		t.Fatal("watchlists are per user")
	}
	code, wl := ann.do("GET", "/api/v1/discover/watchlist", nil)
	want(t, "discover watchlist", code, 200)
	res0 := wl["results"].([]any)
	if wl["totalResults"].(float64) != 1 || wl["page"].(float64) != 1 || len(res0) != 1 || res0[0].(map[string]any)["title"] != "Movie 7" || res0[0].(map[string]any)["mediaType"] != "movie" {
		t.Fatalf("watchlist: %v", wl)
	}
	if _, wl = bob.do("GET", "/api/v1/discover/watchlist", nil); wl["totalResults"].(float64) != 0 {
		t.Fatalf("bob's watchlist: %v", wl)
	}
	// A person's watchlist page: their own, or anyone's for those who manage users or may view watchlists (Seerr's rule).
	annPath := fmt.Sprintf("/api/v1/user/%d/watchlist", annID)
	code, wl = ann.do("GET", annPath, nil)
	want(t, "own watchlist page", code, 200)
	if wl["totalResults"].(float64) != 1 || wl["results"].([]any)[0].(map[string]any)["title"] != "Movie 7" {
		t.Fatalf("user watchlist: %v", wl)
	}
	code, _ = nobody.do("GET", annPath, nil)
	want(t, "a stranger cannot view it", code, 403)
	code, wl = bob.do("GET", annPath, nil)
	want(t, "WatchlistView may view it", code, 200)
	if wl["totalResults"].(float64) != 1 {
		t.Fatalf("bob on ann's watchlist: %v", wl)
	}
	code, _ = o.do("GET", "/api/v1/user/999999/watchlist", nil)
	want(t, "unknown user", code, 404)
	code, _ = ann.do("DELETE", "/api/v1/watchlist/7?mediaType=movie", nil)
	want(t, "watchlist delete", code, 204)
	code, _ = ann.do("DELETE", "/api/v1/watchlist/7?mediaType=movie", nil)
	want(t, "watchlist delete again", code, 404)

	// blocklist
	code, _ = ann.do("POST", "/api/v1/blocklist", map[string]any{"tmdbId": 8, "mediaType": "movie", "title": "Movie 8"})
	want(t, "blocklist needs permission", code, 403)
	code, _ = o.do("POST", "/api/v1/blocklist", map[string]any{"tmdbId": 8, "mediaType": "movie", "title": "Movie 8"})
	want(t, "blocklist add", code, 201)
	code, _ = o.do("POST", "/api/v1/blocklist", map[string]any{"tmdbId": 8, "mediaType": "movie", "title": "Movie 8"})
	want(t, "blocklist duplicate", code, 412)
	code, bl := o.do("GET", "/api/v1/blocklist?search=movie", nil)
	want(t, "blocklist list", code, 200)
	if bl["pageInfo"].(map[string]any)["results"].(float64) != 1 || bl["results"].([]any)[0].(map[string]any)["tmdbId"].(float64) != 8 {
		t.Fatalf("blocklist: %v", bl)
	}
	code, _ = nobody.do("GET", "/api/v1/blocklist", nil)
	want(t, "blocklist list needs permission", code, 403)
	code, _ = ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 8})
	want(t, "blocklisted cannot be requested", code, 412)
	_, m8 := ann.do("GET", "/api/v1/movie/8", nil)
	if m8["mediaInfo"].(map[string]any)["status"].(float64) != 6 {
		t.Fatalf("blocklisted status: %v", m8["mediaInfo"])
	}
	code, _ = o.do("DELETE", "/api/v1/blocklist/8", nil)
	want(t, "blocklist delete needs mediaType", code, 400)
	code, _ = o.do("DELETE", "/api/v1/blocklist/8?mediaType=movie", nil)
	want(t, "blocklist delete", code, 204)
	code, _ = ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 8})
	want(t, "requestable again", code, 201)
}

func TestManageMedia(t *testing.T) {
	e := setupTitles(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	ann, _ := e.member(t, o, "ann@example.com", auth.Request|auth.CreateIssues)
	ctx := context.Background()

	code, _ := ann.do("POST", "/api/v1/media/20/available?mediaType=tv", nil)
	want(t, "needs ManageRequests", code, 403)
	code, _ = o.do("POST", "/api/v1/media/20/available", nil)
	want(t, "needs mediaType", code, 400)
	code, _ = o.do("POST", "/api/v1/media/20/available?mediaType=tv", map[string]any{"seasons": []int{9}})
	want(t, "bad season", code, 400)

	code, _ = ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "tv", "mediaId": 20, "seasons": []int{1}})
	want(t, "request s1", code, 201)
	code, _ = ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "tv", "mediaId": 20, "seasons": []int{3}})
	want(t, "request s3", code, 201)
	code, _ = ann.do("POST", "/api/v1/issue", map[string]any{"issueType": 1, "message": "bad", "mediaId": 20, "mediaType": "tv"})
	want(t, "a title that is not available yet cannot be reported", code, 409)

	code, res := o.do("POST", "/api/v1/media/20/available?mediaType=tv", map[string]any{"seasons": []int{1, 2}})
	want(t, "mark s1,s2", code, 200)
	// Marked available, so it can be reported now.
	code, _ = ann.do("POST", "/api/v1/issue", map[string]any{"issueType": 1, "message": "bad", "mediaId": 20, "mediaType": "tv"})
	want(t, "issue", code, 201)
	if len(res["seasons"].([]any)) != 2 {
		t.Fatalf("marked: %v", res)
	}
	var done, open int
	_ = e.pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE status=5), count(*) FILTER (WHERE status IN (1,2)) FROM media_requests`).Scan(&done, &open)
	if done != 1 || open != 1 {
		t.Fatalf("only the covered request completes: done %d open %d", done, open)
	}
	_, show := ann.do("GET", "/api/v1/tv/20", nil)
	mi := show["mediaInfo"].(map[string]any)
	if mi["status"].(float64) != 5 || len(mi["seasons"].([]any)) != 3 {
		t.Fatalf("mediaInfo after override: %v", mi)
	}
	r0 := mi["requests"].([]any)[0].(map[string]any)
	if r0["requestedBy"].(map[string]any)["displayName"] != "ann" || r0["createdAt"] == nil || r0["seasons"] == nil {
		t.Fatalf("request fields: %v", r0)
	}
	code, _ = ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "tv", "mediaId": 20, "seasons": []int{2}})
	want(t, "marked season cannot be requested", code, 409)

	// movie, no body
	code, _ = o.do("POST", "/api/v1/media/7/available?mediaType=movie", nil)
	want(t, "mark movie", code, 200)
	_, m7 := ann.do("GET", "/api/v1/movie/7", nil)
	if m7["mediaInfo"].(map[string]any)["status"].(float64) != 5 {
		t.Fatalf("movie: %v", m7["mediaInfo"])
	}

	// clear data
	if _, err := e.pool.Exec(ctx, `INSERT INTO media_items(source, external_id, library_id, media_type, title, tmdb_id) VALUES('plex','1','1','tv','Show',20)`); err != nil {
		t.Fatal(err)
	}
	code, _ = ann.do("DELETE", "/api/v1/media/20?mediaType=tv", nil)
	want(t, "clear needs ManageRequests", code, 403)
	code, _ = o.do("DELETE", "/api/v1/media/20?mediaType=tv", nil)
	want(t, "clear", code, 204)
	var n int
	_ = e.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM media_requests WHERE tmdb_id=20)+(SELECT count(*) FROM issues WHERE tmdb_id=20)+
		(SELECT count(*) FROM issue_comments)+(SELECT count(*) FROM media_items WHERE tmdb_id=20)+(SELECT count(*) FROM media_overrides WHERE tmdb_id=20)`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d rows left", n)
	}
	if _, show = ann.do("GET", "/api/v1/tv/20", nil); show["mediaInfo"] != nil {
		t.Fatalf("cleared title has mediaInfo: %v", show["mediaInfo"])
	}
	if _, m7 = ann.do("GET", "/api/v1/movie/7", nil); m7["mediaInfo"] == nil {
		t.Fatal("clearing one title must not touch another")
	}
}

// Settings > General: Allow Partial Series Requests and Allow Special Episodes Requests shape a series request.
func TestRequestSeasonSwitches(t *testing.T) {
	e := setupTitles(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	ann, _ := e.member(t, o, "ann@example.com", auth.Request)
	seasons := func(body map[string]any) []any { return body["seasons"].([]any) }

	// defaults: partial on, specials off, public for the page
	_, pub := e.client().do("GET", "/api/v1/settings/public", nil)
	if pub["partialRequestsEnabled"] != true || pub["enableSpecialEpisodes"] != false || pub["youtubeUrl"] != "" {
		t.Fatalf("public defaults: %v", pub)
	}
	code, _ := ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "tv", "mediaId": 20, "seasons": []int{0}})
	want(t, "season 0 while off", code, 400)

	// specials on: season 0 can be requested, and "all" includes it
	code, _ = o.do("POST", "/api/v1/settings/main", map[string]any{"enableSpecialEpisodes": true})
	want(t, "specials on", code, 200)
	code, r := ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "tv", "mediaId": 20, "seasons": []int{0}})
	want(t, "season 0 while on", code, 201)
	if s := seasons(r); len(s) != 1 || s[0].(map[string]any)["seasonNumber"].(float64) != 0 {
		t.Fatalf("seasons = %v", s)
	}

	// partial off: whatever is sent, the whole series (minus what is already requested) is requested
	code, _ = o.do("POST", "/api/v1/settings/main", map[string]any{"partialRequestsEnabled": false})
	want(t, "partial off", code, 200)
	code, r = ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "tv", "mediaId": 20, "seasons": []int{2}})
	want(t, "whole series", code, 201)
	if s := seasons(r); len(s) != 3 {
		t.Fatalf("seasons = %v", s)
	}

	// the YouTube address
	code, _ = o.do("POST", "/api/v1/settings/main", map[string]any{"youtubeUrl": "not a url"})
	want(t, "bad youtube url", code, 400)
	code, v := o.do("POST", "/api/v1/settings/main", map[string]any{"youtubeUrl": "https://yt.example.com/watch?v="})
	want(t, "youtube url", code, 200)
	if v["youtubeUrl"] != "https://yt.example.com/watch?v=" {
		t.Fatalf("youtubeUrl = %v", v["youtubeUrl"])
	}
}

// Settings > General: the three hide switches are saved and reach the page through the public settings.
func TestHideSwitches(t *testing.T) {
	e := setup(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	_, pub := e.client().do("GET", "/api/v1/settings/public", nil)
	if pub["hideAvailable"] != false || pub["hideBlocklisted"] != false || pub["hideRequested"] != false {
		t.Fatalf("defaults: %v", pub)
	}
	code, _ := o.do("POST", "/api/v1/settings/main", map[string]any{"hideAvailable": true, "hideRequested": true})
	want(t, "save", code, 200)
	_, pub = e.client().do("GET", "/api/v1/settings/public", nil)
	if pub["hideAvailable"] != true || pub["hideBlocklisted"] != false || pub["hideRequested"] != true {
		t.Fatalf("saved: %v", pub)
	}
}

// Auto-Request: the Plex watchlist sync requests what is on a person's watchlist, once, and only when they may.
func TestWatchlistSync(t *testing.T) {
	e := setupTitles(t)
	plexSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/library/sections/watchlist/all":
			w.Write([]byte(`{"MediaContainer":{"Metadata":[{"ratingKey":"a1"},{"ratingKey":"a2"}]}}`))
		case "/library/metadata/a1":
			w.Write([]byte(`{"MediaContainer":{"Metadata":[{"ratingKey":"a1","title":"Movie 7","type":"movie","Guid":[{"id":"tmdb://7"}]}]}}`))
		case "/library/metadata/a2":
			w.Write([]byte(`{"MediaContainer":{"Metadata":[{"ratingKey":"a2","title":"Show","type":"show","Guid":[{"id":"tmdb://20"},{"id":"tvdb://555"}]}]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer plexSrv.Close()
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	_, ann := e.member(t, o, "ann@example.com", auth.Request|auth.AutoRequestMovie)
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `UPDATE users SET plex_token='tok-ann-12345' WHERE id=$1`, ann); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO user_settings(user_id, watchlist_sync_movies, watchlist_sync_tv) VALUES($1,true,true)
		ON CONFLICT (user_id) DO UPDATE SET watchlist_sync_movies=true, watchlist_sync_tv=true`, ann); err != nil {
		t.Fatal(err)
	}
	d := &discoverAPI{db: e.pool, tm: tmdb.New("k", e.tmdbURL), blobs: &cache.MemBlobs{}, log: quiet, settings: store.NewSettings(e.pool)}
	open := func(s string) (string, error) { return s, nil }
	cid := func(context.Context) string { return "client-id-1234" }
	count := func() (n, auto int) {
		_ = e.pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE is_auto) FROM media_requests WHERE requested_by=$1`, ann).Scan(&n, &auto)
		return
	}
	d.syncWatchlists(ctx, store.NewUsers(e.pool), open, cid, plexSrv.URL)
	// may auto-request movies only: the movie is requested, the series is not
	if n, auto := count(); n != 1 || auto != 1 {
		t.Fatalf("after first sync: %d requests, %d auto", n, auto)
	}
	d.syncWatchlists(ctx, store.NewUsers(e.pool), open, cid, plexSrv.URL)
	if n, _ := count(); n != 1 {
		t.Fatalf("second sync made another: %d", n)
	}
	// once allowed for series too, the series follows
	if _, err := e.pool.Exec(ctx, `UPDATE users SET permissions = permissions | $2 WHERE id=$1`, ann, int64(auth.AutoRequestTV|auth.RequestTV)); err != nil {
		t.Fatal(err)
	}
	d.syncWatchlists(ctx, store.NewUsers(e.pool), open, cid, plexSrv.URL)
	if n, auto := count(); n != 2 || auto != 2 {
		t.Fatalf("after series allowed: %d requests, %d auto", n, auto)
	}
	_, list := o.do("GET", "/api/v1/request?take=10&filter=all", nil)
	if res, _ := list["results"].([]any); len(res) != 2 || res[0].(map[string]any)["isAutoRequest"] != true {
		t.Fatalf("isAutoRequest not shown: %v", list)
	}
}

// The user list, a single user and /auth/me carry how many requests the person has made, and the list sorts by it.
func TestUserRequestCounts(t *testing.T) {
	e := setupTitles(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	ann, annID := e.member(t, o, "ann@example.com", auth.Request)
	_, bobID := e.member(t, o, "bob@example.com", auth.Request)
	want(t, "request 1", firstOf(ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 7})), 201)
	want(t, "request 2", firstOf(ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "tv", "mediaId": 20, "seasons": []int{1}})), 201)

	_, me := ann.do("GET", "/api/v1/auth/me", nil)
	if me["requestCount"] != float64(2) {
		t.Fatalf("me: %v", me["requestCount"])
	}
	_, one := o.do("GET", fmt.Sprintf("/api/v1/user/%d", annID), nil)
	if one["requestCount"] != float64(2) {
		t.Fatalf("user: %v", one["requestCount"])
	}
	_, list := o.do("GET", "/api/v1/user?sort=requests&take=10", nil)
	res := list["results"].([]any)
	counts := map[float64]float64{}
	for _, r := range res {
		m := r.(map[string]any)
		counts[m["id"].(float64)] = m["requestCount"].(float64)
	}
	if counts[float64(annID)] != 2 || counts[float64(bobID)] != 0 {
		t.Fatalf("list counts: %v", counts)
	}
	if res[0].(map[string]any)["id"].(float64) != float64(annID) {
		t.Fatalf("sort by requests: first is %v", res[0].(map[string]any)["id"])
	}
}
