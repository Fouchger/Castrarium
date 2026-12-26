package plexapi

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// ServerClient talks directly to a Plex Media Server (not plex.tv), the Go
// equivalent of Seerr's PlexAPI.
type ServerClient struct {
	baseURL    string
	authToken  string
	httpClient *http.Client
}

// connectTimeout mirrors upstream's PlexAPI connection-test timeout
// (server/routes/settings/index.ts: `timeout: 5000`) when probing which of a
// server's several advertised connections is actually reachable.
const connectTimeout = 5 * time.Second

// requestTimeout covers the calls made once a server is chosen: a page of a
// large library can take far longer than the connection probe allows.
const requestTimeout = 30 * time.Second

func NewServerClient(ip string, port int, useSSL bool, authToken string) *ServerClient {
	scheme := "http"
	if useSSL {
		scheme = "https"
	}
	return &ServerClient{
		baseURL:    fmt.Sprintf("%s://%s:%d", scheme, ip, port),
		authToken:  authToken,
		httpClient: &http.Client{Timeout: requestTimeout},
	}
}

// Identity is the server's self-reported identity, the Go equivalent of
// Seerr's PlexAPI.getStatus() response (GET /, MediaContainer attributes).
type Identity struct {
	MachineIdentifier string `xml:"machineIdentifier,attr"`
	FriendlyName      string `xml:"friendlyName,attr"`
}

// GetStatus hits the server root, both the lightweight reachability check
// used to test a candidate connection before committing to it, and the
// source of the server's machine ID and friendly name once it's selected.
func (c *ServerClient) GetStatus() (Identity, error) {
	ctx, cancel := context.WithTimeout(context.Background(), connectTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/", nil)
	if err != nil {
		return Identity{}, err
	}
	req.Header.Set("X-Plex-Token", c.authToken)
	req.Header.Set("Accept", "application/xml")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return Identity{}, fmt.Errorf("unable to reach Plex server: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Identity{}, fmt.Errorf("Plex server returned %d", resp.StatusCode)
	}

	var identity Identity
	if err := xml.NewDecoder(resp.Body).Decode(&identity); err != nil {
		return Identity{}, fmt.Errorf("unable to parse Plex server response: %w", err)
	}
	return identity, nil
}

type Library struct {
	Key   string `xml:"key,attr"`
	Title string `xml:"title,attr"`
	Type  string `xml:"type,attr"`
	Agent string `xml:"agent,attr"`
}

type librarySectionsXML struct {
	XMLName     xml.Name  `xml:"MediaContainer"`
	Directories []Library `xml:"Directory"`
}

// GetLibraries fetches the server's library sections, the Go equivalent of
// PlexAPI.getLibraries() (GET /library/sections).
func (c *ServerClient) GetLibraries() ([]Library, error) {
	req, err := http.NewRequest(http.MethodGet, c.baseURL+"/library/sections", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Plex-Token", c.authToken)
	req.Header.Set("Accept", "application/xml")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("unable to reach Plex server: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Plex server returned %d", resp.StatusCode)
	}

	var parsed librarySectionsXML
	if err := xml.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("unable to parse Plex server response: %w", err)
	}
	return parsed.Directories, nil
}

type librarySizeXML struct {
	XMLName   xml.Name `xml:"MediaContainer"`
	Size      int      `xml:"size,attr"`
	TotalSize int      `xml:"totalSize,attr"`
}

// GetLibraryItemCount fetches how many items a library section holds,
// requesting zero of them (X-Plex-Container-Size=0) so the count comes back
// in the container's `totalSize`/`size` attribute without downloading the
// section itself — the manual library scan's progress bar total.
func (c *ServerClient) GetLibraryItemCount(sectionKey string) (int, error) {
	req, err := http.NewRequest(http.MethodGet, c.baseURL+"/library/sections/"+sectionKey+"/all?X-Plex-Container-Start=0&X-Plex-Container-Size=0", nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("X-Plex-Token", c.authToken)
	req.Header.Set("Accept", "application/xml")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("unable to reach Plex server: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("Plex server returned %d", resp.StatusCode)
	}

	var parsed librarySizeXML
	if err := xml.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return 0, fmt.Errorf("unable to parse Plex server response: %w", err)
	}
	if parsed.TotalSize > 0 {
		return parsed.TotalSize, nil
	}
	return parsed.Size, nil
}

// Guid is one of an item's extended GUIDs (tmdb://, imdb://, tvdb://), only
// present when the request asked for includeGuids=1.
type Guid struct {
	ID string `xml:"id,attr"`
}

// LibraryItem is one top-level entry in a library section's listing — a
// movie, or a show (not its seasons/episodes, which this scanner doesn't
// track individually). The Go equivalent of upstream's PlexLibraryItem.
type LibraryItem struct {
	RatingKey string `xml:"ratingKey,attr"`
	Title     string `xml:"title,attr"`
	Type      string `xml:"type,attr"`
	Guid      string `xml:"guid,attr"`
	AddedAt   int64  `xml:"addedAt,attr"`
	Guids     []Guid `xml:"Guid"`
}

type libraryContentsXML struct {
	XMLName   xml.Name      `xml:"MediaContainer"`
	TotalSize int           `xml:"totalSize,attr"`
	Size      int           `xml:"size,attr"`
	Videos    []LibraryItem `xml:"Video"`
	Dirs      []LibraryItem `xml:"Directory"`
}

// GetLibraryContents fetches one page of a library section's top-level items
// (movies for a movie library, shows for a show library), with their
// extended GUIDs, the Go equivalent of PlexAPI.getLibraryContents()
// (GET /library/sections/{id}/all?includeGuids=1).
func (c *ServerClient) GetLibraryContents(sectionKey string, start, size int) ([]LibraryItem, int, error) {
	url := fmt.Sprintf("%s/library/sections/%s/all?includeGuids=1&X-Plex-Container-Start=%d&X-Plex-Container-Size=%d", c.baseURL, sectionKey, start, size)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("X-Plex-Token", c.authToken)
	req.Header.Set("Accept", "application/xml")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("unable to reach Plex server: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("Plex server returned %d", resp.StatusCode)
	}

	var parsed libraryContentsXML
	if err := xml.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, 0, fmt.Errorf("unable to parse Plex server response: %w", err)
	}
	// Movie libraries use <Video> elements, show libraries use <Directory>
	// (each show is itself a "directory" of seasons in Plex's own model).
	items := parsed.Videos
	if len(items) == 0 {
		items = parsed.Dirs
	}
	return items, parsed.TotalSize, nil
}

// RefreshPath asks the server to scan just path within library section
// sectionKey (GET /library/sections/{key}/refresh?path=...) -- far
// lighter than a full section scan (no path at all), and the Go
// equivalent of the targeted library-update call Radarr/Sonarr make
// right after their own import step. Safe to call on a section path
// doesn't belong to: Plex itself ignores the request rather than
// erroring.
func (c *ServerClient) RefreshPath(sectionKey, path string) error {
	req, err := http.NewRequest(http.MethodGet, c.baseURL+"/library/sections/"+sectionKey+"/refresh?path="+url.QueryEscape(path), nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Plex-Token", c.authToken)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("unable to reach Plex server: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Plex server returned %d refreshing %s", resp.StatusCode, path)
	}
	return nil
}
