package httpapi

import (
	"context"

	"github.com/Fouchger/Castrarium/internal/jellyfinsync"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/plexsync"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
	"github.com/jackc/pgx/v5/pgxpool"
)

// refreshMediaServerPath asks whichever media server is configured to
// rescan the folder a completed import just wrote to (#296 generalizes this
// from plexsync.RefreshPath, which stays Plex-only and unchanged).
func refreshMediaServerPath(ctx context.Context, pool *pgxpool.Pool, mediaType, path string) {
	settings, err := settingsapi.Get(ctx, pool)
	if err != nil {
		return
	}
	if settings.MediaServerType == models.MediaServerTypeJellyfin {
		jellyfinsync.RefreshPath(ctx, pool, mediaType, path)
		return
	}
	plexsync.RefreshPath(ctx, pool, mediaType, path)
}
