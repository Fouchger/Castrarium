package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/indexers"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/go-chi/chi/v5"
)

// handleListIndexers implements GET /api/v1/indexer, mirroring Prowlarr's
// Indexers list page.
func (s *Server) handleListIndexers(w http.ResponseWriter, r *http.Request) {
	list, err := db.ListIndexers(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve indexers.")
		return
	}
	if list == nil {
		list = []db.Indexer{}
	}
	writeJSON(w, http.StatusOK, list)
}

// handleGetIndexer implements GET /api/v1/indexer/{id}.
func (s *Server) handleGetIndexer(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid indexer id.")
		return
	}
	ix, err := db.GetIndexer(r.Context(), s.DB, id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "Indexer not found.")
			return
		}
		writeError(w, http.StatusInternalServerError, "Unable to retrieve indexer.")
		return
	}
	writeJSON(w, http.StatusOK, ix)
}

type indexerBody struct {
	Name       string `json:"name"`
	Enabled    bool   `json:"enabled"`
	Protocol   string `json:"protocol"`
	BaseURL    string `json:"baseUrl"`
	APIPath    string `json:"apiPath"`
	APIKey     string `json:"apiKey"`
	Categories []int  `json:"categories"`
	Priority   int    `json:"priority"`
	Tags       []string `json:"tags"`
}

func (b indexerBody) toIndexer() db.Indexer {
	apiPath := b.APIPath
	if apiPath == "" {
		apiPath = "/api"
	}
	priority := b.Priority
	if priority == 0 {
		priority = 25
	}
	return db.Indexer{
		Name:           b.Name,
		Enabled:        b.Enabled,
		Protocol:       b.Protocol,
		Implementation: models.IndexerImplementationTorznab,
		BaseURL:        strings.TrimSpace(b.BaseURL),
		APIPath:        apiPath,
		APIKey:         b.APIKey,
		Categories:     b.Categories,
		Priority:       priority,
		Tags:           b.Tags,
	}
}

func (b indexerBody) validate() string {
	if strings.TrimSpace(b.Name) == "" {
		return "An indexer name is required."
	}
	if b.Protocol != models.IndexerProtocolTorrent && b.Protocol != models.IndexerProtocolUsenet {
		return "Protocol must be 'torrent' or 'usenet'."
	}
	if strings.TrimSpace(b.BaseURL) == "" {
		return "A base URL is required."
	}
	return ""
}

// handleCreateIndexer implements POST /api/v1/indexer, mirroring Prowlarr's
// "Add Indexer" flow.
func (s *Server) handleCreateIndexer(w http.ResponseWriter, r *http.Request) {
	var body indexerBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	if msg := body.validate(); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	ix, err := db.CreateIndexer(r.Context(), s.DB, body.toIndexer())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to create indexer.")
		return
	}
	writeJSON(w, http.StatusCreated, ix)
}

// handleUpdateIndexer implements PUT /api/v1/indexer/{id}.
func (s *Server) handleUpdateIndexer(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid indexer id.")
		return
	}
	var body indexerBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	if msg := body.validate(); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	ix, err := db.UpdateIndexer(r.Context(), s.DB, id, body.toIndexer())
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "Indexer not found.")
			return
		}
		writeError(w, http.StatusInternalServerError, "Unable to update indexer.")
		return
	}
	writeJSON(w, http.StatusOK, ix)
}

// handleDeleteIndexer implements DELETE /api/v1/indexer/{id}.
func (s *Server) handleDeleteIndexer(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid indexer id.")
		return
	}
	if err := db.DeleteIndexer(r.Context(), s.DB, id); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "Indexer not found.")
			return
		}
		writeError(w, http.StatusInternalServerError, "Unable to delete indexer.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleTestIndexer implements POST /api/v1/indexer/{id}/test, mirroring
// Prowlarr's per-indexer "Test" button: calls the indexer's Torznab `caps`
// endpoint and records the attempt to history either way.
func (s *Server) handleTestIndexer(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid indexer id.")
		return
	}
	ix, err := db.GetIndexer(r.Context(), s.DB, id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "Indexer not found.")
			return
		}
		writeError(w, http.StatusInternalServerError, "Unable to retrieve indexer.")
		return
	}

	start := time.Now()
	testErr := indexers.TestCaps(r.Context(), indexers.Target{
		BaseURL: ix.BaseURL,
		APIPath: ix.APIPath,
		APIKey:  ix.APIKey,
	})
	elapsed := int(time.Since(start).Milliseconds())

	entry := db.IndexerHistoryEntry{
		IndexerID: ix.ID,
		EventType: models.IndexerHistoryEventTest,
		Success:   testErr == nil,
		ElapsedMs: elapsed,
	}
	if testErr != nil {
		entry.ErrorMessage = testErr.Error()
	}
	_ = db.RecordIndexerHistory(r.Context(), s.DB, entry)

	if testErr != nil {
		writeError(w, http.StatusBadGateway, testErr.Error())
		return
	}
	w.WriteHeader(http.StatusOK)
}

// handleSearchIndexers implements GET /api/v1/indexer/search, mirroring
// Prowlarr's Search page: queries every enabled indexer and merges results.
func (s *Server) handleSearchIndexers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	query := q.Get("query")
	var categories []int
	if catParam := q.Get("categories"); catParam != "" {
		for _, c := range strings.Split(catParam, ",") {
			if n, err := strconv.Atoi(strings.TrimSpace(c)); err == nil {
				categories = append(categories, n)
			}
		}
	}

	list, err := db.ListIndexers(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve indexers.")
		return
	}

	type searchResult struct {
		IndexerID   int                 `json:"indexerId"`
		IndexerName string              `json:"indexerName"`
		Releases    []indexers.Release  `json:"releases"`
		Error       string              `json:"error,omitempty"`
	}
	results := make([]searchResult, 0, len(list))

	for _, ix := range list {
		if !ix.Enabled {
			continue
		}
		start := time.Now()
		releases, err := indexers.Search(r.Context(), indexers.Target{
			BaseURL:    ix.BaseURL,
			APIPath:    ix.APIPath,
			APIKey:     ix.APIKey,
			Categories: ix.Categories,
		}, query, categories)
		elapsed := int(time.Since(start).Milliseconds())

		entry := db.IndexerHistoryEntry{
			IndexerID:  ix.ID,
			EventType:  models.IndexerHistoryEventSearch,
			Query:      query,
			Categories: categories,
			Success:    err == nil,
			ElapsedMs:  elapsed,
		}
		res := searchResult{IndexerID: ix.ID, IndexerName: ix.Name}
		if err != nil {
			entry.ErrorMessage = err.Error()
			res.Error = err.Error()
		} else {
			res.Releases = releases
		}
		_ = db.RecordIndexerHistory(r.Context(), s.DB, entry)
		results = append(results, res)
	}

	writeJSON(w, http.StatusOK, results)
}

// handleListIndexerHistory implements GET /api/v1/indexer/history, mirroring
// Prowlarr's History page.
func (s *Server) handleListIndexerHistory(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	take, _ := strconv.Atoi(q.Get("take"))
	if take < 1 {
		take = 50
	}
	skip, _ := strconv.Atoi(q.Get("skip"))

	entries, total, err := db.ListIndexerHistory(r.Context(), s.DB, skip, take)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve indexer history.")
		return
	}
	if entries == nil {
		entries = []db.IndexerHistoryEntry{}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"pageInfo": map[string]int{
			"page":    skip/take + 1,
			"pages":   (total + take - 1) / take,
			"results": total,
		},
		"results": entries,
	})
}
