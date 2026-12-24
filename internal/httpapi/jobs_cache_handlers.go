package httpapi

import (
	"net/http"

	"github.com/Fouchger/Castrarium/internal/cache"
	"github.com/Fouchger/Castrarium/internal/jobs"
	"github.com/go-chi/chi/v5"
)

// handleGetJobs implements GET /api/v1/settings/jobs: every registered
// scheduled job's current status, for Settings > Jobs & Cache's Jobs table.
func (s *Server) handleGetJobs(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, jobs.List())
}

// handleRunJob implements POST /api/v1/settings/jobs/{jobId}/run: the Jobs
// table's "Run Now" button.
func (s *Server) handleRunJob(w http.ResponseWriter, r *http.Request) {
	job := jobs.ByID(chi.URLParam(r, "jobId"))
	if job == nil {
		writeError(w, http.StatusNotFound, "Unknown job.")
		return
	}
	job.RunNow()
	writeJSON(w, http.StatusOK, job.Status())
}

// handleGetCaches implements GET /api/v1/settings/cache: every registered
// cache's current hit/miss/key-count stats, for Settings > Jobs & Cache's
// Cache table.
func (s *Server) handleGetCaches(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, cache.List())
}

// handleFlushCache implements POST /api/v1/settings/cache/{cacheName}/flush:
// the Cache table's "Flush Cache" button.
func (s *Server) handleFlushCache(w http.ResponseWriter, r *http.Request) {
	c := cache.ByID(chi.URLParam(r, "cacheId"))
	if c == nil {
		writeError(w, http.StatusNotFound, "Unknown cache.")
		return
	}
	c.Flush()
	writeJSON(w, http.StatusOK, c.Stats())
}
