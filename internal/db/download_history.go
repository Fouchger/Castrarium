package db

import (
	"context"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AddDownloadHistory records a grab/import/failure event, the Go equivalent
// of Radarr's own History row creation.
func AddDownloadHistory(ctx context.Context, pool *pgxpool.Pool, movieID int, eventType, sourceTitle, quality, torrentHash, indexerName string) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO download_history (movie_id, event_type, source_title, quality, torrent_hash, indexer_name)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, nullableInt(movieID), eventType, sourceTitle, quality, nullableString(torrentHash), nullableString(indexerName))
	return err
}

// ListDownloadHistory returns the most recent history events, joined with
// the library movie's title where one still exists (a removed movie leaves
// its history rows behind with movie_id now unset).
func ListDownloadHistory(ctx context.Context, pool *pgxpool.Pool, limit int) ([]models.DownloadHistoryEntry, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := pool.Query(ctx, `
		SELECT dh.id, dh.movie_id, ml.title, dh.event_type, dh.source_title, dh.quality, dh.torrent_hash, dh.indexer_name, dh.created_at
		FROM download_history dh
		LEFT JOIN movie_library ml ON ml.id = dh.movie_id
		ORDER BY dh.created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.DownloadHistoryEntry
	for rows.Next() {
		var e models.DownloadHistoryEntry
		var movieID *int
		var movieTitle, torrentHash, indexerName *string
		if err := rows.Scan(&e.ID, &movieID, &movieTitle, &e.EventType, &e.SourceTitle, &e.Quality, &torrentHash, &indexerName, &e.CreatedAt); err != nil {
			return nil, err
		}
		if movieID != nil {
			e.MovieID = *movieID
		}
		if movieTitle != nil {
			e.MovieTitle = *movieTitle
		}
		if torrentHash != nil {
			e.TorrentHash = *torrentHash
		}
		if indexerName != nil {
			e.IndexerName = *indexerName
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// FindGrabbedHistoryByHash looks up the most recent "grabbed" history row
// for torrentHash — used by the download-completion job to know which movie
// a finished torrent belongs to.
func FindGrabbedHistoryByHash(ctx context.Context, pool *pgxpool.Pool, torrentHash string) (models.DownloadHistoryEntry, error) {
	var e models.DownloadHistoryEntry
	var movieID *int
	err := pool.QueryRow(ctx, `
		SELECT id, movie_id, event_type, source_title, quality, torrent_hash, indexer_name, created_at
		FROM download_history
		WHERE torrent_hash = $1 AND event_type = $2
		ORDER BY created_at DESC
		LIMIT 1
	`, torrentHash, models.DownloadEventGrabbed).Scan(&e.ID, &movieID, &e.EventType, &e.SourceTitle, &e.Quality, &e.TorrentHash, &e.IndexerName, &e.CreatedAt)
	if err != nil {
		return models.DownloadHistoryEntry{}, err
	}
	if movieID != nil {
		e.MovieID = *movieID
	}
	return e, nil
}

func nullableString(v string) any {
	if v == "" {
		return nil
	}
	return v
}
