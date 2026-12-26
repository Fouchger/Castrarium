package httpapi

import (
	"context"

	"github.com/Fouchger/Castrarium/internal/embysync"
	"github.com/Fouchger/Castrarium/internal/jellyfinsync"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/plexsync"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
	"github.com/jackc/pgx/v5/pgxpool"
)

// refreshMediaServerPath asks whichever media server is configured to
// rescan the folder a completed import just wrote to (#296 generalizes this
// from plexsync.RefreshPath, which stays Plex-only and unchanged; #297 adds
// the Emby branch the same way).
func refreshMediaServerPath(ctx context.Context, pool *pgxpool.Pool, mediaType, path string) {
	settings, err := settingsapi.Get(ctx, pool)
	if err != nil {
		return
	}
	switch settings.MediaServerType {
	case models.MediaServerTypeJellyfin:
		jellyfinsync.RefreshPath(ctx, pool, mediaType, path)
	case models.MediaServerTypeEmby:
		embysync.RefreshPath(ctx, pool, mediaType, path)
	default:
		plexsync.RefreshPath(ctx, pool, mediaType, path)
	}
}
