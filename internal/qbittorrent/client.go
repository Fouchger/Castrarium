// Package qbittorrent is a small client for qBittorrent's Web API v2 and the writer of its qBittorrent.conf. It is
// written from qBittorrent's public Web API documentation; nothing is ported from another project.
//
// Castrarium touches only what it owns: its own categories and its own tagged torrents. It never lists, pauses or
// deletes anything else.
package qbittorrent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Errors a caller can tell apart: the address does not answer (the VPN or the container is down) or the sign-in is refused.
var (
	ErrUnreachable = errors.New("qBittorrent does not answer")
	ErrLogin       = errors.New("qBittorrent refused the user name or password")
)

// Client talks to one qBittorrent Web UI.
type Client struct {
	base string
	user string
	pass string
	hc   *http.Client
}

// New returns a client for base (http://gluetun:8080). A nil hc gets a client with a cookie jar and a short timeout.
func New(base, user, pass string, hc *http.Client) *Client {
	if hc == nil {
		jar, _ := cookiejar.New(nil)
		hc = &http.Client{Timeout: 10 * time.Second, Jar: jar}
	} else if hc.Jar == nil {
		jar, _ := cookiejar.New(nil)
		c := *hc
		c.Jar = jar
		hc = &c
	}
	return &Client{base: strings.TrimRight(base, "/"), user: user, pass: pass, hc: hc}
}

func (c *Client) do(ctx context.Context, method, path string, form url.Values) ([]byte, int, error) {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+"/api/v2"+path, body)
	if err != nil {
		return nil, 0, err
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("%w: %v", ErrUnreachable, err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return b, resp.StatusCode, nil
}

// Login signs in; the session cookie is kept by the client.
func (c *Client) Login(ctx context.Context) error {
	b, code, err := c.do(ctx, http.MethodPost, "/auth/login", url.Values{"username": {c.user}, "password": {c.pass}})
	if err != nil {
		return err
	}
	// qBittorrent answers 200 with "Ok." (older versions) or 204 with no body (newer ones) when the sign-in worked.
	switch {
	case code == http.StatusForbidden:
		return fmt.Errorf("%w (too many failed sign-ins lock the address out for a while)", ErrLogin)
	case code == http.StatusUnauthorized:
		return ErrLogin
	case code == http.StatusNoContent:
		return nil
	case code != http.StatusOK:
		return fmt.Errorf("%w: the Web UI answered %d", ErrUnreachable, code)
	case !strings.HasPrefix(strings.TrimSpace(string(b)), "Ok"):
		return ErrLogin
	}
	return nil
}

func (c *Client) get(ctx context.Context, path string, into any) error {
	b, code, err := c.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	if code == http.StatusForbidden || code == http.StatusUnauthorized {
		return ErrLogin
	}
	if code != http.StatusOK {
		return fmt.Errorf("qBittorrent answered %d for %s", code, path)
	}
	if into == nil {
		return nil
	}
	if s, ok := into.(*string); ok {
		*s = strings.TrimSpace(string(b))
		return nil
	}
	return json.Unmarshal(b, into)
}

func (c *Client) post(ctx context.Context, path string, form url.Values) error {
	_, code, err := c.do(ctx, http.MethodPost, path, form)
	if err != nil {
		return err
	}
	if code == http.StatusForbidden || code == http.StatusUnauthorized {
		return ErrLogin
	}
	if code != http.StatusOK {
		return fmt.Errorf("qBittorrent answered %d for %s", code, path)
	}
	return nil
}

// Info is what the Test button shows.
type Info struct {
	Version    string `json:"version"`
	APIVersion string `json:"apiVersion"`
	SavePath   string `json:"savePath"`
}

// Test signs in and reads the version and the default save path.
func (c *Client) Test(ctx context.Context) (Info, error) {
	var in Info
	if err := c.Login(ctx); err != nil {
		return in, err
	}
	if err := c.get(ctx, "/app/version", &in.Version); err != nil {
		return in, err
	}
	_ = c.get(ctx, "/app/webapiVersion", &in.APIVersion)
	var prefs struct {
		SavePath string `json:"save_path"`
	}
	if err := c.get(ctx, "/app/preferences", &prefs); err != nil {
		return in, err
	}
	in.SavePath = prefs.SavePath
	return in, nil
}

// Category is a qBittorrent category as its Web API shows it.
type Category struct {
	Name     string `json:"name"`
	SavePath string `json:"savePath"`
}

// Categories lists the categories qBittorrent has.
func (c *Client) Categories(ctx context.Context) (map[string]Category, error) {
	var out map[string]Category
	if err := c.get(ctx, "/torrents/categories", &out); err != nil {
		return nil, err
	}
	return out, nil
}

// EnsureCategories creates each wanted category that is missing and corrects the save path of one that differs. It
// touches only the names in want and reports how many it created and changed.
func (c *Client) EnsureCategories(ctx context.Context, want []Category) (created, changed int, err error) {
	if err = c.Login(ctx); err != nil {
		return
	}
	have, err := c.Categories(ctx)
	if err != nil {
		return
	}
	for _, w := range want {
		cur, ok := have[w.Name]
		switch {
		case !ok:
			if err = c.post(ctx, "/torrents/createCategory", url.Values{"category": {w.Name}, "savePath": {w.SavePath}}); err != nil {
				return
			}
			created++
		case strings.TrimRight(cur.SavePath, "/") != strings.TrimRight(w.SavePath, "/"):
			if err = c.post(ctx, "/torrents/editCategory", url.Values{"category": {w.Name}, "savePath": {w.SavePath}}); err != nil {
				return
			}
			changed++
		}
	}
	return
}

// AddOptions says what to add: a magnet link or the bytes of a .torrent file, into a category, with tags.
type AddOptions struct {
	Magnet   string
	Torrent  []byte
	Category string
	Tags     []string
}

// Add sends one torrent to qBittorrent. Sign in first (Login).
func (c *Client) Add(ctx context.Context, o AddOptions) error {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	field := func(k, v string) { _ = mw.WriteField(k, v) }
	if o.Magnet != "" {
		field("urls", o.Magnet)
	} else {
		fw, err := mw.CreateFormFile("torrents", "release.torrent")
		if err != nil {
			return err
		}
		if _, err := fw.Write(o.Torrent); err != nil {
			return err
		}
	}
	if o.Category != "" {
		field("category", o.Category)
	}
	if len(o.Tags) > 0 {
		field("tags", strings.Join(o.Tags, ","))
	}
	field("autoTMM", "true")
	if err := mw.Close(); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/api/v2/torrents/add", &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := c.hc.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnreachable, err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	switch {
	case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized:
		return ErrLogin
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("qBittorrent answered %d when adding the torrent", resp.StatusCode)
	case strings.Contains(string(b), "Fails"):
		return errors.New("qBittorrent did not accept the torrent")
	}
	return nil
}

// Torrent is the part of qBittorrent's torrent info Castrarium uses.
type Torrent struct {
	Hash     string  `json:"hash"`
	Name     string  `json:"name"`
	State    string  `json:"state"`
	Progress float64 `json:"progress"`
	Size     int64   `json:"size"`
	SavePath string  `json:"save_path"`
	Category string  `json:"category"`
	Tags     string  `json:"tags"`
	ETA      int64   `json:"eta"`     // seconds left; 8640000 means never
	DLSpeed  int64   `json:"dlspeed"` // bytes per second
}

// Torrents lists the torrents that carry tag. Castrarium only ever asks for its own tag.
func (c *Client) Torrents(ctx context.Context, tag string) ([]Torrent, error) {
	var out []Torrent
	if err := c.get(ctx, "/torrents/info?tag="+url.QueryEscape(tag), &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Delete removes torrents by hash, with their files when deleteFiles is set.
func (c *Client) Delete(ctx context.Context, hashes []string, deleteFiles bool) error {
	return c.post(ctx, "/torrents/delete", url.Values{"hashes": {strings.Join(hashes, "|")}, "deleteFiles": {strconv.FormatBool(deleteFiles)}})
}

// ForceStart starts (or stops forcing) torrents by hash, whatever the queue limits say: the "grab now" of the Queue page.
func (c *Client) ForceStart(ctx context.Context, hashes []string, on bool) error {
	return c.post(ctx, "/torrents/setForceStart", url.Values{"hashes": {strings.Join(hashes, "|")}, "value": {strconv.FormatBool(on)}})
}
