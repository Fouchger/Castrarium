package httpapi

import (
	"net/http"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
)

// handleListMissingEpisodes implements GET /api/v1/wanted/episodes/missing,
// the episode-level counterpart to handleListMissingMovies
// (movies_handlers.go) -- see issue #251 for why series needs its own
// Wanted list rather than reusing the movie one.
func (s *Server) handleListMissingEpisodes(w http.ResponseWriter, r *http.Request) {
	entries, err := db.ListMissingEpisodes(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve missing episodes.")
		return
	}
	if entries == nil {
		entries = []models.Episode{}
	}
	writeJSON(w, http.StatusOK, entries)
}

// handleListCutoffUnmetEpisodes implements GET /api/v1/wanted/episodes/cutoffunmet.
func (s *Server) handleListCutoffUnmetEpisodes(w http.ResponseWriter, r *http.Request) {
	entries, err := db.ListCutoffUnmetEpisodes(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve cutoff-unmet episodes.")
		return
	}
	if entries == nil {
		entries = []models.Episode{}
	}
	writeJSON(w, http.StatusOK, entries)
}
