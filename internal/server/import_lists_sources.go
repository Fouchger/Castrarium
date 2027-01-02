package server

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"castrarium/internal/httpx"
	"castrarium/internal/plex"
)

// The sources of Import Lists (issue #448). A source turns its settings into titles; a title carries a TMDb id, or an IMDb id
// that is looked up on TMDb. Sources that need a sign-in with a third party (Trakt, Simkl, AniList, MyAnimeList, TMDb account
// lists) are not here yet. Radarr and Sonarr are never sources.

type listTitle struct {
	TMDB  int64
	TVDB  int64
	IMDB  string
	Title string
	Year  int
}

type sourceField struct {
	Key   string   `json:"key"`
	Label string   `json:"label"`
	Kind  string   `json:"kind"` // text, number, select
	Hint  string   `json:"hint,omitempty"`
	Opts  []string `json:"options,omitempty"`
}

type listSource struct {
	ID     string        `json:"id"`
	Name   string        `json:"name"`
	Media  []string      `json:"mediaTypes"` // which targets it can serve
	Fields []sourceField `json:"fields"`
}

var popularPresets = []string{"popular", "top_rated", "upcoming", "now_playing", "on_the_air", "airing_today", "trending_week"}

var listSources = []listSource{
	{"tmdbList", "TMDb List", []string{"movie", "tv"}, []sourceField{{Key: "listId", Label: "List ID", Kind: "number", Hint: "The number in the list's address on themoviedb.org"}}},
	{"tmdbPopular", "TMDb Discover", []string{"movie", "tv"}, []sourceField{{Key: "preset", Label: "Preset", Kind: "select", Opts: popularPresets, Hint: "Upcoming and Now Playing are for movies; On the Air and Airing Today for series"}}},
	{"tmdbPerson", "TMDb Person", []string{"movie", "tv"}, []sourceField{{Key: "personId", Label: "Person ID", Kind: "number"}}},
	{"tmdbCompany", "TMDb Company", []string{"movie"}, []sourceField{{Key: "companyId", Label: "Company ID", Kind: "number"}}},
	{"tmdbKeyword", "TMDb Keyword", []string{"movie", "tv"}, []sourceField{{Key: "keywordId", Label: "Keyword ID", Kind: "number"}}},
	{"plexWatchlist", "Plex Watchlist", []string{"movie", "tv"}, []sourceField{}},
	{"plexRss", "Plex Watchlist RSS", []string{"movie", "tv"}, []sourceField{{Key: "url", Label: "RSS URL", Kind: "text", Hint: "The RSS address Plex gives for the watchlist"}}},
	{"rss", "RSS List", []string{"movie", "tv"}, []sourceField{{Key: "url", Label: "RSS URL", Kind: "text", Hint: "A feed whose items name IMDb ids (tt1234567) or have a TMDb link"}}},
	{"customList", "Custom List", []string{"movie", "tv"}, []sourceField{{Key: "url", Label: "URL", Kind: "text", Hint: "JSON: a list of {\"tmdbId\": 1} or {\"imdbId\": \"tt1\"} (or plain ids)"}}},
	{"imdbList", "IMDb List", []string{"movie", "tv"}, []sourceField{{Key: "listId", Label: "List ID", Kind: "text", Hint: "ls followed by digits, a public list"}}},
	{"stevenlu", "StevenLu Popular Movies", []string{"movie"}, []sourceField{}},
}

func presetFor(media, p string) bool {
	switch p {
	case "popular", "top_rated", "trending_week":
		return true
	case "upcoming", "now_playing":
		return media == "movie"
	case "on_the_air", "airing_today":
		return media == "tv"
	}
	return false
}

func sourceByID(id string) *listSource {
	for i := range listSources {
		if listSources[i].ID == id {
			return &listSources[i]
		}
	}
	return nil
}

// endpoints can be pointed elsewhere by tests.
var (
	imdbBase     = "https://www.imdb.com"
	stevenluURL  = "https://popular-movies-data.stevenlu.com/movies.json"
	listHTTP     = httpx.NewAPI
	maxListBytes = int64(5 << 20)
)

func httpGetList(ctx context.Context, rawURL string) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("the address is not a web address")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errors.New("the address is not valid")
	}
	req.Header.Set("User-Agent", "Castrarium")
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	resp, err := listHTTP().Do(req.WithContext(ctx))
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, fmt.Errorf("the list could not be read: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the list answered with status %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxListBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > maxListBytes {
		return nil, errors.New("the list is larger than 5 MB")
	}
	return b, nil
}

var reIMDB = regexp.MustCompile(`\btt\d{7,10}\b`)
var reTMDBLink = regexp.MustCompile(`themoviedb\.org/(movie|tv)/(\d+)`)

func cfgString(cfg map[string]any, k string) string {
	switch v := cfg[k].(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		return strconv.FormatInt(int64(v), 10)
	}
	return ""
}

func cfgInt(cfg map[string]any, k string) int64 {
	n, _ := strconv.ParseInt(cfgString(cfg, k), 10, 64)
	return n
}

// fetchList reads the titles of a list. plexToken is the owner's Plex token for a Plex Watchlist.
func (d *discoverAPI) fetchList(ctx context.Context, l importList, plexToken string, pc *plex.TV) ([]listTitle, error) {
	cfg := l.Config
	tv := l.Media == "tv"
	switch l.Source {
	case "tmdbList":
		id := cfgInt(cfg, "listId")
		if id <= 0 {
			return nil, errors.New("the list needs a list ID")
		}
		return d.tmdbPages(ctx, fmt.Sprintf("/list/%d", id), nil, l.Media, 3)
	case "tmdbPopular":
		p := cfgString(cfg, "preset")
		if !presetFor(l.Media, p) {
			return nil, errors.New("choose a preset for " + map[bool]string{true: "series", false: "movies"}[tv])
		}
		if p == "trending_week" {
			return d.tmdbPages(ctx, "/trending/"+l.Media+"/week", nil, l.Media, 2)
		}
		return d.tmdbPages(ctx, "/"+l.Media+"/"+p, nil, l.Media, 3)
	case "tmdbPerson":
		id := cfgInt(cfg, "personId")
		if id <= 0 {
			return nil, errors.New("the list needs a person ID")
		}
		b, err := d.tm.Get(ctx, fmt.Sprintf("/person/%d/combined_credits", id), nil)
		if err != nil {
			return nil, tmdbErr(err)
		}
		var body struct {
			Cast []tmdbItem `json:"cast"`
			Crew []tmdbItem `json:"crew"`
		}
		if json.Unmarshal(b, &body) != nil {
			return nil, errors.New("TMDb gave an answer that could not be read")
		}
		return titlesOf(append(body.Cast, body.Crew...), l.Media), nil
	case "tmdbCompany":
		id := cfgInt(cfg, "companyId")
		if id <= 0 || tv {
			return nil, errors.New("the list needs a company ID (movies only)")
		}
		return d.tmdbPages(ctx, "/discover/movie", url.Values{"with_companies": {strconv.FormatInt(id, 10)}, "sort_by": {"popularity.desc"}}, l.Media, 3)
	case "tmdbKeyword":
		id := cfgInt(cfg, "keywordId")
		if id <= 0 {
			return nil, errors.New("the list needs a keyword ID")
		}
		return d.tmdbPages(ctx, "/discover/"+l.Media, url.Values{"with_keywords": {strconv.FormatInt(id, 10)}, "sort_by": {"popularity.desc"}}, l.Media, 3)
	case "plexWatchlist":
		if plexToken == "" || pc == nil {
			return nil, errors.New("the owner of the list has not linked a Plex account")
		}
		items, err := pc.Watchlist(ctx, plexToken, 50)
		if err != nil {
			return nil, errors.New("the Plex watchlist could not be read")
		}
		var out []listTitle
		for _, it := range items {
			if it.Kind == l.Media && (it.TMDB > 0 || it.TVDB > 0) {
				out = append(out, listTitle{TMDB: it.TMDB, TVDB: it.TVDB, Title: it.Title})
			}
		}
		return out, nil
	case "plexRss", "rss":
		b, err := httpGetList(ctx, cfgString(cfg, "url"))
		if err != nil {
			return nil, err
		}
		return parseRSSTitles(b, l.Media)
	case "customList":
		b, err := httpGetList(ctx, cfgString(cfg, "url"))
		if err != nil {
			return nil, err
		}
		return parseCustomList(b)
	case "imdbList":
		id := cfgString(cfg, "listId")
		if !regexp.MustCompile(`^ls\d{4,12}$`).MatchString(id) {
			return nil, errors.New("the list ID is ls followed by digits")
		}
		b, err := httpGetList(ctx, imdbBase+"/list/"+id+"/export")
		if err != nil {
			return nil, err
		}
		return parseIMDbCSV(b, l.Media)
	case "stevenlu":
		if tv {
			return nil, errors.New("this list is for movies")
		}
		b, err := httpGetList(ctx, stevenluURL)
		if err != nil {
			return nil, err
		}
		var rows []struct {
			IMDB  string `json:"imdb_id"`
			Title string `json:"title"`
		}
		if json.Unmarshal(b, &rows) != nil {
			return nil, errors.New("the list could not be read")
		}
		var out []listTitle
		for _, r := range rows {
			if reIMDB.MatchString(r.IMDB) {
				out = append(out, listTitle{IMDB: r.IMDB, Title: r.Title})
			}
		}
		return out, nil
	}
	return nil, errors.New("unknown source")
}

type tmdbItem struct {
	ID    int64  `json:"id"`
	Media string `json:"media_type"`
	Title string `json:"title"`
	Name  string `json:"name"`
	Date  string `json:"release_date"`
	First string `json:"first_air_date"`
}

func tmdbErr(err error) error {
	return errors.New("TMDb could not be read: " + err.Error())
}

func titlesOf(items []tmdbItem, media string) []listTitle {
	var out []listTitle
	seen := map[int64]bool{}
	for _, it := range items {
		if it.ID <= 0 || seen[it.ID] || (it.Media != "" && it.Media != media) {
			continue
		}
		seen[it.ID] = true
		t, date := it.Title, it.Date
		if media == "tv" {
			t, date = it.Name, it.First
		}
		y, _ := strconv.Atoi(strings.SplitN(date, "-", 2)[0])
		out = append(out, listTitle{TMDB: it.ID, Title: t, Year: y})
	}
	return out
}

func (d *discoverAPI) tmdbPages(ctx context.Context, path string, q url.Values, media string, pages int) ([]listTitle, error) {
	var all []tmdbItem
	for p := 1; p <= pages; p++ {
		v := url.Values{"page": {strconv.Itoa(p)}}
		for k, x := range q {
			v[k] = x
		}
		b, err := d.tm.Get(ctx, path, v)
		if err != nil {
			return nil, tmdbErr(err)
		}
		var body struct {
			Results    []tmdbItem `json:"results"`
			Items      []tmdbItem `json:"items"` // a TMDb list
			TotalPages int        `json:"total_pages"`
		}
		if json.Unmarshal(b, &body) != nil {
			return nil, errors.New("TMDb gave an answer that could not be read")
		}
		all = append(all, body.Results...)
		all = append(all, body.Items...)
		if body.TotalPages <= p {
			break
		}
	}
	for i := range all { // /discover and /popular results carry no media_type
		if all[i].Media == "" {
			all[i].Media = media
		}
	}
	return titlesOf(all, media), nil
}

func parseRSSTitles(b []byte, media string) ([]listTitle, error) {
	var feed struct {
		Items []struct {
			Title string `xml:"title"`
			Link  string `xml:"link"`
			GUID  string `xml:"guid"`
			Desc  string `xml:"description"`
		} `xml:"channel>item"`
	}
	if err := xml.Unmarshal(b, &feed); err != nil {
		return nil, errors.New("the feed could not be read")
	}
	var out []listTitle
	for _, it := range feed.Items {
		text := it.Link + " " + it.GUID + " " + it.Title + " " + it.Desc
		if m := reTMDBLink.FindStringSubmatch(text); m != nil && m[1] == media {
			id, _ := strconv.ParseInt(m[2], 10, 64)
			out = append(out, listTitle{TMDB: id, Title: it.Title})
		} else if im := reIMDB.FindString(text); im != "" {
			out = append(out, listTitle{IMDB: im, Title: it.Title})
		}
	}
	return out, nil
}

func parseCustomList(b []byte) ([]listTitle, error) {
	var raw []json.RawMessage
	if json.Unmarshal(b, &raw) != nil {
		return nil, errors.New("the list is not a JSON list")
	}
	var out []listTitle
	for _, r := range raw {
		var n int64
		var s string
		var o struct {
			TMDB  int64  `json:"tmdbId"`
			TMDB2 int64  `json:"tmdb_id"`
			IMDB  string `json:"imdbId"`
			IMDB2 string `json:"imdb_id"`
			Title string `json:"title"`
		}
		switch {
		case json.Unmarshal(r, &n) == nil:
			out = append(out, listTitle{TMDB: n})
		case json.Unmarshal(r, &s) == nil:
			if reIMDB.MatchString(s) {
				out = append(out, listTitle{IMDB: s})
			}
		case json.Unmarshal(r, &o) == nil:
			t := listTitle{TMDB: o.TMDB, IMDB: o.IMDB, Title: o.Title}
			if t.TMDB == 0 {
				t.TMDB = o.TMDB2
			}
			if t.IMDB == "" {
				t.IMDB = o.IMDB2
			}
			if t.TMDB > 0 || reIMDB.MatchString(t.IMDB) {
				out = append(out, t)
			}
		}
	}
	return out, nil
}

// parseIMDbCSV reads the export of an IMDb list: the Const column holds the IMDb id, Title Type tells a movie from a series.
func parseIMDbCSV(b []byte, media string) ([]listTitle, error) {
	rd := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(b), "\ufeff")))
	rd.FieldsPerRecord = -1
	head, err := rd.Read()
	if err != nil {
		return nil, errors.New("the list could not be read")
	}
	col := map[string]int{}
	for i, h := range head {
		col[strings.ToLower(strings.TrimSpace(h))] = i
	}
	ci, ok := col["const"]
	if !ok {
		return nil, errors.New("the list has no Const column; is it a public list?")
	}
	var out []listTitle
	for {
		row, err := rd.Read()
		if err != nil {
			break
		}
		if ci >= len(row) || !reIMDB.MatchString(row[ci]) {
			continue
		}
		if ti, ok := col["title type"]; ok && ti < len(row) {
			isTV := strings.Contains(strings.ToLower(row[ti]), "tv series") || strings.Contains(strings.ToLower(row[ti]), "tv mini")
			isMovie := strings.EqualFold(row[ti], "movie") || strings.Contains(strings.ToLower(row[ti]), "tv movie")
			if (media == "tv" && !isTV) || (media == "movie" && !isMovie) {
				continue
			}
		}
		t := listTitle{IMDB: row[ci]}
		if ni, ok := col["title"]; ok && ni < len(row) {
			t.Title = row[ni]
		}
		out = append(out, t)
	}
	return out, nil
}
