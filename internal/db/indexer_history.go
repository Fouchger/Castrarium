package db

import (
	"context"
	"time"

	"github.com/Fouchger/Castrarium/internal/redact"
	"github.com/jackc/pgx/v5/pgxpool"
)

// IndexerHistoryEntry mirrors the indexer_history table, one row per query
// issued to an indexer, the Go equivalent of a Prowlarr History row.
type IndexerHistoryEntry struct {
	ID           int       `json:"id"`
	IndexerID    int       `json:"indexerId"`
	IndexerName  string    `json:"indexerName"`
	EventType    string    `json:"eventType"`
	Query        string    `json:"query,omitempty"`
	Categories   []int     `json:"categories"`
	Success      bool      `json:"success"`
	ErrorMessage string    `json:"errorMessage,omitempty"`
	ElapsedMs    int       `json:"elapsedMs"`
	CreatedAt    time.Time `json:"createdAt"`
}

// RecordIndexerHistory inserts a history row for a test or search query
// against an indexer, mirroring Prowlarr logging every indexer request to
// its History page.
func RecordIndexerHistory(ctx context.Context, pool *pgxpool.Pool, e IndexerHistoryEntry) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO indexer_history (indexer_id, event_type, query, categories, success, error_message, elapsed_ms)
		VALUES ($1, $2, NULLIF($3, ''), $4, $5, NULLIF($6, ''), $7)
	`, e.IndexerID, e.EventType, e.Query, intsToCSV(e.Categories), e.Success, redact.String(e.ErrorMessage), e.ElapsedMs)
	return err
}

// ListIndexerHistory returns history rows, most recent first, joined with
// the indexer's name, mirroring Prowlarr's History page.
func ListIndexerHistory(ctx context.Context, pool *pgxpool.Pool, skip, take int) ([]IndexerHistoryEntry, int, error) {
	var total int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM indexer_history`).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := pool.Query(ctx, `
		SELECT h.id, h.indexer_id, i.name, h.event_type, COALESCE(h.query, ''), h.categories,
			h.success, COALESCE(h.error_message, ''), h.elapsed_ms, h.created_at
		FROM indexer_history h
		JOIN indexers i ON i.id = h.indexer_id
		ORDER BY h.created_at DESC
		LIMIT $1 OFFSET $2
	`, take, skip)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []IndexerHistoryEntry
	for rows.Next() {
		var e IndexerHistoryEntry
		var categoriesCSV string
		if err := rows.Scan(&e.ID, &e.IndexerID, &e.IndexerName, &e.EventType, &e.Query, &categoriesCSV,
			&e.Success, &e.ErrorMessage, &e.ElapsedMs, &e.CreatedAt); err != nil {
			return nil, 0, err
		}
		e.Categories = csvToInts(categoriesCSV)
		// Rows recorded before redaction was added may still hold URLs.
		e.ErrorMessage = redact.String(e.ErrorMessage)
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}
