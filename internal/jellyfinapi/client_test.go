package jellyfinapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAuthenticate(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/Users/AuthenticateByName" {
			t.Errorf("request path = %q, want /Users/AuthenticateByName", r.URL.Path)
		}
		if got := r.Header.Get("X-Emby-Authorization"); got == "" {
			t.Error("missing X-Emby-Authorization header")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"AccessToken":"tok","ServerId":"srv1","User":{"Id":"user1","Name":"alice","Policy":{"IsAdministrator":true}}}`))
	}))
	defer server.Close()

	client := NewClient(server.URL)
	result, err := client.Authenticate("alice", "secret")
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	if result.AccessToken != "tok" || result.User.ID != "user1" || result.User.Name != "alice" {
		t.Errorf("unexpected result: %+v", result)
	}
}

func TestAuthenticateFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	client := NewClient(server.URL)
	if _, err := client.Authenticate("alice", "wrong"); err == nil {
		t.Error("expected an error on a 401 response, got nil")
	}
}

func TestGetSystemInfo(t *testing.T) {
	var gotToken string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotToken = r.Header.Get("X-Emby-Token")
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"Id":"srv1","ServerName":"My Server","Version":"10.8.0"}`))
	}))
	defer server.Close()

	client := NewClient(server.URL)
	info, err := client.GetSystemInfo("tok")
	if err != nil {
		t.Fatalf("GetSystemInfo: %v", err)
	}
	if info.ServerName != "My Server" {
		t.Errorf("ServerName = %q, want %q", info.ServerName, "My Server")
	}
	if gotToken != "tok" {
		t.Errorf("X-Emby-Token header = %q, want %q", gotToken, "tok")
	}
}

func TestGetLibraries(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[{"ItemId":"1","Name":"Movies","CollectionType":"movies"},{"ItemId":"2","Name":"Shows","CollectionType":"tvshows"}]`))
	}))
	defer server.Close()

	client := NewClient(server.URL)
	libraries, err := client.GetLibraries("tok")
	if err != nil {
		t.Fatalf("GetLibraries: %v", err)
	}
	if len(libraries) != 2 || libraries[0].Name != "Movies" {
		t.Errorf("unexpected libraries: %+v", libraries)
	}
}

func TestGetItems(t *testing.T) {
	var gotQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"Items":[{"Id":"abc","Name":"Some Movie","Type":"Movie","ProviderIds":{"Tmdb":"123"}}],"TotalRecordCount":1}`))
	}))
	defer server.Close()

	client := NewClient(server.URL)
	items, total, err := client.GetItems("tok", "lib1", 0, 50)
	if err != nil {
		t.Fatalf("GetItems: %v", err)
	}
	if total != 1 || len(items) != 1 || items[0].ProviderIds["Tmdb"] != "123" {
		t.Errorf("unexpected items: %+v (total %d)", items, total)
	}
	if !strings.Contains(gotQuery, "ParentId=lib1") {
		t.Errorf("request query %q missing ParentId", gotQuery)
	}
}

func TestRefreshLibraryServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	client := NewClient(server.URL)
	if err := client.RefreshLibrary("tok"); err == nil {
		t.Error("expected an error on a non-200/204 response, got nil")
	}
}
