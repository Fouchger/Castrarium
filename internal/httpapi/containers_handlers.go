package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/Fouchger/Castrarium/internal/dockerctl"
)

// updateAllTimeout bounds how long a detached UpdateAll run is allowed to
// take (see handleUpdateAllContainers below) — generous for pulling four
// images and recreating each changed container, but not unbounded.
const updateAllTimeout = 10 * time.Minute

// handleUpdateAllContainers implements POST
// /api/v1/settings/containers/update-all: pulls and recreates every
// container whose image changed, Settings > Docker's "Update All" button.
// Includes the app container itself, which gets recreated mid-request when
// its own image changed — the frontend warns about this before calling it.
//
// Deliberately runs UpdateAll against a context detached from the request
// (context.Background, not r.Context()) rather than relying on the
// request's own: net/http cancels r.Context() the moment the client
// disconnects, which would kill whatever `docker compose` step
// exec.CommandContext is running at that moment via UpdateAll's own
// subprocess calls — exactly the kind of disconnect "Update All"
// recreating the app container itself causes on every run that touches
// it. A client going away partway through must not leave a container
// stuck mid-recreation (confirmed live: qbittorrent left `Created`,
// never started). The bounded timeout still stops a truly stuck run from
// hanging forever.
func (s *Server) handleUpdateAllContainers(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(context.Background(), updateAllTimeout)
	defer cancel()

	if err := dockerctl.UpdateAll(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to update containers: "+err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
