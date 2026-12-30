package tmdb

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const trendingJSON = `{"results":[
 {"media_type":"movie","backdrop_path":"/aaa.jpg"},
 {"media_type":"person","backdrop_path":"/person.jpg"},
 {"media_type":"tv","backdrop_path":null},
 {"media_type":"tv","backdrop_path":"/../evil.jpg"},
 {"media_type":"tv","backdrop_path":"/bbb.png"},
 {"media_type":"movie","backdrop_path":"/aaa.jpg"}
]}`

func TestTrendingBackdropsFiltersAndAuthenticates(t *testing.T) {
	var gotKeyParam, gotAuth, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKeyParam, gotAuth, gotPath = r.URL.Query().Get("api_key"), r.Header.Get("Authorization"), r.URL.Path
		_, _ = w.Write([]byte(trendingJSON))
	}))
	defer srv.Close()

	got, err := New("plainkey", srv.URL).TrendingBackdrops(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "/aaa.jpg,/bbb.png" {
		t.Fatalf("paths = %v", got)
	}
	if gotPath != "/trending/all/week" || gotKeyParam != "plainkey" || gotAuth != "" {
		t.Fatalf("v3 key: path=%q param=%q auth=%q", gotPath, gotKeyParam, gotAuth)
	}

	jwt := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb.cccccccccccccccccccc"
	if _, err := New(jwt, srv.URL).TrendingBackdrops(context.Background()); err != nil {
		t.Fatal(err)
	}
	if gotKeyParam != "" || gotAuth != "Bearer "+jwt {
		t.Fatalf("v4 token: param=%q auth=%q", gotKeyParam, gotAuth)
	}
}

func TestDisabledAndErrorsNeverLeakTheKey(t *testing.T) {
	if _, err := New("", "").TrendingBackdrops(context.Background()); err != ErrNoKey {
		t.Fatalf("err = %v, want ErrNoKey", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "nope", http.StatusUnauthorized)
	}))
	srv.Close() // closed: the request fails with a connection error
	_, err := New("secretkey123", srv.URL).TrendingBackdrops(context.Background())
	if err == nil || strings.Contains(err.Error(), "secretkey123") {
		t.Fatalf("error missing or leaks the key: %v", err)
	}
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer bad.Close()
	if _, err := New("k", bad.URL).TrendingBackdrops(context.Background()); err == nil {
		t.Fatal("expected error for 401")
	}
}
