package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/go-chi/chi/v5"
)

type addWatchlistBody struct {
	TmdbID    int    `json:"tmdbId"`
	MediaType string `json:"mediaType"`
	Title     string `json:"title"`
}

// handleAddWatchlist implements POST /api/v1/watchlist, mirroring Seerr's
// watchlistRoutes.post('/').
func (s *Server) handleAddWatchlist(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "You must be logged in to add watchlist.")
		return
	}

	var body addWatchlistBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.MediaType == "" || body.TmdbID == 0 {
		writeError(w, http.StatusBadRequest, "Invalid watchlist request.")
		return
	}

	if err := db.AddWatchlistItem(r.Context(), s.DB, user.ID, body.TmdbID, body.MediaType, body.Title); err != nil {
		if errors.Is(err, db.ErrDuplicateWatchlist) {
			writeError(w, http.StatusConflict, "This title is already on the watchlist.")
			return
		}
		writeError(w, http.StatusInternalServerError, "Unable to add to watchlist.")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"tmdbId": body.TmdbID, "mediaType": body.MediaType, "title": body.Title,
	})
}

// handleDeleteWatchlist implements DELETE /api/v1/watchlist/{tmdbId},
// mirroring Seerr's watchlistRoutes.delete('/:tmdbId').
func (s *Server) handleDeleteWatchlist(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "You must be logged in to delete watchlist data.")
		return
	}

	tmdbID, err := strconv.Atoi(chi.URLParam(r, "tmdbId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid tmdbId.")
		return
	}
	mediaType := r.URL.Query().Get("mediaType")
	if mediaType != "movie" && mediaType != "tv" {
		writeError(w, http.StatusBadRequest, "Invalid mediaType query parameter.")
		return
	}

	found, err := db.RemoveWatchlistItem(r.Context(), s.DB, user.ID, tmdbID, mediaType)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to remove from watchlist.")
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "Not found.")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
