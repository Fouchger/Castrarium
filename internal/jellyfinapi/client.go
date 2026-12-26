// Package jellyfinapi is a minimal client for a Jellyfin media server's own
// HTTP API (#296). Unlike Plex, Jellyfin has no central discovery service —
// every call goes straight to the server at the URL the admin configured,
// and a user's "access" is simply having their own account on that server
// (checked by Jellyfin itself when authenticating), so there is no Plex-style
// shared-user / CheckUserAccess step to mirror.
package jellyfinapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const requestTimeout = 30 * time.Second

// authHeader identifies this app to Jellyfin, mirroring the X-Emby-Authorization
// header every Jellyfin/Emby client is expected to send.
const authHeaderValue = `MediaBrowser Client="Castrarium", Device="Castrarium Server", DeviceId="castrarium-server", Version="1.0.0"`

type Client struct {
	baseURL    string
	httpClient *http.Client
}

// NewClient builds a client against a Jellyfin server's base URL, e.g.
// "https://jellyfin.example.com" or "http://192.168.1.10:8096".
func NewClient(baseURL string) *Client {
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{Timeout: requestTimeout},
	}
}

func (c *Client) do(method, path, token string, body any) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(raw)
	}

	req, err := http.NewRequest(method, c.baseURL+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Emby-Authorization", authHeaderValue)
	if token != "" {
		req.Header.Set("X-Emby-Token", token)
	}
	return c.httpClient.Do(req)
}

// AuthUser is the subset of Jellyfin's UserDto this app needs.
type AuthUser struct {
	ID     string `json:"Id"`
	Name   string `json:"Name"`
	Policy struct {
		IsAdministrator bool `json:"IsAdministrator"`
	} `json:"Policy"`
}

type AuthResult struct {
	AccessToken string   `json:"AccessToken"`
	ServerID    string   `json:"ServerId"`
	User        AuthUser `json:"User"`
}

// Authenticate signs in a user by username/password, mirroring
// POST /Users/AuthenticateByName.
func (c *Client) Authenticate(username, password string) (AuthResult, error) {
	resp, err := c.do(http.MethodPost, "/Users/AuthenticateByName", "", map[string]string{
		"Username": username,
		"Pw":       password,
	})
	if err != nil {
		return AuthResult{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return AuthResult{}, fmt.Errorf("jellyfin authentication failed: status %d", resp.StatusCode)
	}

	var result AuthResult
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return AuthResult{}, err
	}
	return result, nil
}

// SystemInfo is the subset of GET /System/Info this app needs.
type SystemInfo struct {
	ID         string `json:"Id"`
	ServerName string `json:"ServerName"`
	Version    string `json:"Version"`
}

// GetSystemInfo confirms the server is reachable and reads its identity,
// the Jellyfin equivalent of plexapi.ServerClient.GetStatus.
func (c *Client) GetSystemInfo(token string) (SystemInfo, error) {
	resp, err := c.do(http.MethodGet, "/System/Info", token, nil)
	if err != nil {
		return SystemInfo{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return SystemInfo{}, fmt.Errorf("unable to reach jellyfin server: status %d", resp.StatusCode)
	}

	var info SystemInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return SystemInfo{}, err
	}
	return info, nil
}

// Library is one entry from GET /Library/VirtualFolders.
type Library struct {
	ItemID         string `json:"ItemId"`
	Name           string `json:"Name"`
	CollectionType string `json:"CollectionType"`
}

// GetLibraries lists the server's configured library folders, the Jellyfin
// equivalent of plexapi.ServerClient.GetLibraries.
func (c *Client) GetLibraries(token string) ([]Library, error) {
	resp, err := c.do(http.MethodGet, "/Library/VirtualFolders", token, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unable to list jellyfin libraries: status %d", resp.StatusCode)
	}

	var libraries []Library
	if err := json.NewDecoder(resp.Body).Decode(&libraries); err != nil {
		return nil, err
	}
	return libraries, nil
}

// Item is one entry from GET /Items, trimmed to what library scanning needs
// to match a title to a TMDB ID.
type Item struct {
	ID          string            `json:"Id"`
	Name        string            `json:"Name"`
	Type        string            `json:"Type"` // "Movie" or "Series"
	ProviderIds map[string]string `json:"ProviderIds"`
}

type itemsResponse struct {
	Items            []Item `json:"Items"`
	TotalRecordCount int    `json:"TotalRecordCount"`
}

// GetItems lists one page of a library's movies/series, the Jellyfin
// equivalent of plexapi.ServerClient.GetLibraryContents. Jellyfin reports
// external IDs directly in ProviderIds (no GUID-string parsing needed, unlike
// Plex's guid/Guids fields).
func (c *Client) GetItems(token, parentID string, start, limit int) ([]Item, int, error) {
	path := "/Items?ParentId=" + parentID +
		"&IncludeItemTypes=Movie,Series&Recursive=true&Fields=ProviderIds" +
		"&StartIndex=" + strconv.Itoa(start) + "&Limit=" + strconv.Itoa(limit)
	resp, err := c.do(http.MethodGet, path, token, nil)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("unable to list jellyfin items: status %d", resp.StatusCode)
	}

	var out itemsResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, 0, err
	}
	return out.Items, out.TotalRecordCount, nil
}

// RefreshLibrary triggers a full library scan, the closest Jellyfin
// equivalent of plexapi.ServerClient.RefreshPath — Jellyfin's API has no
// path-scoped refresh, only POST /Library/Refresh for the whole library.
func (c *Client) RefreshLibrary(token string) error {
	resp, err := c.do(http.MethodPost, "/Library/Refresh", token, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unable to refresh jellyfin library: status %d", resp.StatusCode)
	}
	return nil
}
