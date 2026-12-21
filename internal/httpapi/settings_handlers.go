package httpapi

import (
	"net/http"

	"github.com/Fouchger/Castrarium/internal/settingsapi"
)

// handlePublicSettings implements GET /api/v1/settings/public, the
// unauthenticated subset of settings the frontend needs before login.
func (s *Server) handlePublicSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := settingsapi.Get(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load settings.")
		return
	}
	writeJSON(w, http.StatusOK, settings.Public())
}
