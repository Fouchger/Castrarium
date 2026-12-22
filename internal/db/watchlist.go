package db

import (
	"context"
	"errors"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrDuplicateWatchlist mirrors upstream's DuplicateWatchlistRequestError.
var ErrDuplicateWatchlist = errors.New("already on watchlist")

// AddWatchlistItem adds a title to a local (non-Plex) user's watchlist,
// the Go equivalent of Watchlist.createWatchlist.
func AddWatchlistItem(ctx context.Context, pool *pgxpool.Pool, userID, tmdbID int, mediaType, title string) error {
	exists, err := IsOnWatchlist(ctx, pool, userID, tmdbID, mediaType)
	if err != nil {
		return err
	}
	if exists {
		return ErrDuplicateWatchlist
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO watchlist_item (tmdb_id, media_type, title, user_id) VALUES ($1, $2, $3, $4)`,
		tmdbID, mediaType, title, userID)
	return err
}

// RemoveWatchlistItem removes a title from a user's watchlist, the Go
// equivalent of Watchlist.deleteWatchlist. found is false when there was
// nothing to delete.
func RemoveWatchlistItem(ctx context.Context, pool *pgxpool.Pool, userID, tmdbID int, mediaType string) (found bool, err error) {
	tag, err := pool.Exec(ctx, `DELETE FROM watchlist_item WHERE user_id = $1 AND tmdb_id = $2 AND media_type = $3`,
		userID, tmdbID, mediaType)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// IsOnWatchlist reports whether a title is on a user's local watchlist, the
// Go equivalent of the onUserWatchlist check in movie.ts/tv.ts.
func IsOnWatchlist(ctx context.Context, pool *pgxpool.Pool, userID, tmdbID int, mediaType string) (bool, error) {
	var exists bool
	err := pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM watchlist_item WHERE user_id = $1 AND tmdb_id = $2 AND media_type = $3)`,
		userID, tmdbID, mediaType).Scan(&exists)
	return exists, err
}

// ListWatchlistItems returns a page of a user's local watchlist, newest
// first, the Go equivalent of the local-watchlist branch of
// discoverRoutes.get('/watchlist') for users without a Plex token.
func ListWatchlistItems(ctx context.Context, pool *pgxpool.Pool, userID, skip, take int) ([]models.WatchlistItem, int, error) {
	var total int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM watchlist_item WHERE user_id = $1`, userID).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := pool.Query(ctx, `
		SELECT id, tmdb_id, media_type, title FROM watchlist_item
		WHERE user_id = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3`, userID, take, skip)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []models.WatchlistItem
	for rows.Next() {
		var w models.WatchlistItem
		if err := rows.Scan(&w.ID, &w.TmdbID, &w.MediaType, &w.Title); err != nil {
			return nil, 0, err
		}
		out = append(out, w)
	}
	return out, total, rows.Err()
}
