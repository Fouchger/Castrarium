package db

import (
	"context"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

// BlocklistEntry mirrors upstream's Blocklist entity.
type BlocklistEntry struct {
	ID              int    `json:"id"`
	TmdbID          int    `json:"tmdbId"`
	MediaType       string `json:"mediaType"`
	Title           string `json:"title"`
	BlocklistedTags string `json:"blocklistedTags,omitempty"`
}

// AddToBlocklist adds a title to the blocklist (manual entry, blocklistedTags
// left empty), and marks its media row blocklisted if one exists — the Go
// equivalent of Blocklist.addToBlocklist plus the status update it triggers.
func AddToBlocklist(ctx context.Context, pool *pgxpool.Pool, mediaType string, tmdbID int, title string) error {
	return addToBlocklist(ctx, pool, mediaType, tmdbID, title, "")
}

// AddTagBlocklistEntry adds a title to the blocklist as matched by a
// blocklisted-tag scan, recording which tag matched it (appending to any
// tags already recorded for that title) — the Go equivalent of
// BlocklistedTagProcessor.processResults.
func AddTagBlocklistEntry(ctx context.Context, pool *pgxpool.Pool, mediaType string, tmdbID int, title, tag string) error {
	return addToBlocklist(ctx, pool, mediaType, tmdbID, title, ","+tag+",")
}

// addToBlocklist inserts the blocklist row (a no-op if one already exists for
// this title) and, if blocklistedTags is set, appends the tag to an existing
// entry rather than overwriting it — mirroring upstream's
// BlocklistedTagProcessor.processResults.
func addToBlocklist(ctx context.Context, pool *pgxpool.Pool, mediaType string, tmdbID int, title, blocklistedTags string) error {
	tag, err := pool.Exec(ctx, `
		INSERT INTO blocklist (tmdb_id, media_type, title, blocklisted_tags)
		VALUES ($1, $2, $3, NULLIF($4, ''))
		ON CONFLICT (tmdb_id, media_type) DO NOTHING
	`, tmdbID, mediaType, title, blocklistedTags)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 && blocklistedTags != "" {
		if _, err := pool.Exec(ctx, `
			UPDATE blocklist
			SET blocklisted_tags = COALESCE(blocklisted_tags, '') || $3
			WHERE tmdb_id = $1 AND media_type = $2
			  AND (blocklisted_tags IS NULL OR blocklisted_tags NOT LIKE '%' || $3 || '%')
		`, tmdbID, mediaType, blocklistedTags); err != nil {
			return err
		}
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	media, err := getOrCreateMedia(ctx, tx, mediaType, tmdbID)
	if err != nil {
		return err
	}
	if media.Status != models.MediaStatusBlocklisted {
		if _, err := tx.Exec(ctx, `UPDATE media SET status = $2, updated_at = now() WHERE id = $1`, media.ID, models.MediaStatusBlocklisted); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// IsBlocklisted reports whether a title is on the blocklist.
func IsBlocklisted(ctx context.Context, pool *pgxpool.Pool, mediaType string, tmdbID int) (bool, error) {
	var exists bool
	err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM blocklist WHERE tmdb_id = $1 AND media_type = $2)`, tmdbID, mediaType).Scan(&exists)
	return exists, err
}

// RemoveFromBlocklist deletes a blocklist entry and, if its media row exists
// only because of the blocklist, deletes that row too so the title re-scans
// as new availability data comes in.
func RemoveFromBlocklist(ctx context.Context, pool *pgxpool.Pool, mediaType string, tmdbID int) error {
	_, err := pool.Exec(ctx, `DELETE FROM blocklist WHERE tmdb_id = $1 AND media_type = $2`, tmdbID, mediaType)
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `DELETE FROM media WHERE tmdb_id = $1 AND media_type = $2 AND status = $3`, tmdbID, mediaType, models.MediaStatusBlocklisted)
	return err
}

// ClearTagBlocklistEntries removes every blocklist (and corresponding media)
// row that was added by the tag processor (blocklisted_tags IS NOT NULL),
// the Go equivalent of BlocklistedTagProcessor.cleanBlocklist — run before
// each re-processing pass so a tag removed from settings no longer blocks
// its titles.
func ClearTagBlocklistEntries(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `
		DELETE FROM media
		WHERE status = $1 AND (media_type, tmdb_id) IN (
			SELECT media_type, tmdb_id FROM blocklist WHERE blocklisted_tags IS NOT NULL
		)
	`, models.MediaStatusBlocklisted)
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `DELETE FROM blocklist WHERE blocklisted_tags IS NOT NULL`)
	return err
}

// ListBlocklist returns every blocklisted title, most recent first.
func ListBlocklist(ctx context.Context, pool *pgxpool.Pool) ([]BlocklistEntry, error) {
	rows, err := pool.Query(ctx, `SELECT id, tmdb_id, media_type, title, COALESCE(blocklisted_tags, '') FROM blocklist ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BlocklistEntry
	for rows.Next() {
		var e BlocklistEntry
		if err := rows.Scan(&e.ID, &e.TmdbID, &e.MediaType, &e.Title, &e.BlocklistedTags); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
