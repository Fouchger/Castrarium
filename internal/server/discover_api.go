package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/cache"
	"castrarium/internal/musicbrainz"
	"castrarium/internal/store"
	"castrarium/internal/tmdb"

	"github.com/jackc/pgx/v5/pgxpool"
)

// The Discover pages' API. It mirrors Seerr's /discover routes: TMDB lists mapped to Seerr's result shape,
// each title marked with mediaInfo when the scanned library already has it.
type discoverAPI struct {
	db    *pgxpool.Pool
	tm    *tmdb.Client
	mb    *musicbrainz.Client // artists and albums for the music library
	blobs cache.Blobs
	log   *slog.Logger

	coverDir string          // where album covers are kept on disk; empty means a temporary folder
	cproxy   coverProxyCache // covers of artists that are not in the library yet; see library_music_coverproxy.go

	settings *store.Settings // for the Play on Plex/Jellyfin link; nil in tests that do not need it
	rat      *ratingClient   // Rotten Tomatoes and IMDb lookups; nil means the real services

	// added is called when a title was added to the library from a request (the automatic search on add); nil in tests.
	added func(kind string, id int64)
}

const (
	tmdbListTTL    = 15 * time.Minute
	tmdbStaticTTL  = 24 * time.Hour
	mediaAvailable = 5 // Seerr's MediaStatus.AVAILABLE
)

func (d *discoverAPI) routes(mux *http.ServeMux) {
	h := func(f http.HandlerFunc) http.Handler { return need(f) }
	mux.Handle("GET /api/v1/discover/movies", h(d.list("movie", "")))
	mux.Handle("GET /api/v1/discover/tv", h(d.list("tv", "")))
	mux.Handle("GET /api/v1/discover/movies/upcoming", h(d.list("movie", "upcoming")))
	mux.Handle("GET /api/v1/discover/tv/upcoming", h(d.list("tv", "upcoming")))
	mux.Handle("GET /api/v1/discover/movies/genre/{id}", h(d.list("movie", "genre")))
	mux.Handle("GET /api/v1/discover/tv/genre/{id}", h(d.list("tv", "genre")))
	mux.Handle("GET /api/v1/discover/movies/studio/{id}", h(d.list("movie", "studio")))
	mux.Handle("GET /api/v1/discover/tv/network/{id}", h(d.list("tv", "network")))
	mux.Handle("GET /api/v1/discover/movies/language/{lang}", h(d.list("movie", "language")))
	mux.Handle("GET /api/v1/discover/tv/language/{lang}", h(d.list("tv", "language")))
	mux.Handle("GET /api/v1/discover/trending", h(d.trending))
	mux.Handle("GET /api/v1/discover/genreslider/{kind}", h(d.genreSlider))
	mux.Handle("GET /api/v1/discover/recentlyadded", needWith("You do not have permission to view recently added titles.", d.recentlyAdded, auth.RecentView))
	mux.Handle("GET /api/v1/discover/watchlist", needWith("You do not have permission to view the watchlist.", d.watchlist, auth.WatchlistView))
	mux.Handle("GET /api/v1/genres/{kind}", h(d.genres))
	mux.Handle("GET /api/v1/languages", h(d.languages))
	mux.Handle("GET /api/v1/discover/preferences", h(d.preferences))
	mux.Handle("GET /api/v1/search", h(d.search))
	mux.Handle("GET /api/v1/search/keyword", h(d.searchNamed("keyword")))
	mux.Handle("GET /api/v1/search/company", h(d.searchNamed("company")))
	mux.Handle("GET /api/v1/watchproviders/regions", h(d.providerRegions))
	mux.Handle("GET /api/v1/regions", h(d.regions))
	mux.Handle("GET /api/v1/watchproviders/{kind}", h(d.providers))
	d.titleRoutes(mux)
	d.libraryRoutes(mux)
	d.qualityRoutes(mux)
	_ = auth.Admin
}

// ---- TMDB access with a cache ----

func (d *discoverAPI) fetch(ctx context.Context, path string, q url.Values, ttl time.Duration) ([]byte, error) {
	key := "tmdb:get:v1:" + path + "?" + q.Encode()
	if b, ok := d.blobs.Get(ctx, key); ok {
		return b, nil
	}
	b, err := d.tm.Get(ctx, path, cloneValues(q))
	if err != nil {
		return nil, err
	}
	d.blobs.Set(ctx, key, b, ttl)
	return b, nil
}

func cloneValues(q url.Values) url.Values {
	o := url.Values{}
	for k, v := range q {
		o[k] = append([]string(nil), v...)
	}
	return o
}

// preferences is the caller's resolved locale and regions, so the pages format dates and numbers, and default
// the regions of the filters, the way the caller chose in the profile (or the global setting).
func (d *discoverAPI) preferences(w http.ResponseWriter, r *http.Request) {
	p := d.prefs(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"locale": p.Locale, "discoverRegion": p.DiscoverRegion, "streamingRegion": p.StreamingRegion})
}

func (d *discoverAPI) fail(w http.ResponseWriter, err error, what string) {
	if errors.Is(err, tmdb.ErrNotFound) {
		writeErr(w, http.StatusNotFound, what+" not found.")
		return
	}
	if errors.Is(err, tmdb.ErrNoKey) {
		writeErr(w, http.StatusServiceUnavailable, "TMDB is not configured.")
		return
	}
	d.log.Warn("tmdb request failed", "what", what, "err", err)
	writeErr(w, http.StatusBadGateway, "Unable to retrieve "+what+".")
}

// ---- mapping TMDB results to Seerr's shape ----

type rawItem struct {
	ID               int64     `json:"id"`
	MediaType        string    `json:"media_type"`
	Popularity       float64   `json:"popularity"`
	PosterPath       *string   `json:"poster_path"`
	BackdropPath     *string   `json:"backdrop_path"`
	ProfilePath      *string   `json:"profile_path"`
	VoteCount        int       `json:"vote_count"`
	VoteAverage      float64   `json:"vote_average"`
	GenreIDs         []int     `json:"genre_ids"`
	Overview         string    `json:"overview"`
	OriginalLanguage string    `json:"original_language"`
	Title            string    `json:"title"`
	OriginalTitle    string    `json:"original_title"`
	Name             string    `json:"name"`
	OriginalName     string    `json:"original_name"`
	ReleaseDate      string    `json:"release_date"`
	FirstAirDate     string    `json:"first_air_date"`
	OriginCountry    []string  `json:"origin_country"`
	Adult            bool      `json:"adult"`
	Video            bool      `json:"video"`
	KnownFor         []rawItem `json:"known_for"`
}

func (r rawItem) out(kind string) map[string]any {
	mt := r.MediaType
	if mt == "" {
		mt = kind
	}
	o := map[string]any{"id": r.ID, "mediaType": mt, "popularity": r.Popularity, "adult": r.Adult}
	switch mt {
	case "person":
		o["name"], o["profilePath"] = r.Name, r.ProfilePath
		kf := []map[string]any{}
		for _, k := range r.KnownFor {
			kf = append(kf, k.out(""))
		}
		o["knownFor"] = kf
	case "tv":
		o["name"], o["originalName"], o["firstAirDate"], o["originCountry"] = r.Name, r.OriginalName, r.FirstAirDate, nz(r.OriginCountry)
	default:
		o["title"], o["originalTitle"], o["releaseDate"], o["video"] = r.Title, r.OriginalTitle, r.ReleaseDate, r.Video
	}
	if mt != "person" {
		o["posterPath"], o["backdropPath"] = r.PosterPath, r.BackdropPath
		o["voteCount"], o["voteAverage"], o["overview"], o["originalLanguage"] = r.VoteCount, r.VoteAverage, r.Overview, r.OriginalLanguage
		o["genreIds"] = nzi(r.GenreIDs)
	}
	return o
}

func nz(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
func nzi(s []int) []int {
	if s == nil {
		return []int{}
	}
	return s
}

type listEnvelope struct {
	Page         int       `json:"page"`
	TotalPages   int       `json:"total_pages"`
	TotalResults int       `json:"total_results"`
	Results      []rawItem `json:"results"`
}

func (d *discoverAPI) envelope(ctx context.Context, body []byte, kind string) (map[string]any, error) {
	var e listEnvelope
	if err := json.Unmarshal(body, &e); err != nil {
		return nil, err
	}
	items := make([]map[string]any, 0, len(e.Results))
	for _, r := range e.Results {
		items = append(items, r.out(kind))
	}
	d.mark(ctx, items)
	return map[string]any{"page": e.Page, "totalPages": e.TotalPages, "totalResults": e.TotalResults, "results": items}, nil
}

// mark adds Seerr's mediaInfo (library, requests, blocklist, open issues) to the titles that have any; see title_state.go.
func (d *discoverAPI) mark(ctx context.Context, items []map[string]any) { d.markInfo(ctx, items) }

// ---- discover lists ----

var backdropFile = regexp.MustCompile(`^/[A-Za-z0-9_-]{1,64}\.(jpg|jpeg|png|webp)$`)

var movieSorts = map[string]bool{}
var tvSorts = map[string]bool{}

func init() {
	for _, f := range []string{"popularity", "vote_average", "vote_count", "release_date", "revenue", "primary_release_date", "original_title"} {
		movieSorts[f+".asc"], movieSorts[f+".desc"] = true, true
	}
	for _, f := range []string{"popularity", "vote_average", "vote_count", "first_air_date", "original_name"} {
		tvSorts[f+".asc"], tvSorts[f+".desc"] = true, true
	}
}

var onlyDigitsList = func(s string, sep string) string { // keeps "1,2" / "1|2" lists made of ids only
	parts := strings.Split(s, sep)
	out := parts[:0]
	for _, p := range parts {
		if _, err := strconv.ParseInt(strings.TrimSpace(p), 10, 64); err == nil {
			out = append(out, strings.TrimSpace(p))
		}
	}
	return strings.Join(out, sep)
}

func isDate(s string) bool { _, err := time.Parse("2006-01-02", s); return err == nil }
func isNum(s string) bool  { _, err := strconv.ParseFloat(s, 64); return err == nil }

// params turns Seerr's query names into TMDB's discover parameters.
func discoverParams(kind string, q url.Values) url.Values {
	o := url.Values{}
	sorts, def := movieSorts, "popularity.desc"
	if kind == "tv" {
		sorts = tvSorts
	}
	if s := q.Get("sortBy"); sorts[s] {
		o.Set("sort_by", s)
	} else {
		o.Set("sort_by", def)
	}
	page := "1"
	if p, err := strconv.Atoi(q.Get("page")); err == nil && p >= 1 && p <= 500 {
		page = strconv.Itoa(p)
	}
	o.Set("page", page)
	o.Set("language", "en")
	o.Set("include_adult", "false")
	dateKey := "primary_release_date"
	gteName, lteName := "primaryReleaseDateGte", "primaryReleaseDateLte"
	if kind == "tv" {
		dateKey, gteName, lteName = "first_air_date", "firstAirDateGte", "firstAirDateLte"
		o.Set("include_null_first_air_dates", "false")
	} else {
		o.Set("include_video", "true")
	}
	gte, lte := q.Get(gteName), q.Get(lteName)
	if isDate(gte) || isDate(lte) {
		if !isDate(gte) {
			gte = "1900-01-01"
		}
		if !isDate(lte) {
			lte = time.Now().AddDate(1, 6, 0).Format("2006-01-02")
		}
		o.Set(dateKey+".gte", gte)
		o.Set(dateKey+".lte", lte)
	}
	if v := onlyDigitsList(q.Get("genre"), ","); v != "" {
		o.Set("with_genres", v)
	}
	if kind == "movie" {
		if v := onlyDigitsList(q.Get("studio"), ","); v != "" {
			o.Set("with_companies", v)
		}
	} else {
		if v := onlyDigitsList(q.Get("network"), ","); v != "" {
			o.Set("with_networks", v)
		}
		if v := onlyDigitsList(q.Get("status"), "|"); v != "" {
			o.Set("with_status", v)
		}
	}
	if v := onlyDigitsList(q.Get("keywords"), ","); v != "" {
		o.Set("with_keywords", v)
	}
	if v := onlyDigitsList(q.Get("excludeKeywords"), ","); v != "" {
		o.Set("without_keywords", v)
	}
	if l := q.Get("language"); len(l) >= 2 && len(l) <= 3 && l != "all" && strings.Trim(l, "abcdefghijklmnopqrstuvwxyz") == "" {
		o.Set("with_original_language", l)
	}
	for in, out := range map[string]string{"withRuntimeGte": "with_runtime.gte", "withRuntimeLte": "with_runtime.lte",
		"voteAverageGte": "vote_average.gte", "voteAverageLte": "vote_average.lte", "voteCountGte": "vote_count.gte", "voteCountLte": "vote_count.lte"} {
		if v := q.Get(in); isNum(v) {
			o.Set(out, v)
		}
	}
	if r := q.Get("watchRegion"); len(r) == 2 && strings.Trim(strings.ToUpper(r), "ABCDEFGHIJKLMNOPQRSTUVWXYZ") == "" {
		if p := onlyDigitsList(q.Get("watchProviders"), "|"); p != "" {
			o.Set("watch_region", strings.ToUpper(r))
			o.Set("with_watch_providers", p)
		}
	}
	if c := q.Get("certification"); c != "" && len(c) <= 8 && len(q.Get("certificationCountry")) == 2 {
		o.Set("certification", c)
		o.Set("certification_country", strings.ToUpper(q.Get("certificationCountry")))
	}
	return o
}

func (d *discoverAPI) list(kind, special string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		q := r.URL.Query()
		extra := map[string]any{}
		today := time.Now().Format("2006-01-02")
		switch special {
		case "upcoming":
			if kind == "tv" {
				q.Set("firstAirDateGte", today)
			} else {
				q.Set("primaryReleaseDateGte", today)
			}
		case "genre":
			id := r.PathValue("id")
			if !validNumericID(id) {
				writeErr(w, http.StatusNotFound, "Genre not found.")
				return
			}
			name, ok, err := d.genreName(ctx, kind, id)
			if err != nil {
				d.fail(w, err, "the genre")
				return
			}
			if !ok {
				writeErr(w, http.StatusNotFound, "Genre not found.")
				return
			}
			q.Set("genre", id)
			extra["genre"] = map[string]any{"id": mustInt(id), "name": name}
		case "studio":
			id := r.PathValue("id")
			if !validNumericID(id) {
				writeErr(w, http.StatusNotFound, "Studio not found.")
				return
			}
			b, err := d.fetch(ctx, "/company/"+id, url.Values{}, tmdbStaticTTL)
			if err != nil {
				d.fail(w, err, "Studio")
				return
			}
			extra["studio"] = companyOut(b)
			q.Set("studio", id)
		case "network":
			id := r.PathValue("id")
			if !validNumericID(id) {
				writeErr(w, http.StatusNotFound, "Network not found.")
				return
			}
			b, err := d.fetch(ctx, "/network/"+id, url.Values{}, tmdbStaticTTL)
			if err != nil {
				d.fail(w, err, "Network")
				return
			}
			extra["network"] = companyOut(b)
			q.Set("network", id)
		case "language":
			lang := r.PathValue("lang")
			if !reLanguage.MatchString(lang) {
				writeErr(w, http.StatusNotFound, "Language not found.")
				return
			}
			name, ok, err := d.languageName(ctx, lang)
			if err != nil {
				d.fail(w, err, "the language")
				return
			}
			if !ok {
				writeErr(w, http.StatusNotFound, "Language not found.")
				return
			}
			q.Set("language", lang)
			extra["language"] = map[string]any{"iso_639_1": lang, "english_name": name}
		}
		body, err := d.fetch(ctx, "/discover/"+kind, d.discoverQuery(ctx, kind, q, special != "language"), tmdbListTTL)
		if err != nil {
			d.fail(w, err, "the list")
			return
		}
		env, err := d.envelope(ctx, body, kind)
		if err != nil {
			d.fail(w, err, "the list")
			return
		}
		for k, v := range extra {
			env[k] = v
		}
		if kw := onlyDigitsList(q.Get("keywords"), ","); kw != "" {
			env["keywords"] = d.keywordNames(ctx, strings.Split(kw, ","))
		}
		writeJSON(w, http.StatusOK, env)
	}
}

func mustInt(s string) int64 { n, _ := strconv.ParseInt(s, 10, 64); return n }

func companyOut(b []byte) map[string]any {
	var c struct {
		ID            int64  `json:"id"`
		Name          string `json:"name"`
		LogoPath      string `json:"logo_path"`
		OriginCountry string `json:"origin_country"`
		Homepage      string `json:"homepage"`
		Description   string `json:"description"`
	}
	_ = json.Unmarshal(b, &c)
	return map[string]any{"id": c.ID, "name": c.Name, "logoPath": c.LogoPath, "originCountry": c.OriginCountry, "homepage": c.Homepage, "description": c.Description}
}

func (d *discoverAPI) keywordNames(ctx context.Context, ids []string) []map[string]any {
	out := []map[string]any{}
	for _, id := range ids {
		b, err := d.fetch(ctx, "/keyword/"+id, url.Values{}, tmdbStaticTTL)
		if err != nil {
			continue
		}
		var k struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		}
		if json.Unmarshal(b, &k) == nil {
			out = append(out, map[string]any{"id": k.ID, "name": k.Name})
		}
	}
	return out
}

func (d *discoverAPI) trending(w http.ResponseWriter, r *http.Request) {
	mt, tw := r.URL.Query().Get("mediaType"), r.URL.Query().Get("timeWindow")
	if mt != "movie" && mt != "tv" {
		mt = "all"
	}
	if tw != "week" {
		tw = "day"
	}
	page := "1"
	if p, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && p >= 1 && p <= 500 {
		page = strconv.Itoa(p)
	}
	body, err := d.fetch(r.Context(), "/trending/"+mt+"/"+tw, d.prefs(r.Context()).withLanguage(url.Values{"page": {page}}), tmdbListTTL)
	if err != nil {
		d.fail(w, err, "trending titles")
		return
	}
	kind := mt
	if kind == "all" {
		kind = ""
	}
	env, err := d.envelope(r.Context(), body, kind)
	if err != nil {
		d.fail(w, err, "trending titles")
		return
	}
	writeJSON(w, http.StatusOK, env)
}

// ---- genres, languages, selectors ----

type genre struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

func kindOf(w http.ResponseWriter, s string) (string, bool) {
	if s == "movie" || s == "tv" {
		return s, true
	}
	writeErr(w, http.StatusNotFound, "not found")
	return "", false
}

func (d *discoverAPI) genreList(ctx context.Context, kind string) ([]genre, error) {
	b, err := d.fetch(ctx, "/genre/"+kind+"/list", d.prefs(ctx).withLanguage(url.Values{}), tmdbStaticTTL)
	if err != nil {
		return nil, err
	}
	var g struct {
		Genres []genre `json:"genres"`
	}
	if err := json.Unmarshal(b, &g); err != nil {
		return nil, err
	}
	return g.Genres, nil
}

// genreName is the genre's name; ok is false for an id TMDB has no genre for, and err is a failed lookup.
func (d *discoverAPI) genreName(ctx context.Context, kind, id string) (name string, ok bool, err error) {
	gs, err := d.genreList(ctx, kind)
	if err != nil {
		return "", false, err
	}
	for _, g := range gs {
		if strconv.Itoa(g.ID) == id {
			return g.Name, true, nil
		}
	}
	return "", false, nil
}

func (d *discoverAPI) genres(w http.ResponseWriter, r *http.Request) {
	kind, ok := kindOf(w, r.PathValue("kind"))
	if !ok {
		return
	}
	gs, err := d.genreList(r.Context(), kind)
	if err != nil {
		d.fail(w, err, "genres")
		return
	}
	sort.Slice(gs, func(i, j int) bool { return gs[i].Name < gs[j].Name })
	writeJSON(w, http.StatusOK, gs)
}

type language struct {
	ISO         string `json:"iso_639_1"`
	EnglishName string `json:"english_name"`
	Name        string `json:"name"`
}

func (d *discoverAPI) languageList(ctx context.Context) ([]language, error) {
	b, err := d.fetch(ctx, "/configuration/languages", url.Values{}, tmdbStaticTTL)
	if err != nil {
		return nil, err
	}
	var ls []language
	return ls, json.Unmarshal(b, &ls)
}

func (d *discoverAPI) languageName(ctx context.Context, iso string) (name string, ok bool, err error) {
	ls, err := d.languageList(ctx)
	if err != nil {
		return "", false, err
	}
	for _, l := range ls {
		if l.ISO == iso {
			return l.EnglishName, true, nil
		}
	}
	return "", false, nil
}

func (d *discoverAPI) languages(w http.ResponseWriter, r *http.Request) {
	ls, err := d.languageList(r.Context())
	if err != nil {
		d.fail(w, err, "languages")
		return
	}
	sort.Slice(ls, func(i, j int) bool { return ls[i].EnglishName < ls[j].EnglishName })
	writeJSON(w, http.StatusOK, ls)
}

func (d *discoverAPI) searchNamed(what string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if ids := onlyDigitsList(r.URL.Query().Get("ids"), ","); ids != "" {
			list := strings.Split(ids, ",")
			if len(list) > 20 {
				list = list[:20]
			}
			if what == "keyword" {
				writeJSON(w, http.StatusOK, d.keywordNames(r.Context(), list))
				return
			}
			out := []map[string]any{}
			for _, id := range list {
				if b, err := d.fetch(r.Context(), "/company/"+id, url.Values{}, tmdbStaticTTL); err == nil {
					c := companyOut(b)
					out = append(out, map[string]any{"id": c["id"], "name": c["name"]})
				}
			}
			writeJSON(w, http.StatusOK, out)
			return
		}
		q := strings.TrimSpace(r.URL.Query().Get("query"))
		if q == "" || len(q) > 100 {
			writeJSON(w, http.StatusOK, []any{})
			return
		}
		body, err := d.fetch(r.Context(), "/search/"+what, url.Values{"query": {q}, "page": {"1"}}, tmdbListTTL)
		if err != nil {
			d.fail(w, err, what+" results")
			return
		}
		var res struct {
			Results []struct {
				ID   int64  `json:"id"`
				Name string `json:"name"`
			} `json:"results"`
		}
		_ = json.Unmarshal(body, &res)
		out := []map[string]any{}
		for _, x := range res.Results {
			out = append(out, map[string]any{"id": x.ID, "name": x.Name})
			if len(out) == 20 {
				break
			}
		}
		writeJSON(w, http.StatusOK, out)
	}
}

// regions is Seerr's GET /regions: every country TMDB knows, by English name (the Discover Region list).
func (d *discoverAPI) regions(w http.ResponseWriter, r *http.Request) {
	b, err := d.fetch(r.Context(), "/configuration/countries", url.Values{}, tmdbStaticTTL)
	if err != nil {
		d.fail(w, err, "regions")
		return
	}
	var res []struct {
		ISO         string `json:"iso_3166_1"`
		EnglishName string `json:"english_name"`
	}
	_ = json.Unmarshal(b, &res)
	sort.Slice(res, func(i, j int) bool { return res[i].EnglishName < res[j].EnglishName })
	writeJSON(w, http.StatusOK, res)
}

func (d *discoverAPI) providerRegions(w http.ResponseWriter, r *http.Request) {
	b, err := d.fetch(r.Context(), "/watch/providers/regions", d.prefs(r.Context()).withLanguage(url.Values{}), tmdbStaticTTL)
	if err != nil {
		d.fail(w, err, "regions")
		return
	}
	var res struct {
		Results []struct {
			ISO         string `json:"iso_3166_1"`
			EnglishName string `json:"english_name"`
		} `json:"results"`
	}
	_ = json.Unmarshal(b, &res)
	sort.Slice(res.Results, func(i, j int) bool { return res.Results[i].EnglishName < res.Results[j].EnglishName })
	writeJSON(w, http.StatusOK, res.Results)
}

func (d *discoverAPI) providers(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	if kind == "movies" {
		kind = "movie"
	}
	kind, ok := kindOf(w, kind)
	if !ok {
		return
	}
	p := d.prefs(r.Context())
	region := strings.ToUpper(r.URL.Query().Get("watchRegion"))
	if !reRegion.MatchString(region) {
		region = p.StreamingRegion
	}
	b, err := d.fetch(r.Context(), "/watch/providers/"+kind, p.withLanguage(url.Values{"watch_region": {region}}), tmdbStaticTTL)
	if err != nil {
		d.fail(w, err, "providers")
		return
	}
	var res struct {
		Results []struct {
			ID       int    `json:"provider_id"`
			Name     string `json:"provider_name"`
			LogoPath string `json:"logo_path"`
			Priority int    `json:"display_priority"`
		} `json:"results"`
	}
	_ = json.Unmarshal(b, &res)
	sort.SliceStable(res.Results, func(i, j int) bool { return res.Results[i].Priority < res.Results[j].Priority })
	out := []map[string]any{}
	for _, p := range res.Results {
		out = append(out, map[string]any{"id": p.ID, "name": p.Name, "logoPath": p.LogoPath})
	}
	writeJSON(w, http.StatusOK, out)
}

// genreSlider is one backdrop set per genre (the cards on the Genres slider and list pages). It makes one
// TMDB call per genre, so the finished answer is cached for hours.
func (d *discoverAPI) genreSlider(w http.ResponseWriter, r *http.Request) {
	kind, ok := kindOf(w, r.PathValue("kind"))
	if !ok {
		return
	}
	ctx := r.Context()
	pf := d.prefs(ctx)
	key := "tmdb:genreslider:v2:" + kind + ":" + pf.Locale + ":" + pf.DiscoverRegion + ":" + pf.OriginalLanguage
	if b, hit := d.blobs.Get(ctx, key); hit {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(b)
		return
	}
	gs, err := d.genreList(ctx, kind)
	if err != nil {
		d.fail(w, err, "genres")
		return
	}
	type card struct {
		ID        int      `json:"id"`
		Name      string   `json:"name"`
		Backdrops []string `json:"backdrops"`
	}
	cards := make([]card, len(gs))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)
	for i, g := range gs {
		cards[i] = card{ID: g.ID, Name: g.Name, Backdrops: []string{}}
		wg.Add(1)
		go func(i int, g genre) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			b, err := d.fetch(ctx, "/discover/"+kind, d.discoverQuery(ctx, kind, url.Values{"genre": {strconv.Itoa(g.ID)}}, true), tmdbListTTL)
			if err != nil {
				return
			}
			var e listEnvelope
			if json.Unmarshal(b, &e) != nil {
				return
			}
			for _, it := range e.Results {
				if it.BackdropPath != nil && backdropFile.MatchString(*it.BackdropPath) {
					cards[i].Backdrops = append(cards[i].Backdrops, *it.BackdropPath)
				}
			}
		}(i, g)
	}
	wg.Wait()
	sort.Slice(cards, func(i, j int) bool { return cards[i].Name < cards[j].Name })
	b, _ := json.Marshal(cards)
	d.blobs.Set(ctx, key, b, 6*time.Hour)
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}

// ---- library-backed and empty lists ----

func (d *discoverAPI) recentlyAdded(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	pf := d.prefs(ctx)
	rows, err := d.db.Query(ctx, `SELECT tmdb_id, media_type FROM (
		SELECT tmdb_id, media_type, max(added_at) AS added FROM media_items
		WHERE tmdb_id IS NOT NULL AND media_type IN ('movie','tv') GROUP BY tmdb_id, media_type) t
		ORDER BY added DESC NULLS LAST LIMIT 20`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read the library")
		return
	}
	type ref struct {
		id int64
		mt string
	}
	var refs []ref
	for rows.Next() {
		var x ref
		if rows.Scan(&x.id, &x.mt) == nil {
			refs = append(refs, x)
		}
	}
	rows.Close()
	items := make([]map[string]any, len(refs))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)
	for i, x := range refs {
		wg.Add(1)
		go func(i int, x ref) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			b, err := d.fetch(ctx, "/"+x.mt+"/"+strconv.FormatInt(x.id, 10), pf.withLanguage(url.Values{}), tmdbStaticTTL)
			if err != nil {
				return
			}
			var it rawItem
			if json.Unmarshal(b, &it) == nil {
				items[i] = it.out(x.mt)
			}
		}(i, x)
	}
	wg.Wait()
	out := []map[string]any{}
	for _, it := range items {
		if it != nil {
			out = append(out, it)
		}
	}
	d.mark(ctx, out)
	writeJSON(w, http.StatusOK, map[string]any{"results": out})
}
