package cardigann

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"castrarium/internal/indexers"
)

const htmlDef = `
id: fixture
name: Fixture Tracker
type: private
links:
  - SERVER
settings:
  - name: username
    type: text
  - name: password
    type: password
caps:
  categorymappings:
    - {id: "1", cat: Movies/HD}
    - {id: "2", cat: TV/HD}
  modes:
    search: [q]
login:
  path: /login
  method: form
  form: form#login
  inputs:
    username: "{{ .Config.username }}"
    password: "{{ .Config.password }}"
  error:
    - selector: .error
  test:
    path: /home
    selector: a.logout
search:
  paths:
    - path: /browse
  inputs:
    q: "{{ .Keywords }}"
    cat: "{{ range .Categories }}{{.}},{{end}}"
  rows:
    selector: table tr.release
  fields:
    title:
      selector: td.name a
    details:
      selector: td.name a
      attribute: href
    download:
      selector: a.dl
      attribute: href
    category:
      selector: td.cat
      attribute: data-id
    size:
      selector: td.size
    seeders:
      selector: td.seed
    leechers:
      selector: td.leech
    date:
      selector: td.date
      filters:
        - name: timeparse
          args: "2006-01-02 15:04:05"
    downloadvolumefactor:
      case:
        "span.free": "0"
        "*": "1"
`

const fixturePage = `<html><body><a class="logout" href="/out">out</a>
<table>
<tr class="release"><td class="cat" data-id="1"></td><td class="name"><a href="/t/1">Big Film 2020 1080p</a></td><td><a class="dl" href="/dl/1.torrent">dl</a></td><td class="size">1.5 GB</td><td class="seed">12</td><td class="leech">3</td><td class="date">2026-05-01 10:30:00</td><span class="free"></span></tr>
<tr class="release"><td class="cat" data-id="2"></td><td class="name"><a href="/t/2">Show S01E02 720p</a></td><td><a class="dl" href="/dl/2.torrent">dl</a></td><td class="size">700 MiB</td><td class="seed">1,234</td><td class="leech">0</td><td class="date">2026-05-02 11:00:00</td></tr>
<tr class="release"><td class="name">broken row with no download</td></tr>
</table></body></html>`

func fixtureServer(t *testing.T) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		signed := func() bool { c, err := r.Cookie("sid"); return err == nil && c.Value == "ok" }
		switch r.URL.Path {
		case "/":
			w.Write([]byte("<html>hi</html>"))
		case "/login":
			if r.Method == http.MethodGet {
				w.Write([]byte(`<form id="login" method="post" action="/login"><input type="hidden" name="token" value="abc"><input name="username"><input name="password" type="password"></form>`))
				return
			}
			r.ParseForm()
			if r.Form.Get("token") != "abc" {
				w.Write([]byte(`<div class="error">no token</div>`))
				return
			}
			if r.Form.Get("username") == "bob" && r.Form.Get("password") == "pw" {
				http.SetCookie(w, &http.Cookie{Name: "sid", Value: "ok", Path: "/"})
				http.Redirect(w, r, "/home", http.StatusFound)
				return
			}
			w.Write([]byte(`<div class="error">Wrong password</div>`))
		case "/home":
			if !signed() {
				http.Redirect(w, r, "/login", http.StatusFound)
				return
			}
			w.Write([]byte(fixturePage))
		case "/browse":
			if !signed() {
				http.Redirect(w, r, "/login", http.StatusFound)
				return
			}
			q := strings.ToLower(r.URL.Query().Get("q"))
			if q == "empty" {
				w.Write([]byte("<html>nothing</html>"))
				return
			}
			w.Write([]byte(fixturePage + "<!--" + r.URL.RawQuery + "-->"))
		}
	}))
	return srv
}

func def(t *testing.T, src, server string) *Definition {
	t.Helper()
	d, err := Parse([]byte(strings.ReplaceAll(src, "SERVER", server)))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestLoginAndSearchHTML(t *testing.T) {
	srv := fixtureServer(t)
	defer srv.Close()
	r := New(def(t, htmlDef, srv.URL), map[string]string{"username": "bob", "password": "pw"})
	ctx := context.Background()
	if err := r.Test(ctx); err != nil {
		t.Fatal(err)
	}
	res, err := r.Search(ctx, indexers.Query{Text: "big film", Categories: []int{2000}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 2 {
		t.Fatalf("want 2 results (the broken row is skipped), got %d", len(res))
	}
	a := res[0]
	if a.Title != "Big Film 2020 1080p" || a.Seeders != 12 || a.Peers != 15 || a.Size != int64(1.5*(1<<30)) {
		t.Fatalf("bad first result: %+v", a)
	}
	if a.DownloadURL != srv.URL+"/dl/1.torrent" || a.InfoURL != srv.URL+"/t/1" {
		t.Fatalf("links not made absolute: %q %q", a.DownloadURL, a.InfoURL)
	}
	if len(a.Categories) != 1 || a.Categories[0] != 2040 {
		t.Fatalf("category not mapped: %v", a.Categories)
	}
	if !a.PublishDate.Equal(time.Date(2026, 5, 1, 10, 30, 0, 0, time.UTC)) {
		t.Fatalf("date: %v", a.PublishDate)
	}
	if res[1].Seeders != 1234 || res[1].Size != 700<<20 {
		t.Fatalf("second: %+v", res[1])
	}
}

func TestLoginErrors(t *testing.T) {
	srv := fixtureServer(t)
	defer srv.Close()
	r := New(def(t, htmlDef, srv.URL), map[string]string{"username": "bob", "password": "nope"})
	err := r.Login(context.Background())
	if err == nil || !strings.Contains(err.Error(), "Wrong password") {
		t.Fatalf("want the site's own message, got %v", err)
	}
}

func TestPageWithoutRows(t *testing.T) {
	srv := fixtureServer(t)
	defer srv.Close()
	r := New(def(t, htmlDef, srv.URL), map[string]string{"username": "bob", "password": "pw"})
	res, err := r.Search(context.Background(), indexers.Query{Text: "empty"})
	if err != nil || len(res) != 0 {
		t.Fatalf("%v %d", err, len(res))
	}
}

const jsonDef = `
id: jsonsite
name: JSON Site
type: public
links: SERVER
caps:
  categories:
    "5": Movies
login: {}
search:
  path: /api
  response:
    type: json
  inputs:
    q: "{{ .Keywords }}"
  rows:
    selector: data.torrents
  fields:
    title:
      selector: name
    infohash:
      selector: hash
    size:
      selector: size
    seeders:
      selector: seeds
    category:
      selector: cat
    date:
      selector: added
      filters:
        - name: dateparse
`

func TestJSONSearch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api" {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"data":{"torrents":[{"name":"A","hash":"0123456789ABCDEF0123456789ABCDEF01234567","size":2048,"seeds":7,"cat":5,"added":1700000000}]}}`))
			return
		}
		w.Write([]byte("ok"))
	}))
	defer srv.Close()
	r := New(def(t, jsonDef, srv.URL), nil)
	res, err := r.Search(context.Background(), indexers.Query{Text: "a"})
	if err != nil || len(res) != 1 {
		t.Fatalf("%v %v", err, res)
	}
	if res[0].InfoHash != "0123456789abcdef0123456789abcdef01234567" || res[0].Size != 2048 || res[0].Seeders != 7 || res[0].Categories[0] != 2000 {
		t.Fatalf("%+v", res[0])
	}
	if res[0].PublishDate.Unix() != 1700000000 {
		t.Fatalf("date %v", res[0].PublishDate)
	}
}

type fakeSolver struct {
	calls int
	body  string
}

func (f *fakeSolver) Solve(_ context.Context, req SolveRequest) (*SolveResult, error) {
	f.calls++
	return &SolveResult{Status: 200, URL: req.URL, Body: []byte(f.body), UserAgent: "solver-ua"}, nil
}

func TestChallengeGoesToSolver(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api" {
			w.Header().Set("Cf-Mitigated", "challenge")
			w.WriteHeader(403)
			w.Write([]byte("<html><title>Just a moment...</title></html>"))
			return
		}
		w.Write([]byte("ok"))
	}))
	defer srv.Close()
	r := New(def(t, jsonDef, srv.URL), nil)
	if _, err := r.Search(context.Background(), indexers.Query{Text: "a"}); err != ErrChallenge {
		t.Fatalf("without a solver want ErrChallenge, got %v", err)
	}
	s := &fakeSolver{body: `{"data":{"torrents":[{"name":"Solved","hash":"","size":1,"seeds":1,"cat":5,"added":1700000000}]}}`}
	r = New(def(t, jsonDef, srv.URL), nil)
	r.Solver = s
	res, err := r.Search(context.Background(), indexers.Query{Text: "a"})
	if err != nil || len(res) != 1 || res[0].Title != "Solved" || s.calls != 1 || r.UserAgent != "solver-ua" {
		t.Fatalf("%v %v calls=%d", err, res, s.calls)
	}
	// a solve that still returns a check stops after one try
	s2 := &fakeSolver{body: "<html><title>Just a moment...</title></html>"}
	s2h := &fakeSolverStatus{fakeSolver: s2}
	r = New(def(t, jsonDef, srv.URL), nil)
	r.Solver = s2h
	if _, err := r.Search(context.Background(), indexers.Query{Text: "a"}); err != ErrChallenge || s2.calls != 1 {
		t.Fatalf("want ErrChallenge after one solve, got %v (calls %d)", err, s2.calls)
	}
}

type fakeSolverStatus struct{ *fakeSolver }

func (f *fakeSolverStatus) Solve(ctx context.Context, req SolveRequest) (*SolveResult, error) {
	res, err := f.fakeSolver.Solve(ctx, req)
	if res != nil {
		res.Status = 403
	}
	return res, err
}

func TestParseRejects(t *testing.T) {
	bad := map[string]string{
		"no links":     "id: x\nsearch: {path: /s, rows: {selector: tr}, fields: {title: {selector: a}, download: {selector: b}}}",
		"no title":     "id: x\nlinks: [http://a.test]\nsearch: {path: /s, rows: {selector: tr}, fields: {download: {selector: b}}}",
		"bad category": "id: x\nlinks: [http://a.test]\ncaps: {categories: {'1': Nonsense}}\nsearch: {path: /s, rows: {selector: tr}, fields: {title: {selector: a}, download: {selector: b}}}",
		"bad link":     "id: x\nlinks: [ftp://a.test]\nsearch: {path: /s, rows: {selector: tr}, fields: {title: {selector: a}, download: {selector: b}}}",
	}
	for name, src := range bad {
		if _, err := Parse([]byte(src)); err == nil {
			t.Errorf("%s: should be rejected", name)
		}
	}
}

func TestFilters(t *testing.T) {
	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	cases := []struct{ in, want string }{
		{"2 hours ago", "Wed, 10 Jun 2026 10:00:00 +0000"},
		{"1 day 3 hours ago", "Tue, 09 Jun 2026 09:00:00 +0000"},
		{"Yesterday 09:30 PM", "Tue, 09 Jun 2026 21:30:00 +0000"},
		{"Today 08:15", "Wed, 10 Jun 2026 08:15:00 +0000"},
		{"05-14 10:30", "Thu, 14 May 2026 10:30:00 +0000"},
	}
	for _, c := range cases {
		got, err := filterFuzzy(c.in, now)
		if err != nil || got != c.want {
			t.Errorf("%q: got %q, %v; want %q", c.in, got, err, c.want)
		}
	}
	if got, _ := runFilters([]Filter{{Name: "replace"}}, "x", nil); got != "" {
		// replace without arguments is an error, not a value
		t.Errorf("replace without args should fail")
	}
	v, err := filterDate([]string{"02 Jan 2006"}, "14 Mar 2024", now)
	if err != nil || !strings.Contains(v, "14 Mar 2024") {
		t.Errorf("%q %v", v, err)
	}
}

func TestSizes(t *testing.T) {
	for in, want := range map[string]int64{"1.5 GB": 3 << 29, "700 MiB": 700 << 20, "1,5 GB": 3 << 29, "2048": 2048, "12.00 KB": 12 << 10, "junk": 0} {
		if got := parseSize(in); got != want {
			t.Errorf("%q: %d want %d", in, got, want)
		}
	}
}

// A search text with a space or a reserved character is encoded when it is put into a path, so the site does not answer 400;
// a path that encodes the text itself is not encoded twice.
func TestKeywordsAreEncodedInPaths(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.RequestURI != "/" { // the check of the site address is not a search
			got = append(got, r.RequestURI)
		}
		_, _ = w.Write([]byte("<html><body><table><tr class=\"r\"><td class=\"n\">A</td></tr></table></body></html>"))
	}))
	defer srv.Close()
	for _, path := range []string{"s?q={{ .Keywords }}", "s/{{ .Keywords }}/1", "s?q={{ .Keywords | urlencode }}"} {
		d, err := Parse([]byte("id: x\nname: X\ntype: public\nlinks: [" + srv.URL + "/]\ncaps: {categorymappings: [{id: 1, cat: Other}], modes: {search: [q]}}\nsearch:\n  paths:\n    - path: \"" + path + "\"\n  rows: {selector: tr.r}\n  fields: {title: {selector: td.n}, download: {text: \"http://x/d\"}}\n"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := New(d, nil).Search(context.Background(), indexers.Query{Text: "one piece & more"}); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"/s?q=one%20piece%20%26%20more", "/s/one%20piece%20%26%20more/1", "/s?q=one+piece+%26+more"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("requests:\n got %q\nwant %q", got, want)
	}
}
