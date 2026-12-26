package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestHandleRequestPasswordReset_RequiresEmail(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/reset-password", strings.NewReader(`{}`))
	rr := httptest.NewRecorder()

	s.handleRequestPasswordReset(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 with no email, got %d", rr.Code)
	}
}

func TestHandleConfirmPasswordReset_RequiresLongPassword(t *testing.T) {
	s := &Server{}
	r := chi.NewRouter()
	r.Post("/api/v1/auth/reset-password/{guid}", s.handleConfirmPasswordReset)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/reset-password/some-guid", strings.NewReader(`{"password":"short"}`))
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for a too-short password, got %d", rr.Code)
	}
}
