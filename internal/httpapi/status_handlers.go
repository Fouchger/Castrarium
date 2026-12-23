package httpapi

import (
	"net/http"

	"github.com/Fouchger/Castrarium/internal/githubrepo"
	"github.com/Fouchger/Castrarium/internal/version"
)

type statusResponse struct {
	CommitSHA       string `json:"commitSha"`
	LatestCommitSHA string `json:"latestCommitSha,omitempty"`
	UpdateAvailable bool   `json:"updateAvailable"`
}

// handleStatus implements GET /api/v1/status: this build's own commit vs.
// main's current tip on GitHub — the Go equivalent of Seerr's own
// update-available check. Settings > Docker's bottom-of-sidebar version
// badge reads this, and its "Update" action is a client-side decision
// based on updateAvailable, not anything this endpoint does itself.
func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	resp := statusResponse{CommitSHA: version.CommitSHA}

	if version.CommitSHA != "local" {
		if latest, err := githubrepo.LatestCommitSHA(r.Context()); err == nil {
			resp.LatestCommitSHA = latest
			resp.UpdateAvailable = latest != version.CommitSHA
		}
	}

	writeJSON(w, http.StatusOK, resp)
}
