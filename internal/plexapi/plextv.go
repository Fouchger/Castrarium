// Package plexapi talks to plex.tv on behalf of a user's auth token, mirroring
// the subset of Seerr's server/api/plextv.ts that the login flow needs.
package plexapi

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Fouchger/Castrarium/internal/applog"
)

const baseURL = "https://plex.tv"
const discoverBaseURL = "https://discover.provider.plex.tv"

const plexTVTimeout = 20 * time.Second

type Client struct {
	authToken  string
	httpClient *http.Client
}

func NewClient(authToken string) *Client {
	return &Client{authToken: authToken, httpClient: &http.Client{Timeout: plexTVTimeout}}
}

func (c *Client) do(method, path string, accept string) (*http.Response, error) {
	req, err := http.NewRequest(method, baseURL+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Plex-Token", c.authToken)
	req.Header.Set("Accept", accept)
	return c.httpClient.Do(req)
}

func (c *Client) doFullURL(fullURL string) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodGet, fullURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Plex-Token", c.authToken)
	req.Header.Set("Accept", "application/json")
	return c.httpClient.Do(req)
}

type Account struct {
	ID       int    `json:"id"`
	UUID     string `json:"uuid"`
	Email    string `json:"email"`
	Username string `json:"username"`
	Title    string `json:"title"`
	Thumb    string `json:"thumb"`
}

type accountResponse struct {
	User Account `json:"user"`
}

// GetUser fetches the account belonging to this client's auth token, the
// Go equivalent of PlexTvAPI.getUser() (GET /users/account.json).
func (c *Client) GetUser() (Account, error) {
	resp, err := c.do(http.MethodGet, "/users/account.json", "application/json")
	if err != nil {
		return Account{}, fmt.Errorf("invalid auth token: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return Account{}, fmt.Errorf("invalid auth token: plex.tv returned %d", resp.StatusCode)
	}

	var out accountResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return Account{}, fmt.Errorf("invalid auth token: %w", err)
	}
	return out.User, nil
}

type usersXML struct {
	XMLName xml.Name `xml:"MediaContainer"`
	Users   []struct {
		ID      string `xml:"id,attr"`
		Servers []struct {
			MachineIdentifier string `xml:"machineIdentifier,attr"`
		} `xml:"Server"`
	} `xml:"User"`
}

// CheckUserAccess reports whether the shared user with this Plex user ID has
// access to the server identified by machineID, the Go equivalent of
// PlexTvAPI.checkUserAccess() (GET /api/users, XML).
func (c *Client) CheckUserAccess(userID int, machineID string) bool {
	if machineID == "" {
		return false
	}

	resp, err := c.do(http.MethodGet, "/api/users", "application/xml")
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	var parsed usersXML
	if err := xml.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return false
	}

	for _, u := range parsed.Users {
		if u.ID != fmt.Sprint(userID) {
			continue
		}
		for _, s := range u.Servers {
			if s.MachineIdentifier == machineID {
				return true
			}
		}
		return false
	}
	return false
}

// WatchlistItem is a Plex Universal Watchlist entry resolved to a TMDB ID,
// the Go equivalent of PlexWatchlistItem.
type WatchlistItem struct {
	RatingKey string
	TmdbID    int
	Type      string // "movie" or "show"
	Title     string
}

type watchlistMetadataItem struct {
	RatingKey string `json:"ratingKey"`
}

type watchlistResponse struct {
	MediaContainer struct {
		TotalSize int                     `json:"totalSize"`
		Metadata  []watchlistMetadataItem `json:"Metadata"`
		Video     []watchlistMetadataItem `json:"Video"`
	} `json:"MediaContainer"`
}

type plexGuid struct {
	ID string `json:"id"`
}

type plexMetadataItem struct {
	RatingKey string `json:"ratingKey"`
	Type      string `json:"type"`
	Title     string `json:"title"`
	// GuidURI absorbs the unrelated lowercase "guid" field (a single
	// "plex://..." URI) every metadata item also has. Without it, Go's
	// case-insensitive JSON field matching binds that string onto Guid
	// below instead of the capitalized "Guid" array, and decoding fails.
	GuidURI string     `json:"guid"`
	Guid    []plexGuid `json:"Guid"`
}

type metadataResponse struct {
	MediaContainer struct {
		Metadata []plexMetadataItem `json:"Metadata"`
		Video    []plexMetadataItem `json:"Video"`
	} `json:"MediaContainer"`
}

// fetchWatchlistItemMetadata resolves a watchlist entry's ratingKey to its
// TMDB ID via its Plex Guid array, the Go equivalent of
// PlexTvAPI.fetchWatchlistItemMetadata.
func (c *Client) fetchWatchlistItemMetadata(ratingKey string) (WatchlistItem, bool) {
	resp, err := c.doFullURL(discoverBaseURL + "/library/metadata/" + ratingKey)
	if err != nil {
		applog.Warnf("Plex Watchlist", "metadata request for %s failed: %v", ratingKey, err)
		return WatchlistItem{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		applog.Warnf("Plex Watchlist", "metadata for %s returned status %d", ratingKey, resp.StatusCode)
		return WatchlistItem{}, false
	}

	var out metadataResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		applog.Warnf("Plex Watchlist", "metadata for %s decode failed: %v", ratingKey, err)
		return WatchlistItem{}, false
	}

	var meta *plexMetadataItem
	if len(out.MediaContainer.Metadata) > 0 {
		meta = &out.MediaContainer.Metadata[0]
	} else if len(out.MediaContainer.Video) > 0 {
		meta = &out.MediaContainer.Video[0]
	}
	if meta == nil {
		applog.Warnf("Plex Watchlist", "metadata for %s had no Metadata/Video entries", ratingKey)
		return WatchlistItem{}, false
	}

	var tmdbID int
	for _, g := range meta.Guid {
		if strings.HasPrefix(g.ID, "tmdb://") {
			tmdbID, _ = strconv.Atoi(strings.TrimPrefix(g.ID, "tmdb://"))
			break
		}
	}
	if tmdbID == 0 {
		applog.Warnf("Plex Watchlist", "metadata for %s had no tmdb guid", ratingKey)
		return WatchlistItem{}, false
	}

	return WatchlistItem{RatingKey: meta.RatingKey, TmdbID: tmdbID, Type: meta.Type, Title: meta.Title}, true
}

// GetWatchlist fetches a page of the user's Plex Universal Watchlist,
// resolving each entry to a TMDB ID, the Go equivalent of
// PlexTvAPI.getWatchlist (without upstream's ETag-based caching, which
// this rewrite's single-request model doesn't need).
func (c *Client) GetWatchlist(offset, size int) (items []WatchlistItem, totalSize int, err error) {
	v := url.Values{
		"X-Plex-Container-Start": {strconv.Itoa(offset)},
		"X-Plex-Container-Size":  {strconv.Itoa(size)},
	}
	resp, err := c.doFullURL(discoverBaseURL + "/library/sections/watchlist/all?" + v.Encode())
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("plex watchlist: status %d", resp.StatusCode)
	}

	var out watchlistResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, 0, err
	}

	entries := out.MediaContainer.Metadata
	if len(entries) == 0 {
		entries = out.MediaContainer.Video
	}

	items = make([]WatchlistItem, 0, len(entries))
	for _, e := range entries {
		if item, ok := c.fetchWatchlistItemMetadata(e.RatingKey); ok {
			items = append(items, item)
		}
	}
	return items, out.MediaContainer.TotalSize, nil
}
