// Package indexers talks to Torznab and Newznab indexers and searches several of them at once.
//
// It is written from the public specifications (the Newznab API documentation and the Torznab 1.3 draft), and from what
// real endpoints return. Nothing in it is copied or translated from another project. A Torznab or Newznab endpoint is
// what Prowlarr, Jackett and most usenet indexers offer, so an indexer added here can be any of those.
package indexers

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Protocols an indexer can speak.
const (
	Torznab = "torznab" // torrents
	Newznab = "newznab" // usenet
)

// ValidProtocol reports whether p is a protocol this package can query.
func ValidProtocol(p string) bool { return p == Torznab || p == Newznab }

// Cardigann is the protocol of an indexer described by a definition (internal/cardigann), not by a Torznab address.
const Cardigann = "cardigann"

// Search modes (the "t" parameter of a request). A plain text search is always "search".
const (
	ModeSearch = "search"
	ModeTV     = "tvsearch"
	ModeMovie  = "movie"
	ModeMusic  = "music"
	ModeBook   = "book"
)

// ValidMode reports whether m is a search mode.
func ValidMode(m string) bool {
	switch m {
	case ModeSearch, ModeTV, ModeMovie, ModeMusic, ModeBook:
		return true
	}
	return false
}

// maxBody bounds what one response may be: a page of results is a few hundred kilobytes.
const maxBody = 16 << 20

// Endpoint is where to reach one indexer.
type Endpoint struct {
	BaseURL  string // the API address the indexer shows, with or without a trailing slash and existing query
	APIKey   string
	Protocol string
}

// ValidateURL checks that raw is an http or https address with a host. It does not contact it.
func ValidateURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return errors.New("the address must start with http:// or https:// and name a host")
	}
	return nil
}

// Client sends the requests. The zero value is not usable: call New.
type Client struct {
	http      *http.Client
	userAgent string
}

// New returns a client. userAgent names Castrarium to the indexers; timeout bounds one request (0 means 30 seconds).
func New(userAgent string, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &Client{http: &http.Client{Timeout: timeout}, userAgent: userAgent}
}

// Mode describes one search mode an indexer offers.
type Mode struct {
	Available bool     `json:"available"`
	Params    []string `json:"params"` // the query parameters it accepts, for example "q", "season", "imdbid"
}

// Supports reports whether the mode accepts the parameter.
func (m Mode) Supports(param string) bool {
	for _, p := range m.Params {
		if p == param {
			return true
		}
	}
	return false
}

// Category is one entry of an indexer's category list. Sub-categories are flattened with Parent set.
type Category struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Parent int    `json:"parent,omitempty"`
}

// Caps is what an indexer says it can do (the answer to t=caps).
type Caps struct {
	Title      string          `json:"title"`
	Modes      map[string]Mode `json:"modes"`
	Categories []Category      `json:"categories"`
}

// Has reports whether the indexer offers the mode.
func (c Caps) Has(mode string) bool { return c.Modes[mode].Available }

type xmlCaps struct {
	Server struct {
		Title string `xml:"title,attr"`
	} `xml:"server"`
	Searching struct {
		Items []xmlSearching `xml:",any"`
	} `xml:"searching"`
	Categories struct {
		Cats []xmlCategory `xml:"category"`
	} `xml:"categories"`
}

type xmlSearching struct {
	XMLName   xml.Name
	Available string `xml:"available,attr"`
	Supported string `xml:"supportedParams,attr"`
}

type xmlCategory struct {
	ID   string        `xml:"id,attr"`
	Name string        `xml:"name,attr"`
	Subs []xmlCategory `xml:"subcat"`
}

type xmlError struct {
	Code        string `xml:"code,attr"`
	Description string `xml:"description,attr"`
}

// modeOf maps the element names of a caps document to the "t" values.
var modeOf = map[string]string{
	"search": ModeSearch, "tv-search": ModeTV, "movie-search": ModeMovie, "music-search": ModeMusic, "book-search": ModeBook,
}

// request builds the URL of a call: the address the user gave, plus t, apikey and the parameters.
func (e Endpoint) request(params url.Values) (string, error) {
	u, err := url.Parse(strings.TrimSpace(e.BaseURL))
	if err != nil || u.Host == "" {
		return "", errors.New("the indexer address is not valid")
	}
	q := u.Query()
	for k, vs := range params {
		q[k] = vs
	}
	if e.APIKey != "" {
		q.Set("apikey", e.APIKey)
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// get fetches a URL and returns the body, or an error that says what went wrong without repeating the address (it
// contains the API key).
func (c *Client) get(ctx context.Context, target string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, errors.New("the indexer address is not valid")
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/rss+xml, application/xml, text/xml;q=0.9, */*;q=0.5")
	resp, err := c.http.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // drop the URL: it carries the API key
		}
		return nil, fmt.Errorf("could not reach the indexer: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, fmt.Errorf("could not read the indexer's answer: %v", err)
	}
	if len(body) > maxBody {
		return nil, errors.New("the indexer's answer is too large")
	}
	// Torznab reports errors as an <error> element, usually with HTTP 200 but sometimes with 4xx, so read the body first.
	if perr := parseError(body); perr != nil {
		return nil, perr
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the indexer answered HTTP %d", resp.StatusCode)
	}
	return body, nil
}

// parseError returns the indexer's own error, when the document is an <error> element.
func parseError(body []byte) error {
	dec := xml.NewDecoder(strings.NewReader(string(body)))
	for {
		tok, err := dec.Token()
		if err != nil {
			return nil
		}
		if se, ok := tok.(xml.StartElement); ok {
			if se.Name.Local != "error" {
				return nil
			}
			var e xmlError
			for _, a := range se.Attr {
				switch a.Name.Local {
				case "code":
					e.Code = a.Value
				case "description":
					e.Description = a.Value
				}
			}
			switch {
			case e.Description != "" && e.Code != "":
				return fmt.Errorf("the indexer said: %s (code %s)", e.Description, e.Code)
			case e.Description != "":
				return fmt.Errorf("the indexer said: %s", e.Description)
			}
			return errors.New("the indexer returned an error")
		}
	}
}

// looksLikeHTML reports whether a body is a web page (a wrong address often lands on one).
func looksLikeHTML(body []byte) bool {
	s := strings.ToLower(strings.TrimSpace(string(body[:min(len(body), 512)])))
	return strings.HasPrefix(s, "<!doctype html") || strings.HasPrefix(s, "<html")
}

// Caps asks the indexer what it can do. It is also the connection test: a wrong key or address fails here.
func (c *Client) Caps(ctx context.Context, e Endpoint) (Caps, error) {
	target, err := e.request(url.Values{"t": {"caps"}})
	if err != nil {
		return Caps{}, err
	}
	body, err := c.get(ctx, target)
	if err != nil {
		return Caps{}, err
	}
	if looksLikeHTML(body) {
		return Caps{}, errors.New("the address returned a web page, not a Torznab or Newznab API: check the address")
	}
	var doc xmlCaps
	if err := xml.Unmarshal(body, &doc); err != nil {
		return Caps{}, errors.New("the indexer's answer is not a Torznab or Newznab caps document")
	}
	caps := Caps{Title: doc.Server.Title, Modes: map[string]Mode{}, Categories: []Category{}}
	for _, it := range doc.Searching.Items {
		mode, ok := modeOf[it.XMLName.Local]
		if !ok {
			continue
		}
		m := Mode{Available: strings.EqualFold(it.Available, "yes"), Params: []string{}}
		for _, p := range strings.Split(it.Supported, ",") {
			if p = strings.TrimSpace(p); p != "" {
				m.Params = append(m.Params, p)
			}
		}
		caps.Modes[mode] = m
	}
	if len(caps.Modes) == 0 {
		return Caps{}, errors.New("the indexer's answer is not a Torznab or Newznab caps document")
	}
	for _, cat := range doc.Categories.Cats {
		if id, err := strconv.Atoi(cat.ID); err == nil {
			caps.Categories = append(caps.Categories, Category{ID: id, Name: cat.Name})
			for _, sub := range cat.Subs {
				if sid, err := strconv.Atoi(sub.ID); err == nil {
					caps.Categories = append(caps.Categories, Category{ID: sid, Name: sub.Name, Parent: id})
				}
			}
		}
	}
	return caps, nil
}
