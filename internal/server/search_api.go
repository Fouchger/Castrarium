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

// reTmdbSearch is Seerr's search provider pattern: "tmdb:603" finds the movie, the series and the person with that TMDB id.
var reTmdbSearch = regexp.MustCompile(`tmdb:(\d+)`)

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
	if m := reTmdbSearch.FindStringSubmatch(strings.ToLower(query)); m != nil {
		body = d.searchByID(ctx, m[1])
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
