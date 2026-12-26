package auth

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSessionCookieSecureOnlyOverHTTPS(t *testing.T) {
	for name, tc := range map[string]struct {
		prepare func(*http.Request)
		want    bool
	}{
		"plain http":     {func(*http.Request) {}, false},
		"direct TLS":     {func(r *http.Request) { r.TLS = &tls.ConnectionState{} }, true},
		"behind a proxy": {func(r *http.Request) { r.Header.Set("X-Forwarded-Proto", "https") }, true},
	} {
		r := httptest.NewRequest(http.MethodPost, "/", nil)
		tc.prepare(r)
		w := httptest.NewRecorder()
		SetSessionCookie(w, r, "id", time.Now().Add(time.Hour))
		if got := w.Result().Cookies()[0].Secure; got != tc.want {
			t.Errorf("%s: Secure = %v, want %v", name, got, tc.want)
		}
	}
}
