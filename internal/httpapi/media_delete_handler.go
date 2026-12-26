package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/go-chi/chi/v5"
)

// handleDeleteMedia implements DELETE /api/v1/media/{id}, the "Clear Data"
// action on a title whose metadata no longer resolves.
func (s *Server) handleDeleteMedia(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid media ID.")
		return
	}
	err = db.DeleteMedia(r.Context(), s.DB, id)
	if errors.Is(err, db.ErrNotFound) {
		writeError(w, http.StatusNotFound, "Media not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to delete media.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
