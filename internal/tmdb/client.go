// Package tmdb is a minimal client for The Movie Database API.
// It currently covers what the pre-login screens need: this week's trending backdrops.
package tmdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"castrarium/internal/netcfg"
)

const DefaultBaseURL = "https://api.themoviedb.org/3"

// ErrNoKey is returned when no API key is configured.
var ErrNoKey = errors.New("tmdb: no API key configured")

// A backdrop path is a single file name such as /abc123.jpg. Anything else is dropped.
var backdropPath = regexp.MustCompile(`^/[A-Za-z0-9_-]{1,64}\.(jpg|jpeg|png|webp)$`)

type Client struct {
	base string
	key  string
	hc   *http.Client
}

// New returns a client. An empty apiKey gives a disabled client (Enabled reports false).
// baseURL may be empty to use the public API.
func New(apiKey, baseURL string) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	return &Client{
		base: strings.TrimRight(baseURL, "/"),
		key:  strings.TrimSpace(apiKey),
		hc: &http.Client{
			// The limit is the API request timeout of Settings > Network (10 seconds unless changed).
			Transport: netcfg.WithTimeout(&http.Transport{
				Proxy: netcfg.ProxyFunc, DialContext: netcfg.Dial(&net.Dialer{Timeout: 5 * time.Second}), ForceAttemptHTTP2: true,
				MaxIdleConnsPerHost: 10, IdleConnTimeout: 60 * time.Second, TLSHandshakeTimeout: 5 * time.Second,
			}),
			// Never follow redirects: the host is fixed by configuration.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (c *Client) Enabled() bool { return c != nil && c.key != "" }

// isBearer reports whether the key looks like a v4 read access token (a JWT).
func isBearer(key string) bool { return len(key) > 60 && strings.Count(key, ".") == 2 }

// TrendingBackdrops returns the backdrop image paths of this week's trending movies and shows.
func (c *Client) TrendingBackdrops(ctx context.Context) ([]string, error) {
	if !c.Enabled() {
		return nil, ErrNoKey
	}
	u := c.base + "/trending/all/week?page=1"
	bearer := isBearer(c.key)
	if !bearer {
		u += "&api_key=" + url.QueryEscape(c.key)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, errors.New("tmdb: bad request")
	}
	req.Header.Set("Accept", "application/json")
	if bearer {
		req.Header.Set("Authorization", "Bearer "+c.key)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		// url.Error carries the full URL, which includes the API key: drop it.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, fmt.Errorf("tmdb request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tmdb: unexpected status %d", resp.StatusCode)
	}
	var body struct {
		Results []struct {
			MediaType    string `json:"media_type"`
			BackdropPath string `json:"backdrop_path"`
		} `json:"results"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&body); err != nil {
		return nil, fmt.Errorf("tmdb: decode: %w", err)
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(body.Results))
	for _, r := range body.Results {
		if r.MediaType == "person" || !backdropPath.MatchString(r.BackdropPath) || seen[r.BackdropPath] {
			continue
		}
		seen[r.BackdropPath] = true
		out = append(out, r.BackdropPath)
	}
	return out, nil
}
