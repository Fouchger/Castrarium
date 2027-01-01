package solver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Interactive sessions (issue #212): a person solves a challenge in a real browser that Locksmith runs, and the cookies
// come back. The picture is a polled JPEG and the input a small POST, so every call can be guarded by the app's own
// session, permission and CSRF checks (no WebSocket).

// ErrSessionOver means the session is not there any more: it expired, or it was finished or cancelled.
var ErrSessionOver = errors.New("that browser session is over")

// ErrBusy means Locksmith already has as many interactive sessions open as it allows.
var ErrBusy = errors.New("too many browser sessions are open")

// Session is a started interactive session.
type Session struct {
	ID          string `json:"id"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	MaxSeconds  int    `json:"maxSeconds"`
	IdleSeconds int    `json:"idleSeconds"`
}

// Jar is what a finished session hands back: the cookies of the browser and its user agent.
type Jar struct {
	Cookies      []*http.Cookie `json:"-"`
	CookieHeader string         `json:"cookieHeader"`
	UserAgent    string         `json:"userAgent"`
	URL          string         `json:"url"`
}

const (
	interactiveStartTimeout = 60 * time.Second // the browser may have to start, and the page to load
	interactiveCallTimeout  = 15 * time.Second
	maxFrame                = 8 << 20
)

func (c *Client) interactive(ctx context.Context, method, path string, body any, timeout time.Duration, max int64) ([]byte, http.Header, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return nil, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil && errors.Is(ctx.Err(), context.Canceled) {
			return nil, nil, ctx.Err()
		}
		return nil, nil, fmt.Errorf("%w: %s", ErrUnavailable, reason(err))
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, max))
	if err != nil {
		return nil, nil, fmt.Errorf("%w: the answer could not be read", ErrUnavailable)
	}
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, nil, ErrSessionOver
	case resp.StatusCode == http.StatusTooManyRequests:
		return nil, nil, fmt.Errorf("%w (%s)", ErrBusy, detail(data))
	case resp.StatusCode >= 300:
		return nil, nil, fmt.Errorf("%w: %s", ErrUnavailable, firstNonEmpty(detail(data), fmt.Sprintf("status %d", resp.StatusCode)))
	}
	return data, resp.Header, nil
}

// detail is the message of a FastAPI error body ({"detail": "..."}).
func detail(b []byte) string {
	var d struct {
		Detail any `json:"detail"`
	}
	if json.Unmarshal(b, &d) == nil {
		if s, ok := d.Detail.(string); ok {
			return s
		}
	}
	return ""
}

func firstNonEmpty(s ...string) string {
	for _, x := range s {
		if strings.TrimSpace(x) != "" {
			return x
		}
	}
	return ""
}

// StartInteractive opens a browser session on url (the indexer's own address), through the client's Proxy if it has one.
func (c *Client) StartInteractive(ctx context.Context, url string) (*Session, error) {
	body := map[string]any{"url": url}
	if c.Proxy != nil {
		body["proxy"] = c.Proxy
	}
	data, _, err := c.interactive(ctx, http.MethodPost, "/interactive", body, interactiveStartTimeout, 1<<20)
	if err != nil {
		return nil, err
	}
	var s Session
	if json.Unmarshal(data, &s) != nil || s.ID == "" {
		return nil, fmt.Errorf("%w: it answered with something that is not a session", ErrUnavailable)
	}
	return &s, nil
}

// Frame is the latest picture of the page, a JPEG.
func (c *Client) Frame(ctx context.Context, id string) ([]byte, error) {
	data, _, err := c.interactive(ctx, http.MethodGet, "/interactive/"+id+"/frame", nil, interactiveCallTimeout, maxFrame)
	return data, err
}

// Input forwards mouse and keyboard events (each a JSON object such as {"type":"mouse_down","x":1,"y":2}).
func (c *Client) Input(ctx context.Context, id string, events []map[string]any) error {
	_, _, err := c.interactive(ctx, http.MethodPost, "/interactive/"+id+"/input", map[string]any{"events": events}, interactiveCallTimeout, 1<<20)
	return err
}

// Finish ends the session and returns its cookies and user agent.
func (c *Client) Finish(ctx context.Context, id string) (*Jar, error) {
	data, _, err := c.interactive(ctx, http.MethodPost, "/interactive/"+id+"/finish", nil, interactiveCallTimeout, maxAnswer)
	if err != nil {
		return nil, err
	}
	var r struct {
		Cookies      []cookie `json:"cookies"`
		CookieHeader string   `json:"cookieHeader"`
		UserAgent    string   `json:"userAgent"`
		URL          string   `json:"url"`
	}
	if json.Unmarshal(data, &r) != nil {
		return nil, fmt.Errorf("%w: it answered with something that is not a cookie jar", ErrUnavailable)
	}
	j := &Jar{CookieHeader: r.CookieHeader, UserAgent: r.UserAgent, URL: r.URL}
	for _, ck := range r.Cookies {
		j.Cookies = append(j.Cookies, toHTTP(ck))
	}
	return j, nil
}

// Cancel throws the session away. It is not an error when the session is already gone.
func (c *Client) Cancel(ctx context.Context, id string) error {
	_, _, err := c.interactive(ctx, http.MethodDelete, "/interactive/"+id, nil, interactiveCallTimeout, 1<<20)
	if errors.Is(err, ErrSessionOver) {
		return nil
	}
	return err
}
