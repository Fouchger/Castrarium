package server

import (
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
	"castrarium/internal/tmdb"

	"github.com/redis/go-redis/v9"
)

func TestImportListParsers(t *testing.T) {
	rss := `<rss><channel><item><title>A Film</title><link>https://example.com/x</link><guid>tt1234567</guid></item>
<item><title>Other</title><link>https://www.themoviedb.org/movie/42-other</link></item>
<item><title>A Show</title><link>https://www.themoviedb.org/tv/77-show</link></item><item><title>Nothing here</title></item></channel></rss>`
	got, err := parseRSSTitles([]byte(rss), "movie")
	if err != nil || len(got) != 2 || got[0].IMDB != "tt1234567" || got[1].TMDB != 42 {
		t.Fatalf("rss movie: %v %v", got, err)
	}
	if got, _ = parseRSSTitles([]byte(rss), "tv"); len(got) != 2 || got[1].TMDB != 77 { // the tt id has no kind: it is resolved on TMDb by kind
		t.Fatalf("rss tv: %v", got)
	}
	got, err = parseCustomList([]byte(`[7, "tt0000009", {"tmdbId": 5}, {"imdb_id": "tt1111111"}, {"x": 1}, "junk"]`))
	if err != nil || len(got) != 4 || got[0].TMDB != 7 || got[1].IMDB != "tt0000009" || got[2].TMDB != 5 || got[3].IMDB != "tt1111111" {
		t.Fatalf("custom: %v %v", got, err)
	}
	if _, err = parseCustomList([]byte(`{"a":1}`)); err == nil {
		t.Fatal("not a list")
	}
	csv := "Position,Const,Created,Title,Title Type\n1,tt0000001,x,One,Movie\n2,tt0000002,x,Two,TV Series\n3,tt0000003,x,Three,TV Movie\n"
	if m, _ := parseIMDbCSV([]byte(csv), "movie"); len(m) != 2 || m[0].IMDB != "tt0000001" || m[1].IMDB != "tt0000003" {
		t.Fatalf("imdb movies: %v", m)
	}
	if s, _ := parseIMDbCSV([]byte(csv), "tv"); len(s) != 1 || s[0].Title != "Two" {
		t.Fatalf("imdb series: %v", s)
	}
	if _, err = parseIMDbCSV([]byte("a,b\n1,2\n"), "movie"); err == nil {
		t.Fatal("no Const column")
	}
}

func TestImportLists(t *testing.T) {
	e := setup(t)
	tm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch p := r.URL.Path; {
		case p == "/movie/7" || p == "/movie/8" || p == "/movie/9":
			id := p[len("/movie/"):]
			fmt.Fprintf(w, `{"id":%s,"title":"Movie %s","release_date":"2026-01-02","poster_path":"/p.jpg","overview":"o","genre_ids":[],"credits":{"cast":[],"crew":[]}}`, id, id)
		case p == "/find/tt0000009":
			w.Write([]byte(`{"movie_results":[{"id":9}],"tv_results":[]}`))
		case p == "/movie/popular":
			w.Write([]byte(`{"page":1,"total_pages":1,"results":[{"id":7,"title":"Movie 7","release_date":"2026-01-02"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer tm.Close()
	feed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[7, 8, "tt0000009"]`))
	}))
	defer feed.Close()
	ro, _ := redis.ParseURL(os.Getenv("CASTRARIUM_TEST_REDIS_URL"))
	rdb := redis.NewClient(ro)
	defer rdb.Close()
	s := New(modules.Deps{DB: e.pool, Redis: rdb, TMDB: tmdb.New("k", tm.URL), Blobs: &cache.MemBlobs{}}, nil,
		fstest.MapFS{"index.html": {Data: []byte("x")}}, quiet, Options{Mailer: e.mailer, Secrets: secrets.NewRandom()})
	e.srv.Close()
	e.srv = httptest.NewServer(s.Handler())
	defer e.srv.Close()
	o := e.admin(t)
	plain, _ := e.member(t, o, "il@example.com", auth.Request)
	code, _ := plain.do("GET", "/api/v1/importlist", nil)
	want(t, "needs Manage Settings", code, 403)

	code, res := o.do("GET", "/api/v1/importlist", nil)
	want(t, "none by default", code, 200)
	if len(res["lists"].([]any)) != 0 || len(res["sources"].([]any)) < 8 || res["options"].(map[string]any)["cleanLibraryLevel"] != "disabled" {
		t.Fatalf("defaults: %v", res)
	}

	bad := map[string]string{
		`{"name":"","source":"customList","mediaType":"movie","intervalMinutes":360}`:                                        "name",
		`{"name":"L","source":"radarr","mediaType":"movie","intervalMinutes":360}`:                                           "source",
		`{"name":"L","source":"customList","mediaType":"music","intervalMinutes":360}`:                                       "Movies or Series",
		`{"name":"L","source":"customList","mediaType":"movie","intervalMinutes":1}`:                                         "interval",
		`{"name":"L","source":"customList","mediaType":"movie","intervalMinutes":360,"config":{}}`:                           "URL is needed",
		`{"name":"L","source":"customList","mediaType":"movie","intervalMinutes":360,"config":{"url":"ftp://x"}}`:            "http",
		`{"name":"L","source":"tmdbCompany","mediaType":"tv","intervalMinutes":360,"config":{"companyId":1}}`:               "cannot be used",
		`{"name":"L","source":"tmdbPopular","mediaType":"tv","intervalMinutes":360,"config":{"preset":"upcoming"}}`:         "preset",
		`{"name":"L","source":"tmdbList","mediaType":"movie","intervalMinutes":360,"config":{"listId":"abc"}}`:              "number",
	}
	for body, frag := range bad {
		code, r := o.do("POST", "/api/v1/importlist", json.RawMessage(body))
		want(t, "refused "+body, code, 400)
		if m, _ := r["error"].(string); !strings.Contains(m, frag) {
			t.Fatalf("%s: %v", body, r)
		}
	}

	code, r := o.do("POST", "/api/v1/importlist", json.RawMessage(`{"name":"Mine","source":"customList","mediaType":"movie","intervalMinutes":360,"config":{"url":"`+feed.URL+`"}}`))
	want(t, "create", code, 200)
	id := int64(r["id"].(float64))
	code, _ = o.do("POST", "/api/v1/importlist", json.RawMessage(`{"name":"mine","source":"stevenlu","mediaType":"movie","intervalMinutes":360}`))
	want(t, "the same name twice", code, 409)

	// exclusions
	code, _ = o.do("POST", "/api/v1/importlist/exclusion", json.RawMessage(`{"mediaType":"movie"}`))
	want(t, "an exclusion needs an id", code, 400)
	code, r = o.do("POST", "/api/v1/importlist/exclusion", json.RawMessage(`{"mediaType":"movie","tmdbId":8,"title":"Movie 8","year":2026}`))
	want(t, "exclude", code, 201)
	exID := int64(r["id"].(float64))
	code, _ = o.do("POST", "/api/v1/importlist/exclusion", json.RawMessage(`{"mediaType":"movie","tmdbId":8}`))
	want(t, "excluded twice", code, 409)
	code, _ = o.do("POST", "/api/v1/importlist/exclusion", json.RawMessage(`{"mediaType":"tv","tmdbId":8}`))
	want(t, "the same id for a series is another title", code, 201)

	// a run: 7 and 9 (found by its IMDb id) are requested, 8 is excluded; a second run asks for nothing
	code, r = o.do("POST", fmt.Sprintf("/api/v1/importlist/%d/sync", id), nil)
	want(t, "sync", code, 200)
	if r["found"].(float64) != 3 || r["requested"].(float64) != 2 || r["excluded"].(float64) != 1 || r["error"] != nil {
		t.Fatalf("first run: %v", r)
	}
	var n int
	_ = e.pool.QueryRow(t.Context(), `SELECT count(*) FROM media_requests WHERE media_type='movie' AND tmdb_id IN (7,9)`).Scan(&n)
	if n != 2 {
		t.Fatalf("requests: %d", n)
	}
	_, r = o.do("POST", fmt.Sprintf("/api/v1/importlist/%d/sync", id), nil)
	if r["requested"].(float64) != 0 {
		t.Fatalf("second run: %v", r)
	}
	// take the exclusion away: 8 follows
	code, _ = o.do("DELETE", fmt.Sprintf("/api/v1/importlist/exclusion/%d", exID), nil)
	want(t, "remove the exclusion", code, 200)
	_, r = o.do("POST", fmt.Sprintf("/api/v1/importlist/%d/sync", id), nil)
	if r["requested"].(float64) != 1 {
		t.Fatalf("third run: %v", r)
	}
	_, res = o.do("GET", "/api/v1/importlist", nil)
	l := res["lists"].([]any)[0].(map[string]any)
	if l["lastRun"] == nil || l["lastFound"].(float64) != 3 {
		t.Fatalf("list state: %v", l)
	}

	// a TMDb source
	code, r = o.do("POST", "/api/v1/importlist", json.RawMessage(`{"name":"Popular","source":"tmdbPopular","mediaType":"movie","intervalMinutes":60,"config":{"preset":"popular"}}`))
	want(t, "create popular", code, 200)
	code, r = o.do("POST", fmt.Sprintf("/api/v1/importlist/%d/sync", int64(r["id"].(float64))), nil)
	want(t, "sync popular", code, 200)
	if r["found"].(float64) != 1 || r["requested"].(float64) != 0 { // 7 is already requested
		t.Fatalf("popular: %v", r)
	}
	// a source that fails says why and keeps the list
	code, r = o.do("POST", "/api/v1/importlist", json.RawMessage(`{"name":"Broken","source":"customList","mediaType":"movie","intervalMinutes":60,"config":{"url":"http://127.0.0.1:1/x"}}`))
	want(t, "create broken", code, 200)
	_, r = o.do("POST", fmt.Sprintf("/api/v1/importlist/%d/sync", int64(r["id"].(float64))), nil)
	if r["error"] == nil {
		t.Fatalf("a failing source must say so: %v", r)
	}

	code, _ = o.do("PUT", "/api/v1/importlist/options", json.RawMessage(`{"cleanLibraryLevel":"nonsense"}`))
	want(t, "bad level", code, 400)
	code, _ = o.do("PUT", "/api/v1/importlist/options", json.RawMessage(`{"cleanLibraryLevel":"logOnly"}`))
	want(t, "level", code, 200)
	code, _ = o.do("DELETE", fmt.Sprintf("/api/v1/importlist/%d", id), nil)
	want(t, "delete", code, 200)
	code, _ = o.do("DELETE", fmt.Sprintf("/api/v1/importlist/%d", id), nil)
	want(t, "delete again", code, 404)
}
