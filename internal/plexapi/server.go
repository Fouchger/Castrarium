package plexapi

import (
	"encoding/xml"
	"fmt"
	"net/http"
)

// ServerClient talks directly to a Plex Media Server (not plex.tv), the Go
// equivalent of Seerr's PlexAPI.
type ServerClient struct {
	baseURL    string
	authToken  string
	httpClient *http.Client
}

func NewServerClient(ip string, port int, useSSL bool, authToken string) *ServerClient {
	scheme := "http"
	if useSSL {
		scheme = "https"
	}
	return &ServerClient{
		baseURL:    fmt.Sprintf("%s://%s:%d", scheme, ip, port),
		authToken:  authToken,
		httpClient: &http.Client{},
	}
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
