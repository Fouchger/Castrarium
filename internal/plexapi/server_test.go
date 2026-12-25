package plexapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRefreshPath(t *testing.T) {
	var gotPath, gotQuery, gotToken string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		gotToken = r.Header.Get("X-Plex-Token")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := &ServerClient{baseURL: server.URL, authToken: "secret-token", httpClient: server.Client()}

	err := client.RefreshPath("3", "/data/movies/Some Movie (2024)/Some Movie (2024).mkv")
	if err != nil {
		t.Fatalf("RefreshPath: %v", err)
	}

	if want := "/library/sections/3/refresh"; gotPath != want {
		t.Errorf("request path = %q, want %q", gotPath, want)
	}
	if !strings.Contains(gotQuery, "path=") {
		t.Errorf("request query %q missing a path parameter", gotQuery)
	}
	if gotToken != "secret-token" {
		t.Errorf("X-Plex-Token header = %q, want %q", gotToken, "secret-token")
	}
}

func TestRefreshPathServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	client := &ServerClient{baseURL: server.URL, authToken: "t", httpClient: server.Client()}
	if err := client.RefreshPath("3", "/data/movies/x.mkv"); err == nil {
		t.Error("expected an error on a non-200 response, got nil")
	}
}
