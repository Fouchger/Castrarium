package embyapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// embyapi is a thin alias over jellyfinapi (see client.go); this just
// confirms the wiring actually works end-to-end against a real HTTP
// exchange, rather than re-testing jellyfinapi's own request/response logic.
func TestAuthenticate(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/Users/AuthenticateByName" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		if got := r.Header.Get("X-Emby-Authorization"); got == "" {
			t.Fatalf("expected an X-Emby-Authorization header")
		}
		_ = json.NewEncoder(w).Encode(AuthResult{
			AccessToken: "tok",
			ServerID:    "server-1",
			User:        AuthUser{ID: "u1", Name: "alice"},
		})
	}))
	defer server.Close()

	result, err := NewClient(server.URL).Authenticate("alice", "secret")
	if err != nil {
		t.Fatalf("Authenticate returned error: %v", err)
	}
	if result.AccessToken != "tok" || result.User.Name != "alice" {
		t.Fatalf("unexpected result: %+v", result)
	}
}
