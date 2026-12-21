package httpapi

import (
	"net/http"

	"github.com/Fouchger/Castrarium/internal/tmdb"
)

// handleBackdrops implements GET /api/v1/backdrops, used by the login page's
// background slideshow.
func (s *Server) handleBackdrops(w http.ResponseWriter, r *http.Request) {
	backdrops, err := tmdb.GetTrendingBackdrops()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve backdrops.")
		return
	}
	writeJSON(w, http.StatusOK, backdrops)
}
