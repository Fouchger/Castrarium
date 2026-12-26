package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandleEmbyLogin_RequiresCredentials(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/emby", strings.NewReader(`{}`))
	rr := httptest.NewRecorder()

	s.handleEmbyLogin(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 with no username/password/email, got %d", rr.Code)
	}
}

func TestHandleEmbyLogin_RequiresEmail(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/emby", strings.NewReader(`{"username":"alice","password":"secret"}`))
	rr := httptest.NewRecorder()

	s.handleEmbyLogin(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 with no email, got %d", rr.Code)
	}
}

func TestHandleSaveEmbySettings_RequiresEmbyAccount(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/settings/emby", strings.NewReader(`{"url":"http://emby.example.com"}`))
	rr := httptest.NewRecorder()

	s.handleSaveEmbySettings(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 with no linked Emby account, got %d", rr.Code)
	}
}

func TestHandleSyncEmbyLibraries_RequiresEmbyAccount(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/settings/emby/library/sync", nil)
	rr := httptest.NewRecorder()

	s.handleSyncEmbyLibraries(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 with no linked Emby account, got %d", rr.Code)
	}
}

func TestHandleUpdateEmbyLibrary_RequiresValidBody(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodPut, "/api/v1/settings/emby/library/1", strings.NewReader(`not json`))
	rr := httptest.NewRecorder()

	s.handleUpdateEmbyLibrary(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for an invalid request body, got %d", rr.Code)
	}
}

func TestHandleEmbySyncControl_RequiresValidBody(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/settings/emby/sync", strings.NewReader(`not json`))
	rr := httptest.NewRecorder()

	s.handleEmbySyncControl(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for an invalid request body, got %d", rr.Code)
	}
}
