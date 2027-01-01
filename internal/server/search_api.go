// Parts of this file are a re-write of Seerr (MIT), https://github.com/seerr-team/seerr: server/routes/search.ts
// (GET /api/v1/search) and server/lib/search.ts (the "tmdb:<id>" search provider). Written in Go, not copied.
// See THIRD_PARTY_LICENSES/seerr/NOTICE.md.

package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"castrarium/internal/tmdb"
)

func isNoKey(err error) bool { return errors.Is(err, tmdb.ErrNoKey) }

// Seerr's search providers, tried in this order on the lower-cased query: "tmdb:603" finds the movie, the series and the
// person with that TMDB id; "imdb:tt0133093" or "imdb:nm0000206" and "tvdb:121361" find them by that external id;
// "year:2021 dune" searches movies and series released that year.
var (
	reTmdbSearch = regexp.MustCompile(`tmdb:(\d+)`)
	reImdbSearch = regexp.MustCompile(`imdb:((?:tt|nm)\d+)`)
	reTvdbSearch = regexp.MustCompile(`tvdb:(\d+)`)
	reYearSearch = regexp.MustCompile(`year:(\d{4})`)
)

// search answers the header search: movies, series and people together, as TMDB's multi search, in Seerr's shape with the
// library, request and blocklist state added (mediaInfo) like the discover lists. TMDB trouble gives an empty list, as Seerr does.
func (d *discoverAPI) search(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	query := strings.TrimSpace(r.URL.Query().Get("query"))
	empty := map[string]any{"page": 1, "totalPages": 1, "totalResults": 0, "results": []any{}}
	if query == "" || len(query) > 200 {
		writeJSON(w, http.StatusOK, empty)
		return
	}
	page := "1"
	if p, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && p >= 1 && p <= 500 {
		page = strconv.Itoa(p)
	}
	var body []byte
	lower := strings.ToLower(query)
	if m := reTmdbSearch.FindStringSubmatch(lower); m != nil {
		body = d.searchByID(ctx, m[1])
	} else if m := reImdbSearch.FindStringSubmatch(lower); m != nil {
		body = d.searchByExternal(ctx, m[1], "imdb_id")
	} else if m := reTvdbSearch.FindStringSubmatch(lower); m != nil {
		body = d.searchByExternal(ctx, m[1], "tvdb_id")
	} else if m := reYearSearch.FindStringSubmatch(lower); m != nil {
		body = d.searchByYear(ctx, strings.TrimSpace(reYearSearch.ReplaceAllString(lower, "")), m[1])
	} else {
		b, err := d.fetch(ctx, "/search/multi", d.prefs(ctx).withLanguage(url.Values{"query": {query}, "page": {page}, "include_adult": {"false"}}), tmdbListTTL)
		if err != nil {
			d.log.Warn("search failed", "err", err)
			if isNoKey(err) {
				d.fail(w, err, "search results")
				return
			}
			writeJSON(w, http.StatusOK, empty)
			return
		}
		body = b
	}
	env, err := d.envelope(ctx, body, "")
	if err != nil {
		writeJSON(w, http.StatusOK, empty)
		return
	}
	writeJSON(w, http.StatusOK, env)
}

// searchByID builds the answer of a "tmdb:<id>" search: whichever of the movie, the series and the person exist.
func (d *discoverAPI) searchByID(ctx context.Context, id string) []byte {
	if len(id) > 9 {
		return []byte(`{"page":1,"total_pages":1,"total_results":0,"results":[]}`)
	}
	kinds := []string{"movie", "tv", "person"}
	found := make([]json.RawMessage, len(kinds))
	var wg sync.WaitGroup
	for i, k := range kinds {
		wg.Add(1)
		go func(i int, k string) {
			defer wg.Done()
			cx, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			b, err := d.fetch(cx, "/"+k+"/"+id, d.prefs(ctx).withLanguage(url.Values{}), tmdbListTTL)
			if err != nil {
				return
			}
			var obj map[string]any
			if json.Unmarshal(b, &obj) != nil {
				return
			}
			obj["media_type"] = k
			if gs, ok := obj["genres"].([]any); ok { // a details answer lists genres; a result lists their ids
				ids := []any{}
				for _, g := range gs {
					if gm, ok := g.(map[string]any); ok {
						ids = append(ids, gm["id"])
					}
				}
				obj["genre_ids"] = ids
			}
			delete(obj, "known_for")
			if out, err := json.Marshal(obj); err == nil {
				found[i] = out
			}
		}(i, k)
	}
	wg.Wait()
	list := []json.RawMessage{}
	for _, f := range found {
		if f != nil {
			list = append(list, f)
		}
	}
	out, _ := json.Marshal(map[string]any{"page": 1, "total_pages": 1, "total_results": len(list), "results": list})
	return out
}

// searchByExternal answers an "imdb:" or "tvdb:" search through TMDB's find endpoint; that answer carries no media type,
// so it is set here (movie, series, person), as Seerr does.
func (d *discoverAPI) searchByExternal(ctx context.Context, id, source string) []byte {
	none := []byte(`{"page":1,"total_pages":1,"total_results":0,"results":[]}`)
	if len(id) > 14 {
		return none
	}
	b, err := d.fetch(ctx, "/find/"+id, d.prefs(ctx).withLanguage(url.Values{"external_source": {source}}), tmdbListTTL)
	if err != nil {
		return none
	}
	var res map[string][]map[string]any
	if json.Unmarshal(b, &res) != nil {
		return none
	}
	list := []map[string]any{}
	for _, k := range [][2]string{{"movie_results", "movie"}, {"tv_results", "tv"}, {"person_results", "person"}} {
		for _, it := range res[k[0]] {
			it["media_type"] = k[1]
			list = append(list, it)
		}
	}
	out, _ := json.Marshal(map[string]any{"page": 1, "total_pages": 1, "total_results": len(list), "results": list})
	return out
}

// searchByYear answers a "year:2021 words" search: movies and series that match the words and came out that year.
func (d *discoverAPI) searchByYear(ctx context.Context, words, year string) []byte {
	type part struct {
		kind, yearParam string
		out             []map[string]any
	}
	parts := []*part{{kind: "movie", yearParam: "primary_release_year"}, {kind: "tv", yearParam: "first_air_date_year"}}
	var wg sync.WaitGroup
	for _, p := range parts {
		wg.Add(1)
		go func(p *part) {
			defer wg.Done()
			b, err := d.fetch(ctx, "/search/"+p.kind, d.prefs(ctx).withLanguage(url.Values{"query": {words}, "page": {"1"}, "include_adult": {"false"}, p.yearParam: {year}}), tmdbListTTL)
			if err != nil {
				return
			}
			var res struct {
				Results []map[string]any `json:"results"`
			}
			if json.Unmarshal(b, &res) == nil {
				for _, it := range res.Results {
					it["media_type"] = p.kind // the search endpoints do not say
					p.out = append(p.out, it)
				}
			}
		}(p)
	}
	wg.Wait()
	list := []map[string]any{}
	for _, p := range parts {
		list = append(list, p.out...)
	}
	out, _ := json.Marshal(map[string]any{"page": 1, "total_pages": 1, "total_results": len(list), "results": list})
	return out
}
