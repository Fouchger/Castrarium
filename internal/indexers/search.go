package indexers

import (
	"context"
	"encoding/xml"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ErrNotSearchable is returned when an indexer cannot answer the query at all: it takes none of the ids given and there is no
// text. It says nothing about the indexer's health.
var ErrNotSearchable = errors.New("this indexer cannot search for that: it takes none of the ids given and there is no text")

// Query is what to look for. Fill only what you know: the text, or the ids, or both.
type Query struct {
	Mode       string // one of the Mode constants; empty means ModeSearch
	Text       string // free text (the "q" parameter)
	Categories []int
	Limit      int // results per indexer; 0 means 100

	// ids, used only when the indexer says it accepts them
	IMDbID string // with or without the "tt"
	TMDbID int
	TVDbID int

	Season, Episode int // tv
	Year            int // movie
	Artist, Album   string
}

// Result is one release an indexer offers.
type Result struct {
	Title       string    `json:"title"`
	GUID        string    `json:"guid"`
	IndexerID   int64     `json:"indexerId"`
	Indexer     string    `json:"indexer"`
	Protocol    string    `json:"protocol"`
	Size        int64     `json:"size"`
	PublishDate time.Time `json:"publishDate"`
	Categories  []int     `json:"categories"`
	Seeders     int       `json:"seeders"`
	Peers       int       `json:"peers"`
	Grabs       int       `json:"grabs"`
	InfoHash    string    `json:"infoHash,omitempty"`
	MagnetURL   string    `json:"magnetUrl,omitempty"`
	InfoURL     string    `json:"infoUrl,omitempty"`
	// Freeleech is true when the indexer says a download does not count against the ratio.
	Freeleech bool `json:"freeleech"`
	// DownloadURL is where the release is fetched from. It contains the indexer's API key, so it is never sent to the
	// browser: the download step (a later change) uses it on the server.
	DownloadURL string `json:"-"`
}

type xmlFeed struct {
	Channel struct {
		Items []xmlItem `xml:"item"`
	} `xml:"channel"`
}

type xmlItem struct {
	Title      string   `xml:"title"`
	GUID       string   `xml:"guid"`
	Link       string   `xml:"link"`
	Comments   string   `xml:"comments"`
	PubDate    string   `xml:"pubDate"`
	Size       string   `xml:"size"`
	Categories []string `xml:"category"`
	Enclosure  struct {
		URL    string `xml:"url,attr"`
		Length string `xml:"length,attr"`
	} `xml:"enclosure"`
	// <torznab:attr name="seeders" value="12"/> and <newznab:attr .../>: the namespace prefix is ignored on purpose.
	Attrs []struct {
		Name  string `xml:"name,attr"`
		Value string `xml:"value,attr"`
	} `xml:"attr"`
}

// dates an indexer may use for pubDate
var dateLayouts = []string{time.RFC1123Z, time.RFC1123, time.RFC822Z, time.RFC822, time.RFC3339, "Mon, 02 Jan 2006 15:04:05 -0700 (MST)"}

func parseDate(s string) time.Time {
	s = strings.TrimSpace(s)
	for _, l := range dateLayouts {
		if t, err := time.Parse(l, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

func atoi64(s string) int64 { n, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64); return n }

// parseResults reads a search response. It skips items without a title, and gives each result what the item offers.
func parseResults(body []byte, ix Endpoint) ([]Result, error) {
	var feed xmlFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		if looksLikeHTML(body) {
			return nil, errors.New("the address returned a web page, not a Torznab or Newznab API: check the address")
		}
		return nil, errors.New("the indexer's answer is not a search result feed")
	}
	out := make([]Result, 0, len(feed.Channel.Items))
	for _, it := range feed.Channel.Items {
		title := strings.TrimSpace(it.Title)
		if title == "" {
			continue
		}
		r := Result{
			Title: title, GUID: strings.TrimSpace(it.GUID), Protocol: ix.Protocol, InfoURL: strings.TrimSpace(it.Comments),
			PublishDate: parseDate(it.PubDate), DownloadURL: strings.TrimSpace(it.Enclosure.URL),
		}
		if r.DownloadURL == "" {
			r.DownloadURL = strings.TrimSpace(it.Link)
		}
		r.Size = atoi64(it.Size)
		if r.Size == 0 {
			r.Size = atoi64(it.Enclosure.Length)
		}
		var peers, seeders int
		var havePeers bool
		dl := -1.0
		for _, a := range it.Attrs {
			switch a.Name {
			case "size":
				if n := atoi64(a.Value); n > 0 {
					r.Size = n
				}
			case "seeders":
				seeders = int(atoi64(a.Value))
				r.Seeders = seeders
			case "peers":
				peers, havePeers = int(atoi64(a.Value)), true
			case "grabs":
				r.Grabs = int(atoi64(a.Value))
			case "infohash":
				r.InfoHash = strings.ToLower(strings.TrimSpace(a.Value))
			case "magneturl":
				r.MagnetURL = strings.TrimSpace(a.Value)
			case "category":
				if n, err := strconv.Atoi(strings.TrimSpace(a.Value)); err == nil {
					r.Categories = append(r.Categories, n)
				}
			case "downloadvolumefactor":
				if f, err := strconv.ParseFloat(strings.TrimSpace(a.Value), 64); err == nil {
					dl = f
				}
			}
		}
		// Torznab's "peers" counts seeders and leechers together; a feed that gives none has peers = seeders.
		r.Peers = seeders
		if havePeers && peers > seeders {
			r.Peers = peers
		}
		r.Freeleech = dl == 0
		if len(r.Categories) == 0 {
			for _, c := range it.Categories {
				if n, err := strconv.Atoi(strings.TrimSpace(c)); err == nil {
					r.Categories = append(r.Categories, n)
				}
			}
		}
		if r.GUID == "" {
			r.GUID = r.DownloadURL
		}
		for _, cand := range []string{r.DownloadURL, strings.TrimSpace(it.Link)} {
			if r.MagnetURL == "" && strings.HasPrefix(cand, "magnet:") {
				r.MagnetURL = cand
			}
		}
		out = append(out, r)
	}
	return out, nil
}

// params turns a query into request parameters for one indexer, sending an id only when the indexer accepts it. It
// reports whether the query can be answered at all: an id-only query needs an indexer that takes one of the ids.
func (q Query) params(caps Caps) (mode string, v url.Values, ok bool) {
	mode = q.Mode
	if mode == "" {
		mode = ModeSearch
	}
	// An indexer without the wanted mode gets a plain text search instead, when there is text.
	if mode != ModeSearch && !caps.Has(mode) {
		if q.Text == "" {
			return mode, nil, false
		}
		mode = ModeSearch
	}
	m := caps.Modes[mode]
	v = url.Values{"t": {mode}}
	limit := q.Limit
	if limit <= 0 {
		limit = 100
	}
	v.Set("limit", strconv.Itoa(limit))
	if q.Text != "" {
		v.Set("q", q.Text)
	}
	usedID := false
	addID := func(param, val string) {
		if val != "" && val != "0" && m.Supports(param) {
			v.Set(param, val)
			usedID = true
		}
	}
	if mode != ModeSearch {
		addID("imdbid", strings.TrimPrefix(strings.ToLower(strings.TrimSpace(q.IMDbID)), "tt"))
		addID("tmdbid", strconv.Itoa(q.TMDbID))
		addID("tvdbid", strconv.Itoa(q.TVDbID))
		if q.Season > 0 && m.Supports("season") {
			v.Set("season", strconv.Itoa(q.Season))
		}
		if q.Episode > 0 && m.Supports("ep") {
			v.Set("ep", strconv.Itoa(q.Episode))
		}
		if q.Year > 0 && m.Supports("year") {
			v.Set("year", strconv.Itoa(q.Year))
		}
		if q.Artist != "" && m.Supports("artist") {
			v.Set("artist", q.Artist)
		}
		if q.Album != "" && m.Supports("album") {
			v.Set("album", q.Album)
		}
	}
	if len(q.Categories) > 0 {
		ids := make([]string, len(q.Categories))
		for i, c := range q.Categories {
			ids[i] = strconv.Itoa(c)
		}
		v.Set("cat", strings.Join(ids, ","))
	}
	// With no text, no id the indexer takes, and no artist/album, there is nothing to search for; a bare search lists the
	// newest releases, which is what the empty-text case of ModeSearch means.
	if q.Text == "" && !usedID && mode != ModeSearch && v.Get("artist") == "" && v.Get("album") == "" {
		return mode, nil, false
	}
	return mode, v, true
}

// Search runs the query against one indexer. caps is what Caps returned for it (zero value when unknown: then only a
// plain text search is sent).
func (c *Client) Search(ctx context.Context, e Endpoint, caps Caps, q Query) ([]Result, error) {
	if caps.Modes == nil {
		caps.Modes = map[string]Mode{ModeSearch: {Available: true, Params: []string{"q"}}}
	}
	_, params, ok := q.params(caps)
	if !ok {
		return nil, ErrNotSearchable
	}
	target, err := e.request(params)
	if err != nil {
		return nil, err
	}
	body, err := c.get(ctx, target)
	if err != nil {
		return nil, err
	}
	return parseResults(body, e)
}
