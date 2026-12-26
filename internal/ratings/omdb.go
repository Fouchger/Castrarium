package ratings

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// httpClient bounds every ratings lookup.
var httpClient = &http.Client{Timeout: 15 * time.Second}

// IMDbRating is a trimmed shape of the IMDb-specific fields of an OMDb
// response, enough for the IMDb score badge.
type IMDbRating struct {
	Score      float64 // out of 10
	VoteCount  int
	URL        string
}

type omdbResponse struct {
	ImdbRating string `json:"imdbRating"`
	ImdbVotes  string `json:"imdbVotes"`
	ImdbID     string `json:"imdbID"`
	Response   string `json:"Response"`
}

// GetIMDbRating looks up a title's IMDb rating from OMDb (omdbapi.com) by
// IMDb ID. OMDb is a real, documented, key-based public API — unlike
// upstream Seerr's own IMDb integration, which only works through a
// Radarr/Sonarr proxy this rewrite doesn't have. Returns (nil, nil) if no
// API key is configured, so callers can treat it as an optional feature.
func GetIMDbRating(apiKey, imdbID string) (*IMDbRating, error) {
	if apiKey == "" || imdbID == "" {
		return nil, nil
	}
	v := url.Values{"apikey": {apiKey}, "i": {imdbID}}
	resp, err := httpClient.Get("https://www.omdbapi.com/?" + v.Encode())
	if err != nil {
		return nil, fmt.Errorf("omdb: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("omdb: status %d", resp.StatusCode)
	}
	var out omdbResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if out.Response != "True" || out.ImdbRating == "" || out.ImdbRating == "N/A" {
		return nil, nil
	}
	score, err := strconv.ParseFloat(out.ImdbRating, 64)
	if err != nil {
		return nil, nil
	}
	votes, _ := strconv.Atoi(removeCommas(out.ImdbVotes))
	return &IMDbRating{
		Score:     score,
		VoteCount: votes,
		URL:       fmt.Sprintf("https://www.imdb.com/title/%s", imdbID),
	}, nil
}

func removeCommas(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] != ',' {
			out = append(out, s[i])
		}
	}
	return string(out)
}
