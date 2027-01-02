package cardigann

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/encoding/charmap"

	"castrarium/internal/indexers"
)

// serve answers every page with body, in contentType, and records the raw request it last got.
func serve(t *testing.T, contentType string, body []byte, last *string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" && r.URL.RawQuery == "" { // the check of the site address
			_, _ = w.Write([]byte("ok"))
			return
		}
		if last != nil {
			r.ParseForm()
			*last = r.RequestURI + " " + r.PostForm.Encode()
		}
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func runDef(t *testing.T, yml string, site *httptest.Server, q string) []indexers.Result {
	t.Helper()
	d, err := Parse([]byte(strings.ReplaceAll(yml, "SITE", site.URL)))
	if err != nil {
		t.Fatal(err)
	}
	res, err := New(d, nil).Search(context.Background(), indexers.Query{Text: q})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// An RSS feed: prefixed elements are found by their local name, the text of <link> is kept, and case does not matter.
func TestXMLFeedReadByLocalName(t *testing.T) {
	feed := `<?xml version="1.0"?><rss version="2.0" xmlns:tv="https://x.test" xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel><title>T</title>
<item><title>Raw</title><tv:raw_title>Show S01E01 1080p</tv:raw_title><link>magnet:?xt=urn:btih:3A3A0679B8DFEA662662EB7FBDED03A7DC8E6210&amp;dn=x</link>
<pubDate>Sat, 02 Jan 2027 04:25:05 +0800</pubDate><torznab:attr name="seeders" value="7"/></item></channel></rss>`
	site := serve(t, "application/xml", []byte(feed), nil)
	res := runDef(t, `
id: x
name: X
type: public
links: [SITE]
caps: {categorymappings: [{id: 1, cat: TV}], modes: {search: [q]}}
search:
  paths: [{path: feed, response: {type: xml}}]
  rows: {selector: rss > channel > item}
  fields:
    title: {selector: raw_title}
    download: {selector: link}
    date: {selector: pubDate, filters: [{name: dateparse, args: "ddd, dd MMM yyyy HH:mm:ss zzz"}]}
    seeders: {selector: "[name=seeders]", attribute: value}
`, site, "show")
	if len(res) != 1 || res[0].Title != "Show S01E01 1080p" || res[0].Seeders != 7 || !strings.HasPrefix(res[0].DownloadURL, "magnet:?xt=urn:btih:3A3A") {
		t.Fatalf("%+v", res)
	}
	if res[0].PublishDate.UTC().Format("2006-01-02 15:04") != "2027-01-01 20:25" {
		t.Fatalf("a zone written as +0800: %v", res[0].PublishDate)
	}
}

// A selector may hold a template, and a regular expression may use a .NET block class.
func TestTemplatedSelectorAndBlockClass(t *testing.T) {
	page := `<table><tr class="r"><td><a href="/d/1">Фильм One Piece</a></td><td>12</td><td>34</td></tr></table>`
	site := serve(t, "text/html; charset=utf-8", []byte(page), nil)
	res := runDef(t, `
id: x
name: X
type: public
links: [SITE]
caps: {categorymappings: [{id: 1, cat: Other}], modes: {search: [q]}}
search:
  paths: [{path: s}]
  rows: {selector: tr.r}
  fields:
    title: {selector: a, filters: [{name: re_replace, args: ["\\p{IsCyrillic}+\\s*", ""]}]}
    download: {selector: a, attribute: href}
    seeders: {selector: "{{ if .Keywords }}td:nth-child(2){{ else }}td:nth-child(3){{ end }}"}
    leechers: {selector: "{{ if .Keywords }}td:nth-child(3){{ else }}td:nth-child(2){{ end }}"}
`, site, "one")
	if len(res) != 1 || res[0].Title != "One Piece" || res[0].Seeders != 12 || res[0].Peers != 46 {
		t.Fatalf("%+v", res)
	}
}

// A page in windows-1251 is read as text, and a search text is sent in that set.
func TestSiteCharset(t *testing.T) {
	enc := charmap.Windows1251.NewEncoder()
	page, _ := enc.String(`<html><body><table><tr class="r"><td class="n">Привет мир</td><td><a href="/d/1">d</a></td></tr></table></body></html>`)
	var last string
	site := serve(t, "text/html; charset=windows-1251", []byte(page), &last)
	res := runDef(t, `
id: x
name: X
type: public
encoding: windows-1251
links: [SITE]
caps: {categorymappings: [{id: 1, cat: Other}], modes: {search: [q]}}
search:
  paths: [{path: "s?in={{ .Keywords }}"}]
  inputs: {nm: "{{ .Keywords }}"}
  rows: {selector: tr.r}
  fields:
    title: {selector: td.n}
    download: {selector: a, attribute: href}
`, site, "мир")
	if len(res) != 1 || res[0].Title != "Привет мир" {
		t.Fatalf("the page was not decoded: %+v", res)
	}
	want := url.QueryEscape("\xec\xe8\xf0") // "мир" in windows-1251
	if !strings.Contains(last, "in=%EC%E8%F0") || !strings.Contains(last, "nm="+want) {
		t.Fatalf("the search text was not sent in windows-1251: %s", last)
	}
}

// A date with a full month name where the layout has the short one, and a default of "now".
func TestDateOddities(t *testing.T) {
	if got, err := filterDate([]string{"d MMM yy zzz"}, "1 January 27 +03:00", time.Now()); err != nil || !strings.HasPrefix(got, "Thu, 31 Dec 2026 21:00") {
		t.Fatalf("%q %v", got, err)
	}
	page := `<table><tr class="r"><td><a href="/d/1">A</a></td></tr></table>`
	site := serve(t, "text/html", []byte(page), nil)
	res := runDef(t, `
id: x
name: X
type: public
links: [SITE]
caps: {categorymappings: [{id: 1, cat: Other}], modes: {search: [q]}}
search:
  paths: [{path: s}]
  rows: {selector: tr.r}
  fields:
    title: {selector: a}
    download: {selector: a, attribute: href}
    date: {selector: td.date, optional: true, default: now}
`, site, "a")
	if len(res) != 1 || res[0].PublishDate.Year() < 2026 {
		t.Fatalf("a default of now: %+v", res)
	}
}
