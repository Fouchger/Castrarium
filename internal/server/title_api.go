package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Title pages: movie, series, season, person, collection, and the recommendation lists. The answers follow
// Seerr's /movie, /tv, /person and /collection routes, with TMDB's field names turned into camelCase.

func (d *discoverAPI) titleRoutes(mux *http.ServeMux) {
	h := func(f http.HandlerFunc) http.Handler { return need(f) }
	mux.Handle("GET /api/v1/movie/{id}", h(d.title("movie")))
	mux.Handle("GET /api/v1/tv/{id}", h(d.title("tv")))
	mux.Handle("GET /api/v1/tv/{id}/season/{n}", h(d.season))
	mux.Handle("GET /api/v1/movie/{id}/recommendations", h(d.related("movie", "recommendations")))
	mux.Handle("GET /api/v1/movie/{id}/similar", h(d.related("movie", "similar")))
	mux.Handle("GET /api/v1/tv/{id}/recommendations", h(d.related("tv", "recommendations")))
	mux.Handle("GET /api/v1/tv/{id}/similar", h(d.related("tv", "similar")))
	mux.Handle("GET /api/v1/person/{id}", h(d.person))
	mux.Handle("GET /api/v1/person/{id}/combined_credits", h(d.combinedCredits))
	mux.Handle("GET /api/v1/collection/{id}", h(d.collection))
}

var snakeRe = regexp.MustCompile(`_([a-z])`)

// camel turns TMDB's snake_case keys into camelCase, leaving keys such as iso_3166_1 alone.
func camel(v any) any {
	switch x := v.(type) {
	case map[string]any:
		o := make(map[string]any, len(x))
		for k, val := range x {
			o[snakeRe.ReplaceAllStringFunc(k, func(s string) string { return strings.ToUpper(s[1:]) })] = camel(val)
		}
		return o
	case []any:
		o := make([]any, len(x))
		for i, val := range x {
			o[i] = camel(val)
		}
		return o
	}
	return v
}

func idOf(w http.ResponseWriter, r *http.Request, name string) (string, bool) {
	s := r.PathValue(name)
	if !validNumericID(s) {
		writeErr(w, http.StatusNotFound, "not found")
		return "", false
	}
	return s, true
}

func sub(m map[string]any, key string) map[string]any {
	x, _ := m[key].(map[string]any)
	if x == nil {
		return map[string]any{}
	}
	return x
}
func list(m map[string]any, key string) []any {
	x, _ := m[key].([]any)
	if x == nil {
		return []any{}
	}
	return x
}

func (d *discoverAPI) title(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := idOf(w, r, "id")
		if !ok {
			return
		}
		app := "credits,external_ids,videos,keywords,release_dates,watch/providers"
		if kind == "tv" {
			app = "aggregate_credits,credits,external_ids,keywords,videos,content_ratings,watch/providers"
		}
		pf := d.prefs(r.Context())
		b, err := d.fetch(r.Context(), "/"+kind+"/"+id, pf.withLanguage(url.Values{"append_to_response": {app}, "include_video_language": {pf.videoLanguages()}}), 12*tmdbListTTL)
		if err != nil {
			d.fail(w, err, "the title")
			return
		}
		var raw map[string]any
		if json.Unmarshal(b, &raw) != nil {
			d.fail(w, context.Canceled, "the title")
			return
		}
		out := camel(titleShape(kind, raw)).(map[string]any)
		out["mediaType"] = kind
		// What the page needs to choose the certification, release dates and watch providers of the right region.
		out["discoverRegion"], out["streamingRegion"], out["locale"] = pf.DiscoverRegion, pf.StreamingRegion, pf.Locale
		items := []map[string]any{{"id": int64(raw["id"].(float64)), "mediaType": kind}}
		d.mark(r.Context(), items)
		if mi, ok := items[0]["mediaInfo"]; ok {
			out["mediaInfo"] = mi
		}
		out["onUserWatchlist"] = d.onWatchlist(r.Context(), kind, items[0]["id"].(int64))
		writeJSON(w, http.StatusOK, out)
	}
}

// titleShape moves the appended TMDB blocks to the places the page reads them from.
func titleShape(kind string, raw map[string]any) map[string]any {
	credits := sub(raw, "credits")
	cast := list(credits, "cast")
	if kind == "tv" {
		cast = []any{}
		for _, c := range list(sub(raw, "aggregate_credits"), "cast") {
			cm, _ := c.(map[string]any)
			if cm == nil {
				continue
			}
			if roles := list(cm, "roles"); len(roles) > 0 {
				if r0, _ := roles[0].(map[string]any); r0 != nil {
					cm["character"] = r0["character"]
				}
			}
			delete(cm, "roles")
			cast = append(cast, cm)
		}
	}
	raw["credits"] = map[string]any{"cast": cast, "crew": list(credits, "crew")}
	delete(raw, "aggregate_credits")
	if kind == "tv" {
		raw["keywords"] = list(sub(raw, "keywords"), "results")
		raw["content_ratings"] = sub(raw, "content_ratings")
	} else {
		raw["keywords"] = list(sub(raw, "keywords"), "keywords")
		raw["releases"] = sub(raw, "release_dates")
		delete(raw, "release_dates")
		if c, ok := raw["belongs_to_collection"].(map[string]any); ok {
			raw["collection"] = c
		}
		delete(raw, "belongs_to_collection")
	}
	vids := []any{}
	for _, v := range list(sub(raw, "videos"), "results") {
		if vm, ok := v.(map[string]any); ok && vm["site"] == "YouTube" {
			if k, _ := vm["key"].(string); k != "" {
				vm["url"] = "https://www.youtube.com/watch?v=" + k
				vids = append(vids, vm)
			}
		}
	}
	raw["related_videos"] = vids
	delete(raw, "videos")
	wps := []any{}
	for iso, v := range sub(sub(raw, "watch/providers"), "results") {
		vm, _ := v.(map[string]any)
		if vm == nil {
			continue
		}
		fl := []any{}
		for _, p := range list(vm, "flatrate") {
			if pm, ok := p.(map[string]any); ok {
				fl = append(fl, map[string]any{"id": pm["provider_id"], "name": pm["provider_name"], "logo_path": pm["logo_path"], "display_priority": pm["display_priority"]})
			}
		}
		wps = append(wps, map[string]any{"iso_3166_1": iso, "link": vm["link"], "flatrate": fl})
	}
	raw["watch_providers"] = wps
	delete(raw, "watch/providers")
	return raw
}

func (d *discoverAPI) season(w http.ResponseWriter, r *http.Request) {
	id, ok := idOf(w, r, "id")
	if !ok {
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 0 || n > 999 {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	b, err := d.fetch(r.Context(), "/tv/"+id+"/season/"+strconv.Itoa(n), d.prefs(r.Context()).withLanguage(url.Values{}), 12*tmdbListTTL)
	if err != nil {
		d.fail(w, err, "the season")
		return
	}
	var raw map[string]any
	_ = json.Unmarshal(b, &raw)
	writeJSON(w, http.StatusOK, camel(raw))
}

func (d *discoverAPI) related(kind, what string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := idOf(w, r, "id")
		if !ok {
			return
		}
		page := "1"
		if p, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && p >= 1 && p <= 500 {
			page = strconv.Itoa(p)
		}
		b, err := d.fetch(r.Context(), "/"+kind+"/"+id+"/"+what, d.prefs(r.Context()).withLanguage(url.Values{"page": {page}}), tmdbListTTL)
		if err != nil {
			d.fail(w, err, "the list")
			return
		}
		env, err := d.envelope(r.Context(), b, kind)
		if err != nil {
			d.fail(w, err, "the list")
			return
		}
		writeJSON(w, http.StatusOK, env)
	}
}

func (d *discoverAPI) person(w http.ResponseWriter, r *http.Request) {
	id, ok := idOf(w, r, "id")
	if !ok {
		return
	}
	b, err := d.fetch(r.Context(), "/person/"+id, d.prefs(r.Context()).withLanguage(url.Values{}), 12*tmdbListTTL)
	if err != nil {
		d.fail(w, err, "the person")
		return
	}
	var raw map[string]any
	_ = json.Unmarshal(b, &raw)
	writeJSON(w, http.StatusOK, camel(raw))
}

type creditItem struct {
	rawItem
	Character  string `json:"character"`
	Job        string `json:"job"`
	Department string `json:"department"`
}

func (d *discoverAPI) combinedCredits(w http.ResponseWriter, r *http.Request) {
	id, ok := idOf(w, r, "id")
	if !ok {
		return
	}
	b, err := d.fetch(r.Context(), "/person/"+id+"/combined_credits", d.prefs(r.Context()).withLanguage(url.Values{}), 12*tmdbListTTL)
	if err != nil {
		d.fail(w, err, "the credits")
		return
	}
	var raw struct {
		Cast []creditItem `json:"cast"`
		Crew []creditItem `json:"crew"`
	}
	if json.Unmarshal(b, &raw) != nil {
		d.fail(w, context.Canceled, "the credits")
		return
	}
	conv := func(in []creditItem, role string) []map[string]any {
		out := []map[string]any{}
		for _, c := range in {
			if c.Adult || (role == "cast" && c.Character == "Thanks") || (role == "crew" && c.Job == "Thanks") || (c.MediaType != "movie" && c.MediaType != "tv") {
				continue
			}
			o := c.rawItem.out(c.MediaType)
			if role == "cast" {
				o["character"] = c.Character
			} else {
				o["job"], o["department"] = c.Job, c.Department
			}
			out = append(out, o)
		}
		d.mark(r.Context(), out)
		return out
	}
	writeJSON(w, http.StatusOK, map[string]any{"cast": conv(raw.Cast, "cast"), "crew": conv(raw.Crew, "crew")})
}

func (d *discoverAPI) collection(w http.ResponseWriter, r *http.Request) {
	id, ok := idOf(w, r, "id")
	if !ok {
		return
	}
	b, err := d.fetch(r.Context(), "/collection/"+id, d.prefs(r.Context()).withLanguage(url.Values{}), 12*tmdbListTTL)
	if err != nil {
		d.fail(w, err, "the collection")
		return
	}
	var raw struct {
		ID           int64     `json:"id"`
		Name         string    `json:"name"`
		Overview     string    `json:"overview"`
		PosterPath   *string   `json:"poster_path"`
		BackdropPath *string   `json:"backdrop_path"`
		Parts        []rawItem `json:"parts"`
	}
	if json.Unmarshal(b, &raw) != nil {
		d.fail(w, context.Canceled, "the collection")
		return
	}
	sort.SliceStable(raw.Parts, func(i, j int) bool {
		a, b := raw.Parts[i].ReleaseDate, raw.Parts[j].ReleaseDate
		if a == "" || b == "" {
			return a != "" && b == ""
		}
		return a < b
	})
	parts := []map[string]any{}
	for _, p := range raw.Parts {
		parts = append(parts, p.out("movie"))
	}
	d.mark(r.Context(), parts)
	writeJSON(w, http.StatusOK, map[string]any{"id": raw.ID, "name": raw.Name, "overview": raw.Overview, "posterPath": raw.PosterPath, "backdropPath": raw.BackdropPath, "parts": parts})
}
