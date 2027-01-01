// Package solver is the Go client for Locksmith, Castrarium's Cloudflare solver sidecar (see solver/ and issue #91).
//
// Client implements cardigann.Solver: when an indexer answers with a bot check, the engine calls Solve, Locksmith
// passes the check in a browser, and the cookies and user agent it returns are kept by the engine for the following
// requests. The sidecar is part of the stack; without CASTRARIUM_SOLVER_URL there is no solver (see Configured).
package solver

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
	"strings"
	"time"

	"castrarium/internal/cardigann"
)

// ErrUnavailable means the sidecar could not pass the check: it is not reachable, answered badly, ran out of time, or
// none of its tiers got through. The message says which. errors.Is works through the engine's wrapping.
var ErrUnavailable = errors.New("the solver is not available")

// BlockedError means every tier ran and the site still shows its browser check (Locksmith's code "challenge"). It is
// an ErrUnavailable (nothing came back) and a cardigann.ErrChallenge (the page is a bot check), so the app can say
// "blocked by a challenge" instead of "the solver is not available", which would be wrong: the solver worked.
type BlockedError struct{ Reason string }

func (e *BlockedError) Error() string { return "blocked by a challenge: " + e.Reason }

func (e *BlockedError) Is(target error) bool {
	return target == ErrUnavailable || target == cardigann.ErrChallenge
}

// UnreachableError means the sidecar could not be reached at all (connection refused, no such host, not started yet),
// as opposed to answering badly or running out of time. It is an ErrUnavailable; the app tells it apart so that a
// solver that is down does not count against the indexers.
type UnreachableError struct{ Reason string }

func (e *UnreachableError) Error() string { return ErrUnavailable.Error() + ": " + e.Reason }

func (e *UnreachableError) Is(target error) bool { return target == ErrUnavailable }

const (
	// solveTimeout is what Locksmith is given for one solve (its tiers share it).
	solveTimeout = 60 * time.Second
	// overhead is the extra time the HTTP call gets beyond solveTimeout, so a slow but successful solve is not cut off.
	overhead = 15 * time.Second
	// maxAnswer caps what is read back from the sidecar.
	maxAnswer = 32 << 20
)

// Proxy is Playwright's proxy shape, which Locksmith takes. The clearance cookie is tied to the address that earned
// it, so an indexer that is reached through a proxy must be solved through the same one.
type Proxy struct {
	Server   string `json:"server"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

// Client talks to one Locksmith sidecar. The optional fields are per indexer: set them on a copy for an indexer that
// needs a proxy, pinned certificates or fixed headers.
type Client struct {
	Proxy        *Proxy
	Certificates []string          // SHA-1 fingerprints of certificates to accept even if they do not validate
	Headers      map[string]string // extra request headers for the navigation

	base string
	http *http.Client
}

// New returns a client for the sidecar at base, for example http://solver:6970.
func New(base string) *Client {
	return &Client{base: strings.TrimRight(base, "/"), http: &http.Client{Timeout: solveTimeout + overhead}}
}

// Configured returns the solver for a CASTRARIUM_SOLVER_URL value, or a nil interface when it is empty. Assign the
// result to Runner.Solver as it is: returning a nil *Client instead would make a non-nil interface.
func Configured(base string) cardigann.Solver {
	if strings.TrimSpace(base) == "" {
		return nil
	}
	return New(base)
}

type cookie struct {
	Name     string  `json:"name"`
	Value    string  `json:"value"`
	Domain   string  `json:"domain,omitempty"`
	Path     string  `json:"path,omitempty"`
	Expires  float64 `json:"expires,omitempty"` // Unix seconds; -1 or 0 for a session cookie
	HTTPOnly bool    `json:"httpOnly,omitempty"`
	Secure   bool    `json:"secure,omitempty"`
}

type request struct {
	Cmd          string            `json:"cmd"`
	URL          string            `json:"url"`
	MaxTimeout   int64             `json:"maxTimeout"`
	PostData     string            `json:"postData,omitempty"`
	Cookies      []cookie          `json:"cookies,omitempty"`
	Proxy        *Proxy            `json:"proxy,omitempty"`
	Certificates []string          `json:"certificates,omitempty"`
	Headers      map[string]string `json:"headers,omitempty"`
}

type answer struct {
	Status   string `json:"status"`
	Message  string `json:"message"`
	Code     string `json:"code"`
	Solution *struct {
		URL       string   `json:"url"`
		Status    int      `json:"status"`
		Response  string   `json:"response"`
		UserAgent string   `json:"userAgent"`
		Cookies   []cookie `json:"cookies"`
	} `json:"solution"`
}

// Solve passes the browser check for req and returns the page. A GET uses request.get, a POST request.post with the
// form as postData (Locksmith sends the form from inside the page that passed the check).
func (c *Client) Solve(ctx context.Context, req cardigann.SolveRequest) (*cardigann.SolveResult, error) {
	body := request{
		Cmd:          "request.get",
		URL:          req.URL,
		MaxTimeout:   solveTimeout.Milliseconds(),
		Proxy:        c.Proxy,
		Certificates: c.Certificates,
		Headers:      c.Headers,
	}
	if req.Method == http.MethodPost {
		body.Cmd = "request.post"
		body.PostData = req.Form.Encode()
	} else if len(req.Form) > 0 {
		u, err := url.Parse(req.URL)
		if err != nil {
			return nil, fmt.Errorf("%w: bad address: %v", ErrUnavailable, err)
		}
		q := u.Query()
		for k, vs := range req.Form {
			for _, v := range vs {
				q.Add(k, v)
			}
		}
		u.RawQuery = q.Encode()
		body.URL = u.String()
	}
	for _, ck := range req.Cookies {
		body.Cookies = append(body.Cookies, cookie{Name: ck.Name, Value: ck.Value, Domain: ck.Domain, Path: ck.Path})
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}

	ctx, cancel := context.WithTimeout(ctx, solveTimeout+overhead)
	defer cancel()
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/v1", bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	hr.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(hr)
	if err != nil {
		if ctx.Err() != nil && errors.Is(ctx.Err(), context.Canceled) {
			return nil, ctx.Err() // the caller gave up; that is not a solver fault
		}
		var ne net.Error
		if !errors.Is(err, context.DeadlineExceeded) && !(errors.As(err, &ne) && ne.Timeout()) {
			return nil, &UnreachableError{Reason: reason(err)} // refused, no such host: Locksmith is down or starting
		}
		return nil, fmt.Errorf("%w: %s", ErrUnavailable, reason(err))
	}
	defer resp.Body.Close()
	var a answer
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(&a); err != nil {
		return nil, fmt.Errorf("%w: unexpected answer (HTTP %d)", ErrUnavailable, resp.StatusCode)
	}
	if a.Status != "ok" || a.Solution == nil {
		msg := strings.TrimSpace(a.Message)
		if msg == "" {
			msg = "no reason given"
		}
		if a.Code == "challenge" {
			return nil, &BlockedError{Reason: msg}
		}
		return nil, fmt.Errorf("%w: %s", ErrUnavailable, msg)
	}

	res := &cardigann.SolveResult{
		Status:    a.Solution.Status,
		URL:       a.Solution.URL,
		Body:      []byte(a.Solution.Response),
		UserAgent: a.Solution.UserAgent,
	}
	for _, ck := range a.Solution.Cookies {
		res.Cookies = append(res.Cookies, toHTTP(ck))
	}
	return res, nil
}

// reason keeps a connection error short and free of the request URL.
func reason(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timed out"
	}
	return err.Error()
}

func toHTTP(c cookie) *http.Cookie {
	out := &http.Cookie{Name: c.Name, Value: c.Value, Domain: c.Domain, Path: c.Path, HttpOnly: c.HTTPOnly, Secure: c.Secure}
	if c.Expires > 0 {
		out.Expires = time.Unix(int64(c.Expires), 0)
	}
	return out
}
