package plexsync

import (
	"context"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/plexapi"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RefreshPath asks Plex to rescan just the folder a completed import (see
// issue #260) just wrote to, instead of leaving Discover's badge to wait
// on the next periodic or manual full-library scan (see issue #264).
// mediaType is "movie" or "tv", matching MarkMovieImported/
// MarkMediaAvailable's own convention -- translated here to the "movie"/
// "show" section-type strings Plex itself uses.
//
// Every failure here (no owner Plex account linked, no enabled library of
// the right type, the server unreachable) is logged and swallowed, never
// returned: this is a latency improvement over the periodic scan, which
// still runs regardless and remains the fallback if this one call doesn't
// land.
func RefreshPath(ctx context.Context, pool *pgxpool.Pool, mediaType, path string) {
	owner, err := db.GetUserByID(ctx, pool, 1)
	if err != nil || owner.PlexToken == "" {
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

	client := plexapi.NewServerClient(settings.Plex.IP, settings.Plex.Port, settings.Plex.UseSSL, owner.PlexToken)
	for _, l := range settings.Plex.Libraries {
		if !l.Enabled || l.Type != sectionType {
			continue
		}
		if err := client.RefreshPath(l.ID, path); err != nil {
			applog.Warnf("Plex Sync", "refreshing %q in library %q: %v", path, l.Name, err)
		}
	}
}
