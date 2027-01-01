package indexers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const capsXML = `<?xml version="1.0" encoding="UTF-8"?>
<caps>
  <server title="Test Indexer"/>
  <searching>
    <search available="yes" supportedParams="q"/>
    <tv-search available="yes" supportedParams="q,season,ep,tvdbid,imdbid"/>
    <movie-search available="yes" supportedParams="q,imdbid,tmdbid,year"/>
    <music-search available="no" supportedParams=""/>
  </searching>
  <categories>
    <category id="2000" name="Movies"><subcat id="2040" name="Movies/HD"/><subcat id="2045" name="Movies/UHD"/></category>
    <category id="5000" name="TV"/>
  </categories>
</caps>`

const feedXML = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:torznab="http://torznab.com/schemas/2015/feed" xmlns:newznab="http://www.newznab.com/DTD/2010/feeds/attributes/">
<channel><title>t</title>
<item>
  <title>Film.2020.1080p.BluRay</title>
  <guid>guid-1</guid>
  <link>http://ix.example/dl/1?apikey=SECRET</link>
  <comments>http://ix.example/details/1</comments>
  <pubDate>Mon, 02 Jan 2006 15:04:05 +0000</pubDate>
  <size>2147483648</size>
  <category>2040</category>
  <enclosure url="http://ix.example/dl/1?apikey=SECRET" length="2147483648" type="application/x-bittorrent"/>
  <torznab:attr name="seeders" value="25"/>
  <torznab:attr name="peers" value="40"/>
  <torznab:attr name="grabs" value="7"/>
  <torznab:attr name="infohash" value="ABCDEF0123456789ABCDEF0123456789ABCDEF01"/>
  <torznab:attr name="downloadvolumefactor" value="0"/>
</item>
<item>
  <title>  </title>
  <guid>empty</guid>
</item>
<item>
  <title>Film.2020.720p</title>
  <guid>guid-2</guid>
  <link>magnet:?xt=urn:btih:1234</link>
  <enclosure url="http://ix.example/dl/2" length="500"/>
  <newznab:attr name="category" value="2040"/>
  <torznab:attr name="seeders" value="3"/>
</item>
</channel></rss>`

// indexerStub answers caps and search like a Torznab endpoint and records the requests it gets.
func indexerStub(t *testing.T, key string) (*httptest.Server, *[]string) {
	t.Helper()
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.RawQuery)
		if r.URL.Query().Get("apikey") != key {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`<error code="100" description="Incorrect user credentials"/>`))
			return
		}
		switch r.URL.Query().Get("t") {
		case "caps":
			_, _ = w.Write([]byte(capsXML))
		case "search", "tvsearch", "movie":
			_, _ = w.Write([]byte(feedXML))
		default:
			_, _ = w.Write([]byte(`<error code="202" description="No such function"/>`))
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &seen
}

func TestCaps(t *testing.T) {
	srv, _ := indexerStub(t, "k")
	c := New("test", 5*time.Second)
	caps, err := c.Caps(context.Background(), Endpoint{BaseURL: srv.URL + "/api", APIKey: "k", Protocol: Torznab})
	if err != nil {
		t.Fatal(err)
	}
	if caps.Title != "Test Indexer" || !caps.Has(ModeMovie) || caps.Has(ModeMusic) || !caps.Modes[ModeTV].Supports("tvdbid") || caps.Modes[ModeTV].Supports("tmdbid") {
		t.Fatalf("caps = %+v", caps)
	}
	if len(caps.Categories) != 4 || caps.Categories[1] != (Category{ID: 2040, Name: "Movies/HD", Parent: 2000}) {
		t.Fatalf("categories = %+v", caps.Categories)
	}
}

func TestCapsErrors(t *testing.T) {
	srv, _ := indexerStub(t, "good")
	c := New("test", 5*time.Second)
	ctx := context.Background()

	_, err := c.Caps(ctx, Endpoint{BaseURL: srv.URL, APIKey: "SECRETKEY"})
	if err == nil || !strings.Contains(err.Error(), "Incorrect user credentials") {
		t.Fatalf("wrong key: %v", err)
	}
	if strings.Contains(err.Error(), "SECRETKEY") {
		t.Fatalf("the error repeats the API key: %v", err)
	}

	html := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<!DOCTYPE html><html><body>Login</body></html>"))
	}))
	defer html.Close()
	if _, err := c.Caps(ctx, Endpoint{BaseURL: html.URL}); err == nil || !strings.Contains(err.Error(), "web page") {
		t.Fatalf("html: %v", err)
	}

	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(502) }))
	defer down.Close()
	if _, err := c.Caps(ctx, Endpoint{BaseURL: down.URL}); err == nil || !strings.Contains(err.Error(), "HTTP 502") {
		t.Fatalf("502: %v", err)
	}

	dead := httptest.NewServer(http.NotFoundHandler())
	addr := dead.URL
	dead.Close()
	_, err = c.Caps(ctx, Endpoint{BaseURL: addr, APIKey: "SECRETKEY"})
	if err == nil || !strings.Contains(err.Error(), "could not reach") || strings.Contains(err.Error(), "SECRETKEY") {
		t.Fatalf("unreachable: %v", err)
	}

	if _, err := c.Caps(ctx, Endpoint{BaseURL: "not a url"}); err == nil {
		t.Fatal("a bad address was accepted")
	}
}

func TestValidateURL(t *testing.T) {
	for raw, ok := range map[string]bool{"http://h:9117/api": true, "https://h/x?y=1": true, "ftp://h": false, "h:9117": false, "": false, "http://": false} {
		if (ValidateURL(raw) == nil) != ok {
			t.Errorf("ValidateURL(%q) ok = %v, want %v", raw, !ok, ok)
		}
	}
}

func TestSearchParsesResults(t *testing.T) {
	srv, _ := indexerStub(t, "k")
	c := New("test", 5*time.Second)
	e := Endpoint{BaseURL: srv.URL, APIKey: "k", Protocol: Torznab}
	res, err := c.Search(context.Background(), e, Caps{}, Query{Text: "film"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 2 {
		t.Fatalf("got %d results, want 2 (the untitled item is skipped)", len(res))
	}
	a, b := res[0], res[1]
	if a.Title != "Film.2020.1080p.BluRay" || a.Size != 2147483648 || a.Seeders != 25 || a.Peers != 40 || a.Grabs != 7 || !a.Freeleech ||
		a.InfoHash != "abcdef0123456789abcdef0123456789abcdef01" || a.InfoURL != "http://ix.example/details/1" ||
		len(a.Categories) != 1 || a.Categories[0] != 2040 || a.PublishDate.Year() != 2006 || a.Protocol != Torznab {
		t.Fatalf("first result: %+v", a)
	}
	if !strings.Contains(a.DownloadURL, "dl/1") {
		t.Fatalf("download url: %q", a.DownloadURL)
	}
	if b.Size != 500 || b.MagnetURL != "magnet:?xt=urn:btih:1234" || b.Seeders != 3 || b.Peers != 3 || len(b.Categories) != 1 || b.Freeleech {
		t.Fatalf("second result: %+v", b)
	}
}

func TestQueryParamsFollowCaps(t *testing.T) {
	var caps Caps
	srv, _ := indexerStub(t, "k")
	caps, err := New("t", time.Second).Caps(context.Background(), Endpoint{BaseURL: srv.URL, APIKey: "k"})
	if err != nil {
		t.Fatal(err)
	}

	// a movie search sends the ids the indexer takes (imdbid without "tt", tmdbid) and not the ones it does not (tvdbid)
	mode, v, ok := Query{Mode: ModeMovie, IMDbID: "tt0133093", TMDbID: 603, TVDbID: 9, Year: 1999, Categories: []int{2040, 2045}}.params(caps)
	if !ok || mode != ModeMovie || v.Get("imdbid") != "0133093" || v.Get("tmdbid") != "603" || v.Get("tvdbid") != "" || v.Get("year") != "1999" || v.Get("cat") != "2040,2045" || v.Get("q") != "" {
		t.Fatalf("movie: %v %v %v", mode, v, ok)
	}
	// a tv search sends season and episode, and tvdbid
	_, v, ok = Query{Mode: ModeTV, Text: "show", TVDbID: 81189, Season: 2, Episode: 5}.params(caps)
	if !ok || v.Get("t") != ModeTV || v.Get("tvdbid") != "81189" || v.Get("season") != "2" || v.Get("ep") != "5" || v.Get("q") != "show" {
		t.Fatalf("tv: %v %v", v, ok)
	}
	// music is not offered: text falls back to a plain search, no text cannot be answered
	mode, v, ok = Query{Mode: ModeMusic, Text: "album"}.params(caps)
	if !ok || mode != ModeSearch || v.Get("q") != "album" {
		t.Fatalf("music fallback: %v %v %v", mode, v, ok)
	}
	if _, _, ok = (Query{Mode: ModeMusic}).params(caps); ok {
		t.Fatal("an empty music query was accepted")
	}
	// ids the indexer does not take, and no text: nothing to send
	if _, _, ok = (Query{Mode: ModeTV, TMDbID: 5}).params(caps); ok {
		t.Fatal("an id-only query the indexer cannot use was accepted")
	}
	// a plain search with no text lists the newest releases
	if _, v, ok = (Query{}).params(caps); !ok || v.Get("t") != ModeSearch || v.Get("limit") != "100" {
		t.Fatalf("recent: %v %v", v, ok)
	}
}

func TestSearchAllMergesAndSurvivesFailure(t *testing.T) {
	good, _ := indexerStub(t, "k")
	other, _ := indexerStub(t, "k") // serves the same release, with the same info hash
	bad, _ := indexerStub(t, "other")
	c := New("t", 5*time.Second)
	src := []Source{
		{ID: 1, Name: "A", Priority: 25, Endpoint: Endpoint{BaseURL: good.URL, APIKey: "k", Protocol: Torznab}},
		{ID: 2, Name: "B", Priority: 10, Endpoint: Endpoint{BaseURL: other.URL, APIKey: "k", Protocol: Torznab}},
		{ID: 3, Name: "C", Priority: 25, Endpoint: Endpoint{BaseURL: bad.URL, APIKey: "wrong", Protocol: Torznab}},
	}
	res, outs := c.SearchAll(context.Background(), src, Query{Text: "film"}, 5*time.Second)
	if len(outs) != 3 || outs[0].Count != 2 || outs[1].Count != 2 || outs[2].Error == "" || outs[2].Count != 0 {
		t.Fatalf("outcomes: %+v", outs)
	}
	// the torrent with the info hash appears once, from the preferred indexer on equal seeders; the other item has no
	// info hash, so it is kept once per indexer
	if len(res) != 3 {
		t.Fatalf("got %d results: %+v", len(res), res)
	}
	if res[0].Seeders != 25 || res[0].IndexerID != 2 {
		t.Fatalf("best result: %+v", res[0])
	}
	if res[1].Seeders != 3 || res[2].Seeders != 3 {
		t.Fatalf("order: %+v", res)
	}
}

func TestSearchTimesOut(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(2 * time.Second):
		case <-r.Context().Done():
		}
	}))
	defer slow.Close()
	c := New("t", 5*time.Second)
	_, outs := c.SearchAll(context.Background(), []Source{{ID: 1, Name: "Slow", Endpoint: Endpoint{BaseURL: slow.URL}}}, Query{Text: "x"}, 100*time.Millisecond)
	if outs[0].Error == "" {
		t.Fatal("a slow indexer did not time out")
	}
}
