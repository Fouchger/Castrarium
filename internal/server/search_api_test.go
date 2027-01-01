package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"castrarium/internal/cache"
	"castrarium/internal/tmdb"
)

// The header search: movies, series and people together (TMDB multi search, adult titles off), a "tmdb:<id>" query
// finds the title or person with that id, an empty query and a TMDB failure give an empty list, as Seerr does.
func TestSearch(t *testing.T) {
	var asked []string
	var mu sync.Mutex
	fail := false
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.Path+"?"+r.URL.RawQuery)
		mu.Unlock()
		if fail {
			http.Error(w, "down", http.StatusInternalServerError)
			return
		}
		switch r.URL.Path {
		case "/search/multi":
			w.Write([]byte(`{"page":1,"total_pages":3,"total_results":41,"results":[
				{"id":438631,"media_type":"movie","title":"Dune","release_date":"2021-09-15","poster_path":"/d.jpg","overview":"x","genre_ids":[12]},
				{"id":1,"media_type":"tv","name":"Dune: Prophecy","first_air_date":"2024-11-17","poster_path":"/p.jpg","genre_ids":[18]},
				{"id":2,"media_type":"person","name":"Dune Person","profile_path":"/a.jpg","known_for":[]}]}`))
		case "/movie/603":
			w.Write([]byte(`{"id":603,"title":"The Matrix","release_date":"1999-03-30","genres":[{"id":28,"name":"Action"}]}`))
		case "/find/tt0133093", "/find/121361":
			w.Write([]byte(`{"movie_results":[{"id":603,"title":"The Matrix"}],"tv_results":[{"id":4,"name":"A Show"}],"person_results":[]}`))
		case "/search/movie":
			w.Write([]byte(`{"results":[{"id":9,"title":"Dune 2021"}]}`))
		case "/search/tv":
			w.Write([]byte(`{"results":[{"id":8,"name":"Dune Show"}]}`))
		case "/person/603":
			w.Write([]byte(`{"id":603,"name":"Somebody","profile_path":"/s.jpg"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer stub.Close()
	d := &discoverAPI{tm: tmdb.New("test-key", stub.URL), blobs: &cache.MemBlobs{}, log: quiet}
	call := func(target string) (int, map[string]any) {
		w := httptest.NewRecorder()
		d.search(w, httptest.NewRequest("GET", target, nil))
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}

	code, out := call("/api/v1/search?query=dune&page=2")
	rs, _ := out["results"].([]any)
	if code != 200 || len(rs) != 3 || out["totalPages"].(float64) != 3 || out["totalResults"].(float64) != 41 {
		t.Fatalf("search: %d %v", code, out)
	}
	for i, want := range []string{"movie", "tv", "person"} {
		if got := rs[i].(map[string]any)["mediaType"]; got != want {
			t.Errorf("result %d is %v, want %v", i, got, want)
		}
	}
	if len(asked) != 1 || asked[0] == "" || !contains(asked[0], "query=dune") || !contains(asked[0], "page=2") || !contains(asked[0], "include_adult=false") {
		t.Errorf("TMDB was asked %v", asked)
	}

	// tmdb:<id> finds the movie and the person with that id (the series lookup is a 404 and is left out)
	code, out = call("/api/v1/search?query=TMDB:603")
	rs, _ = out["results"].([]any)
	if code != 200 || len(rs) != 2 || rs[0].(map[string]any)["mediaType"] != "movie" || rs[1].(map[string]any)["mediaType"] != "person" {
		t.Fatalf("tmdb:603: %d %v", code, out)
	}
	if ids := rs[0].(map[string]any)["genreIds"].([]any); len(ids) != 1 || ids[0].(float64) != 28 {
		t.Errorf("a details answer must give genre ids: %v", rs[0])
	}

	// imdb: and tvdb: go through TMDB's find endpoint and get their media type set; year: searches movies and series of that year
	for q, kinds := range map[string][]string{"imdb:tt0133093": {"movie", "tv"}, "tvdb:121361": {"movie", "tv"}, "year:2021 dune": {"movie", "tv"}} {
		code, out = call("/api/v1/search?query=" + url.QueryEscape(q))
		rs, _ = out["results"].([]any)
		if code != 200 || len(rs) != len(kinds) {
			t.Fatalf("%s: %d %v", q, code, out)
		}
		for i, k := range kinds {
			if rs[i].(map[string]any)["mediaType"] != k {
				t.Errorf("%s result %d is %v, want %v", q, i, rs[i].(map[string]any)["mediaType"], k)
			}
		}
	}
	gotMovie, gotTv := false, false
	for _, a := range asked {
		if contains(a, "query=dune") && contains(a, "primary_release_year=2021") {
			gotMovie = true
		}
		if contains(a, "query=dune") && contains(a, "first_air_date_year=2021") {
			gotTv = true
		}
		if contains(a, "year%3A") {
			t.Errorf("the year: text must not be sent on: %s", a)
		}
	}
	if !gotMovie || !gotTv {
		t.Errorf("the year search must ask for movies and series of that year: %v", asked)
	}

	// no query: nothing is asked; TMDB down: an empty list, not an error
	n := len(asked)
	if code, out = call("/api/v1/search?query="); code != 200 || len(out["results"].([]any)) != 0 || len(asked) != n {
		t.Fatalf("empty query: %d %v %v", code, out, asked)
	}
	fail = true
	if code, out = call("/api/v1/search?query=other"); code != 200 || len(out["results"].([]any)) != 0 {
		t.Fatalf("TMDB down: %d %v", code, out)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
