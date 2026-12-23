// Package ratings is a best-effort port of upstream Seerr's rating
// integrations (server/api/rating/*). Rotten Tomatoes has no official,
// documented public API — RT retired the one it used to offer. What
// upstream does instead, and what this file replicates, is call the same
// undocumented Algolia search endpoint RT's own website uses client-side,
// then fuzzy-match the title to find the right entry. The Algolia
// application ID and API key below are the same public, read-only values
// embedded in RT's own frontend (and in upstream Seerr's open-source
// client) — not a credential of ours.
package ratings

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

const (
	rtAlgoliaURL   = "https://79frdp12pn-dsn.algolia.net/1/indexes/*/queries"
	rtAlgoliaKey   = "175588f6e5f8319b27702e4cc4013561"
	rtAlgoliaAppID = "79FRDP12PN"
)

// RTRating mirrors upstream's RTRating interface.
type RTRating struct {
	Title          string
	URL            string
	CriticsRating  string // "Certified Fresh" | "Fresh" | "Rotten"
	CriticsScore   int
	AudienceRating string // "Upright" | "Spilled"
	AudienceScore  int
	Year           int
}

type rtHit struct {
	Title          string   `json:"title"`
	Titles         []string `json:"titles"`
	AKA            []string `json:"aka"`
	ReleaseYear    int      `json:"releaseYear"`
	Vanity         string   `json:"vanity"`
	RottenTomatoes *struct {
		AudienceScore  int  `json:"audienceScore"`
		CriticsScore   int  `json:"criticsScore"`
		CertifiedFresh bool `json:"certifiedFresh"`
	} `json:"rottenTomatoes"`
}

type algoliaRequestBody struct {
	Requests []algoliaQuery `json:"requests"`
}

type algoliaQuery struct {
	IndexName string `json:"indexName"`
	Query     string `json:"query"`
	Params    string `json:"params"`
}

type algoliaResponse struct {
	Results []struct {
		Hits  []rtHit `json:"hits"`
		Index string  `json:"index"`
	} `json:"results"`
}

// Tunables, ported verbatim from rottentomatoes.ts.
const (
	inexactTitleFactor   = 0.25
	alternateTitleFactor = 0.8
	perYearPenalty       = 0.4
	minimumScore         = 0.175
)

var nonAlnumRe = regexp.MustCompile(`[^\p{L}\p{N} ]`)
var leadingTheRe = regexp.MustCompile(`(?i)\bthe\b ?`)

func normTitle(s string) string {
	return nonAlnumRe.ReplaceAllString(strings.ToLower(s), "")
}

// jaroSimilarity is the standard Jaro string similarity metric (not
// Jaro-Winkler), matching the `wink-jaro-distance` npm package upstream uses.
func jaroSimilarity(s1, s2 string) float64 {
	if s1 == s2 {
		return 1
	}
	r1, r2 := []rune(s1), []rune(s2)
	len1, len2 := len(r1), len(r2)
	if len1 == 0 || len2 == 0 {
		return 0
	}
	matchDistance := int(math.Max(float64(len1), float64(len2))/2) - 1
	if matchDistance < 0 {
		matchDistance = 0
	}
	s1Matches := make([]bool, len1)
	s2Matches := make([]bool, len2)
	matches := 0
	for i := 0; i < len1; i++ {
		start := i - matchDistance
		if start < 0 {
			start = 0
		}
		end := i + matchDistance + 1
		if end > len2 {
			end = len2
		}
		for j := start; j < end; j++ {
			if s2Matches[j] || r1[i] != r2[j] {
				continue
			}
			s1Matches[i] = true
			s2Matches[j] = true
			matches++
			break
		}
	}
	if matches == 0 {
		return 0
	}
	transpositions := 0
	k := 0
	for i := 0; i < len1; i++ {
		if !s1Matches[i] {
			continue
		}
		for !s2Matches[k] {
			k++
		}
		if r1[i] != r2[k] {
			transpositions++
		}
		k++
	}
	t := float64(transpositions) / 2
	m := float64(matches)
	return (m/float64(len1) + m/float64(len2) + (m-t)/m) / 3
}

func titleSimilarity(a, b string) float64 {
	if a == b {
		return 1
	}
	return jaroSimilarity(a, b) * inexactTitleFactor
}

func titleScore(hit rtHit, search string) float64 {
	best := 0.0
	all := append([]string{hit.Title}, hit.AKA...)
	all = append(all, hit.Titles...)
	for i, t := range all {
		s := titleSimilarity(normTitle(t), normTitle(search))
		if i > 0 {
			s *= alternateTitleFactor
		}
		if s > best {
			best = s
		}
	}
	return best
}

func yearScore(hit rtHit, year int) float64 {
	if year == 0 {
		return 1
	}
	s := 1 - math.Abs(float64(hit.ReleaseYear-year))*perYearPenalty
	if s < 0 {
		s = 0
	}
	return s
}

func extraScore(hit rtHit) float64 {
	if hit.RottenTomatoes != nil {
		return 1
	}
	return 0.5
}

func bestHit(hits []rtHit, name string, year int) *rtHit {
	var best *rtHit
	bestScore := minimumScore
	for i := range hits {
		s := titleScore(hits[i], name) * yearScore(hits[i], year) * extraScore(hits[i])
		if s > bestScore {
			bestScore = s
			best = &hits[i]
		}
	}
	return best
}

func rtSearch(mediaType, query string, year int, allowCertifiedFresh bool) (*RTRating, error) {
	filters := fmt.Sprintf(`isEmsSearchable=1 AND type:"%s"`, mediaType)
	body := algoliaRequestBody{Requests: []algoliaQuery{{
		IndexName: "content_rt",
		Query:     query,
		Params:    "filters=" + url.QueryEscape(filters) + "&hitsPerPage=20",
	}}}
	buf, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, rtAlgoliaURL, bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("x-algolia-agent", "Algolia for Go (Castrarium)")
	req.Header.Set("x-algolia-api-key", rtAlgoliaKey)
	req.Header.Set("x-algolia-application-id", rtAlgoliaAppID)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("rt algolia: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("rt algolia: status %d", resp.StatusCode)
	}
	var out algoliaResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}

	var hits []rtHit
	for _, r := range out.Results {
		if r.Index == "content_rt" {
			hits = r.Hits
		}
	}
	hit := bestHit(hits, query, year)
	if hit == nil || hit.RottenTomatoes == nil {
		return nil, nil
	}

	criticsRating := "Rotten"
	if allowCertifiedFresh && hit.RottenTomatoes.CertifiedFresh {
		criticsRating = "Certified Fresh"
	} else if hit.RottenTomatoes.CriticsScore >= 60 {
		criticsRating = "Fresh"
	}
	audienceRating := "Spilled"
	if hit.RottenTomatoes.AudienceScore >= 60 {
		audienceRating = "Upright"
	}
	urlSegment := "m"
	if mediaType == "tv" {
		urlSegment = "tv"
	}

	return &RTRating{
		Title:          hit.Title,
		URL:            fmt.Sprintf("https://www.rottentomatoes.com/%s/%s", urlSegment, hit.Vanity),
		CriticsRating:  criticsRating,
		CriticsScore:   hit.RottenTomatoes.CriticsScore,
		AudienceRating: audienceRating,
		AudienceScore:  hit.RottenTomatoes.AudienceScore,
		Year:           hit.ReleaseYear,
	}, nil
}

// GetMovieRatings mirrors RottenTomatoes.getMovieRatings: searches RT's
// content index for a movie by title/year. Returns (nil, nil) if RT has no
// match, matching upstream's "best effort" semantics.
func GetMovieRatings(title string, year int) (*RTRating, error) {
	query := leadingTheRe.ReplaceAllString(title, "")
	return rtSearch("movie", query, year, true)
}

// GetTVRatings mirrors RottenTomatoes.getTVRatings.
func GetTVRatings(title string, year int) (*RTRating, error) {
	return rtSearch("tv", title, year, false)
}
