package server

import (
	"sync/atomic"
	"time"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"castrarium/internal/auth"
	"castrarium/internal/cardigann"
	"castrarium/internal/solver"
)

const defTestSite = `<html><body><a class="logout">out</a><table>
<tr class="r"><td class="n">Big Film 2020</td><td><a class="d" href="/dl/1">x</a></td><td class="s">9</td></tr></table></body></html>`

func defTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login":
			r.ParseForm()
			if r.Form.Get("username") == "bob" && r.Form.Get("password") == "SECRETPW" {
				http.SetCookie(w, &http.Cookie{Name: "sid", Value: "ok", Path: "/"})
				http.Redirect(w, r, "/home", http.StatusFound)
				return
			}
			_, _ = w.Write([]byte(`<div class="err">Wrong password</div><form><input name="username"></form>`))
		case "/home", "/browse":
			if c, err := r.Cookie("sid"); err != nil || c.Value != "ok" {
				http.Redirect(w, r, "/login", http.StatusFound)
				return
			}
			_, _ = w.Write([]byte(defTestSite))
		default:
			_, _ = w.Write([]byte("ok"))
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func defTestDefinition(site string) string {
	return strings.ReplaceAll(`
id: fixture
name: Fixture Tracker
type: private
links: [SITE]
caps:
  categorymappings:
    - {id: "1", cat: Movies/HD}
login:
  path: /login
  method: post
  inputs:
    username: "{{ .Config.username }}"
    password: "{{ .Config.password }}"
  error:
    - selector: .err
  test:
    path: /home
    selector: a.logout
search:
  path: /browse
  inputs:
    q: "{{ .Keywords }}"
  rows:
    selector: tr.r
  fields:
    title: {selector: td.n}
    download: {selector: a.d, attribute: href}
    seeders: {selector: td.s}
    category: {text: "1"}
`, "SITE", site)
}

func TestDefinitionIndexer(t *testing.T) {
	site := defTestServer(t)
	cat := cardigann.NewCatalog()
	if err := cat.Add("fixture.yml", []byte(defTestDefinition(site.URL))); err != nil {
		t.Fatal(err)
	}
	e := setupWith(t, func(o *Options) { o.Definitions = cat })
	o := e.admin(t)

	code, out := o.do("GET", "/api/v1/indexers/definitions", nil)
	want(t, "definitions", code, 200)
	defs := out["definitions"].([]any)
	if len(defs) != 1 || defs[0].(map[string]any)["id"] != "fixture" {
		t.Fatalf("definitions: %v", out)
	}

	code, _ = o.do("POST", "/api/v1/indexers", map[string]any{"name": "X", "protocol": "cardigann", "definitionId": "nope"})
	want(t, "unknown definition", code, 400)

	code, ix := o.do("POST", "/api/v1/indexers", map[string]any{"name": "Fixture", "protocol": "cardigann", "definitionId": "fixture",
		"settings": map[string]string{"username": "bob", "password": "SECRETPW"}})
	want(t, "add", code, 201)
	id := int64(ix["id"].(float64))
	if strings.Contains(fmt.Sprint(ix), "SECRETPW") {
		t.Fatalf("the password reached the browser: %v", ix)
	}
	if ix["settings"].(map[string]any)["username"] != "bob" || fmt.Sprint(ix["secretsSet"]) != "[password]" {
		t.Fatalf("view: %v", ix)
	}

	code, out = o.do("POST", fmt.Sprintf("/api/v1/indexers/%d/test", id), nil)
	want(t, "test", code, 200)
	if out["ok"] != true {
		t.Fatalf("test failed: %v", out)
	}

	code, out = o.do("GET", "/api/v1/indexers/search?q=film", nil)
	want(t, "search", code, 200)
	res := out["results"].([]any)
	if len(res) != 1 || res[0].(map[string]any)["title"] != "Big Film 2020" || res[0].(map[string]any)["indexer"] != "Fixture" {
		t.Fatalf("results: %v", out)
	}
	if strings.Contains(fmt.Sprint(out), "SECRETPW") {
		t.Fatalf("the password reached the browser: %v", out)
	}

	// saving without the password keeps the stored one
	code, _ = o.do("PUT", fmt.Sprintf("/api/v1/indexers/%d", id), map[string]any{"name": "Fixture", "protocol": "cardigann", "definitionId": "fixture",
		"settings": map[string]string{"username": "bob"}})
	want(t, "update", code, 200)
	code, out = o.do("POST", fmt.Sprintf("/api/v1/indexers/%d/test", id), nil)
	want(t, "test after update", code, 200)
	if out["ok"] != true {
		t.Fatalf("the stored password was lost: %v", out)
	}

	// a wrong password gives the site's own message and counts as a failure
	code, _ = o.do("PUT", fmt.Sprintf("/api/v1/indexers/%d", id), map[string]any{"name": "Fixture", "protocol": "cardigann", "definitionId": "fixture",
		"settings": map[string]string{"username": "bob", "password": "wrong"}})
	want(t, "update to wrong password", code, 200)
	_, out = o.do("POST", fmt.Sprintf("/api/v1/indexers/%d/test", id), nil)
	if out["ok"] != false || !strings.Contains(fmt.Sprint(out["error"]), "Wrong password") {
		t.Fatalf("want the site's message: %v", out)
	}
}

type stubSolver struct{ calls int }

func (s *stubSolver) Solve(_ context.Context, req cardigann.SolveRequest) (*cardigann.SolveResult, error) {
	s.calls++
	return &cardigann.SolveResult{Status: 200, URL: req.URL, UserAgent: "solver-ua",
		Body: []byte(`<html><table><tr class="r"><td class="n">Solved Film</td><td><a class="d" href="/dl/9">x</a></td><td class="s">5</td></tr></table></html>`)}, nil
}

func TestDefinitionIndexerBehindABrowserCheck(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/browse" {
			w.Header().Set("Cf-Mitigated", "challenge")
			w.WriteHeader(403)
			_, _ = w.Write([]byte("<html><title>Just a moment...</title></html>"))
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(site.Close)
	src := strings.ReplaceAll(`
id: guarded
name: Guarded
type: public
links: [SITE]
caps: {categorymappings: [{id: "1", cat: Movies}]}
search:
  path: /browse
  rows: {selector: tr.r}
  fields:
    title: {selector: td.n}
    download: {selector: a.d, attribute: href}
    seeders: {selector: td.s}
    category: {text: "1"}
`, "SITE", site.URL)
	cat := cardigann.NewCatalog()
	if err := cat.Add("guarded.yml", []byte(src)); err != nil {
		t.Fatal(err)
	}

	// without a solver the page says what to set
	e := setupWith(t, func(o *Options) { o.Definitions = cat })
	o := e.admin(t)
	code, ix := o.do("POST", "/api/v1/indexers", map[string]any{"name": "G", "protocol": "cardigann", "definitionId": "guarded"})
	want(t, "add", code, 201)
	_, out := o.do("POST", fmt.Sprintf("/api/v1/indexers/%d/test", int64(ix["id"].(float64))), nil)
	if out["ok"] != false || !strings.Contains(fmt.Sprint(out["error"]), "CASTRARIUM_SOLVER_URL") {
		t.Fatalf("want the hint: %v", out)
	}

	// with one, the search goes through it
	sv := &stubSolver{}
	e2 := setupWith(t, func(o *Options) { o.Definitions = cat; o.Solver = sv })
	o2 := e2.admin(t)
	code, _ = o2.do("POST", "/api/v1/indexers", map[string]any{"name": "G", "protocol": "cardigann", "definitionId": "guarded"})
	want(t, "add 2", code, 201)
	code, res := o2.do("GET", "/api/v1/indexers/search?q=film", nil)
	want(t, "search", code, 200)
	rows := res["results"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["title"] != "Solved Film" || sv.calls == 0 {
		t.Fatalf("results %v calls %d", res, sv.calls)
	}
}

// challengeSolver answers like Locksmith does: a BlockedError, or (as an older Locksmith did, #295) "ok" with the
// challenge page itself.
type challengeSolver struct{ asOK bool }

func (s challengeSolver) Solve(_ context.Context, req cardigann.SolveRequest) (*cardigann.SolveResult, error) {
	if s.asOK {
		return &cardigann.SolveResult{Status: 403, URL: req.URL, Body: []byte("<html><title>Just a moment...</title></html>")}, nil
	}
	return nil, &solver.BlockedError{Reason: req.URL + " is still behind a challenge after every tier tried (impersonate, camoucat)."}
}

// A site that stays behind its check after Locksmith ran says "blocked by a challenge", not "the solver is not available".
func TestChallengeThatStaysIsReportedAsBlocked(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cf-Mitigated", "challenge")
		w.WriteHeader(403)
		_, _ = w.Write([]byte("<html><title>Just a moment...</title></html>"))
	}))
	t.Cleanup(site.Close)
	src := strings.ReplaceAll("id: guarded\nname: Guarded\ntype: public\nlinks: [SITE]\ncaps: {categorymappings: [{id: \"1\", cat: Movies}]}\nsearch:\n  path: /browse\n  rows: {selector: tr.r}\n  fields:\n    title: {selector: td.n}\n    download: {selector: a.d, attribute: href}\n    category: {text: \"1\"}\n", "SITE", site.URL)
	cat := cardigann.NewCatalog()
	if err := cat.Add("guarded.yml", []byte(src)); err != nil {
		t.Fatal(err)
	}
	for name, sv := range map[string]challengeSolver{"blocked error": {}, "ok with the challenge page": {asOK: true}} {
		e := setupWith(t, func(o *Options) { o.Definitions = cat; o.Solver = sv })
		o := e.admin(t)
		code, ix := o.do("POST", "/api/v1/indexers", map[string]any{"name": "G", "protocol": "cardigann", "definitionId": "guarded"})
		want(t, name+": add", code, 201)
		_, out := o.do("POST", fmt.Sprintf("/api/v1/indexers/%d/test", int64(ix["id"].(float64))), nil)
		msg := strings.ToLower(fmt.Sprint(out["error"])) // the page capitalises the first letter
		if out["ok"] != false || !strings.Contains(msg, "blocked by a challenge") || strings.Contains(msg, "not available") || strings.Contains(msg, "CASTRARIUM_SOLVER_URL") {
			t.Fatalf("%s: %v", name, out)
		}
		if name == "blocked error" && !strings.Contains(msg, "impersonate, camoucat") {
			t.Fatalf("the tiers tried are lost: %s", msg)
		}
	}
}

// slowSolver takes its time: it answers once gate is closed.
type slowSolver struct {
	gate  chan struct{}
	calls atomic.Int32
}

func (s *slowSolver) Solve(ctx context.Context, req cardigann.SolveRequest) (*cardigann.SolveResult, error) {
	s.calls.Add(1)
	select {
	case <-s.gate:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return &cardigann.SolveResult{Status: 200, URL: req.URL, UserAgent: "solver-ua",
		Body: []byte(`<html><table><tr class="r"><td class="n">Slow Film</td><td><a class="d" href="/dl/9">x</a></td><td class="s">5</td></tr></table></html>`)}, nil
}

func TestSlowSolveKeepsRunningAndIsNotAFailure(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cf-Mitigated", "challenge")
		w.WriteHeader(403)
		_, _ = w.Write([]byte("<html><title>Just a moment...</title></html>"))
	}))
	t.Cleanup(site.Close)
	src := strings.ReplaceAll(`
id: slowsite
name: Slow
type: public
links: [SITE]
caps: {categorymappings: [{id: "1", cat: Movies}]}
search:
  path: /browse
  rows: {selector: tr.r}
  fields:
    title: {selector: td.n}
    download: {selector: a.d, attribute: href}
    seeders: {selector: td.s}
    category: {text: "1"}
`, "SITE", site.URL)
	cat := cardigann.NewCatalog()
	if err := cat.Add("slowsite.yml", []byte(src)); err != nil {
		t.Fatal(err)
	}
	old := searchBudget
	searchBudget = 300 * time.Millisecond
	t.Cleanup(func() { searchBudget = old })

	sv := &slowSolver{gate: make(chan struct{})}
	e := setupWith(t, func(o *Options) { o.Definitions = cat; o.Solver = sv })
	o := e.admin(t)
	code, _ := o.do("POST", "/api/v1/indexers", map[string]any{"name": "S", "protocol": "cardigann", "definitionId": "slowsite"})
	want(t, "add", code, 201)

	// the budget ends while the solve runs: the answer says so, and the indexer is not marked failing
	code, res := o.do("GET", "/api/v1/indexers/search?q=film", nil)
	want(t, "search 1", code, 200)
	outs := res["indexers"].([]any)
	if len(outs) != 1 || !strings.Contains(fmt.Sprint(outs[0].(map[string]any)["error"]), "Solving this site") {
		t.Fatalf("want the solving note: %v", res)
	}
	// a second search while it still runs answers at once and does not start another solve
	start := time.Now()
	_, res = o.do("GET", "/api/v1/indexers/search?q=film", nil)
	if time.Since(start) > 200*time.Millisecond || sv.calls.Load() != 1 {
		t.Fatalf("second search took %v, solver calls %d: %v", time.Since(start), sv.calls.Load(), res)
	}
	_, list := o.do("GET", "/api/v1/indexers", nil)
	if s := fmt.Sprint(list); strings.Contains(s, "failing") || strings.Contains(s, "paused") {
		t.Fatalf("a solve in progress must not count as a failure: %v", list)
	}

	// the solve finishes; the next search gets the results
	close(sv.gate)
	deadline := time.Now().Add(5 * time.Second)
	for {
		_, res = o.do("GET", "/api/v1/indexers/search?q=film", nil)
		if rows, _ := res["results"].([]any); len(rows) == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("never got results: %v", res)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// downSolver answers as the client does when Locksmith cannot be reached at all.
type downSolver struct{ err error }

func (s downSolver) Solve(context.Context, cardigann.SolveRequest) (*cardigann.SolveResult, error) {
	return nil, s.err
}

// Locksmith not running (or still starting) is said plainly and does not count against the indexer: several searches in
// a row must leave it healthy, while a solver that answers badly is still an ordinary failure.
func TestSolverDownIsNotAnIndexerFailure(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cf-Mitigated", "challenge")
		w.WriteHeader(403)
		_, _ = w.Write([]byte("<html><title>Just a moment...</title></html>"))
	}))
	t.Cleanup(site.Close)
	src := strings.ReplaceAll("id: guarded\nname: Guarded\ntype: public\nlinks: [SITE]\ncaps: {categorymappings: [{id: \"1\", cat: Movies}]}\nsearch:\n  path: /browse\n  rows: {selector: tr.r}\n  fields:\n    title: {selector: td.n}\n    download: {selector: a.d, attribute: href}\n    category: {text: \"1\"}\n", "SITE", site.URL)
	cat := cardigann.NewCatalog()
	if err := cat.Add("guarded.yml", []byte(src)); err != nil {
		t.Fatal(err)
	}
	down := fmt.Errorf("%w", &solver.UnreachableError{Reason: "dial tcp 10.0.0.9:6970: connect: connection refused"})
	e := setupWith(t, func(o *Options) { o.Definitions = cat; o.Solver = downSolver{err: down} })
	o := e.admin(t)
	code, ix := o.do("POST", "/api/v1/indexers", map[string]any{"name": "G", "protocol": "cardigann", "definitionId": "guarded"})
	want(t, "add", code, 201)
	id := int64(ix["id"].(float64))

	_, out := o.do("POST", fmt.Sprintf("/api/v1/indexers/%d/test", id), nil)
	msg := fmt.Sprint(out["error"])
	if out["ok"] != false || !strings.HasPrefix(msg, "The solver (Locksmith) did not answer") || !strings.Contains(msg, "connection refused") || !strings.Contains(msg, "try again in a minute") || strings.Contains(msg, "not available") {
		t.Fatalf("test: %v", out)
	}
	for i := 0; i < 6; i++ { // more than enough failures to pause an indexer
		_, res := o.do("GET", "/api/v1/indexers/search?q=film", nil)
		outs := res["indexers"].([]any)
		if len(outs) != 1 || !strings.Contains(fmt.Sprint(outs[0].(map[string]any)["error"]), "did not answer") {
			t.Fatalf("search %d: %v", i, res)
		}
	}
	_, list := o.do("GET", "/api/v1/indexers", nil)
	if s := fmt.Sprint(list); strings.Contains(s, "failing") || strings.Contains(s, "paused") || strings.Contains(s, "backoff") {
		t.Fatalf("a solver that is down must not count as a failure of the indexer: %v", list)
	}
}

// A TorrentLeech indexer gets its per-tracker qBittorrent categories; an indexer of any other tracker gets none.
func TestTrackerCategoriesOnIndexer(t *testing.T) {
	cat := cardigann.NewCatalog()
	site := defTestServer(t)
	tl := strings.NewReplacer("id: fixture", "id: torrentleech", "Fixture Tracker", "TorrentLeech").Replace(defTestDefinition(site.URL))
	if err := cat.Add("torrentleech.yml", []byte(tl)); err != nil {
		t.Fatal(err)
	}
	if err := cat.Add("fixture.yml", []byte(defTestDefinition(site.URL))); err != nil {
		t.Fatal(err)
	}
	cats := map[string]string{}
	var logins int
	qbt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/auth/login":
			logins++
			_, _ = w.Write([]byte("Ok."))
		case "/api/v2/torrents/categories":
			out := map[string]map[string]string{}
			for n, p := range cats {
				out[n] = map[string]string{"name": n, "savePath": p}
			}
			_ = json.NewEncoder(w).Encode(out)
		case "/api/v2/torrents/createCategory", "/api/v2/torrents/editCategory":
			r.ParseForm()
			cats[r.Form.Get("category")] = r.Form.Get("savePath")
		}
	}))
	defer qbt.Close()
	e := setupWith(t, func(o *Options) { o.Definitions = cat })
	o := e.admin(t)
	dl, _ := e.member(t, o, "dl2@example.com", auth.Request|auth.ManageDownloads)
	add := func(name, def string) int64 {
		code, ix := o.do("POST", "/api/v1/indexers", map[string]any{"name": name, "protocol": "cardigann", "definitionId": def,
			"settings": map[string]string{"username": "bob", "password": "SECRETPW"}})
		want(t, "add "+name, code, 201)
		return int64(ix["id"].(float64))
	}
	names := func() []string {
		_, d := dl.do("GET", "/api/v1/settings/downloaders", nil)
		var out []string
		for _, c := range d["categories"].([]any) {
			out = append(out, c.(map[string]any)["name"].(string))
		}
		return out
	}

	// Another tracker: the default six categories stay, qBittorrent hears nothing.
	add("Other", "fixture")
	if n := names(); len(n) != 6 || len(cats) != 0 {
		t.Fatalf("a tracker with no categories of its own changed something: %v %v", n, cats)
	}

	// TorrentLeech before qBittorrent is set up: the categories are listed for the page, and nothing is contacted.
	id := add("TorrentLeech", "torrentleech")
	if n := names(); len(n) != 12 || len(cats) != 0 {
		t.Fatalf("categories not listed: %v %v", n, cats)
	}

	// With qBittorrent set up, saving the indexer again creates them there, with the right save paths.
	body := map[string]any{
		"vpn": map[string]any{"provider": "custom", "type": "wireguard", "wgPrivateKey": "SECRETKEYSECRETKEYSECRETKEYSECRETKEYSECRET0=", "wgAddresses": "10.64.222.21/32",
			"wgPublicKey": "PUBLICKEYPUBLICKEYPUBLICKEYPUBLICKEYPUBLI0=", "endpointIp": "203.0.113.5", "endpointPort": 51820, "countries": []string{"Sweden"},
			"firewall": true, "timezone": "UTC", "logLevel": "info"},
		"qbittorrent": map[string]any{"url": qbt.URL, "user": "castrarium", "password": "webui-pass-1", "savePath": "/data/downloads/torrents/others/",
			"tempPath": "/data/downloads/torrents/incomplete/", "port": 6881},
		"categories": []map[string]string{{"name": "radarr-download", "savePath": "/data/downloads/radarr/download"}},
	}
	code, _ := dl.do("PUT", "/api/v1/settings/downloaders", body)
	want(t, "save downloaders", code, 200)
	code, _ = o.do("PUT", fmt.Sprintf("/api/v1/indexers/%d", id), map[string]any{"name": "TorrentLeech", "protocol": "cardigann", "definitionId": "torrentleech"})
	want(t, "update indexer", code, 200)
	if cats["torrentleech_radarr-download"] != "/data/downloads/torrentleech/download" || cats["torrentleech_sonarr-complete"] != "/data/downloads/torrentleech/complete-tv" || cats["torrentleech_lidarr-complete"] != "/data/downloads/torrentleech/complete-music" || len(cats) != 6 {
		t.Fatalf("qBittorrent categories: %v", cats)
	}
	if n := names(); len(n) != 7 {
		t.Fatalf("the list must keep the saved categories and add the tracker's: %v", n)
	}

	// Deleting the indexer leaves the categories (and so the downloads) alone.
	code, _ = o.do("DELETE", fmt.Sprintf("/api/v1/indexers/%d", id), nil)
	want(t, "delete", code, 204)
	if len(cats) != 6 || len(names()) != 7 {
		t.Fatalf("deleting the indexer removed categories: %v %v", cats, names())
	}
}
