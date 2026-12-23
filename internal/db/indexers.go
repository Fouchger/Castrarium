package db

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Indexer mirrors the indexers table: a Torznab/Newznab-protocol indexer
// definition, the Go equivalent of a Prowlarr IndexerDefinition row.
type Indexer struct {
	ID             int       `json:"id"`
	Name           string    `json:"name"`
	Enabled        bool      `json:"enabled"`
	Protocol       string    `json:"protocol"`
	Implementation string    `json:"implementation"`
	BaseURL        string    `json:"baseUrl"`
	APIPath        string    `json:"apiPath"`
	APIKey         string    `json:"apiKey,omitempty"`
	Categories     []int     `json:"categories"`
	Priority       int       `json:"priority"`
	Tags           []string  `json:"tags"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

// intsToCSV/csvToInts and stringsToCSV/csvToStrings store small multi-value
// fields as comma-delimited TEXT, matching this project's existing
// convention (see blocklist.blocklisted_tags) rather than native Postgres
// arrays.
func intsToCSV(vals []int) string {
	strs := make([]string, len(vals))
	for i, v := range vals {
		strs[i] = strconv.Itoa(v)
	}
	return strings.Join(strs, ",")
}

func csvToInts(csv string) []int {
	if csv == "" {
		return []int{}
	}
	parts := strings.Split(csv, ",")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		if n, err := strconv.Atoi(strings.TrimSpace(p)); err == nil {
			out = append(out, n)
		}
	}
	return out
}

func stringsToCSV(vals []string) string {
	return strings.Join(vals, ",")
}

func csvToStrings(csv string) []string {
	if csv == "" {
		return []string{}
	}
	parts := strings.Split(csv, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func scanIndexer(row pgx.Row) (Indexer, error) {
	var ix Indexer
	var categoriesCSV, tagsCSV string
	if err := row.Scan(&ix.ID, &ix.Name, &ix.Enabled, &ix.Protocol, &ix.Implementation,
		&ix.BaseURL, &ix.APIPath, &ix.APIKey, &categoriesCSV, &ix.Priority, &tagsCSV,
		&ix.CreatedAt, &ix.UpdatedAt); err != nil {
		return Indexer{}, err
	}
	ix.Categories = csvToInts(categoriesCSV)
	ix.Tags = csvToStrings(tagsCSV)
	return ix, nil
}

const indexerColumns = `id, name, enabled, protocol, implementation, base_url, api_path,
	COALESCE(api_key, ''), categories, priority, tags, created_at, updated_at`

// ListIndexers returns every configured indexer, highest priority first,
// mirroring Prowlarr's Indexers list page.
func ListIndexers(ctx context.Context, pool *pgxpool.Pool) ([]Indexer, error) {
	rows, err := pool.Query(ctx, `SELECT `+indexerColumns+` FROM indexers ORDER BY priority DESC, name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Indexer
	for rows.Next() {
		ix, err := scanIndexer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, ix)
	}
	return out, rows.Err()
}

// GetIndexer returns a single indexer by ID, or ErrNotFound.
func GetIndexer(ctx context.Context, pool *pgxpool.Pool, id int) (Indexer, error) {
	row := pool.QueryRow(ctx, `SELECT `+indexerColumns+` FROM indexers WHERE id = $1`, id)
	ix, err := scanIndexer(row)
	if err != nil {
		if err == pgx.ErrNoRows {
			return Indexer{}, ErrNotFound
		}
		return Indexer{}, err
	}
	return ix, nil
}

// CreateIndexer inserts a new indexer definition.
func CreateIndexer(ctx context.Context, pool *pgxpool.Pool, ix Indexer) (Indexer, error) {
	row := pool.QueryRow(ctx, `
		INSERT INTO indexers (name, enabled, protocol, implementation, base_url, api_path, api_key, categories, priority, tags)
		VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), $8, $9, $10)
		RETURNING `+indexerColumns,
		ix.Name, ix.Enabled, ix.Protocol, ix.Implementation, ix.BaseURL, ix.APIPath, ix.APIKey,
		intsToCSV(ix.Categories), ix.Priority, stringsToCSV(ix.Tags),
	)
	return scanIndexer(row)
}

// UpdateIndexer replaces an existing indexer definition's editable fields.
func UpdateIndexer(ctx context.Context, pool *pgxpool.Pool, id int, ix Indexer) (Indexer, error) {
	row := pool.QueryRow(ctx, `
		UPDATE indexers SET
			name = $2, enabled = $3, protocol = $4, implementation = $5,
			base_url = $6, api_path = $7, api_key = NULLIF($8, ''),
			categories = $9, priority = $10, tags = $11, updated_at = now()
		WHERE id = $1
		RETURNING `+indexerColumns,
		id, ix.Name, ix.Enabled, ix.Protocol, ix.Implementation, ix.BaseURL, ix.APIPath, ix.APIKey,
		intsToCSV(ix.Categories), ix.Priority, stringsToCSV(ix.Tags),
	)
	ix, err := scanIndexer(row)
	if err != nil {
		if err == pgx.ErrNoRows {
			return Indexer{}, ErrNotFound
		}
		return Indexer{}, err
	}
	return ix, nil
}

// DeleteIndexer removes an indexer definition (and its history, via the
// foreign key's ON DELETE CASCADE).
func DeleteIndexer(ctx context.Context, pool *pgxpool.Pool, id int) error {
	tag, err := pool.Exec(ctx, `DELETE FROM indexers WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
