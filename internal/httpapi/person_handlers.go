package httpapi

import (
	"net/http"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/tmdb"
	"github.com/go-chi/chi/v5"
)

// handlePersonDetails implements GET /api/v1/person/{id}: the person's
// biography, birth details and profile image.
func (s *Server) handlePersonDetails(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid person ID.")
		return
	}
	details, err := tmdb.GetPersonDetails(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "Person not found.")
		return
	}
	writeJSON(w, http.StatusOK, details)
}

// handlePersonCombinedCredits implements GET
// /api/v1/person/{id}/combined_credits: every movie/TV credit the person has,
// as cast and crew, with our own mediaInfo attached the same way
// attachMediaInfo does for discover results.
func (s *Server) handlePersonCombinedCredits(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid person ID.")
		return
	}
	credits, err := tmdb.GetPersonCombinedCredits(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve credits.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"cast": s.attachMediaInfoToCredits(r, credits.Cast),
		"crew": s.attachMediaInfoToCredits(r, credits.Crew),
	})
}

func (s *Server) attachMediaInfoToCredits(r *http.Request, items []tmdb.CreditItem) []any {
	movieIDs, tvIDs := []int{}, []int{}
	for _, it := range items {
		if it.MediaType == "tv" {
			tvIDs = append(tvIDs, it.ID)
		} else if it.MediaType == "movie" {
			movieIDs = append(movieIDs, it.ID)
		}
	}
	related := map[int]any{}
	if mm, err := db.GetRelatedMedia(r.Context(), s.DB, "movie", movieIDs); err == nil {
		for id, media := range mm {
			related[id] = media
		}
	}
	if tm, err := db.GetRelatedMedia(r.Context(), s.DB, "tv", tvIDs); err == nil {
		for id, media := range tm {
			related[id] = media
		}
	}

	out := make([]any, 0, len(items))
	for _, it := range items {
		item := map[string]any{
			"id": it.ID, "mediaType": it.MediaType, "title": it.Title, "name": it.Name,
			"releaseDate": it.ReleaseDate, "firstAirDate": it.FirstAirDate,
			"posterPath": it.PosterPath, "backdropPath": it.BackdropPath,
			"overview": it.Overview, "voteAverage": it.VoteAverage, "voteCount": it.VoteCount,
		}
		if it.Character != "" {
			item["character"] = it.Character
		}
		if it.Job != "" {
			item["job"] = it.Job
		}
		if mi, ok := related[it.ID]; ok {
			item["mediaInfo"] = mi
		}
		out = append(out, item)
	}
	return out
}

// handleCollectionDetails implements GET /api/v1/collection/{id}: a movie
// collection (e.g. "The Avengers Collection") and its member movies, each
// with our own mediaInfo attached.
func (s *Server) handleCollectionDetails(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid collection ID.")
		return
	}
	details, err := tmdb.GetCollectionDetails(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "Collection not found.")
		return
	}

	ids := make([]int, 0, len(details.Parts))
	for _, p := range details.Parts {
		ids = append(ids, p.ID)
	}
	related := map[int]any{}
	if mm, err := db.GetRelatedMedia(r.Context(), s.DB, "movie", ids); err == nil {
		for id, media := range mm {
			related[id] = media
		}
	}

	parts := make([]any, 0, len(details.Parts))
	for _, p := range details.Parts {
		item := map[string]any{
			"id": p.ID, "mediaType": "movie", "title": p.Title, "releaseDate": p.ReleaseDate,
			"posterPath": p.PosterPath, "backdropPath": p.BackdropPath, "overview": p.Overview,
			"voteAverage": p.VoteAverage, "voteCount": p.VoteCount,
		}
		if mi, ok := related[p.ID]; ok {
			item["mediaInfo"] = mi
		}
		parts = append(parts, item)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"id": details.ID, "name": details.Name, "overview": details.Overview,
		"posterPath": details.PosterPath, "backdropPath": details.BackdropPath,
		"parts": parts,
	})
}
