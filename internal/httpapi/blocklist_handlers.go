package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/go-chi/chi/v5"
)

type blocklistResultsResponse struct {
	PageInfo struct {
		Pages   int `json:"pages"`
		Page    int `json:"page"`
		Results int `json:"results"`
	} `json:"pageInfo"`
	Results []db.BlocklistEntry `json:"results"`
}

// handleListBlocklist implements GET /api/v1/blocklist, mirroring Seerr's
// blocklistRoutes.get('/').
func (s *Server) handleListBlocklist(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	take, _ := strconv.Atoi(q.Get("take"))
	if take < 1 {
		take = 25
	}
	skip, _ := strconv.Atoi(q.Get("skip"))

	entries, total, err := db.ListBlocklist(r.Context(), s.DB, q.Get("filter"), q.Get("search"), skip, take)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve blocklisted items.")
		return
	}
	if entries == nil {
		entries = []db.BlocklistEntry{}
	}

	var resp blocklistResultsResponse
	resp.Results = entries
	resp.PageInfo.Results = total
	resp.PageInfo.Page = skip/take + 1
	if take > 0 {
		resp.PageInfo.Pages = (total + take - 1) / take
	}
	writeJSON(w, http.StatusOK, resp)
}

// handleGetBlocklistEntry implements GET /api/v1/blocklist/{tmdbId}.
func (s *Server) handleGetBlocklistEntry(w http.ResponseWriter, r *http.Request) {
	tmdbID, err := strconv.Atoi(chi.URLParam(r, "tmdbId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid tmdbId.")
		return
	}
	mediaType := r.URL.Query().Get("mediaType")
	if mediaType != "movie" && mediaType != "tv" {
		writeError(w, http.StatusBadRequest, "Invalid or missing mediaType query parameter.")
		return
	}

	entry, err := db.GetBlocklistEntry(r.Context(), s.DB, mediaType, tmdbID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "Blocklist item not found.")
			return
		}
		writeError(w, http.StatusInternalServerError, "Unable to retrieve blocklist item.")
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

type addBlocklistBody struct {
	TmdbID    int    `json:"tmdbId"`
	MediaType string `json:"mediaType"`
	Title     string `json:"title"`
	User      int    `json:"user"`
}

// handleAddBlocklist implements POST /api/v1/blocklist, mirroring Seerr's
// blocklistRoutes.post('/'). Collection-wide blocklisting
// (POST /blocklist/collection/:id in upstream) isn't ported: this rewrite's
// collection page doesn't yet drive the bulk eye-button flow that uses it.
func (s *Server) handleAddBlocklist(w http.ResponseWriter, r *http.Request) {
	var body addBlocklistBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	if body.MediaType != "movie" && body.MediaType != "tv" {
		writeError(w, http.StatusBadRequest, "Invalid mediaType.")
		return
	}

	if err := db.AddToBlocklist(r.Context(), s.DB, body.MediaType, body.TmdbID, body.Title, body.User); err != nil {
		if errors.Is(err, db.ErrAlreadyBlocklisted) {
			writeError(w, http.StatusPreconditionFailed, "Item already blocklisted")
			return
		}
		writeError(w, http.StatusInternalServerError, "Unable to add item to blocklist.")
		return
	}
	w.WriteHeader(http.StatusCreated)
}

// handleRemoveBlocklist implements DELETE /api/v1/blocklist/{tmdbId}.
func (s *Server) handleRemoveBlocklist(w http.ResponseWriter, r *http.Request) {
	tmdbID, err := strconv.Atoi(chi.URLParam(r, "tmdbId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid tmdbId.")
		return
	}
	mediaType := r.URL.Query().Get("mediaType")
	if mediaType != "movie" && mediaType != "tv" {
		writeError(w, http.StatusBadRequest, "Invalid or missing mediaType query parameter.")
		return
	}

	if _, err := db.GetBlocklistEntry(r.Context(), s.DB, mediaType, tmdbID); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "Blocklist item not found.")
			return
		}
		writeError(w, http.StatusInternalServerError, "Unable to remove item from blocklist.")
		return
	}

	if err := db.RemoveFromBlocklist(r.Context(), s.DB, mediaType, tmdbID); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to remove item from blocklist.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
