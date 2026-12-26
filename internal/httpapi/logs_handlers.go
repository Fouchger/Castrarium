package httpapi

import (
	"net/http"
	"path/filepath"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/dockerctl"
)

// LogFilePath is where applog persists entries, inside this container's
// bind-mounted view of the project directory (see docker-compose.yml's app
// service), the same appdata/<service> convention as postgres/gluetun/
// qbittorrent use for their own on-host, backupable data.
func LogFilePath() string {
	return filepath.Join(dockerctl.ProjectDir(), "appdata", "logs", "castrarium.log")
}

type logEntryResponse struct {
	Timestamp string         `json:"timestamp"`
	Level     string         `json:"level"`
	Label     string         `json:"label,omitempty"`
	Message   string         `json:"message"`
	Data      map[string]any `json:"data,omitempty"`
}

type logsResultsResponse struct {
	PageInfo struct {
		Pages    int `json:"pages"`
		Page     int `json:"page"`
		Results  int `json:"results"`
		PageSize int `json:"pageSize"`
	} `json:"pageInfo"`
	Results []logEntryResponse `json:"results"`
}

// handleGetLogs implements GET /api/v1/settings/logs, matching upstream's
// query params (take/skip/filter/search) and response shape.
func (s *Server) handleGetLogs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	take, _ := strconv.Atoi(q.Get("take"))
	if take <= 0 {
		take = 25
	}
	skip, _ := strconv.Atoi(q.Get("skip"))
	skip = max(skip, 0)

	result, err := applog.Query(LogFilePath(), applog.QueryOptions{
		Take:   take,
		Skip:   skip,
		Filter: q.Get("filter"),
		Search: q.Get("search"),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to read logs.")
		return
	}

	resp := logsResultsResponse{}
	resp.PageInfo.Pages = (result.Total + take - 1) / take
	resp.PageInfo.Page = skip/take + 1
	resp.PageInfo.Results = result.Total
	resp.PageInfo.PageSize = take
	resp.Results = make([]logEntryResponse, len(result.Entries))
	for i, e := range result.Entries {
		resp.Results[i] = logEntryResponse{
			Timestamp: e.Timestamp.Format("2006-01-02T15:04:05.000Z"),
			Level:     e.Level,
			Label:     e.Label,
			Message:   e.Message,
			Data:      e.Data,
		}
	}

	writeJSON(w, http.StatusOK, resp)
}
