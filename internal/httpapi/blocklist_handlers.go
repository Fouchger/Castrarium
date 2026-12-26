package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/tmdb"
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

	viewer, _ := auth.UserFromContext(r.Context())
	for i := range entries {
		entries[i] = redactBlocklistEntry(viewer, entries[i])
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
	viewer, _ := auth.UserFromContext(r.Context())
	writeJSON(w, http.StatusOK, redactBlocklistEntry(viewer, entry))
}

type addBlocklistBody struct {
	TmdbID    int    `json:"tmdbId"`
	MediaType string `json:"mediaType"`
	Title     string `json:"title"`
	User      int    `json:"user"`
}

// handleAddBlocklist implements POST /api/v1/blocklist, mirroring Seerr's
// blocklistRoutes.post('/').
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

// collectionPartIDs fetches a collection from TMDB and returns its unique
// movie part tmdbIds plus a tmdbId->title lookup, mirroring upstream's
// `[...new Map(collection.parts.map((p) => [p.id, p])).values()]` dedupe.
func collectionPartIDs(collectionID int) ([]int, map[int]string, error) {
	collection, err := tmdb.GetCollectionDetails(collectionID)
	if err != nil {
		return nil, nil, err
	}
	seen := map[int]bool{}
	ids := make([]int, 0, len(collection.Parts))
	titles := make(map[int]string, len(collection.Parts))
	for _, part := range collection.Parts {
		if seen[part.ID] {
			continue
		}
		seen[part.ID] = true
		ids = append(ids, part.ID)
		titles[part.ID] = part.Title
	}
	return ids, titles, nil
}

// handleAddCollectionBlocklist implements POST /api/v1/blocklist/collection/{id},
// mirroring Seerr's blocklistRoutes.post('/collection/:id'): blocklists
// every movie in the collection, skipping parts already blocklisted.
func (s *Server) handleAddCollectionBlocklist(w http.ResponseWriter, r *http.Request) {
	collectionID, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid collection id.")
		return
	}
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Please sign in.")
		return
	}

	ids, titles, err := collectionPartIDs(collectionID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to look up collection.")
		return
	}
	if err := db.AddCollectionToBlocklist(r.Context(), s.DB, ids, titles, user.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to blocklist collection.")
		return
	}
	w.WriteHeader(http.StatusCreated)
}

// handleRemoveCollectionBlocklist implements
// DELETE /api/v1/blocklist/collection/{id}, mirroring Seerr's
// blocklistRoutes.delete('/collection/:id').
func (s *Server) handleRemoveCollectionBlocklist(w http.ResponseWriter, r *http.Request) {
	collectionID, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid collection id.")
		return
	}

	ids, _, err := collectionPartIDs(collectionID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to look up collection.")
		return
	}
	if err := db.RemoveCollectionFromBlocklist(r.Context(), s.DB, ids); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to remove collection from blocklist.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
