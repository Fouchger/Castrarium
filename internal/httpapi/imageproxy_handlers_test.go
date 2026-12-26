package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestHandleImageProxy_UnknownProviderNotFound(t *testing.T) {
	s := &Server{}
	r := chi.NewRouter()
	r.Get("/imageproxy/{provider}/*", s.handleImageProxy)

	req := httptest.NewRequest(http.MethodGet, "/imageproxy/unknown/foo.jpg", nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown provider, got %d", rr.Code)
	}
}
