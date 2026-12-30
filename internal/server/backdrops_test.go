package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"castrarium/internal/cache"
	"castrarium/internal/tmdb"
)

func TestBackdropsHandler(t *testing.T) {
	var hits atomic.Int32
	tm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte(`{"results":[{"media_type":"movie","backdrop_path":"/a.jpg"},{"media_type":"person","backdrop_path":"/p.jpg"}]}`))
	}))
	defer tm.Close()

	h := backdropsHandler(tmdb.New("key", tm.URL), &cache.MemBlobs{}, quiet)
	for i := 0; i < 2; i++ {
		rr := httptest.NewRecorder()
		h(rr, httptest.NewRequest("GET", "/api/v1/backdrops", nil))
		if rr.Code != 200 || strings.TrimSpace(rr.Body.String()) != `["/a.jpg"]` {
			t.Fatalf("call %d: %d %q", i, rr.Code, rr.Body.String())
		}
	}
	if hits.Load() != 1 {
		t.Fatalf("TMDB hit %d times, want 1 (second call must come from cache)", hits.Load())
	}
}

func TestBackdropsNoKeyAndFailure(t *testing.T) {
	rr := httptest.NewRecorder()
	backdropsHandler(tmdb.New("", ""), &cache.MemBlobs{}, quiet)(rr, httptest.NewRequest("GET", "/", nil))
	if rr.Code != 200 || strings.TrimSpace(rr.Body.String()) != "[]" {
		t.Fatalf("no key: %d %q", rr.Code, rr.Body.String())
	}

	var hits atomic.Int32
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer bad.Close()
	h := backdropsHandler(tmdb.New("key", bad.URL), &cache.MemBlobs{}, quiet)
	for i := 0; i < 3; i++ {
		rr := httptest.NewRecorder()
		h(rr, httptest.NewRequest("GET", "/", nil))
		if rr.Code != 200 || strings.TrimSpace(rr.Body.String()) != "[]" {
			t.Fatalf("failure call %d: %d %q", i, rr.Code, rr.Body.String())
		}
	}
	if hits.Load() != 1 {
		t.Fatalf("failing TMDB hit %d times, want 1 (failure is cached briefly)", hits.Load())
	}
}

func proxyMux(base string, blobs cache.Blobs) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /imageproxy/tmdb/t/p/{size}/{file}", imageProxyHandler(base, blobs, nil, quiet))
	return mux
}

func TestImageProxy(t *testing.T) {
	var hits atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch r.URL.Path {
		case "/t/p/w1280/ok.jpg":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write([]byte("JPEGDATA"))
		case "/t/p/w1280/html.jpg":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<script>x</script>"))
		case "/t/p/w1280/huge.jpg":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write([]byte(strings.Repeat("a", maxProxiedImage+10)))
		default:
			http.NotFound(w, r)
		}
	}))
	defer up.Close()
	mux := proxyMux(up.URL, &cache.MemBlobs{})

	get := func(p string) *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest("GET", p, nil))
		return rr
	}

	for i := 0; i < 2; i++ {
		rr := get("/imageproxy/tmdb/t/p/w1280/ok.jpg")
		body, _ := io.ReadAll(rr.Body)
		if rr.Code != 200 || string(body) != "JPEGDATA" || rr.Header().Get("Content-Type") != "image/jpeg" {
			t.Fatalf("ok call %d: %d %q %q", i, rr.Code, body, rr.Header().Get("Content-Type"))
		}
	}
	if hits.Load() != 1 {
		t.Fatalf("upstream hit %d times, want 1 (second call cached)", hits.Load())
	}

	cases := map[string]int{
		"/imageproxy/tmdb/t/p/w9999/ok.jpg":          400, // size not whitelisted
		"/imageproxy/tmdb/t/p/w1280/ok.gif":          400, // extension not allowed
		"/imageproxy/tmdb/t/p/w1280/..%2Fsecret.jpg": 400, // path trickery
		"/imageproxy/tmdb/t/p/w1280/missing.jpg":     404, // upstream 404
		"/imageproxy/tmdb/t/p/w1280/html.jpg":        502, // not an image
		"/imageproxy/tmdb/t/p/w1280/huge.jpg":        502, // too large
	}
	for p, want := range cases {
		if got := get(p).Code; got != want {
			t.Errorf("%s = %d, want %d", p, got, want)
		}
	}
}
