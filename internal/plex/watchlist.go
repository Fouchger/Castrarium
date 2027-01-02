package plex

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// DefaultDiscoverURL is Plex's metadata service, where a person's watchlist lives.
const DefaultDiscoverURL = "https://discover.provider.plex.tv"

// WatchlistItem is one title on a person's Plex watchlist, with the ids Castrarium can request it by.
type WatchlistItem struct {
	RatingKey string
	Title     string
	Kind      string // "movie" or "tv"
	TMDB      int64
	TVDB      int64
}

// NewDiscover returns a client for the watchlist service (baseURL empty = Plex's own).
func NewDiscover(clientID, baseURL string) *TV {
	if baseURL == "" {
		baseURL = DefaultDiscoverURL
	}
	return NewTV(clientID, baseURL)
}

type discoverMeta struct {
	RatingKey string `json:"ratingKey"`
	Title     string `json:"title"`
	Type      string `json:"type"`
	Guid      []struct {
		ID string `json:"id"`
	} `json:"Guid"`
}

type discoverBody struct {
	MediaContainer struct {
		Metadata []discoverMeta `json:"Metadata"`
		Video    []discoverMeta `json:"Video"`
	} `json:"MediaContainer"`
}

func (t *TV) discoverGet(ctx context.Context, path, token string, out *discoverBody) (int, error) {
	resp, err := t.do(ctx, http.MethodGet, path, token, "")
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return resp.StatusCode, ErrInvalidToken
	}
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, fmt.Errorf("plex discover: unexpected status %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(out); err != nil {
		return resp.StatusCode, fmt.Errorf("plex discover: bad answer")
	}
	return resp.StatusCode, nil
}

func guids(m discoverMeta) (tmdb, tvdb int64) {
	for _, g := range m.Guid {
		switch {
		case strings.HasPrefix(g.ID, "tmdb://"):
			tmdb, _ = strconv.ParseInt(strings.TrimPrefix(g.ID, "tmdb://"), 10, 64)
		case strings.HasPrefix(g.ID, "tvdb://"):
			tvdb, _ = strconv.ParseInt(strings.TrimPrefix(g.ID, "tvdb://"), 10, 64)
		}
	}
	return
}

// Watchlist returns the newest `size` titles on the person's watchlist that have a TMDB id. The list only carries Plex's own keys,
// so each title is looked up once for its ids (as Seerr does); a title Plex no longer knows is skipped.
func (t *TV) Watchlist(ctx context.Context, token string, size int) ([]WatchlistItem, error) {
	if size < 1 || size > 100 {
		size = 20
	}
	var list discoverBody
	q := url.Values{"X-Plex-Container-Start": {"0"}, "X-Plex-Container-Size": {strconv.Itoa(size)}}
	if _, err := t.discoverGet(ctx, "/library/sections/watchlist/all?"+q.Encode(), token, &list); err != nil {
		return nil, err
	}
	metas := append(list.MediaContainer.Metadata, list.MediaContainer.Video...)
	var out []WatchlistItem
	for _, m := range metas {
		if m.RatingKey == "" || strings.ContainsAny(m.RatingKey, "/?#") {
			continue
		}
		var d discoverBody
		code, err := t.discoverGet(ctx, "/library/metadata/"+url.PathEscape(m.RatingKey), token, &d)
		if err != nil {
			if code == http.StatusNotFound || code == 0 {
				continue
			}
			return out, err
		}
		dm := append(d.MediaContainer.Metadata, d.MediaContainer.Video...)
		if len(dm) == 0 {
			continue
		}
		tmdb, tvdb := guids(dm[0])
		kind := "movie"
		if dm[0].Type == "show" {
			kind = "tv"
		} else if dm[0].Type != "movie" {
			continue
		}
		if tmdb > 0 {
			out = append(out, WatchlistItem{RatingKey: m.RatingKey, Title: dm[0].Title, Kind: kind, TMDB: tmdb, TVDB: tvdb})
		}
	}
	return out, nil
}
