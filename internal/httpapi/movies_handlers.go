package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/tmdb"
	"github.com/go-chi/chi/v5"
)

// handleListMovieLibrary implements GET /api/v1/movies: the Movies
// dashboard's library grid.
func (s *Server) handleListMovieLibrary(w http.ResponseWriter, r *http.Request) {
	entries, err := db.ListMovieLibrary(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve the movie library.")
		return
	}
	if entries == nil {
		entries = []models.MovieLibraryEntry{}
	}
	writeJSON(w, http.StatusOK, entries)
}

type addMovieBody struct {
	TmdbID int `json:"tmdbId"`
}

// handleAddMovie implements POST /api/v1/movies: adds a title to the
// library by TMDB id, monitored by default. Looks up the title/year/poster
// from TMDB itself rather than trusting the request body, since those are
// display data, not the client's to set.
func (s *Server) handleAddMovie(w http.ResponseWriter, r *http.Request) {
	var body addMovieBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.TmdbID == 0 {
		writeError(w, http.StatusBadRequest, "A valid tmdbId is required.")
		return
	}

	details, err := tmdb.GetMovieDetails(body.TmdbID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Unable to look up that movie on TMDB.")
		return
	}

	year := 0
	if len(details.ReleaseDate) >= 4 {
		if y, err := strconv.Atoi(details.ReleaseDate[:4]); err == nil {
			year = y
		}
	}

	entry, err := db.AddMovieToLibrary(r.Context(), s.DB, body.TmdbID, details.Title, year, details.PosterPath, "Any", "")
	if err != nil {
		if errors.Is(err, db.ErrAlreadyInLibrary) {
			writeError(w, http.StatusConflict, "This movie is already in the library.")
			return
		}
		writeError(w, http.StatusInternalServerError, "Unable to add this movie.")
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

type setMonitoredBody struct {
	Monitored bool `json:"monitored"`
}

// handleSetMovieMonitored implements PUT /api/v1/movies/{id}/monitor: the
// library grid's Monitored toggle.
func (s *Server) handleSetMovieMonitored(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	var body setMonitoredBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	if err := db.SetMovieMonitored(r.Context(), s.DB, id, body.Monitored); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to update this movie.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleRemoveMovie implements DELETE /api/v1/movies/{id}.
func (s *Server) handleRemoveMovie(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	if err := db.RemoveMovieFromLibrary(r.Context(), s.DB, id); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to remove this movie.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// addApprovedMovieToLibrary mirrors a real Overseerr+Radarr pair's own
// behavior: approving a movie request hands it to Radarr, which then
// manages it as a monitored library title. Run via `go` alongside
// notifyMediaRequest, since a slow TMDB lookup must never delay the
// request/approval response; an already-libraried title or a TMDB lookup
// failure is not an error worth surfacing here, matching that handler's own
// best-effort pattern.
func (s *Server) addApprovedMovieToLibrary(req models.MediaRequest) {
	if req.MediaType != "movie" || req.Media == nil {
		return
	}
	go func() {
		defer func() {
			if r := recover(); r != nil {
				applog.Errorf("Movies", "addApprovedMovieToLibrary: recovered from panic: %v", r)
			}
		}()

		details, err := tmdb.GetMovieDetails(req.Media.TmdbID)
		if err != nil {
			applog.Warnf("Movies", "addApprovedMovieToLibrary: TMDB lookup for %d failed: %v", req.Media.TmdbID, err)
			return
		}
		year := 0
		if len(details.ReleaseDate) >= 4 {
			if y, err := strconv.Atoi(details.ReleaseDate[:4]); err == nil {
				year = y
			}
		}
		_, err = db.AddMovieToLibrary(context.Background(), s.DB, req.Media.TmdbID, details.Title, year, details.PosterPath, "Any", "")
		if err != nil && !errors.Is(err, db.ErrAlreadyInLibrary) {
			applog.Warnf("Movies", "addApprovedMovieToLibrary: failed to add tmdbId %d: %v", req.Media.TmdbID, err)
		}
	}()
}
