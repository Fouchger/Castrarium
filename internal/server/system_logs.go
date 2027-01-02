package server

import (
	"net/http"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/logbuf"
)

// System > Logs (issue #360): the most recent application log entries, as Seerr's Settings > Logs reads them. Admin only. The
// buffer (internal/logbuf) strips secrets before an entry is stored, so nothing sensitive can reach this page.

func (s *Server) logsRoutes(opts Options) {
	s.mux.Handle("GET /api/v1/system/logs", need(func(w http.ResponseWriter, r *http.Request) { serveLogs(w, r, opts.Logs) }, auth.Admin))
}

func serveLogs(w http.ResponseWriter, r *http.Request, buf *logbuf.Buffer) {
	q := r.URL.Query()
	filter := q.Get("filter")
	switch filter {
	case "", "all", "debug", "info", "warn", "error":
	default:
		writeErr(w, http.StatusBadRequest, "filter is debug, info, warn, error or all.")
		return
	}
	take, skip := paging(q, 25)
	var all []logbuf.Entry
	if buf != nil {
		all = buf.Entries(filter, q.Get("search"))
	}
	end := skip + take
	if skip > len(all) {
		skip = len(all)
	}
	if end > len(all) {
		end = len(all)
	}
	results := []map[string]any{}
	for _, e := range all[skip:end] {
		results = append(results, map[string]any{"label": e.Label, "level": e.Level, "message": e.Message, "timestamp": e.Time.Format(time.RFC3339Nano), "data": e.Data})
	}
	writeJSON(w, http.StatusOK, map[string]any{"pageInfo": pageInfo(take, skip, int64(len(all))), "results": results})
}
