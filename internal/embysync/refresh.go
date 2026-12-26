package embysync

import (
	"context"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/embyapi"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RefreshPath asks Emby to rescan, mirroring jellyfinsync.RefreshPath
// (internal/jellyfinsync/refresh.go) for an Emby server: a whole-library
// POST /Library/Refresh per enabled library of the right type, same
// failure-swallowing rationale as plexsync.RefreshPath (a periodic/manual
// scan is always the fallback).
func RefreshPath(ctx context.Context, pool *pgxpool.Pool, mediaType, path string) {
	owner, err := db.GetUserByID(ctx, pool, 1)
	if err != nil || owner.EmbyToken == "" {
		return
	}
	settings, err := settingsapi.Get(ctx, pool)
	if err != nil {
		return
	}

	sectionType := "movie"
	if mediaType == "tv" {
		sectionType = "show"
	}

	hasEnabled := false
	for _, l := range settings.Emby.Libraries {
		if l.Enabled && l.Type == sectionType {
			hasEnabled = true
			break
		}
	}
	if !hasEnabled {
		return
	}

	client := embyapi.NewClient(settings.Emby.URL)
	if err := client.RefreshLibrary(owner.EmbyToken); err != nil {
		applog.Warnf("Emby Sync", "refreshing %q: %v", path, err)
	}
}
