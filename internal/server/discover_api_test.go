package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"castrarium/internal/cache"
	"castrarium/internal/tmdb"
)

func TestDiscoverParams(t *testing.T) {
	q := url.Values{"sortBy": {"release_date.asc"}, "genre": {"28,12,x"}, "studio": {"2"}, "keywords": {"1,2"},
		"primaryReleaseDateGte": {"2026-12-31"}, "withRuntimeGte": {"90"}, "voteAverageLte": {"abc"},
		"watchRegion": {"nz"}, "watchProviders": {"8|9"}, "certification": {"PG-13"}, "certificationCountry": {"us"}, "language": {"fr"}, "page": {"3"}}
	o := discoverParams("movie", q)
	for k, v := range map[string]string{"sort_by": "release_date.asc", "with_genres": "28,12", "with_companies": "2", "with_keywords": "1,2",
		"primary_release_date.gte": "2026-12-31", "with_runtime.gte": "90", "watch_region": "NZ", "with_watch_providers": "8|9",
		"certification": "PG-13", "certification_country": "US", "with_original_language": "fr", "page": "3", "include_adult": "false"} {
		if o.Get(k) != v {
			t.Errorf("%s = %q, want %q", k, o.Get(k), v)
		}
	}
	if o.Get("primary_release_date.lte") == "" {
		t.Error("a lone start date needs an end date")
	}
	if o.Has("vote_average.lte") {
		t.Error("a non-number must be dropped")
	}
	if got := discoverParams("movie", url.Values{"sortBy": {"first_air_date.desc"}}).Get("sort_by"); got != "popularity.desc" {
		t.Errorf("a sort from the other kind must fall back, got %q", got)
	}
	tv := discoverParams("tv", url.Values{"network": {"213"}, "status": {"0|3"}, "firstAirDateGte": {"2026-01-01"}})
	if tv.Get("with_networks") != "213" || tv.Get("with_status") != "0|3" || tv.Get("first_air_date.gte") != "2026-01-01" {
		t.Errorf("tv params: %v", tv)
	}
}

func TestDiscoverHandlers(t *testing.T) {
	var asked []string
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path+"?"+r.URL.RawQuery)
		switch r.URL.Path {
		case "/discover/movie":
			w.Write([]byte(`{"page":1,"total_pages":5,"total_results":100,"results":[{"id":7,"title":"Seven","release_date":"2026-01-02","poster_path":"/p.jpg","overview":"o","genre_ids":[28],"vote_average":7.5}]}`))
		case "/genre/movie/list":
			w.Write([]byte(`{"genres":[{"id":28,"name":"Action"},{"id":12,"name":"Adventure"}]}`))
		case "/trending/all/day":
			w.Write([]byte(`{"page":1,"total_pages":1,"total_results":2,"results":[{"id":1,"media_type":"person","name":"Ann","profile_path":"/a.jpg","known_for":[]},{"id":2,"media_type":"tv","name":"Show","first_air_date":"2025-05-05"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer stub.Close()
	d := &discoverAPI{tm: tmdb.New("test-key", stub.URL), blobs: &cache.MemBlobs{}, log: quiet}
	call := func(h http.HandlerFunc, target string, path map[string]string) (int, map[string]any) {
		r := httptest.NewRequest("GET", target, nil)
		for k, v := range path {
			r.SetPathValue(k, v)
		}
		w := httptest.NewRecorder()
		h(w, r)
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}

	code, out := call(d.list("movie", ""), "/api/v1/discover/movies?genre=28&page=2", nil)
	if code != 200 || out["totalPages"].(float64) != 5 {
		t.Fatalf("list: %d %v", code, out)
	}
	it := out["results"].([]any)[0].(map[string]any)
	if it["mediaType"] != "movie" || it["title"] != "Seven" || it["releaseDate"] != "2026-01-02" || it["posterPath"] != "/p.jpg" {
		t.Fatalf("mapped item: %v", it)
	}
	if !strings.Contains(strings.Join(asked, " "), "with_genres=28") || !strings.Contains(strings.Join(asked, " "), "page=2") {
		t.Fatalf("TMDB was asked: %v", asked)
	}

	code, out = call(d.list("movie", "genre"), "/x", map[string]string{"id": "28"})
	if code != 200 || out["genre"].(map[string]any)["name"] != "Action" {
		t.Fatalf("genre page: %d %v", code, out)
	}
	if code, _ = call(d.list("movie", "genre"), "/x", map[string]string{"id": "999"}); code != 404 {
		t.Fatalf("unknown genre: %d", code)
	}

	code, out = call(d.trending, "/api/v1/discover/trending", nil)
	res := out["results"].([]any)
	if code != 200 || res[0].(map[string]any)["mediaType"] != "person" || res[1].(map[string]any)["name"] != "Show" {
		t.Fatalf("trending: %d %v", code, out)
	}

	// the path whitelist: nothing outside it may reach TMDB
	if _, err := d.tm.Get(t.Context(), "/account/1/favorite", nil); err == nil {
		t.Fatal("a path outside the whitelist was allowed")
	}
}
