package db

import (
	"context"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// GetMediaSeasons returns every tracked season row for a media id, ordered
// by season number, for attaching to a TV show's mediaInfo.
func GetMediaSeasons(ctx context.Context, pool *pgxpool.Pool, mediaID int) ([]models.MediaSeason, error) {
	rows, err := pool.Query(ctx,
		`SELECT id, media_id, season_number, status, status4k FROM media_season WHERE media_id = $1 ORDER BY season_number`,
		mediaID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.MediaSeason
	for rows.Next() {
		var s models.MediaSeason
		if err := rows.Scan(&s.ID, &s.MediaID, &s.SeasonNumber, &s.Status, &s.Status4k); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// upsertMediaSeasonStatus creates or updates a season's status, leaving
// status4k untouched on update. Run inside the caller's transaction so it
// commits atomically with the media/media_request change that triggered it.
func upsertMediaSeasonStatus(ctx context.Context, tx pgx.Tx, mediaID, seasonNumber, status int) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO media_season (media_id, season_number, status)
		VALUES ($1, $2, $3)
		ON CONFLICT (media_id, season_number)
		DO UPDATE SET status = $3, updated_at = now()
		WHERE media_season.status <> $4 OR $3 = $4`,
		mediaID, seasonNumber, status, models.MediaStatusAvailable,
	)
	return err
}

// markMediaSeasonAvailable sets a single season AVAILABLE, creating its
// row if it doesn't exist yet. Used by the Plex scan once it can resolve
// per-season matches, and available for future season-level "mark
// available" actions.
func markMediaSeasonAvailable(ctx context.Context, tx pgx.Tx, mediaID, seasonNumber int) error {
	return upsertMediaSeasonStatus(ctx, tx, mediaID, seasonNumber, models.MediaStatusAvailable)
}
