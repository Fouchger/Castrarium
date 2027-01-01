package server

// Follows Seerr (seerr-team/seerr, MIT): server/routes/settings/index.ts, the "about" route, and the fields of
// SettingsAboutResponse. Re-implemented, not copied; see THIRD_PARTY_LICENSES/seerr/NOTICE.md.

import (
	"net/http"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	"castrarium/internal/auth"
)

// The data behind System > About, as Seerr's Settings > About shows it (GET /api/v1/settings/about): the version, how many
// media items and requests the app knows, where its data lives and the time zone.
type aboutAPI struct {
	db      *pgxpool.Pool
	dataDir string
	version string
}

func newAboutAPI(db *pgxpool.Pool, o Options, current string) *aboutAPI {
	return &aboutAPI{db: db, dataDir: o.ConfigDir, version: current}
}

func (a *aboutAPI) routes(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/settings/about", need(a.get, auth.ManageSettings))
}

func (a *aboutAPI) get(w http.ResponseWriter, r *http.Request) {
	var media, requests int64
	if a.db != nil {
		if err := a.db.QueryRow(r.Context(), `SELECT (SELECT count(*) FROM media_items), (SELECT count(*) FROM media_requests)`).Scan(&media, &requests); err != nil {
			writeErr(w, http.StatusInternalServerError, "Unable to read the totals.")
			return
		}
	}
	out := map[string]any{"version": a.version, "totalMediaItems": media, "totalRequests": requests, "appDataPath": a.dataDir}
	if tz := os.Getenv("TZ"); tz != "" {
		out["tz"] = tz
	}
	writeJSON(w, http.StatusOK, out)
}
