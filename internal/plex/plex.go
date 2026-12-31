// Package plex is a client for plex.tv and for a Plex Media Server, covering sign-in, access
// checks, server selection, libraries and user import.
package plex

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"castrarium/internal/httpx"
)

const (
	DefaultTVURL = "https://plex.tv"
	product      = "Castrarium"
	version      = "0.1.0"
	maxBody      = 8 << 20
)

// ErrInvalidToken means plex.tv did not accept the token.
var ErrInvalidToken = errors.New("plex: invalid token")

var (
	tokenRe  = regexp.MustCompile(`^[A-Za-z0-9_-]{8,128}$`)
	clientRe = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)
)

// ValidToken reports whether s looks like a Plex token (they are short alphanumeric strings).
func ValidToken(s string) bool { return tokenRe.MatchString(s) }

// TV talks to plex.tv.
type TV struct {
	base     string
	clientID string
	hc       *http.Client
}

// NewTV returns a plex.tv client. clientID identifies this installation to Plex. baseURL may be
// empty to use plex.tv.
func NewTV(clientID, baseURL string) *TV {
	if baseURL == "" {
		baseURL = DefaultTVURL
	}
	return &TV{base: strings.TrimRight(baseURL, "/"), clientID: clientID, hc: httpx.New(10 * time.Second)}
}

func (t *TV) headers(token string) http.Header {
	h := http.Header{}
	h.Set("Accept", "application/json")
	h.Set("X-Plex-Product", product)
	h.Set("X-Plex-Version", version)
	h.Set("X-Plex-Client-Identifier", t.clientID)
	h.Set("X-Plex-Platform", "Castrarium")
	h.Set("X-Plex-Device-Name", product)
	if token != "" {
		h.Set("X-Plex-Token", token)
	}
	return h
}

func (t *TV) do(ctx context.Context, method, path, token string, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, t.base+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header = t.headers(token)
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := t.hc.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // the URL can carry identifiers; keep only the cause
		}
		return nil, fmt.Errorf("plex.tv request: %w", err)
	}
	return resp, nil
}

// Pin is a sign-in PIN created at plex.tv.
type Pin struct {
	ID   int64  `json:"id"`
	Code string `json:"code"`
}

// CreatePin starts the PIN sign-in. The user approves it at app.plex.tv with the returned code.
func (t *TV) CreatePin(ctx context.Context) (Pin, error) {
	var p Pin
	resp, err := t.do(ctx, http.MethodPost, "/api/v2/pins?strong=true", "", "")
	if err != nil {
		return p, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return p, fmt.Errorf("plex.tv: unexpected status %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&p); err != nil || p.ID == 0 || p.Code == "" {
		return Pin{}, errors.New("plex.tv: bad PIN answer")
	}
	return p, nil
}

// PinToken returns the token once the user has approved the PIN, or "" while pending.
// expired is true when plex.tv no longer knows the PIN.
func (t *TV) PinToken(ctx context.Context, id int64, code string) (token string, expired bool, err error) {
	resp, err := t.do(ctx, http.MethodGet, "/api/v2/pins/"+strconv.FormatInt(id, 10)+"?code="+url.QueryEscape(code), "", "")
	if err != nil {
		return "", false, err
	}
	defer resp.Body.Close()
	// A 404 can be transient, so (like Seerr) it counts as "not yet": the client deadline and the
	// stored PIN's lifetime end the wait, and expiresAt below ends it early when plex.tv says so.
	if resp.StatusCode == http.StatusNotFound {
		return "", false, nil
	}
	if resp.StatusCode != http.StatusOK {
		return "", false, fmt.Errorf("plex.tv: unexpected status %d", resp.StatusCode)
	}
	var r struct {
		AuthToken string `json:"authToken"`
		ExpiresAt string `json:"expiresAt"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&r); err != nil {
		return "", false, errors.New("plex.tv: bad PIN answer")
	}
	if r.AuthToken == "" && r.ExpiresAt != "" {
		if e, err := time.Parse(time.RFC3339, r.ExpiresAt); err == nil && time.Now().After(e) {
			return "", true, nil
		}
	}
	return r.AuthToken, false, nil
}

// AuthURL is the page where the user approves a PIN.
func (t *TV) AuthURL(code string) string {
	q := url.Values{}
	q.Set("clientID", t.clientID)
	q.Set("code", code)
	q.Set("context[device][product]", product)
	return "https://app.plex.tv/auth/#!?" + strings.NewReplacer("%5B", "[", "%5D", "]").Replace(q.Encode())
}

// Account is a plex.tv user.
type Account struct {
	ID       int64  `json:"id"`
	Email    string `json:"email"`
	Username string `json:"username"`
	Thumb    string `json:"thumb"`
}

// Account returns the account a token belongs to.
func (t *TV) Account(ctx context.Context, token string) (Account, error) {
	var a Account
	resp, err := t.do(ctx, http.MethodGet, "/users/account.json", token, "")
	if err != nil {
		return a, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return a, ErrInvalidToken
	}
	if resp.StatusCode != http.StatusOK {
		return a, fmt.Errorf("plex.tv: unexpected status %d", resp.StatusCode)
	}
	var r struct {
		User Account `json:"user"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&r); err != nil || r.User.ID == 0 {
		return a, errors.New("plex.tv: bad account answer")
	}
	r.User.Email = strings.ToLower(strings.TrimSpace(r.User.Email))
	if u, err := url.Parse(r.User.Thumb); err != nil || u.Scheme != "https" || u.Host == "" {
		r.User.Thumb = "" // only https avatars are kept
	}
	return r.User, nil
}

// SharedUser is a user the server owner shared libraries with.
type SharedUser struct {
	ID       int64
	Email    string
	Username string
	Thumb    string
	Servers  []string // machine identifiers they can access
}

// SharedUsers lists the owner's shared users (their friends with access to servers).
func (t *TV) SharedUsers(ctx context.Context, ownerToken string) ([]SharedUser, error) {
	resp, err := t.do(ctx, http.MethodGet, "/api/users", ownerToken, "application/xml")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("plex.tv: unexpected status %d", resp.StatusCode)
	}
	var doc struct {
		Users []struct {
			ID       int64  `xml:"id,attr"`
			Title    string `xml:"title,attr"`
			Username string `xml:"username,attr"`
			Email    string `xml:"email,attr"`
			Thumb    string `xml:"thumb,attr"`
			Servers  []struct {
				Machine string `xml:"machineIdentifier,attr"`
			} `xml:"Server"`
		} `xml:"User"`
	}
	if err := xml.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&doc); err != nil {
		return nil, errors.New("plex.tv: bad users answer")
	}
	out := make([]SharedUser, 0, len(doc.Users))
	for _, u := range doc.Users {
		su := SharedUser{ID: u.ID, Email: strings.ToLower(u.Email), Username: u.Username, Thumb: u.Thumb}
		if su.Username == "" {
			su.Username = u.Title
		}
		for _, s := range u.Servers {
			su.Servers = append(su.Servers, s.Machine)
		}
		out = append(out, su)
	}
	return out, nil
}

// HasAccess reports whether the shared user id may use the server with the given machine id.
func HasAccess(users []SharedUser, userID int64, machineID string) bool {
	for _, u := range users {
		if u.ID != userID {
			continue
		}
		for _, m := range u.Servers {
			if m == machineID {
				return true
			}
		}
	}
	return false
}

// Connection is one way to reach a server.
type Connection struct {
	Protocol string `json:"protocol"`
	Address  string `json:"address"`
	Port     int    `json:"port"`
	URI      string `json:"uri"`
	Local    bool   `json:"local"`
	Status   int    `json:"status,omitempty"`
	Message  string `json:"message,omitempty"`
}

// Server is a Plex Media Server the account owns.
type Server struct {
	Name       string       `json:"name"`
	MachineID  string       `json:"clientIdentifier"`
	Product    string       `json:"product"`
	Version    string       `json:"productVersion"`
	Connection []Connection `json:"connection"`
}

// OwnedServers lists servers the account owns.
func (t *TV) OwnedServers(ctx context.Context, ownerToken string) ([]Server, error) {
	resp, err := t.do(ctx, http.MethodGet, "/api/resources?includeHttps=1", ownerToken, "application/xml")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, ErrInvalidToken
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("plex.tv: unexpected status %d", resp.StatusCode)
	}
	var doc struct {
		Devices []struct {
			Name     string `xml:"name,attr"`
			Product  string `xml:"product,attr"`
			Version  string `xml:"productVersion,attr"`
			Provides string `xml:"provides,attr"`
			Owned    string `xml:"owned,attr"`
			Machine  string `xml:"clientIdentifier,attr"`
			Conns    []struct {
				Protocol string `xml:"protocol,attr"`
				Address  string `xml:"address,attr"`
				Port     int    `xml:"port,attr"`
				URI      string `xml:"uri,attr"`
				Local    string `xml:"local,attr"`
			} `xml:"Connection"`
		} `xml:"Device"`
	}
	if err := xml.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&doc); err != nil {
		return nil, errors.New("plex.tv: bad resources answer")
	}
	out := []Server{}
	for _, d := range doc.Devices {
		if d.Owned != "1" || !containsWord(d.Provides, "server") || d.Machine == "" {
			continue
		}
		s := Server{Name: d.Name, MachineID: d.Machine, Product: d.Product, Version: d.Version, Connection: []Connection{}}
		for _, c := range d.Conns {
			s.Connection = append(s.Connection, Connection{Protocol: c.Protocol, Address: c.Address, Port: c.Port, URI: c.URI, Local: c.Local == "1"})
		}
		out = append(out, s)
	}
	return out, nil
}

func containsWord(list, w string) bool {
	for _, p := range strings.Split(list, ",") {
		if strings.TrimSpace(p) == w {
			return true
		}
	}
	return false
}

// ---- the Plex Media Server --------------------------------------------------------------

// Addr is where a Plex Media Server lives.
type Addr struct {
	Host   string `json:"ip"`
	Port   int    `json:"port"`
	UseSSL bool   `json:"useSsl"`
}

var hostRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)

// ErrBadAddr is returned for an address that is not a plain host and port.
var ErrBadAddr = errors.New("plex: invalid server address")

// BaseURL validates the address and returns it as a URL.
func (a Addr) BaseURL() (string, error) {
	host := strings.TrimSpace(a.Host)
	if net.ParseIP(host) == nil && !hostRe.MatchString(host) {
		return "", ErrBadAddr
	}
	port := a.Port
	if port == 0 {
		port = 32400
	}
	if port < 1 || port > 65535 {
		return "", ErrBadAddr
	}
	scheme := "http"
	if a.UseSSL {
		scheme = "https"
	}
	return (&url.URL{Scheme: scheme, Host: net.JoinHostPort(host, strconv.Itoa(port))}).String(), nil
}

// Server talks to one Plex Media Server with a token.
type PMS struct {
	base     string
	token    string
	clientID string
	hc       *http.Client
}

func NewPMS(a Addr, clientID, token string) (*PMS, error) {
	base, err := a.BaseURL()
	if err != nil {
		return nil, err
	}
	if !ValidToken(token) {
		return nil, ErrInvalidToken
	}
	if !clientRe.MatchString(clientID) {
		clientID = "castrarium"
	}
	return &PMS{base: base, token: token, clientID: clientID, hc: httpx.New(6 * time.Second)}, nil
}

func (p *PMS) getJSON(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.base+path, nil)
	if err != nil {
		return ErrBadAddr
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Plex-Token", p.token)
	req.Header.Set("X-Plex-Client-Identifier", p.clientID)
	req.Header.Set("X-Plex-Product", product)
	resp, err := p.hc.Do(req)
	if err != nil {
		return errors.New("cannot connect to the Plex server")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return ErrInvalidToken
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("plex server: unexpected status %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(out); err != nil {
		slog.Warn("plex: unreadable reply", "path", path, "err", err)
		return errors.New("the address did not answer like a Plex server")
	}
	return nil
}

// Title is one movie or series in a library.
type Title struct {
	ID, Name   string
	Year       int
	TMDB, TVDB int64
	IMDB       string
	AddedAt    time.Time
}

// Items lists a page of a library's titles with their provider ids, and how many it holds.
func (p *PMS) Items(ctx context.Context, libID string, start, size int) ([]Title, int, error) {
	if !sectionRe.MatchString(libID) {
		return nil, 0, ErrBadAddr
	}
	var r struct {
		MediaContainer struct {
			TotalSize int `json:"totalSize"`
			Size      int `json:"size"`
			Metadata  []struct {
				RatingKey string `json:"ratingKey"`
				Title     string `json:"title"`
				Year      int    `json:"year"`
				AddedAt   int64  `json:"addedAt"`
				// Plex sends both "guid" (a string) and "Guid" (a list); Go matches keys without case, so the string needs its own field.
				PlexGuid string `json:"guid"`
				Guid     []struct {
					ID string `json:"id"`
				} `json:"Guid"`
			} `json:"Metadata"`
		} `json:"MediaContainer"`
	}
	path := fmt.Sprintf("/library/sections/%s/all?includeGuids=1&X-Plex-Container-Start=%d&X-Plex-Container-Size=%d", libID, start, size)
	if err := p.getJSON(ctx, path, &r); err != nil {
		return nil, 0, err
	}
	out := make([]Title, 0, len(r.MediaContainer.Metadata))
	for _, m := range r.MediaContainer.Metadata {
		t := Title{ID: m.RatingKey, Name: m.Title, Year: m.Year}
		if m.AddedAt > 0 {
			t.AddedAt = time.Unix(m.AddedAt, 0).UTC()
		}
		for _, g := range m.Guid {
			scheme, id, ok := strings.Cut(g.ID, "://")
			if !ok {
				continue
			}
			switch scheme {
			case "tmdb":
				t.TMDB, _ = strconv.ParseInt(id, 10, 64)
			case "tvdb":
				t.TVDB, _ = strconv.ParseInt(id, 10, 64)
			case "imdb":
				t.IMDB = id
			}
		}
		out = append(out, t)
	}
	return out, r.MediaContainer.TotalSize, nil
}

var sectionRe = regexp.MustCompile(`^[0-9]{1,9}$`)

// Identity is what a Plex Media Server says about itself.
type Identity struct {
	Name      string
	MachineID string
}

// Status reads the server's name and machine identifier.
func (p *PMS) Status(ctx context.Context) (Identity, error) {
	var r struct {
		MediaContainer struct {
			FriendlyName      string `json:"friendlyName"`
			MachineIdentifier string `json:"machineIdentifier"`
		} `json:"MediaContainer"`
	}
	if err := p.getJSON(ctx, "/", &r); err != nil {
		return Identity{}, err
	}
	if r.MediaContainer.MachineIdentifier == "" {
		return Identity{}, errors.New("the address did not answer like a Plex server")
	}
	return Identity{Name: r.MediaContainer.FriendlyName, MachineID: r.MediaContainer.MachineIdentifier}, nil
}

// Library is a movie or TV library.
type Library struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"` // movie or show
}

func (p *PMS) Libraries(ctx context.Context) ([]Library, error) {
	var r struct {
		MediaContainer struct {
			Directory []struct {
				Key   string `json:"key"`
				Title string `json:"title"`
				Type  string `json:"type"`
			} `json:"Directory"`
		} `json:"MediaContainer"`
	}
	if err := p.getJSON(ctx, "/library/sections", &r); err != nil {
		return nil, err
	}
	out := []Library{}
	for _, d := range r.MediaContainer.Directory {
		if d.Type == "movie" || d.Type == "show" {
			out = append(out, Library{ID: d.Key, Name: d.Title, Type: d.Type})
		}
	}
	return out, nil
}

// Season is one season of a series and the episodes the server holds for it.
type Season struct{ Number, Episodes int }

var ratingKeyRe = regexp.MustCompile(`^[0-9]{1,12}$`)

// Seasons lists the seasons of a series (by its rating key) that hold at least one episode.
func (p *PMS) Seasons(ctx context.Context, ratingKey string) ([]Season, error) {
	if !ratingKeyRe.MatchString(ratingKey) {
		return nil, ErrBadAddr
	}
	var r struct {
		MediaContainer struct {
			Metadata []struct {
				Type      string `json:"type"`
				Index     int    `json:"index"`
				LeafCount int    `json:"leafCount"`
			} `json:"Metadata"`
		} `json:"MediaContainer"`
	}
	if err := p.getJSON(ctx, "/library/metadata/"+ratingKey+"/children", &r); err != nil {
		return nil, err
	}
	out := []Season{}
	for _, m := range r.MediaContainer.Metadata {
		if m.Type == "season" && m.LeafCount > 0 {
			out = append(out, Season{Number: m.Index, Episodes: m.LeafCount})
		}
	}
	return out, nil
}
