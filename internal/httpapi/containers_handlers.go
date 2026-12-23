package httpapi

import (
	"net/http"

	"github.com/Fouchger/Castrarium/internal/dockerctl"
)

// handleUpdateAllContainers implements POST
// /api/v1/settings/containers/update-all: pulls and recreates every
// container whose image changed, Settings > Docker's "Update All" button.
// Includes the app container itself, which gets recreated mid-request when
// its own image changed — the frontend warns about this before calling it.
func (s *Server) handleUpdateAllContainers(w http.ResponseWriter, r *http.Request) {
	if err := dockerctl.UpdateAll(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to update containers: "+err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
