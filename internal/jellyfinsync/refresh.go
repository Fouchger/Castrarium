package jellyfinsync

import (
	"context"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/jellyfinapi"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RefreshPath asks Jellyfin to rescan, mirroring plexsync.RefreshPath
// (internal/plexsync/refresh.go) for a Jellyfin server. Jellyfin's API has
// no path-scoped refresh (unlike Plex's /library/sections/{key}/refresh?
// path=), only a whole-library POST /Library/Refresh — called once per
// enabled library of the right type, same failure-swallowing rationale as
// plexsync.RefreshPath (a periodic/manual scan is always the fallback).
func RefreshPath(ctx context.Context, pool *pgxpool.Pool, mediaType, path string) {
	owner, err := db.GetUserByID(ctx, pool, 1)
	if err != nil || owner.JellyfinToken == "" {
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
	for _, l := range settings.Jellyfin.Libraries {
		if l.Enabled && l.Type == sectionType {
			hasEnabled = true
			break
		}
	}
	if !hasEnabled {
		return
	}

	client := jellyfinapi.NewClient(settings.Jellyfin.URL)
	if err := client.RefreshLibrary(owner.JellyfinToken); err != nil {
		applog.Warnf("Jellyfin Sync", "refreshing %q: %v", path, err)
	}
}
