// Parts of this file are a translation of Seerr (MIT), https://github.com/seerr-team/seerr: the sign-in, the
// error codes and the library listing of server/api/jellyfin.ts. See THIRD_PARTY_LICENSES/seerr/NOTICE.md.

// Package jellyfin is a client for the parts of the Jellyfin and Emby APIs that sign-in,
// user import and library selection need.
package jellyfin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"castrarium/internal/httpx"
)

// Error codes, the same strings Seerr's UI knows.
const (
	CodeInvalidURL         = "INVALID_URL"
	CodeConnectionError    = "CONNECTION_ERROR"
	CodeInvalidCredentials = "INVALID_CREDENTIALS"
	CodeInvalidAuthToken   = "INVALID_AUTH_TOKEN"
	CodeNotAdmin           = "NOT_ADMIN"
	CodeNoAdminUser        = "NO_ADMIN_USER"
	CodeUnknown            = "UNKNOWN"
)

// Error carries one of the codes above.
type Error struct {
	Code   string
	Status int
}

func (e *Error) Error() string { return e.Code }

func codeOf(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return CodeUnknown
}

// ErrorCode returns the code of err (UNKNOWN when it is not a jellyfin.Error).
func ErrorCode(err error) string { return codeOf(err) }

const (
	maxBody    = 8 << 20
	appName    = "Castrarium"
	appVersion = "0.1.0"
)

var (
	hostRe    = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)
	urlBaseRe = regexp.MustCompile(`^/?[A-Za-z0-9._~/-]{0,100}$`)
	tokenRe   = regexp.MustCompile(`^[A-Za-z0-9._~+/=-]{1,200}$`)
)

// Addr is where a media server lives.
type Addr struct {
	Host    string `json:"hostname"`
	Port    int    `json:"port"`
	URLBase string `json:"urlBase"`
	UseSSL  bool   `json:"useSsl"`
}

// BaseURL validates the address and returns it as a URL without a trailing slash.
func (a Addr) BaseURL() (string, error) {
	host := strings.TrimSpace(a.Host)
	if net.ParseIP(host) == nil && !hostRe.MatchString(host) {
		return "", &Error{Code: CodeInvalidURL}
	}
	port := a.Port
	if port == 0 {
		port = 8096
	}
	if port < 1 || port > 65535 {
		return "", &Error{Code: CodeInvalidURL}
	}
	base := strings.TrimSpace(a.URLBase)
	if !urlBaseRe.MatchString(base) || strings.Contains(base, "..") {
		return "", &Error{Code: CodeInvalidURL}
	}
	base = strings.Trim(base, "/")
	scheme := "http"
	if a.UseSSL {
		scheme = "https"
	}
	u := url.URL{Scheme: scheme, Host: net.JoinHostPort(host, strconv.Itoa(port))}
	s := u.String()
	if base != "" {
		s += "/" + base
	}
	return s, nil
}

func newHTTP() *http.Client { return httpx.NewAPI() }

// Client talks to one server.
type Client struct {
	base     string
	deviceID string
	token    string
	hc       *http.Client
}

// New returns a client. token may be empty (before sign-in). deviceID identifies this
// installation to the server; it must be a short plain string.
func New(a Addr, deviceID, token string) (*Client, error) {
	base, err := a.BaseURL()
	if err != nil {
		return nil, err
	}
	if token != "" && !tokenRe.MatchString(token) {
		return nil, &Error{Code: CodeInvalidAuthToken}
	}
	if deviceID == "" || strings.ContainsAny(deviceID, "\"\r\n") {
		deviceID = "BOT_castrarium"
	}
	return &Client{base: base, deviceID: deviceID, token: token, hc: newHTTP()}, nil
}

func (c *Client) authHeader() string {
	h := fmt.Sprintf(`MediaBrowser Client=%q, Device=%q, DeviceId=%q, Version=%q`, appName, appName, c.deviceID, appVersion)
	if c.token != "" {
		h += fmt.Sprintf(`, Token=%q`, c.token)
	}
	return h
}

// do sends a request and decodes a JSON answer into out (when non-nil). Non-2xx is an *Error
// carrying the status; a transport failure is CONNECTION_ERROR.
func (c *Client) do(ctx context.Context, method, path string, body, out any, hdr http.Header) error {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return &Error{Code: CodeInvalidURL}
	}
	req.Header.Set("Authorization", c.authHeader())
	req.Header.Set("X-Emby-Authorization", c.authHeader()) // older Emby releases read this one
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range hdr {
		req.Header[k] = v
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return &Error{Code: CodeConnectionError}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		return &Error{Code: CodeUnknown, Status: resp.StatusCode}
	}
	if out == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxBody))
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(out); err != nil {
		return &Error{Code: CodeInvalidURL} // answered, but not like a media server
	}
	return nil
}

// ---- types ---------------------------------------------------------------------------

type User struct {
	ID       string `json:"Id"`
	Name     string `json:"Name"`
	ServerID string `json:"ServerId"`
	Policy   struct {
		IsAdministrator bool `json:"IsAdministrator"`
	} `json:"Policy"`
	PrimaryImageTag string `json:"PrimaryImageTag"`
}

type LoginResponse struct {
	User        User   `json:"User"`
	AccessToken string `json:"AccessToken"`
}

type PublicInfo struct {
	ServerName string `json:"ServerName"`
	ID         string `json:"Id"`
	Version    string `json:"Version"`
}

type Library struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"` // movie or show
}

// ---- calls ---------------------------------------------------------------------------

// PublicInfo asks the server who it is. It needs no credentials.
func (c *Client) PublicInfo(ctx context.Context) (PublicInfo, error) {
	var p PublicInfo
	if err := c.do(ctx, http.MethodGet, "/System/Info/Public", nil, &p, nil); err != nil {
		return p, err
	}
	if p.ServerName == "" && p.ID == "" {
		return p, &Error{Code: CodeInvalidURL} // not a Jellyfin or Emby server
	}
	return p, nil
}

// Login signs a user in by name. As Seerr does, it first passes the visitor's address on in
// X-Forwarded-For, and retries without it if the server rejects that.
func (c *Client) Login(ctx context.Context, username, password, clientIP string) (LoginResponse, error) {
	var out LoginResponse
	body := map[string]string{"Username": username, "Pw": password}
	try := func(h http.Header) error {
		return c.do(ctx, http.MethodPost, "/Users/AuthenticateByName", body, &out, h)
	}
	var h http.Header
	if net.ParseIP(clientIP) != nil {
		h = http.Header{"X-Forwarded-For": {clientIP}}
	}
	err := try(h)
	if err == nil {
		return out, nil
	}
	var e *Error
	if errors.As(err, &e) {
		switch {
		case e.Code == CodeConnectionError || e.Code == CodeInvalidURL:
			return out, &Error{Code: e.Code}
		case e.Status == http.StatusUnauthorized:
			return out, &Error{Code: CodeInvalidCredentials, Status: 401}
		}
	}
	if h != nil {
		if err = try(nil); err == nil {
			return out, nil
		}
		if errors.As(err, &e) && e.Status == http.StatusUnauthorized {
			return out, &Error{Code: CodeInvalidCredentials, Status: 401}
		}
	}
	return out, err
}

func (c *Client) QuickConnectInitiate(ctx context.Context) (code, secret string, err error) {
	var r struct{ Code, Secret string }
	if err = c.do(ctx, http.MethodPost, "/QuickConnect/Initiate", nil, &r, nil); err != nil {
		return
	}
	return r.Code, r.Secret, nil
}

func (c *Client) QuickConnectCheck(ctx context.Context, secret string) (bool, error) {
	var r struct{ Authenticated bool }
	err := c.do(ctx, http.MethodGet, "/QuickConnect/Connect?secret="+url.QueryEscape(secret), nil, &r, nil)
	return r.Authenticated, err
}

func (c *Client) QuickConnectAuthenticate(ctx context.Context, secret string) (LoginResponse, error) {
	var out LoginResponse
	err := c.do(ctx, http.MethodPost, "/Users/AuthenticateWithQuickConnect", map[string]string{"Secret": secret}, &out, nil)
	return out, err
}

// CreateAPIKey makes an API key named app and returns it (the caller must be an administrator).
func (c *Client) CreateAPIKey(ctx context.Context, app string) (string, error) {
	if err := c.do(ctx, http.MethodPost, "/Auth/Keys?App="+url.QueryEscape(app), nil, nil, nil); err != nil {
		return "", err
	}
	var keys struct {
		Items []struct{ AppName, AccessToken string } `json:"Items"`
	}
	if err := c.do(ctx, http.MethodGet, "/Auth/Keys", nil, &keys, nil); err != nil {
		return "", err
	}
	for i := len(keys.Items) - 1; i >= 0; i-- { // newest last
		if keys.Items[i].AppName == app && keys.Items[i].AccessToken != "" {
			return keys.Items[i].AccessToken, nil
		}
	}
	return "", &Error{Code: CodeUnknown}
}

func (c *Client) Users(ctx context.Context) ([]User, error) {
	var out []User
	err := c.do(ctx, http.MethodGet, "/Users", nil, &out, nil)
	return out, err
}

// Libraries lists movie and show libraries (music, books and the like are left out, as in Seerr).
func (c *Client) Libraries(ctx context.Context) ([]Library, error) {
	var r struct {
		Items []struct {
			ID, Name, Type, CollectionType string
		} `json:"Items"`
	}
	if err := c.do(ctx, http.MethodGet, "/Library/MediaFolders", nil, &r, nil); err != nil {
		return nil, err
	}
	excluded := map[string]bool{"music": true, "books": true, "musicvideos": true, "homevideos": true, "boxsets": true}
	out := []Library{}
	for _, it := range r.Items {
		if it.Type != "CollectionFolder" || excluded[it.CollectionType] {
			continue
		}
		t := "show"
		if it.CollectionType == "movies" {
			t = "movie"
		}
		out = append(out, Library{ID: it.ID, Name: it.Name, Type: t})
	}
	return out, nil
}

// DeleteDevice removes this app's registration for a device id (used at sign-out).
func (c *Client) DeleteDevice(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/Devices?id="+url.QueryEscape(id), nil, nil, nil)
}

// Title is one movie or series in a library.
type Title struct {
	ID, Name   string
	Year       int
	TMDB, TVDB int64
	IMDB       string
	AddedAt    time.Time
}

var idRe = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

// Items lists a page of a library's titles with their provider ids, and how many it holds.
func (c *Client) Items(ctx context.Context, libID, libType string, start, size int) ([]Title, int, error) {
	if !idRe.MatchString(libID) {
		return nil, 0, &Error{Code: CodeInvalidURL}
	}
	kind := "Movie"
	if libType == "show" {
		kind = "Series"
	}
	q := url.Values{}
	q.Set("ParentId", libID)
	q.Set("Recursive", "true")
	q.Set("IncludeItemTypes", kind)
	q.Set("Fields", "ProviderIds,DateCreated")
	q.Set("StartIndex", strconv.Itoa(start))
	q.Set("Limit", strconv.Itoa(size))
	var r struct {
		TotalRecordCount int `json:"TotalRecordCount"`
		Items            []struct {
			ID          string            `json:"Id"`
			Name        string            `json:"Name"`
			Year        int               `json:"ProductionYear"`
			DateCreated string            `json:"DateCreated"`
			ProviderIDs map[string]string `json:"ProviderIds"`
		} `json:"Items"`
	}
	if err := c.do(ctx, http.MethodGet, "/Items?"+q.Encode(), nil, &r, nil); err != nil {
		return nil, 0, err
	}
	out := make([]Title, 0, len(r.Items))
	for _, it := range r.Items {
		t := Title{ID: it.ID, Name: it.Name, Year: it.Year}
		if d, err := time.Parse(time.RFC3339, it.DateCreated); err == nil {
			t.AddedAt = d.UTC()
		}
		for k, v := range it.ProviderIDs {
			switch strings.ToLower(k) {
			case "tmdb":
				t.TMDB, _ = strconv.ParseInt(v, 10, 64)
			case "tvdb":
				t.TVDB, _ = strconv.ParseInt(v, 10, 64)
			case "imdb":
				t.IMDB = v
			}
		}
		out = append(out, t)
	}
	return out, r.TotalRecordCount, nil
}

// Season is one season of a series and the episodes the server holds for it (0 when it did not say).
type Season struct{ Number, Episodes int }

// Seasons lists the seasons of a series that are on the server (not the ones it shows as missing).
func (c *Client) Seasons(ctx context.Context, seriesID string) ([]Season, error) {
	if !idRe.MatchString(seriesID) {
		return nil, &Error{Code: CodeInvalidURL}
	}
	var r struct {
		Items []struct {
			Index    *int `json:"IndexNumber"`
			Children *int `json:"ChildCount"`
			Recent   *int `json:"RecursiveItemCount"`
		} `json:"Items"`
	}
	q := url.Values{"isMissing": {"false"}, "Fields": {"ItemCounts"}}
	if err := c.do(ctx, http.MethodGet, "/Shows/"+seriesID+"/Seasons?"+q.Encode(), nil, &r, nil); err != nil {
		return nil, err
	}
	out := []Season{}
	for _, it := range r.Items {
		if it.Index == nil {
			continue
		}
		n := 0
		switch {
		case it.Recent != nil:
			n = *it.Recent
		case it.Children != nil:
			n = *it.Children
		default:
			n = 0
		}
		if (it.Recent != nil || it.Children != nil) && n == 0 {
			continue // a season with no episodes on the server
		}
		out = append(out, Season{Number: *it.Index, Episodes: n})
	}
	return out, nil
}

// maxAvatar is the largest profile picture that is passed on.
const maxAvatar = 5 << 20

// Avatar reads a user's profile picture (Seerr's avatarproxy: Jellyfin's /UserImage, Emby's /Users/{id}/Images/Primary).
// userID must be the 32 hex characters of a media-server user id. Found is false when the user has no picture.
func (c *Client) Avatar(ctx context.Context, userID string, emby bool) (body []byte, contentType string, found bool, err error) {
	if !userIDRe.MatchString(userID) {
		return nil, "", false, &Error{Code: CodeInvalidURL}
	}
	path := "/UserImage?UserId=" + userID
	if emby {
		path = "/Users/" + userID + "/Images/Primary?quality=90"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return nil, "", false, &Error{Code: CodeInvalidURL}
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, "", false, &Error{Code: CodeConnectionError}
	}
	defer resp.Body.Close()
	ct := resp.Header.Get("Content-Type")
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(ct, "image/") || strings.Contains(ct, "svg") {
		return nil, "", false, nil
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxAvatar+1))
	if err != nil || len(b) > maxAvatar {
		return nil, "", false, nil
	}
	return b, ct, true, nil
}

var userIDRe = regexp.MustCompile(`^[a-f0-9]{32}$`)
