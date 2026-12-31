// Parts of this file are a translation of Seerr (MIT), https://github.com/seerr-team/seerr: the Rotten Tomatoes and
// IMDb ratings and the title matching (server/api/rating/rottentomatoes.ts, imdbRadarrProxy.ts).
// See THIRD_PARTY_LICENSES/seerr/NOTICE.md.

package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"castrarium/internal/httpx"
)

// Ratings from Rotten Tomatoes and IMDb, as Seerr does it (server/api/rating). Both are best effort:
// RT is found by searching the public Algolia index its own site uses, IMDb through the Radarr metadata
// proxy. Each call has a 5 second limit, answers are cached for 24 hours, and a failure only means that
// the rating is missing. The only hosts called are the two below.

const (
	algoliaBase = "https://79frdp12pn-dsn.algolia.net"
	radarrBase  = "https://api.radarr.video"
	ratingTTL   = 24 * time.Hour
	ratingWait  = 5 * time.Second
	// These two are the public, search-only credentials that the Rotten Tomatoes website sends from every
	// visitor's browser; Seerr ships the same values.
	algoliaAppID = "79FRDP12PN"
	algoliaKey   = "175588f6e5f8319b27702e4cc4013561"
)

type ratingClient struct {
	hc          *http.Client
	algoliaBase string
	radarrBase  string
}

func (d *discoverAPI) ratingsClient() *ratingClient {
	if d.rat != nil {
		return d.rat
	}
	return &ratingClient{hc: httpx.New(ratingWait), algoliaBase: algoliaBase, radarrBase: radarrBase}
}

// RTRating is Seerr's RTRating.
type RTRating struct {
	Title          string `json:"title"`
	Year           int    `json:"year"`
	CriticsRating  string `json:"criticsRating"`
	CriticsScore   int    `json:"criticsScore"`
	AudienceRating string `json:"audienceRating,omitempty"`
	AudienceScore  int    `json:"audienceScore,omitempty"`
	URL            string `json:"url"`
}

// IMDBRating is Seerr's IMDBRating.
type IMDBRating struct {
	Title             string  `json:"title"`
	URL               string  `json:"url"`
	CriticsScore      float64 `json:"criticsScore"`
	CriticsScoreCount int     `json:"criticsScoreCount"`
}

type rtHit struct {
	Title       string   `json:"title"`
	Titles      []string `json:"titles"`
	Aka         []string `json:"aka"`
	ReleaseYear int      `json:"releaseYear"`
	Vanity      string   `json:"vanity"`
	RT          *struct {
		AudienceScore  int  `json:"audienceScore"`
		CriticsScore   int  `json:"criticsScore"`
		CertifiedFresh bool `json:"certifiedFresh"`
	} `json:"rottenTomatoes"`
}

// ---- Seerr's title matching ----

const (
	inexactTitleFactor   = 0.25
	alternateTitleFactor = 0.8
	perYearPenalty       = 0.4
	minimumScore         = 0.175
)

func normTitle(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsNumber(r) || r == ' ' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// jaro is the Jaro similarity of two strings, as the wink-jaro-distance package computes it.
func jaro(a, b string) float64 {
	ra, rb := []rune(a), []rune(b)
	if len(ra) == 0 && len(rb) == 0 {
		return 1
	}
	if len(ra) == 0 || len(rb) == 0 {
		return 0
	}
	win := max(len(ra), len(rb))/2 - 1
	if win < 0 {
		win = 0
	}
	ma, mb := make([]bool, len(ra)), make([]bool, len(rb))
	matches := 0
	for i := range ra {
		for j := max(0, i-win); j <= min(len(rb)-1, i+win); j++ {
			if !mb[j] && ra[i] == rb[j] {
				ma[i], mb[j] = true, true
				matches++
				break
			}
		}
	}
	if matches == 0 {
		return 0
	}
	trans, k := 0, 0
	for i := range ra {
		if !ma[i] {
			continue
		}
		for !mb[k] {
			k++
		}
		if ra[i] != rb[k] {
			trans++
		}
		k++
	}
	m := float64(matches)
	return (m/float64(len(ra)) + m/float64(len(rb)) + (m-float64(trans)/2)/m) / 3
}

func similarity(a, b string) float64 {
	if a == b {
		return 1
	}
	return jaro(a, b) * inexactTitleFactor
}

func titleScore(h rtHit, s string) float64 {
	best := 0.0
	all := append(append([]string{h.Title}, h.Aka...), h.Titles...)
	for i, t := range all {
		f := similarity(normTitle(t), normTitle(s))
		if i > 0 {
			f *= alternateTitleFactor
		}
		best = math.Max(best, f)
	}
	return best
}

func hitScore(h rtHit, name string, year int) float64 {
	ys := 1.0
	if year != 0 {
		ys = math.Max(0, 1-math.Abs(float64(h.ReleaseYear-year))*perYearPenalty)
	}
	extra := 0.5
	if h.RT != nil {
		extra = 1
	}
	return titleScore(h, name) * ys * extra
}

// bestHit returns the highest scoring hit above the minimum score, or nil.
func bestHit(hits []rtHit, name string, year int) *rtHit {
	type sc struct {
		s float64
		h rtHit
	}
	var all []sc
	for _, h := range hits {
		if s := hitScore(h, name, year); s > minimumScore {
			all = append(all, sc{s, h})
		}
	}
	if len(all) == 0 {
		return nil
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].s > all[j].s })
	return &all[0].h
}

var theRe = regexp.MustCompile(`(?i)\bthe\b ?`)

// rtLookup searches Rotten Tomatoes. kind is "movie" or "tv". It returns nil when there is no match.
func (c *ratingClient) rtLookup(ctx context.Context, kind, name string, year int) (*RTRating, error) {
	query := name
	if kind == "movie" {
		query = theRe.ReplaceAllString(name, "")
	}
	filters := url.QueryEscape(`isEmsSearchable=1 AND type:"` + kind + `"`)
	body, _ := json.Marshal(map[string]any{"requests": []map[string]any{{"indexName": "content_rt", "query": query, "params": "filters=" + filters + "&hitsPerPage=20"}}})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.algoliaBase+"/1/indexes/*/queries", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("x-algolia-api-key", algoliaKey)
	req.Header.Set("x-algolia-application-id", algoliaAppID)
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("rotten tomatoes: status %d", resp.StatusCode)
	}
	var data struct {
		Results []struct {
			Index string  `json:"index"`
			Hits  []rtHit `json:"hits"`
		} `json:"results"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&data); err != nil {
		return nil, err
	}
	var hits []rtHit
	for _, r := range data.Results {
		if r.Index == "content_rt" {
			hits = r.Hits
		}
	}
	h := bestHit(hits, name, year)
	if h == nil || h.RT == nil || h.Vanity == "" || !vanityRe.MatchString(h.Vanity) {
		return nil, nil
	}
	out := &RTRating{Title: h.Title, Year: h.ReleaseYear, CriticsScore: h.RT.CriticsScore, AudienceScore: h.RT.AudienceScore, CriticsRating: "Rotten"}
	if h.RT.CriticsScore >= 60 {
		out.CriticsRating = "Fresh"
	}
	if kind == "movie" && h.RT.CertifiedFresh {
		out.CriticsRating = "Certified Fresh"
	}
	out.AudienceRating = "Spilled"
	if h.RT.AudienceScore >= 60 {
		out.AudienceRating = "Upright"
	}
	if kind == "movie" {
		out.URL = "https://www.rottentomatoes.com/m/" + h.Vanity
	} else {
		out.URL = "https://www.rottentomatoes.com/tv/" + h.Vanity
	}
	return out, nil
}

var (
	vanityRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,200}$`)
	imdbRe   = regexp.MustCompile(`^tt[0-9]{1,10}$`)
)

// imdbLookup asks the Radarr metadata proxy for the movie's IMDb rating.
func (c *ratingClient) imdbLookup(ctx context.Context, imdbID string) (*IMDBRating, error) {
	if !imdbRe.MatchString(imdbID) {
		return nil, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.radarrBase+"/v1/movie/imdb/"+imdbID, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("radarr proxy: status %d", resp.StatusCode)
	}
	var data []struct {
		ImdbID       string `json:"ImdbId"`
		Title        string `json:"Title"`
		MovieRatings struct {
			Imdb *struct {
				Count int     `json:"Count"`
				Value float64 `json:"Value"`
			} `json:"Imdb"`
		} `json:"MovieRatings"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&data); err != nil {
		return nil, err
	}
	if len(data) == 0 || data[0].ImdbID != imdbID || data[0].MovieRatings.Imdb == nil {
		return nil, nil
	}
	return &IMDBRating{Title: data[0].Title, URL: "https://www.imdb.com/title/" + imdbID, CriticsScore: data[0].MovieRatings.Imdb.Value, CriticsScoreCount: data[0].MovieRatings.Imdb.Count}, nil
}

// ---- handlers ----

func noRatings(w http.ResponseWriter, msg string) {
	writeJSON(w, http.StatusNotFound, map[string]any{"message": msg, "error": msg})
}

func yearOf(date string) int {
	if len(date) >= 4 {
		if n, err := strconv.Atoi(date[:4]); err == nil {
			return n
		}
	}
	return 0
}

func (d *discoverAPI) movieRatings(w http.ResponseWriter, r *http.Request) {
	id, ok := idOf(w, r, "id")
	if !ok {
		return
	}
	ctx := r.Context()
	key := "ratings:v1:movie:" + id
	if b, ok := d.blobs.Get(ctx, key); ok {
		if len(b) == 0 || string(b) == "{}" {
			noRatings(w, "No ratings found.")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(b)
		return
	}
	tb, err := d.fetch(ctx, "/movie/"+id, url.Values{"language": {"en"}}, tmdbStaticTTL)
	if err != nil {
		d.fail(w, err, "the movie")
		return
	}
	var m struct {
		Title       string `json:"title"`
		ReleaseDate string `json:"release_date"`
		ImdbID      string `json:"imdb_id"`
	}
	_ = json.Unmarshal(tb, &m)
	c := d.ratingsClient()
	cctx, cancel := context.WithTimeout(ctx, ratingWait)
	defer cancel()
	var rt *RTRating
	var im *IMDBRating
	var rtErr, imErr error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); rt, rtErr = c.rtLookup(cctx, "movie", m.Title, yearOf(m.ReleaseDate)) }()
	go func() { defer wg.Done(); im, imErr = c.imdbLookup(cctx, m.ImdbID) }()
	wg.Wait()
	if rtErr != nil || imErr != nil {
		d.log.Debug("ratings lookup failed", "rt", rtErr, "imdb", imErr)
	}
	out := map[string]any{}
	if rt != nil {
		out["rt"] = rt
	}
	if im != nil {
		out["imdb"] = im
	}
	if rtErr == nil && imErr == nil { // a failed lookup is not remembered
		b, _ := json.Marshal(out)
		d.blobs.Set(ctx, key, b, ratingTTL)
	}
	if len(out) == 0 {
		noRatings(w, "No ratings found.")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (d *discoverAPI) tvRatings(w http.ResponseWriter, r *http.Request) {
	id, ok := idOf(w, r, "id")
	if !ok {
		return
	}
	ctx := r.Context()
	key := "ratings:v1:tv:" + id
	if b, ok := d.blobs.Get(ctx, key); ok {
		if len(b) == 0 || string(b) == "{}" {
			noRatings(w, "Rotten Tomatoes ratings not found.")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(b)
		return
	}
	tb, err := d.fetch(ctx, "/tv/"+id, url.Values{"language": {"en"}}, tmdbStaticTTL)
	if err != nil {
		d.fail(w, err, "the series")
		return
	}
	var t struct {
		Name         string `json:"name"`
		FirstAirDate string `json:"first_air_date"`
	}
	_ = json.Unmarshal(tb, &t)
	cctx, cancel := context.WithTimeout(ctx, ratingWait)
	defer cancel()
	rt, err := d.ratingsClient().rtLookup(cctx, "tv", t.Name, yearOf(t.FirstAirDate))
	if err != nil {
		d.log.Debug("ratings lookup failed", "rt", err)
		noRatings(w, "Rotten Tomatoes ratings not found.")
		return
	}
	if rt == nil {
		d.blobs.Set(ctx, key, []byte("{}"), ratingTTL)
		noRatings(w, "Rotten Tomatoes ratings not found.")
		return
	}
	b, _ := json.Marshal(rt)
	d.blobs.Set(ctx, key, b, ratingTTL)
	writeJSON(w, http.StatusOK, rt)
}
