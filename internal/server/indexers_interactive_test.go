package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"testing"

	"castrarium/internal/auth"
	"castrarium/internal/cardigann"
	"castrarium/internal/solver"
)

const testSession = "0123456789abcdef0123456789abcdef"

// sidecarStub is a Locksmith that only knows the interactive endpoints.
type sidecarStub struct {
	mu       sync.Mutex
	started  []string
	inputs   [][]any
	full     bool
	finished bool
	canceled bool
}

func (s *sidecarStub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ok := strings.Contains(r.URL.Path, "/interactive/"+testSession)
	switch {
	case r.Method == "POST" && r.URL.Path == "/interactive":
		if s.full {
			w.WriteHeader(429)
			w.Write([]byte(`{"detail":"3 interactive sessions are already open"}`))
			return
		}
		var in struct{ URL string }
		json.NewDecoder(r.Body).Decode(&in)
		s.started = append(s.started, in.URL)
		fmt.Fprintf(w, `{"id":%q,"width":1280,"height":800,"maxSeconds":600,"idleSeconds":120}`, testSession)
	case !ok || s.finished || s.canceled:
		w.WriteHeader(404)
		w.Write([]byte(`{"detail":"over"}`))
	case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/frame"):
		w.Header().Set("Content-Type", "image/jpeg")
		w.Write([]byte("\xff\xd8frame"))
	case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/input"):
		var in struct{ Events []any }
		json.NewDecoder(r.Body).Decode(&in)
		s.inputs = append(s.inputs, in.Events)
		w.Write([]byte(`{"ok":true}`))
	case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/finish"):
		s.finished = true
		w.Write([]byte(`{"cookies":[{"name":"clr","value":"1","domain":"x","path":"/"},{"name":"other","value":"2","domain":"x","path":"/"}],"cookieHeader":"clr=1; other=2","userAgent":"HumanUA","url":"http://x/"}`))
	case r.Method == "DELETE":
		s.canceled = true
		w.Write([]byte(`{"ok":true}`))
	}
}

func TestInteractiveSolveSavesTheBrowserSession(t *testing.T) {
	site := defTestServer(t)
	// A protected tracker: only a browser that holds the clearance cookie, with the user agent that earned it, gets in.
	u, _ := url.Parse(site.URL)
	proxy := httputil.NewSingleHostReverseProxy(u)
	var gateHits sync.Map
	gate := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("clr")
		if err != nil || c.Value != "1" || r.UserAgent() != "HumanUA" {
			gateHits.Store("blocked", true)
			http.Error(w, "Just a moment...", http.StatusForbidden)
			return
		}
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(gate.Close)
	cat := cardigann.NewCatalog()
	if err := cat.Add("fixture.yml", []byte(defTestDefinition(gate.URL))); err != nil {
		t.Fatal(err)
	}

	// Without the solver there is nothing to open.
	e0 := setupWith(t, func(o *Options) { o.Definitions = cat })
	o0 := e0.admin(t)
	code, ix := o0.do("POST", "/api/v1/indexers", map[string]any{"name": "Fixture", "protocol": "cardigann", "definitionId": "fixture",
		"settings": map[string]string{"username": "bob", "password": "SECRETPW"}})
	want(t, "add", code, 201)
	code, out := o0.do("POST", fmt.Sprintf("/api/v1/indexers/%d/interactive", int64(ix["id"].(float64))), nil)
	want(t, "no solver", code, 503)
	if !strings.Contains(fmt.Sprint(out["error"]), "solver") {
		t.Fatalf("message: %v", out)
	}

	stub := &sidecarStub{}
	sidecar := httptest.NewServer(stub)
	t.Cleanup(sidecar.Close)
	e := setupWith(t, func(o *Options) { o.Definitions = cat; o.Solver = solver.New(sidecar.URL) })
	o := e.admin(t)
	code, ix = o.do("POST", "/api/v1/indexers", map[string]any{"name": "Fixture", "protocol": "cardigann", "definitionId": "fixture",
		"settings": map[string]string{"username": "bob", "password": "SECRETPW"}})
	want(t, "add", code, 201)
	id := int64(ix["id"].(float64))
	base := fmt.Sprintf("/api/v1/indexers/%d/interactive", id)

	// The check blocks the indexer until a person has solved it.
	code, out = o.do("POST", fmt.Sprintf("/api/v1/indexers/%d/test", id), nil)
	want(t, "test before", code, 200)
	if out["ok"] == true {
		t.Fatalf("the protected site let the runner in: %v", out)
	}

	// permissions: a user without ManageSettings cannot open a browser
	viewer, _ := e.member(t, o, "viewer@example.com", auth.Vote)
	code, _ = viewer.do("POST", base, nil)
	want(t, "viewer", code, 403)

	// start: the address is the indexer's own
	code, s := o.do("POST", base, nil)
	want(t, "start", code, 200)
	if s["session"] != testSession || s["width"].(float64) != 1280 || s["url"] != gate.URL || len(stub.started) != 1 || stub.started[0] != gate.URL {
		t.Fatalf("start: %v %v", s, stub.started)
	}
	sess := base + "/" + testSession

	// the picture and the input go through, for the user and indexer that started the session only
	resp, err := o.http.Get(e.srv.URL + sess + "/frame")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/jpeg" || !strings.HasPrefix(string(b), "\xff\xd8") {
		t.Fatalf("frame: %d %q", resp.StatusCode, b)
	}
	code, _ = o.do("POST", sess+"/input", map[string]any{"events": []map[string]any{{"type": "mouse_down", "x": 1, "y": 2}}})
	want(t, "input", code, 200)
	if len(stub.inputs) != 1 {
		t.Fatalf("the events did not reach the sidecar: %v", stub.inputs)
	}
	code, _ = o.do("POST", sess+"/input", map[string]any{"events": []map[string]any{}})
	want(t, "no events", code, 400)
	code, _ = viewer.do("POST", sess+"/input", map[string]any{"events": []map[string]any{{"type": "type", "text": "x"}}})
	want(t, "someone else's session", code, 403)
	code, _ = o.do("POST", fmt.Sprintf("/api/v1/indexers/%d/interactive/%s/input", id+1, testSession), map[string]any{"events": []map[string]any{{"type": "type", "text": "x"}}})
	want(t, "another indexer's session", code, 404)
	code, _ = o.do("POST", base+"/not-an-id/input", map[string]any{"events": []map[string]any{{"type": "type", "text": "x"}}})
	want(t, "made-up id", code, 404)

	// Done: the cookies and the user agent are sealed with the settings and used from now on
	code, out = o.do("POST", sess+"/finish", nil)
	want(t, "finish", code, 200)
	if out["saved"] != true || out["cookies"].(float64) != 2 || strings.Contains(fmt.Sprint(out), "clr=1") {
		t.Fatalf("finish: %v", out)
	}
	code, _ = o.do("POST", sess+"/finish", nil)
	want(t, "finish twice", code, 404)
	code, out = o.do("GET", "/api/v1/indexers", nil)
	_ = out
	want(t, "list", code, 200)
	code, out = o.do("POST", fmt.Sprintf("/api/v1/indexers/%d/test", id), nil)
	want(t, "test after", code, 200)
	if out["ok"] != true {
		t.Fatalf("the saved browser session was not used: %v", out)
	}

	// the cookies never reach the page, and an edit of the form keeps them
	code, put := o.do("PUT", fmt.Sprintf("/api/v1/indexers/%d", id), map[string]any{"name": "Fixture", "protocol": "cardigann", "definitionId": "fixture",
		"settings": map[string]string{"username": "bob"}})
	want(t, "update", code, 200)
	if strings.Contains(fmt.Sprint(put), "clr=1") || strings.Contains(fmt.Sprint(put), "HumanUA") || put["browserSession"] == nil {
		t.Fatalf("view after update: %v", put)
	}
	code, out = o.do("POST", fmt.Sprintf("/api/v1/indexers/%d/test", id), nil)
	want(t, "test after update", code, 200)
	if out["ok"] != true {
		t.Fatalf("an edit lost the browser session: %v", out)
	}

	// capacity and cancel
	stub.mu.Lock()
	stub.full, stub.finished = true, false
	stub.mu.Unlock()
	code, out = o.do("POST", base, nil)
	want(t, "full", code, 409)
	stub.mu.Lock()
	stub.full = false
	stub.mu.Unlock()
	code, _ = o.do("POST", base, nil)
	want(t, "start again", code, 200)
	code, _ = o.do("DELETE", sess, nil)
	want(t, "cancel", code, 200)
	if !stub.canceled {
		t.Fatal("the sidecar was not told to close the browser")
	}
	code, _ = o.do("GET", sess+"/frame", nil)
	want(t, "after cancel", code, 404)
}
