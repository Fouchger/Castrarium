package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/autosearch"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/plexsync"
	"github.com/Fouchger/Castrarium/internal/tmdb"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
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
	TmdbID           int    `json:"tmdbId"`
	QualityProfileID int    `json:"qualityProfileId"`
	RootFolder       string `json:"rootFolder"`
}

// handleAddMovie implements POST /api/v1/movies: adds a title to the
// library by TMDB id, monitored by default. Looks up the title/year/poster
// from TMDB itself rather than trusting the request body, since those are
// display data, not the client's to set. Falls back to the default quality
// profile if the caller didn't pick one.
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

	qualityProfileID, err := resolveQualityProfileID(r.Context(), s.DB, body.QualityProfileID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid qualityProfileId.")
		return
	}

	rootFolder, err := resolveRootFolder(r.Context(), s.DB, body.RootFolder)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid rootFolder. Add one under Settings > Root Folders first.")
		return
	}

	entry, err := db.AddMovieToLibrary(r.Context(), s.DB, body.TmdbID, details.Title, year, details.PosterPath, qualityProfileID, rootFolder)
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

// resolveQualityProfileID returns requested if it names a real profile, or
// the default profile if requested is 0.
func resolveQualityProfileID(ctx context.Context, pool *pgxpool.Pool, requested int) (int, error) {
	if requested == 0 {
		return db.DefaultQualityProfileID(ctx, pool)
	}
	if _, err := db.GetQualityProfile(ctx, pool, requested); err != nil {
		return 0, err
	}
	return requested, nil
}

// resolveRootFolder returns requested if it names a registered root
// folder, or the first registered one if requested is blank. Errors if
// none are registered at all, or requested doesn't match one.
func resolveRootFolder(ctx context.Context, pool *pgxpool.Pool, requested string) (string, error) {
	folders, err := db.ListRootFolders(ctx, pool)
	if err != nil {
		return "", err
	}
	if len(folders) == 0 {
		return "", errors.New("no root folders are registered")
	}
	if requested == "" {
		return folders[0].Path, nil
	}
	for _, f := range folders {
		if f.Path == requested {
			return f.Path, nil
		}
	}
	return "", errors.New("unknown root folder")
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

// handleListQualityProfiles implements GET /api/v1/qualityprofile.
func (s *Server) handleListQualityProfiles(w http.ResponseWriter, r *http.Request) {
	profiles, err := db.ListQualityProfiles(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve quality profiles.")
		return
	}
	if profiles == nil {
		profiles = []models.QualityProfile{}
	}
	writeJSON(w, http.StatusOK, profiles)
}

type setQualityProfileBody struct {
	QualityProfileID int `json:"qualityProfileId"`
}

// handleSetMovieQualityProfile implements PUT /api/v1/movies/{id}/qualityprofile.
func (s *Server) handleSetMovieQualityProfile(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	var body setQualityProfileBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	if _, err := db.GetQualityProfile(r.Context(), s.DB, body.QualityProfileID); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid qualityProfileId.")
		return
	}
	if err := db.SetMovieQualityProfile(r.Context(), s.DB, id, body.QualityProfileID); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to update this movie.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleListMissingMovies implements GET /api/v1/wanted/missing.
func (s *Server) handleListMissingMovies(w http.ResponseWriter, r *http.Request) {
	entries, err := db.ListMissingMovies(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve missing movies.")
		return
	}
	if entries == nil {
		entries = []models.MovieLibraryEntry{}
	}
	writeJSON(w, http.StatusOK, entries)
}

// handleListCutoffUnmetMovies implements GET /api/v1/wanted/cutoffunmet.
func (s *Server) handleListCutoffUnmetMovies(w http.ResponseWriter, r *http.Request) {
	entries, err := db.ListCutoffUnmetMovies(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve cutoff-unmet movies.")
		return
	}
	if entries == nil {
		entries = []models.MovieLibraryEntry{}
	}
	writeJSON(w, http.StatusOK, entries)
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
		qualityProfileID, err := db.DefaultQualityProfileID(context.Background(), s.DB)
		if err != nil {
			applog.Warnf("Movies", "addApprovedMovieToLibrary: no default quality profile: %v", err)
			return
		}
		rootFolder, err := defaultRootFolder(context.Background(), s.DB, "movie")
		if err != nil {
			applog.Warnf("Movies", "addApprovedMovieToLibrary: no root folder registered: %v", err)
			return
		}
		entry, err := db.AddMovieToLibrary(context.Background(), s.DB, req.Media.TmdbID, details.Title, year, details.PosterPath, qualityProfileID, rootFolder)
		if err != nil {
			if !errors.Is(err, db.ErrAlreadyInLibrary) {
				applog.Warnf("Movies", "addApprovedMovieToLibrary: failed to add tmdbId %d: %v", req.Media.TmdbID, err)
				return
			}
			entry, err = db.GetMovieLibraryEntryByTmdbID(context.Background(), s.DB, req.Media.TmdbID)
			if err != nil {
				applog.Warnf("Movies", "addApprovedMovieToLibrary: looking up existing entry for tmdbId %d: %v", req.Media.TmdbID, err)
				return
			}
		}

		// Enqueue an immediate search rather than leaving this movie for
		// the next hourly "Movie Auto Search" scan (see issue #15) — the
		// request flow itself doesn't change, this just makes its
		// existing downstream library-add step actually drive #246's
		// automation right away.
		if entry.HasFile {
			// Already on disk: the request is fulfilled straight away.
			plexsync.CompleteAndNotify(context.Background(), s.DB, "movie", req.Media.TmdbID, false)
			return
		}
		if s.Queue == nil {
			return
		}
		if err := autosearch.EnqueueMovie(s.Queue, entry.ID); err != nil {
			applog.Warnf("Movies", "addApprovedMovieToLibrary: enqueueing search for %q: %v", entry.Title, err)
		}
	}()
}
