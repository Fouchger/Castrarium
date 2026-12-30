package server

import (
	"compress/gzip"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func TestRecoverer(t *testing.T) {
	h := chain(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }), quiet)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/x", nil))
	if rr.Code != 500 {
		t.Fatalf("status = %d, want 500", rr.Code)
	}
	if rr.Header().Get("X-Request-Id") == "" || rr.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing request id / security headers")
	}
}

func TestStaticETagGzipAndFallback(t *testing.T) {
	ui := fstest.MapFS{
		"index.html": {Data: []byte("<html>" + strings.Repeat("hello ", 200) + "</html>")},
		"app.js":     {Data: []byte("console.log(1)")},
	}
	h := chain(staticHandler(ui), quiet)

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Header().Get("Content-Encoding") != "gzip" {
		t.Fatal("index.html not gzipped")
	}
	zr, err := gzip.NewReader(rr.Body)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(zr)
	if !strings.Contains(string(body), "hello") {
		t.Fatal("bad gzip body")
	}
	etag := rr.Header().Get("ETag")

	req = httptest.NewRequest("GET", "/", nil)
	req.Header.Set("If-None-Match", etag)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != 304 {
		t.Fatalf("conditional GET = %d, want 304", rr.Code)
	}

	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/some/route", nil))
	if rr.Code != 200 {
		t.Fatalf("SPA fallback = %d, want 200", rr.Code)
	}
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/missing.png", nil))
	if rr.Code != 404 {
		t.Fatalf("missing asset = %d, want 404", rr.Code)
	}
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/api/v1/nope", nil))
	if rr.Code != 404 || !strings.Contains(rr.Header().Get("Content-Type"), "json") {
		t.Fatalf("api 404 = %d %q", rr.Code, rr.Header().Get("Content-Type"))
	}
}

func TestBodyLimit(t *testing.T) {
	h := chain(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			http.Error(w, "too large", http.StatusRequestEntityTooLarge)
		}
	}), quiet)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("POST", "/", strings.NewReader(strings.Repeat("a", MaxBodyBytes+1))))
	if rr.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", rr.Code)
	}
}

func TestStaticServesNamedHTMLPage(t *testing.T) {
	ui := fstest.MapFS{
		"index.html":         {Data: []byte("INDEX")},
		"login.html":         {Data: []byte("LOGIN")},
		"resetpassword.html": {Data: []byte("RESET")},
	}
	h := staticHandler(ui)
	for path, want := range map[string]string{"/login": "LOGIN", "/login.html": "LOGIN", "/other": "INDEX", "/resetpassword/abc123": "RESET", "/": "INDEX"} {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest("GET", path, nil))
		if rr.Code != 200 || rr.Body.String() != want {
			t.Errorf("%s = %d %q, want %q", path, rr.Code, rr.Body.String(), want)
		}
	}
}
