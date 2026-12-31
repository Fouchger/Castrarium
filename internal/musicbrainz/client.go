// Package musicbrainz is a small client for the MusicBrainz web service (WS/2, JSON). It needs no key. The service
// allows one request a second, so every call goes through one limiter, and answers are cached for a while.
// Cover art is fetched in cover.go.
package musicbrainz

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"castrarium/internal/httpx"
)

const DefaultBaseURL = "https://musicbrainz.org/ws/2"

// ErrNotFound is returned when MusicBrainz answers 404 or the artist or album has no usable data.
var ErrNotFound = errors.New("musicbrainz: not found")

const uuid = `[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`

// getPaths is every path Get will call. The list is closed on purpose: ids come from request input.
var getPaths = regexp.MustCompile(`^/(artist|release-group|release)(/` + uuid + `)?$`)

// IsMBID reports whether s is a MusicBrainz id.
func IsMBID(s string) bool { return mbidRe.MatchString(s) }

var mbidRe = regexp.MustCompile(`^` + uuid + `$`)

type cacheEntry struct {
	body []byte
	at   time.Time
}

type Client struct {
	base string
	ua   string
	hc   *http.Client

	// CoverBase is the Cover Art Archive's address; empty means the public one (tests point it at a stub).
	CoverBase string
	coverHC   *http.Client

	// Interval is the least time between two requests; the service asks for one a second. Tests set it to 0.
	Interval time.Duration
	// RetryWait is how long to wait before the first retry after a 429 or 503; each further retry waits longer (up to three retries).
	RetryWait time.Duration
	// PageSize is how many release groups one browse request asks for (the service allows up to 100).
	PageSize int
	// CacheTTL is how long an answer is kept; 0 means 15 minutes.
	CacheTTL time.Duration

	mu    sync.Mutex
	next  time.Time
	cache map[string]cacheEntry
}

// New returns a client. baseURL may be empty for the public service; version goes into the User-Agent, which
// carries no personal data.
func New(baseURL, version string) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	if version == "" {
		version = "dev"
	}
	return &Client{
		base:      strings.TrimRight(baseURL, "/"),
		ua:        "Castrarium/" + version + " ( https://github.com/Fouchger/Castrarium )",
		hc:        httpx.New(20 * time.Second),
		Interval:  1100 * time.Millisecond,
		RetryWait: 3 * time.Second,
		PageSize:  100,
		cache:     map[string]cacheEntry{},
	}
}

func (c *Client) wait(ctx context.Context) error {
	if c.Interval <= 0 {
		return ctx.Err()
	}
	c.mu.Lock()
	now := time.Now()
	at := c.next
	if at.Before(now) {
		at = now
	}
	c.next = at.Add(c.Interval)
	c.mu.Unlock()
	if d := time.Until(at); d > 0 {
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-t.C:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return ctx.Err()
}

type freshKey struct{}

// Fresh returns a context whose requests skip the cache (a refresh wants what MusicBrainz says now); the answers are still stored.
func Fresh(ctx context.Context) context.Context { return context.WithValue(ctx, freshKey{}, true) }

// Get calls a whitelisted path and returns the JSON body.
func (c *Client) Get(ctx context.Context, path string, q url.Values) ([]byte, error) {
	if !getPaths.MatchString(path) {
		return nil, errors.New("musicbrainz: path not allowed")
	}
	q = cloneValues(q)
	q.Set("fmt", "json")
	key := path + "?" + encodeQuery(q)
	ttl := c.CacheTTL
	if ttl == 0 {
		ttl = 15 * time.Minute
	}
	if ctx.Value(freshKey{}) == nil {
		c.mu.Lock()
		if e, ok := c.cache[key]; ok && time.Since(e.at) < ttl {
			c.mu.Unlock()
			return e.body, nil
		}
		c.mu.Unlock()
	}
	var body []byte
	for attempt := 0; ; attempt++ {
		if err := c.wait(ctx); err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+key, nil)
		if err != nil {
			return nil, errors.New("musicbrainz: bad request")
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", c.ua)
		resp, err := c.hc.Do(req)
		if err != nil {
			var ue *url.Error
			if errors.As(err, &ue) {
				err = ue.Err
			}
			return nil, fmt.Errorf("musicbrainz request: %w", err)
		}
		code := resp.StatusCode
		if code == http.StatusOK {
			body, err = io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		}
		resp.Body.Close()
		switch {
		case code == http.StatusOK:
			if err != nil {
				return nil, err
			}
		case code == http.StatusNotFound:
			return nil, ErrNotFound
		case (code == http.StatusTooManyRequests || code == http.StatusServiceUnavailable) && attempt < 3:
			select {
			case <-time.After(c.RetryWait * time.Duration(attempt+1)):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			continue
		default:
			return nil, fmt.Errorf("musicbrainz: unexpected status %d", code)
		}
		break
	}
	c.mu.Lock()
	if len(c.cache) > 400 {
		c.cache = map[string]cacheEntry{}
	}
	c.cache[key] = cacheEntry{body: body, at: time.Now()}
	c.mu.Unlock()
	return body, nil
}

// encodeQuery encodes the query the way MusicBrainz reads it: its "inc" list is joined with a literal "+", which
// url.Values.Encode would turn into %2B.
func encodeQuery(q url.Values) string {
	inc := q.Get("inc")
	if inc == "" {
		return q.Encode()
	}
	rest := cloneValues(q)
	rest.Del("inc")
	parts := strings.Split(strings.NewReplacer(" ", "+").Replace(inc), "+")
	for i, p := range parts {
		parts[i] = url.QueryEscape(p)
	}
	out := "inc=" + strings.Join(parts, "+")
	if e := rest.Encode(); e != "" {
		out += "&" + e
	}
	return out
}

func cloneValues(q url.Values) url.Values {
	o := url.Values{}
	for k, v := range q {
		o[k] = append([]string(nil), v...)
	}
	return o
}

// ---- artists ----

type Artist struct {
	MBID           string
	Name           string
	SortName       string
	Disambiguation string
	Type           string
	Country        string
	Overview       string
	BeginYear      int
	EndYear        int
	Ended          bool
	Genres         []string
	Rating         float64 // 0-5 on MusicBrainz, stored as 0-10
	Votes          int
	Score          int // search relevance, 0-100
}

type artistJSON struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	SortName       string `json:"sort-name"`
	Disambiguation string `json:"disambiguation"`
	Type           string `json:"type"`
	Country        string `json:"country"`
	Annotation     string `json:"annotation"`
	Score          int    `json:"score"`
	LifeSpan       struct {
		Begin string `json:"begin"`
		End   string `json:"end"`
		Ended bool   `json:"ended"`
	} `json:"life-span"`
	Genres []struct {
		Name  string `json:"name"`
		Count int    `json:"count"`
	} `json:"genres"`
	Rating struct {
		Value *float64 `json:"value"`
		Votes int      `json:"votes-count"`
	} `json:"rating"`
	Area *struct {
		ISO []string `json:"iso-3166-1-codes"`
	} `json:"area"`
}

func year(s string) int {
	if len(s) >= 4 {
		if n, err := strconv.Atoi(s[:4]); err == nil {
			return n
		}
	}
	return 0
}

func (a artistJSON) artist() Artist {
	o := Artist{MBID: a.ID, Name: a.Name, SortName: a.SortName, Disambiguation: a.Disambiguation, Type: a.Type, Country: a.Country,
		Overview: strings.TrimSpace(a.Annotation), BeginYear: year(a.LifeSpan.Begin), EndYear: year(a.LifeSpan.End), Ended: a.LifeSpan.Ended,
		Votes: a.Rating.Votes, Score: a.Score, Genres: []string{}}
	if o.Country == "" && a.Area != nil && len(a.Area.ISO) > 0 {
		o.Country = a.Area.ISO[0]
	}
	if a.Rating.Value != nil {
		o.Rating = *a.Rating.Value * 2
	}
	sort.SliceStable(a.Genres, func(i, j int) bool { return a.Genres[i].Count > a.Genres[j].Count })
	for i, g := range a.Genres {
		if i == 5 {
			break
		}
		o.Genres = append(o.Genres, titleCase(g.Name))
	}
	return o
}

func titleCase(s string) string {
	parts := strings.Fields(s)
	for i, p := range parts {
		parts[i] = strings.ToUpper(p[:1]) + p[1:]
	}
	return strings.Join(parts, " ")
}

// SearchArtists finds up to eight artists for a name.
func (c *Client) SearchArtists(ctx context.Context, term string) ([]Artist, error) {
	b, err := c.Get(ctx, "/artist", url.Values{"query": {term}, "limit": {"8"}})
	if err != nil {
		return nil, err
	}
	var r struct {
		Artists []artistJSON `json:"artists"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	out := make([]Artist, 0, len(r.Artists))
	for _, a := range r.Artists {
		if IsMBID(a.ID) && a.Name != "" {
			out = append(out, a.artist())
		}
	}
	return out, nil
}

// Artist reads one artist.
func (c *Client) Artist(ctx context.Context, mbid string) (Artist, error) {
	if !IsMBID(mbid) {
		return Artist{}, ErrNotFound
	}
	b, err := c.Get(ctx, "/artist/"+mbid, url.Values{"inc": {"genres+ratings+annotation"}})
	if err != nil {
		return Artist{}, err
	}
	var a artistJSON
	if err := json.Unmarshal(b, &a); err != nil {
		return Artist{}, err
	}
	if !IsMBID(a.ID) || a.Name == "" {
		return Artist{}, ErrNotFound
	}
	return a.artist(), nil
}

// ---- release groups (albums) ----

type ReleaseGroup struct {
	MBID           string
	Title          string
	PrimaryType    string
	SecondaryTypes []string
	Date           *time.Time // first release date; a partial date counts as its first day
	Rating         float64    // 0-10
	Votes          int
	Genres         []string
}

type rgJSON struct {
	ID               string   `json:"id"`
	Title            string   `json:"title"`
	PrimaryType      string   `json:"primary-type"`
	SecondaryTypes   []string `json:"secondary-types"`
	FirstReleaseDate string   `json:"first-release-date"`
	Genres           []struct {
		Name  string `json:"name"`
		Count int    `json:"count"`
	} `json:"genres"`
	Rating struct {
		Value *float64 `json:"value"`
		Votes int      `json:"votes-count"`
	} `json:"rating"`
}

// ParseDate reads "2014-05-19", "2014-05" or "2014" as a date.
func ParseDate(s string) *time.Time {
	for _, l := range []string{"2006-01-02", "2006-01", "2006"} {
		if len(s) == len(l) {
			if t, err := time.Parse(l, s); err == nil {
				return &t
			}
		}
	}
	return nil
}

// ReleaseGroups lists every release group of an artist, all pages.
func (c *Client) ReleaseGroups(ctx context.Context, artistMBID string) ([]ReleaseGroup, error) {
	if !IsMBID(artistMBID) {
		return nil, ErrNotFound
	}
	size := c.PageSize
	if size < 1 || size > 100 {
		size = 100
	}
	var out []ReleaseGroup
	for offset, pages := 0, 0; pages < 20; pages++ {
		b, err := c.Get(ctx, "/release-group", url.Values{"artist": {artistMBID}, "inc": {"genres+ratings"}, "limit": {strconv.Itoa(size)}, "offset": {strconv.Itoa(offset)}})
		if err != nil {
			return nil, err
		}
		var r struct {
			Count  int      `json:"release-group-count"`
			Groups []rgJSON `json:"release-groups"`
		}
		if err := json.Unmarshal(b, &r); err != nil {
			return nil, err
		}
		for _, g := range r.Groups {
			if !IsMBID(g.ID) || g.Title == "" {
				continue
			}
			rg := ReleaseGroup{MBID: g.ID, Title: g.Title, PrimaryType: g.PrimaryType, SecondaryTypes: g.SecondaryTypes, Date: ParseDate(g.FirstReleaseDate),
				Votes: g.Rating.Votes, Genres: []string{}}
			if rg.SecondaryTypes == nil {
				rg.SecondaryTypes = []string{}
			}
			if g.Rating.Value != nil {
				rg.Rating = *g.Rating.Value * 2
			}
			sort.SliceStable(g.Genres, func(i, j int) bool { return g.Genres[i].Count > g.Genres[j].Count })
			for i, x := range g.Genres {
				if i == 3 {
					break
				}
				rg.Genres = append(rg.Genres, titleCase(x.Name))
			}
			out = append(out, rg)
		}
		offset += len(r.Groups)
		if len(r.Groups) == 0 || offset >= r.Count {
			break
		}
	}
	return out, nil
}

// ---- tracklists ----

type Track struct {
	MBID       string
	Disc       int
	Number     int
	Title      string
	DurationMs int
}

type releaseBrief struct {
	ID    string `json:"id"`
	Date  string `json:"date"`
	Media []struct {
		TrackCount int `json:"track-count"`
	} `json:"media"`
}

func (r releaseBrief) tracks() (n int) {
	for _, m := range r.Media {
		n += m.TrackCount
	}
	return
}

// pickRelease chooses the release whose tracklist stands for the album: the earliest dated one, the one with
// most tracks when dates tie. Releases without a date come last.
func pickRelease(rs []releaseBrief) (releaseBrief, bool) {
	best, found := releaseBrief{}, false
	for _, r := range rs {
		if !IsMBID(r.ID) {
			continue
		}
		if !found {
			best, found = r, true
			continue
		}
		bd, rd := ParseDate(best.Date), ParseDate(r.Date)
		switch {
		case rd != nil && (bd == nil || rd.Before(*bd)):
			best = r
		case (rd == nil) == (bd == nil) && (rd == nil || rd.Equal(*bd)) && r.tracks() > best.tracks():
			best = r
		}
	}
	return best, found
}

// Tracklist reads the tracks of a release group, from its earliest official release (any release when none is
// official). It returns no tracks when the release group has no release.
func (c *Client) Tracklist(ctx context.Context, rgMBID string) ([]Track, error) {
	if !IsMBID(rgMBID) {
		return nil, ErrNotFound
	}
	var pick releaseBrief
	var found bool
	for _, status := range []string{"official", ""} {
		q := url.Values{"release-group": {rgMBID}, "inc": {"media"}, "limit": {"100"}}
		if status != "" {
			q.Set("status", status)
		}
		b, err := c.Get(ctx, "/release", q)
		if err != nil {
			return nil, err
		}
		var r struct {
			Releases []releaseBrief `json:"releases"`
		}
		if err := json.Unmarshal(b, &r); err != nil {
			return nil, err
		}
		if pick, found = pickRelease(r.Releases); found {
			break
		}
	}
	if !found {
		return nil, nil
	}
	b, err := c.Get(ctx, "/release/"+pick.ID, url.Values{"inc": {"recordings"}})
	if err != nil {
		return nil, err
	}
	var rel struct {
		Media []struct {
			Position int `json:"position"`
			Tracks   []struct {
				Position  int    `json:"position"`
				Title     string `json:"title"`
				Length    *int   `json:"length"`
				Recording struct {
					ID     string `json:"id"`
					Length *int   `json:"length"`
				} `json:"recording"`
			} `json:"tracks"`
		} `json:"media"`
	}
	if err := json.Unmarshal(b, &rel); err != nil {
		return nil, err
	}
	var out []Track
	for i, m := range rel.Media {
		disc := m.Position
		if disc < 1 {
			disc = i + 1
		}
		for j, t := range m.Tracks {
			n := t.Position
			if n < 1 {
				n = j + 1
			}
			d := 0
			switch {
			case t.Length != nil:
				d = *t.Length
			case t.Recording.Length != nil:
				d = *t.Recording.Length
			}
			out = append(out, Track{MBID: t.Recording.ID, Disc: disc, Number: n, Title: t.Title, DurationMs: d})
		}
	}
	return out, nil
}
