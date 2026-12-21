// Package plexapi talks to plex.tv on behalf of a user's auth token, mirroring
// the subset of Seerr's server/api/plextv.ts that the login flow needs.
package plexapi

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
)

const baseURL = "https://plex.tv"

type Client struct {
	authToken  string
	httpClient *http.Client
}

func NewClient(authToken string) *Client {
	return &Client{authToken: authToken, httpClient: &http.Client{}}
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
