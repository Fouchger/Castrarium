// Package tmdb is a minimal client for the TheMovieDB API, covering just
// the trending endpoint the Login/Discover backdrop slideshow needs.
package tmdb

import (
	"encoding/json"
	"net/http"
	"net/url"
)

// apiKey is the same public, rate-limited TMDB API key embedded in Seerr's
// own open-source client (server/api/themoviedb/index.ts) — it ships in
// their public repo already, so reusing it here preserves 1:1 behavior.
const apiKey = "431a8708161bcd1f1fbe7536137e61ed"

const baseURL = "https://api.themoviedb.org/3"

type trendingResult struct {
	MediaType    string `json:"media_type"`
	BackdropPath string `json:"backdrop_path"`
}

type trendingResponse struct {
	Results []trendingResult `json:"results"`
}

// GetTrendingBackdrops returns the backdrop_path of this week's trending
// movies/TV shows (people excluded), mirroring GET /api/v1/backdrops.
func GetTrendingBackdrops() ([]string, error) {
	u := baseURL + "/trending/all/week?" + url.Values{"api_key": {apiKey}}.Encode()

	resp, err := http.Get(u)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var out trendingResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}

	backdrops := make([]string, 0, len(out.Results))
	for _, r := range out.Results {
		if r.MediaType != "person" && r.BackdropPath != "" {
			backdrops = append(backdrops, r.BackdropPath)
		}
	}
	return backdrops, nil
}
