package db

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrAlreadyBlocklisted mirrors upstream's 412 "Item already blocklisted"
// response from a duplicate POST /api/v1/blocklist.
var ErrAlreadyBlocklisted = errors.New("item already blocklisted")

// BlocklistEntry mirrors upstream's Blocklist entity.
type BlocklistEntry struct {
	ID              int                `json:"id"`
	TmdbID          int                `json:"tmdbId"`
	MediaType       string             `json:"mediaType"`
	Title           string             `json:"title"`
	BlocklistedTags string             `json:"blocklistedTags,omitempty"`
	CreatedAt       time.Time          `json:"createdAt"`
	User            *models.PublicUser `json:"user,omitempty"`
	userID          *int
}

// AddToBlocklist adds a title to the blocklist (manual entry, blocklistedTags
// left empty), recording which user requested it, and marks its media row
// blocklisted if one exists — the Go equivalent of Blocklist.addToBlocklist
// plus the status update it triggers. Returns ErrAlreadyBlocklisted if the
// title was already on the blocklist.
func AddToBlocklist(ctx context.Context, pool *pgxpool.Pool, mediaType string, tmdbID int, title string, userID int) error {
	return addToBlocklist(ctx, pool, mediaType, tmdbID, title, "", userID, true)
}

// AddTagBlocklistEntry adds a title to the blocklist as matched by a
// blocklisted-tag scan, recording which tag matched it (appending to any
// tags already recorded for that title) — the Go equivalent of
// BlocklistedTagProcessor.processResults. A title already blocklisted this
// way is not an error: the tag is merged in instead.
func AddTagBlocklistEntry(ctx context.Context, pool *pgxpool.Pool, mediaType string, tmdbID int, title, tag string) error {
	return addToBlocklist(ctx, pool, mediaType, tmdbID, title, ","+tag+",", 0, false)
}

// addToBlocklist inserts the blocklist row and, if blocklistedTags is set,
// appends the tag to an existing entry rather than overwriting it —
// mirroring upstream's BlocklistedTagProcessor.processResults. When
// failOnDuplicate is set (the manual, user-triggered path) a pre-existing
// row is reported as ErrAlreadyBlocklisted instead of silently merged.
func addToBlocklist(ctx context.Context, pool *pgxpool.Pool, mediaType string, tmdbID int, title, blocklistedTags string, userID int, failOnDuplicate bool) error {
	return inTx(ctx, pool, func(tx pgx.Tx) error {
		return addToBlocklistTx(ctx, tx, mediaType, tmdbID, title, blocklistedTags, userID, failOnDuplicate)
	})
}

// inTx runs fn in a transaction, committing only if it succeeds.
func inTx(ctx context.Context, pool *pgxpool.Pool, fn func(pgx.Tx) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func addToBlocklistTx(ctx context.Context, tx pgx.Tx, mediaType string, tmdbID int, title, blocklistedTags string, userID int, failOnDuplicate bool) error {
	var userIDArg any
	if userID != 0 {
		userIDArg = userID
	}

	tag, err := tx.Exec(ctx, `
		INSERT INTO blocklist (tmdb_id, media_type, title, blocklisted_tags, user_id)
		VALUES ($1, $2, $3, NULLIF($4, ''), $5)
		ON CONFLICT (tmdb_id, media_type) DO NOTHING
	`, tmdbID, mediaType, title, blocklistedTags, userIDArg)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		if failOnDuplicate {
			return ErrAlreadyBlocklisted
		}
		if blocklistedTags != "" {
			if _, err := tx.Exec(ctx, `
				UPDATE blocklist
				SET blocklisted_tags = COALESCE(blocklisted_tags, '') || $3
				WHERE tmdb_id = $1 AND media_type = $2
				  AND blocklisted_tags IS NOT NULL AND blocklisted_tags NOT LIKE '%' || $3 || '%'
			`, tmdbID, mediaType, blocklistedTags); err != nil {
				return err
			}
		}
	}

	media, err := getOrCreateMedia(ctx, tx, mediaType, tmdbID)
	if err != nil {
		return err
	}
	if media.Status != models.MediaStatusBlocklisted {
		if _, err := tx.Exec(ctx, `UPDATE media SET status = $2, updated_at = now() WHERE id = $1`, media.ID, models.MediaStatusBlocklisted); err != nil {
			return err
		}
	}
	return nil
}

// IsBlocklisted reports whether a title is on the blocklist.
func IsBlocklisted(ctx context.Context, pool *pgxpool.Pool, mediaType string, tmdbID int) (bool, error) {
	var exists bool
	err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM blocklist WHERE tmdb_id = $1 AND media_type = $2)`, tmdbID, mediaType).Scan(&exists)
	return exists, err
}

// GetBlocklistEntry returns a single blocklist entry, or ErrNotFound.
func GetBlocklistEntry(ctx context.Context, pool *pgxpool.Pool, mediaType string, tmdbID int) (BlocklistEntry, error) {
	row := pool.QueryRow(ctx, `
		SELECT id, tmdb_id, media_type, title, COALESCE(blocklisted_tags, ''), created_at, user_id
		FROM blocklist WHERE tmdb_id = $1 AND media_type = $2`, tmdbID, mediaType)
	e, err := scanBlocklistEntry(row)
	if err != nil {
		if err == pgx.ErrNoRows {
			return BlocklistEntry{}, ErrNotFound
		}
		return BlocklistEntry{}, err
	}
	return hydrateBlocklistEntry(ctx, pool, e), nil
}

// RemoveFromBlocklist deletes a blocklist entry and, if its media row exists
// only because of the blocklist, deletes that row too so the title re-scans
// as new availability data comes in.
func RemoveFromBlocklist(ctx context.Context, pool *pgxpool.Pool, mediaType string, tmdbID int) error {
	return inTx(ctx, pool, func(tx pgx.Tx) error {
		return removeFromBlocklistTx(ctx, tx, mediaType, tmdbID)
	})
}

func removeFromBlocklistTx(ctx context.Context, tx pgx.Tx, mediaType string, tmdbID int) error {
	_, err := tx.Exec(ctx, `DELETE FROM blocklist WHERE tmdb_id = $1 AND media_type = $2`, tmdbID, mediaType)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `DELETE FROM media WHERE tmdb_id = $1 AND media_type = $2 AND status = $3`, tmdbID, mediaType, models.MediaStatusBlocklisted)
	return err
}

// AddCollectionToBlocklist blocklists every given movie tmdbId (a
// collection's member parts), skipping any already on the blocklist, the Go
// equivalent of upstream's POST /blocklist/collection/:id.
func AddCollectionToBlocklist(ctx context.Context, pool *pgxpool.Pool, tmdbIDs []int, titles map[int]string, userID int) error {
	return inTx(ctx, pool, func(tx pgx.Tx) error {
		for _, id := range tmdbIDs {
			err := addToBlocklistTx(ctx, tx, "movie", id, titles[id], "", userID, true)
			if err != nil && !errors.Is(err, ErrAlreadyBlocklisted) {
				return err
			}
		}
		return nil
	})
}

// RemoveCollectionFromBlocklist un-blocklists every given movie tmdbId, the
// Go equivalent of upstream's DELETE /blocklist/collection/:id.
func RemoveCollectionFromBlocklist(ctx context.Context, pool *pgxpool.Pool, tmdbIDs []int) error {
	return inTx(ctx, pool, func(tx pgx.Tx) error {
		for _, id := range tmdbIDs {
			if err := removeFromBlocklistTx(ctx, tx, "movie", id); err != nil {
				return err
			}
		}
		return nil
	})
}

// ClearTagBlocklistEntries removes every blocklist (and corresponding media)
// row that was added by the tag processor (blocklisted_tags IS NOT NULL),
// the Go equivalent of BlocklistedTagProcessor.cleanBlocklist — run before
// each re-processing pass so a tag removed from settings no longer blocks
// its titles.
func ClearTagBlocklistEntries(ctx context.Context, pool *pgxpool.Pool) error {
	return inTx(ctx, pool, func(tx pgx.Tx) error {
		return clearTagBlocklistEntriesTx(ctx, tx)
	})
}

func clearTagBlocklistEntriesTx(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `
		DELETE FROM media
		WHERE status = $1 AND (media_type, tmdb_id) IN (
			SELECT media_type, tmdb_id FROM blocklist WHERE blocklisted_tags IS NOT NULL
		)
	`, models.MediaStatusBlocklisted)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `DELETE FROM blocklist WHERE blocklisted_tags IS NOT NULL`)
	return err
}

func scanBlocklistEntry(row pgx.Row) (BlocklistEntry, error) {
	var e BlocklistEntry
	if err := row.Scan(&e.ID, &e.TmdbID, &e.MediaType, &e.Title, &e.BlocklistedTags, &e.CreatedAt, &e.userID); err != nil {
		return BlocklistEntry{}, err
	}
	return e, nil
}

func hydrateBlocklistEntry(ctx context.Context, pool *pgxpool.Pool, e BlocklistEntry) BlocklistEntry {
	if e.userID != nil {
		if u, err := GetUserByID(ctx, pool, *e.userID); err == nil {
			public := u.Public()
			e.User = &public
		}
	}
	return e
}

// ListBlocklist returns blocklisted titles, most recent first, optionally
// filtered to manual entries, tag-sourced entries, or by a title search —
// mirroring upstream's GET /api/v1/blocklist.
func ListBlocklist(ctx context.Context, pool *pgxpool.Pool, filter, search string, skip, take int) ([]BlocklistEntry, int, error) {
	where := "WHERE 1 = 1"
	var args []any
	argN := 1

	switch filter {
	case "manual":
		where += " AND blocklisted_tags IS NULL"
	case "blocklistedTags":
		where += " AND blocklisted_tags IS NOT NULL"
	}

	if search != "" {
		where += " AND title ILIKE $" + strconv.Itoa(argN)
		args = append(args, "%"+search+"%")
		argN++
	}

	var total int
	countSQL := "SELECT count(*) FROM blocklist " + where
	if err := pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	listSQL := `SELECT id, tmdb_id, media_type, title, COALESCE(blocklisted_tags, ''), created_at, user_id
		FROM blocklist ` + where + `
		ORDER BY created_at DESC LIMIT $` + strconv.Itoa(argN) + ` OFFSET $` + strconv.Itoa(argN+1)
	rows, err := pool.Query(ctx, listSQL, append(args, take, skip)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []BlocklistEntry
	for rows.Next() {
		e, err := scanBlocklistEntry(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	for i, e := range out {
		out[i] = hydrateBlocklistEntry(ctx, pool, e)
	}

	return out, total, nil
}
