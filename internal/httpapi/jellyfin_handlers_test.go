package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandleJellyfinLogin_RequiresCredentials(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/jellyfin", strings.NewReader(`{}`))
	rr := httptest.NewRecorder()

	s.handleJellyfinLogin(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 with no username/password/email, got %d", rr.Code)
	}
}

func TestHandleJellyfinLogin_RequiresEmail(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/jellyfin", strings.NewReader(`{"username":"alice","password":"secret"}`))
	rr := httptest.NewRecorder()

	s.handleJellyfinLogin(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 with no email, got %d", rr.Code)
	}
}

func TestHandleSaveJellyfinSettings_RequiresJellyfinAccount(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/settings/jellyfin", strings.NewReader(`{"url":"http://jellyfin.example.com"}`))
	rr := httptest.NewRecorder()

	s.handleSaveJellyfinSettings(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 with no linked Jellyfin account, got %d", rr.Code)
	}
}

func TestHandleSyncJellyfinLibraries_RequiresJellyfinAccount(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/settings/jellyfin/library/sync", nil)
	rr := httptest.NewRecorder()

	s.handleSyncJellyfinLibraries(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 with no linked Jellyfin account, got %d", rr.Code)
	}
}

func TestHandleUpdateJellyfinLibrary_RequiresValidBody(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodPut, "/api/v1/settings/jellyfin/library/1", strings.NewReader(`not json`))
	rr := httptest.NewRecorder()

	s.handleUpdateJellyfinLibrary(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for an invalid request body, got %d", rr.Code)
	}
}

func TestHandleJellyfinSyncControl_RequiresValidBody(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/settings/jellyfin/sync", strings.NewReader(`not json`))
	rr := httptest.NewRecorder()

	s.handleJellyfinSyncControl(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for an invalid request body, got %d", rr.Code)
	}
}
