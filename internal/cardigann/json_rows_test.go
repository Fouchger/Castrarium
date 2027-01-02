package cardigann

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"castrarium/internal/indexers"
)

// A JSON answer whose rows are the torrents inside each movie (the YTS shape): the row attribute lists them, "..title" reads
// the movie they came from, and a count of 0 means no results.
func TestJSONRowsFromAttributeAndParentFields(t *testing.T) {
	const def = `
id: x
name: X
type: public
links: [SITE]
caps: {categorymappings: [{id: 1, cat: Movies}], modes: {search: [q]}}
search:
  paths: [{path: list.json, response: {type: json}}]
  rows:
    selector: data.movies
    attribute: torrents
    multiple: true
    count: {selector: data.movie_count}
  fields:
    quality: {selector: quality}
    year: {selector: ..year}
    movie: {selector: ..title}
    title: {text: "{{ .Result.movie }} ({{ .Result.year }}) [{{ .Result.quality }}]"}
    download: {selector: url}
    seeders: {selector: seeds}
    size: {selector: size_bytes}
`
	body := `{"data":{"movie_count":2,"movies":[
 {"title":"Alpha","year":2020,"torrents":[{"quality":"720p","url":"https://x.test/a720","seeds":5,"size_bytes":1000},{"quality":"1080p","url":"https://x.test/a1080","seeds":9,"size_bytes":2000}]},
 {"title":"Beta","year":2021,"torrents":[{"quality":"2160p","url":"https://x.test/b","seeds":1,"size_bytes":3000}]},
 {"title":"Gamma","year":2022}]}}`
	site := jsonSite(t, body)
	res := searchJSON(t, def, site)
	var got []string
	for _, r := range res {
		got = append(got, r.Title)
	}
	if strings.Join(got, "|") != "Alpha (2020) [720p]|Alpha (2020) [1080p]|Beta (2021) [2160p]" {
		t.Fatalf("rows: %q", got)
	}
	if res[1].Seeders != 9 || res[1].Size != 2000 || res[1].DownloadURL != "https://x.test/a1080" {
		t.Fatalf("fields of a torrent row: %+v", res[1])
	}
	none := jsonSite(t, `{"data":{"movie_count":0,"movies":[{"title":"Stale","year":1,"torrents":[{"quality":"720p","url":"https://x.test/s"}]}]}}`)
	if res := searchJSON(t, def, none); len(res) != 0 {
		t.Fatalf("a count of 0 must give no results: %+v", res)
	}
}

func jsonSite(t *testing.T, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/list.json" {
			_, _ = w.Write([]byte("ok"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func searchJSON(t *testing.T, yml string, site *httptest.Server) []indexers.Result {
	q := `a "b" c`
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

// The UNIT3D shape: each item of "data" holds its fields in an "attributes" object, and the item is the row.
func TestJSONRowAttributeIsAnObject(t *testing.T) {
	const def = `
id: x
name: X
type: public
links: [SITE]
caps: {categorymappings: [{id: 1, cat: Movies}], modes: {search: [q]}}
search:
  paths: [{path: list.json, response: {type: json}}]
  rows:
    selector: data
    attribute: attributes
  fields:
    title: {selector: name}
    id: {selector: ..id}
    download: {text: "https://x.test/{{ .Result.id }}"}
    seeders: {selector: seeders}
`
	site := jsonSite(t, `{"data":[{"id":"7","attributes":{"name":"One","seeders":3}},{"id":"8","attributes":{"name":"Two","seeders":4}}]}`)
	res := searchJSON(t, def, site)
	if len(res) != 2 || res[0].Title != "One" || res[1].Seeders != 4 || res[1].DownloadURL != "https://x.test/8" {
		t.Fatalf("rows: %+v", res)
	}
}

// A search sent as a POST with a JSON body: {{ ... | jsonstring }} quotes the text, and the answer is JSON.
func TestPostJSONBody(t *testing.T) {
	var gotType, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api" {
			_, _ = w.Write([]byte("ok"))
			return
		}
		b := make([]byte, 1<<12)
		n, _ := r.Body.Read(b)
		gotType, gotBody = r.Header.Get("Content-Type"), string(b[:n])
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"hits":[{"title":"Hit","seeders":2,"link":"https://x.test/h"}]}`))
	}))
	defer srv.Close()
	const def = `
id: x
name: X
type: public
links: [SITE]
caps: {categorymappings: [{id: 1, cat: Other}], modes: {search: [q]}}
search:
  headers:
    Content-Type: application/json
  paths:
    - path: /api
      method: post
      response: {type: json}
      inputs:
        $raw: '{"query": {{ .Keywords | jsonstring }}, "size": 50, "order_by": "seeders"}'
  rows: {selector: hits}
  fields:
    title: {selector: title}
    seeders: {selector: seeders}
    download: {selector: link}
`
	res := searchJSON(t, def, srv)
	if gotType != "application/json" || gotBody != `{"query": "a \"b\" c", "size": 50, "order_by": "seeders"}` {
		t.Fatalf("request: %q %q", gotType, gotBody)
	}
	if len(res) != 1 || res[0].Title != "Hit" {
		t.Fatalf("rows: %+v", res)
	}
}
