package server

import (
	"errors"
	"net/http"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/jobs"
)

// System > Jobs (issue #361), as Seerr's Settings > Jobs: the scheduled background jobs with their next run, Run now, Cancel
// and a changeable schedule. Admin only.

func jobsRoutes(mux *http.ServeMux, m *jobs.Manager) {
	mux.Handle("GET /api/v1/system/jobs", need(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, m.List())
	}, auth.Admin))
	act := func(do func(id string, r *http.Request) error, ok int) http.Handler {
		return need(func(w http.ResponseWriter, r *http.Request) {
			err := do(r.PathValue("id"), r)
			switch {
			case err == nil:
				writeJSON(w, ok, map[string]any{"ok": true})
			case errors.Is(err, jobs.ErrUnknown):
				writeErr(w, http.StatusNotFound, "There is no such job.")
			case errors.Is(err, jobs.ErrRunning), errors.Is(err, jobs.ErrNotBusy):
				writeErr(w, http.StatusConflict, "The job "+map[bool]string{true: "is already running.", false: "is not running."}[errors.Is(err, jobs.ErrRunning)])
			case errors.Is(err, jobs.ErrInterval):
				writeErr(w, http.StatusBadRequest, err.Error()+".")
			default:
				writeErr(w, http.StatusInternalServerError, "unable to save the schedule")
			}
		}, auth.Admin)
	}
	mux.Handle("POST /api/v1/system/jobs/{id}/run", act(func(id string, _ *http.Request) error { return m.RunNow(id) }, http.StatusOK))
	mux.Handle("POST /api/v1/system/jobs/{id}/cancel", act(func(id string, _ *http.Request) error { return m.Cancel(id) }, http.StatusOK))
	mux.Handle("PUT /api/v1/system/jobs/{id}/schedule", need(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Interval int64 `json:"interval"` // seconds
		}
		if !decode(w, r, &in) {
			return
		}
		act(func(id string, r *http.Request) error {
			return m.SetInterval(r.Context(), id, time.Duration(in.Interval)*time.Second)
		}, http.StatusOK).ServeHTTP(w, r)
	}, auth.Admin))
}
