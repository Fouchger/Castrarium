package httpapi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/Fouchger/Castrarium/internal/auth"
)

func TestWebuiProxy_StripsPrefixAndKeepsAppCredentialsBack(t *testing.T) {
	var got *http.Request
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		http.SetCookie(w, &http.Cookie{Name: "SID", Value: "abc", Path: "/", HttpOnly: true})
		io.WriteString(w, "ok")
	}))
	defer upstream.Close()
	target, _ := url.Parse(upstream.URL)

	req := httptest.NewRequest(http.MethodPost, "http://app.local/qbittorrent/api/v2/auth/login?a=1", strings.NewReader("x"))
	req.Header.Set("Origin", "http://app.local")
	req.Header.Set("Referer", "http://app.local/qbittorrent/")
	req.Header.Set("X-API-Key", "secret")
	req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: "session"})
	req.AddCookie(&http.Cookie{Name: "SID", Value: "abc"})
	rec := httptest.NewRecorder()
	webuiProxy(target).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if got.URL.RequestURI() != "/api/v2/auth/login?a=1" {
		t.Errorf("upstream URI = %q", got.URL.RequestURI())
	}
	if got.Host != target.Host {
		t.Errorf("upstream Host = %q", got.Host)
	}
	for _, h := range []string{"Origin", "Referer", "X-API-Key"} {
		if v := got.Header.Get(h); v != "" {
			t.Errorf("%s reached qbittorrent: %q", h, v)
		}
	}
	if c := got.Header.Get("Cookie"); c != "SID=abc" {
		t.Errorf("upstream Cookie = %q", c)
	}
	if c := rec.Header().Get("Set-Cookie"); !strings.Contains(c, "Path=/qbittorrent/") {
		t.Errorf("Set-Cookie = %q", c)
	}
}

func TestWebuiProxy_RefusesCrossOriginChanges(t *testing.T) {
	target, _ := url.Parse("http://127.0.0.1:1")
	for _, origin := range []string{"http://evil.example", "http://app.local:9999", "null"} {
		req := httptest.NewRequest(http.MethodPost, "http://app.local/qbittorrent/api/v2/torrents/delete", nil)
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		webuiProxy(target).ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("origin %q: status = %d", origin, rec.Code)
		}
	}
}

func TestWebuiProxy_Unreachable(t *testing.T) {
	target, _ := url.Parse("http://127.0.0.1:1")
	rec := httptest.NewRecorder()
	webuiProxy(target).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/qbittorrent/", nil))
	if rec.Code != http.StatusBadGateway {
		t.Errorf("status = %d", rec.Code)
	}
}
