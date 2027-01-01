package solver

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"castrarium/internal/cardigann"
	"castrarium/internal/indexers"
)

// fakeLocksmith answers /v1 like the sidecar and records what it was asked.
func fakeLocksmith(t *testing.T, got *request, reply string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1" || r.Method != http.MethodPost {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		if got != nil {
			if err := json.NewDecoder(r.Body).Decode(got); err != nil {
				t.Errorf("bad request body: %v", err)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(reply))
	}))
}

const okReply = `{"status":"ok","solution":{"url":"https://site.test/api","status":200,"response":"<p>hi</p>","userAgent":"Firefox UA",
"cookies":[{"name":"cf_clearance","value":"tok","domain":".site.test","path":"/","expires":1900000000,"httpOnly":true,"secure":true},
{"name":"s","value":"1","domain":"site.test","path":"/","expires":-1}]}}`

func TestSolveGetMapsAnswerAndCookies(t *testing.T) {
	var got request
	srv := fakeLocksmith(t, &got, okReply)
	defer srv.Close()
	c := New(srv.URL + "/")
	res, err := c.Solve(context.Background(), cardigann.SolveRequest{Method: "GET", URL: "https://site.test/api?q=a", UserAgent: "ua",
		Cookies: []*http.Cookie{{Name: "old", Value: "v"}}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Cmd != "request.get" || got.URL != "https://site.test/api?q=a" || got.MaxTimeout != 60000 || len(got.Cookies) != 1 || got.Cookies[0].Name != "old" {
		t.Fatalf("request: %+v", got)
	}
	if res.Status != 200 || res.URL != "https://site.test/api" || string(res.Body) != "<p>hi</p>" || res.UserAgent != "Firefox UA" {
		t.Fatalf("result: %+v", res)
	}
	if len(res.Cookies) != 2 {
		t.Fatalf("cookies: %+v", res.Cookies)
	}
	cf := res.Cookies[0]
	if cf.Name != "cf_clearance" || cf.Value != "tok" || cf.Domain != ".site.test" || cf.Path != "/" || !cf.HttpOnly || !cf.Secure || cf.Expires.Unix() != 1900000000 {
		t.Fatalf("clearance cookie: %+v", cf)
	}
	if !res.Cookies[1].Expires.IsZero() {
		t.Fatalf("a session cookie (expires -1) must have no expiry: %+v", res.Cookies[1])
	}
}

func TestSolvePostSendsTheForm(t *testing.T) {
	var got request
	srv := fakeLocksmith(t, &got, okReply)
	defer srv.Close()
	_, err := New(srv.URL).Solve(context.Background(), cardigann.SolveRequest{Method: "POST", URL: "https://site.test/login",
		Form: url.Values{"username": {"bob"}, "password": {"p w"}}})
	if err != nil {
		t.Fatal(err)
	}
	vals, _ := url.ParseQuery(got.PostData)
	if got.Cmd != "request.post" || vals.Get("username") != "bob" || vals.Get("password") != "p w" {
		t.Fatalf("request: %+v", got)
	}
}

func TestSolveGetFoldsTheFormIntoTheAddress(t *testing.T) {
	var got request
	srv := fakeLocksmith(t, &got, okReply)
	defer srv.Close()
	_, err := New(srv.URL).Solve(context.Background(), cardigann.SolveRequest{Method: "GET", URL: "https://site.test/s?x=1", Form: url.Values{"q": {"a b"}}})
	if err != nil {
		t.Fatal(err)
	}
	if got.URL != "https://site.test/s?q=a+b&x=1" || got.PostData != "" {
		t.Fatalf("request: %+v", got)
	}
}

func TestSolvePassesPerIndexerOptions(t *testing.T) {
	var got request
	srv := fakeLocksmith(t, &got, okReply)
	defer srv.Close()
	c := New(srv.URL)
	c.Proxy = &Proxy{Server: "http://p:3128", Username: "u", Password: "s"}
	c.Certificates = []string{"AA:BB"}
	c.Headers = map[string]string{"X-A": "b"}
	if _, err := c.Solve(context.Background(), cardigann.SolveRequest{Method: "GET", URL: "https://site.test/"}); err != nil {
		t.Fatal(err)
	}
	if got.Proxy == nil || got.Proxy.Server != "http://p:3128" || got.Proxy.Username != "u" || got.Certificates[0] != "AA:BB" || got.Headers["X-A"] != "b" {
		t.Fatalf("request: %+v", got)
	}
}

func TestErrorsAreUnavailable(t *testing.T) {
	cases := map[string]string{
		"solver said error": `{"status":"error","message":"https://site.test/ is still behind a challenge after every tier."}`,
		"no solution":       `{"status":"ok"}`,
		"not json":          `<html>502</html>`,
		"unsupported":       `{"status":"error","message":"Unsupported command 'request.post'; only request.get."}`,
	}
	for name, reply := range cases {
		srv := fakeLocksmith(t, nil, reply)
		_, err := New(srv.URL).Solve(context.Background(), cardigann.SolveRequest{Method: "GET", URL: "https://site.test/"})
		srv.Close()
		if !errors.Is(err, ErrUnavailable) {
			t.Errorf("%s: want ErrUnavailable, got %v", name, err)
		}
	}
	// the sidecar's own words survive
	srv := fakeLocksmith(t, nil, cases["solver said error"])
	defer srv.Close()
	_, err := New(srv.URL).Solve(context.Background(), cardigann.SolveRequest{Method: "GET", URL: "https://site.test/"})
	if !strings.Contains(err.Error(), "still behind a challenge") {
		t.Fatalf("message lost: %v", err)
	}
}

func TestUnreachableIsUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	base := srv.URL
	srv.Close()
	_, err := New(base).Solve(context.Background(), cardigann.SolveRequest{Method: "GET", URL: "https://site.test/"})
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("want ErrUnavailable, got %v", err)
	}
	if strings.Contains(err.Error(), base) {
		t.Fatalf("the sidecar address should not be repeated in the message: %v", err)
	}
}

func TestCancelledByCallerIsNotASolverFault(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := New(srv.URL).Solve(ctx, cardigann.SolveRequest{Method: "GET", URL: "https://site.test/"})
	if !errors.Is(err, context.Canceled) || errors.Is(err, ErrUnavailable) {
		t.Fatalf("want context.Canceled only, got %v", err)
	}
}

func TestConfiguredIsNilWithoutURL(t *testing.T) {
	for _, v := range []string{"", "  "} {
		if s := Configured(v); s != nil {
			t.Fatalf("Configured(%q) = %#v, want a nil interface", v, s)
		}
	}
	if Configured("http://solver:6970") == nil {
		t.Fatal("a URL must give a solver")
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

// The engine, a site that challenges, and a fake Locksmith, end to end: the search gets through and the unavailable
// case surfaces as ErrUnavailable through the engine's own wrapping.
func TestEngineSearchThroughLocksmith(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cf-Mitigated", "challenge")
		w.WriteHeader(403)
		w.Write([]byte("<html><title>Just a moment...</title></html>"))
	}))
	defer site.Close()
	page := `{"data":{"torrents":[{"name":"Solved","hash":"","size":1,"seeds":1,"cat":5,"added":1700000000}]}}`
	reply, _ := json.Marshal(map[string]any{"status": "ok", "solution": map[string]any{"url": site.URL + "/api", "status": 200,
		"response": page, "userAgent": "Firefox UA", "cookies": []map[string]any{{"name": "cf_clearance", "value": "tok", "domain": "127.0.0.1", "path": "/"}}}})
	lock := fakeLocksmith(t, nil, string(reply))
	defer lock.Close()

	d, err := cardigann.Parse([]byte(strings.ReplaceAll(jsonDef, "SERVER", site.URL)))
	if err != nil {
		t.Fatal(err)
	}
	r := cardigann.New(d, nil)
	r.Solver = Configured(lock.URL)
	res, err := r.Search(context.Background(), indexers.Query{Text: "a"})
	if err != nil || len(res) != 1 || res[0].Title != "Solved" || r.UserAgent != "Firefox UA" {
		t.Fatalf("%v %v ua=%q", err, res, r.UserAgent)
	}

	bad := fakeLocksmith(t, nil, `{"status":"error","message":"no browser"}`)
	defer bad.Close()
	r = cardigann.New(d, nil)
	r.Solver = Configured(bad.URL)
	if _, err := r.Search(context.Background(), indexers.Query{Text: "a"}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("want ErrUnavailable through the engine, got %v", err)
	}
	r = cardigann.New(d, nil)
	if _, err := r.Search(context.Background(), indexers.Query{Text: "a"}); !errors.Is(err, cardigann.ErrChallenge) {
		t.Fatalf("no solver: want ErrChallenge, got %v", err)
	}
}

// #295: every tier ran and the site still shows its browser check. That is "blocked by a challenge", which is an
// ErrUnavailable (no page came back) and a cardigann.ErrChallenge (it is a bot check), never "the solver is not available".
func TestChallengeCodeIsBlockedNotUnavailableText(t *testing.T) {
	srv := fakeLocksmith(t, nil, `{"status":"error","code":"challenge","message":"https://site.test/ is still behind a challenge after every tier tried (impersonate, camoucat)."}`)
	defer srv.Close()
	_, err := New(srv.URL).Solve(context.Background(), cardigann.SolveRequest{Method: "GET", URL: "https://site.test/"})
	var b *BlockedError
	if !errors.As(err, &b) || !errors.Is(err, cardigann.ErrChallenge) || !errors.Is(err, ErrUnavailable) {
		t.Fatalf("want a BlockedError that is both: %v", err)
	}
	if strings.Contains(err.Error(), "not available") || !strings.Contains(err.Error(), "blocked by a challenge") || !strings.Contains(err.Error(), "impersonate, camoucat") {
		t.Fatalf("message: %v", err)
	}
	// an error without the code (an older Locksmith, a timeout) stays a plain ErrUnavailable
	srv2 := fakeLocksmith(t, nil, `{"status":"error","message":"timed out"}`)
	defer srv2.Close()
	_, err = New(srv2.URL).Solve(context.Background(), cardigann.SolveRequest{Method: "GET", URL: "https://site.test/"})
	if errors.Is(err, cardigann.ErrChallenge) || !errors.Is(err, ErrUnavailable) {
		t.Fatalf("plain error: %v", err)
	}
}

// A Locksmith that cannot be reached at all (nothing listening) is an UnreachableError, so the app can tell "down" from
// "answered badly" or "ran out of time"; it is still an ErrUnavailable.
func TestClosedPortIsUnreachable(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close() // nothing listens there now
	c := New("http://" + addr)
	_, err = c.Solve(context.Background(), cardigann.SolveRequest{URL: "https://example.invalid/"})
	var u *UnreachableError
	if !errors.As(err, &u) || !errors.Is(err, ErrUnavailable) {
		t.Fatalf("want UnreachableError, got %T %v", err, err)
	}
}
