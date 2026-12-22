package db

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const mediaColumns = `id, media_type, tmdb_id, status, status4k, created_at, updated_at`

func scanMedia(row pgx.Row) (models.Media, error) {
	var m models.Media
	err := row.Scan(&m.ID, &m.MediaType, &m.TmdbID, &m.Status, &m.Status4k, &m.CreatedAt, &m.UpdatedAt)
	if err != nil {
		return models.Media{}, err
	}
	m.DownloadStatus = []any{}
	m.DownloadStatus4k = []any{}
	m.Watchlists = []any{}
	return m, nil
}

// GetMediaByTmdb returns the media row for a tmdbId+mediaType pair, or
// ErrNotFound if nothing has been requested/tracked for it yet. For TV it
// also attaches any per-season availability rows (see GetMediaSeasons).
func GetMediaByTmdb(ctx context.Context, pool *pgxpool.Pool, mediaType string, tmdbID int) (models.Media, error) {
	row := pool.QueryRow(ctx, `SELECT `+mediaColumns+` FROM media WHERE media_type = $1 AND tmdb_id = $2`, mediaType, tmdbID)
	m, err := scanMedia(row)
	if err == pgx.ErrNoRows {
		return models.Media{}, ErrNotFound
	}
	if err != nil {
		return models.Media{}, err
	}
	if mediaType == "tv" {
		if seasons, err := GetMediaSeasons(ctx, pool, m.ID); err == nil {
			m.Seasons = seasons
		}
	}
	return m, nil
}

// GetRelatedMedia batches a lookup of media rows for a set of tmdbId+mediaType
// pairs, keyed by "mediaType:tmdbId", mirroring Media.getRelatedMedia.
func GetRelatedMedia(ctx context.Context, pool *pgxpool.Pool, mediaType string, tmdbIDs []int) (map[int]models.Media, error) {
	out := map[int]models.Media{}
	if len(tmdbIDs) == 0 {
		return out, nil
	}
	rows, err := pool.Query(ctx, `SELECT `+mediaColumns+` FROM media WHERE media_type = $1 AND tmdb_id = ANY($2)`, mediaType, tmdbIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		m, err := scanMedia(rows)
		if err != nil {
			return nil, err
		}
		out[m.TmdbID] = m
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Attach active-request info (pending or approved) per media row.
	for tmdbID, m := range out {
		var hasActive bool
		pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM media_request WHERE media_id = $1 AND status IN (1,2))`, m.ID).Scan(&hasActive)
		m.HasActiveRequest = hasActive
		out[tmdbID] = m
	}
	return out, nil
}

// MarkMediaAvailable upserts a media row for a tmdbId+mediaType pair and
// sets its status to AVAILABLE, the Go equivalent of the Plex scanner's
// Media.getRelatedMedia()-then-save() upsert. It's a no-op (but still
// returns the current row) if the media is already AVAILABLE, so a repeat
// scan doesn't regress a title that's since been blocklisted or deleted.
func MarkMediaAvailable(ctx context.Context, pool *pgxpool.Pool, mediaType string, tmdbID int) (models.Media, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return models.Media{}, err
	}
	defer tx.Rollback(ctx)

	media, err := getOrCreateMedia(ctx, tx, mediaType, tmdbID)
	if err != nil {
		return models.Media{}, err
	}

	if media.Status != models.MediaStatusAvailable {
		if _, err := tx.Exec(ctx, `UPDATE media SET status = $2, updated_at = now() WHERE id = $1`, media.ID, models.MediaStatusAvailable); err != nil {
			return models.Media{}, err
		}
		media.Status = models.MediaStatusAvailable
	}

	if err := tx.Commit(ctx); err != nil {
		return models.Media{}, err
	}
	return media, nil
}

// ListMedia returns a page of media rows, the Go equivalent of upstream's
// GET /media (mediaRoutes.get('/')). filter mirrors upstream's status
// filters (available/partial/allavailable/processing/pending, "" for none).
// sort is "modified" (updated_at desc), "mediaAdded", or "" (id desc).
//
// Upstream's "mediaAdded" sort orders by Media.mediaAddedAt, the date Plex
// itself added the title — a column this rewrite's media table doesn't
// have yet. created_at (when the scanner first wrote the row) is used as
// the closest available proxy.
func ListMedia(ctx context.Context, pool *pgxpool.Pool, filter, sort string, skip, take int) ([]models.Media, int, error) {
	where := ""
	switch filter {
	case "available":
		where = fmt.Sprintf("WHERE status = %d", models.MediaStatusAvailable)
	case "partial":
		where = fmt.Sprintf("WHERE status = %d", models.MediaStatusPartiallyAvailable)
	case "allavailable":
		where = fmt.Sprintf("WHERE status IN (%d, %d)", models.MediaStatusAvailable, models.MediaStatusPartiallyAvailable)
	case "processing":
		where = fmt.Sprintf("WHERE status = %d", models.MediaStatusProcessing)
	case "pending":
		where = fmt.Sprintf("WHERE status = %d", models.MediaStatusPending)
	}

	order := "id DESC"
	switch sort {
	case "modified":
		order = "updated_at DESC"
	case "mediaAdded":
		order = "created_at DESC"
	}

	var total int
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM media %s`, where)).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := pool.Query(ctx, fmt.Sprintf(`
		SELECT `+mediaColumns+` FROM media %s
		ORDER BY %s LIMIT $1 OFFSET $2`, where, order), take, skip)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []models.Media
	for rows.Next() {
		m, err := scanMedia(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

func getOrCreateMedia(ctx context.Context, tx pgx.Tx, mediaType string, tmdbID int) (models.Media, error) {
	row := tx.QueryRow(ctx, `SELECT `+mediaColumns+` FROM media WHERE media_type = $1 AND tmdb_id = $2`, mediaType, tmdbID)
	m, err := scanMedia(row)
	if err == nil {
		return m, nil
	}
	if err != pgx.ErrNoRows {
		return models.Media{}, err
	}
	row = tx.QueryRow(ctx, `INSERT INTO media (media_type, tmdb_id) VALUES ($1, $2) RETURNING `+mediaColumns, mediaType, tmdbID)
	return scanMedia(row)
}

// CreateRequest creates a pending request for a movie or tv show, creating
// the backing media row if one doesn't exist yet, and marks the media as
// PENDING, mirroring upstream's MediaRequest creation flow.
func CreateRequest(ctx context.Context, pool *pgxpool.Pool, mediaType string, tmdbID int, seasons []int, requestedByID int) (models.MediaRequest, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return models.MediaRequest{}, err
	}
	defer tx.Rollback(ctx)

	media, err := getOrCreateMedia(ctx, tx, mediaType, tmdbID)
	if err != nil {
		return models.MediaRequest{}, err
	}

	var seasonsJSON []byte
	if len(seasons) > 0 {
		seasonsJSON, _ = json.Marshal(seasons)
	}

	var reqID int
	err = tx.QueryRow(ctx, `
		INSERT INTO media_request (media_id, media_type, status, seasons, requested_by_id)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		media.ID, mediaType, models.RequestStatusPending, seasonsJSON, requestedByID,
	).Scan(&reqID)
	if err != nil {
		return models.MediaRequest{}, err
	}

	if media.Status == models.MediaStatusUnknown {
		if _, err := tx.Exec(ctx, `UPDATE media SET status = $2, updated_at = now() WHERE id = $1`, media.ID, models.MediaStatusPending); err != nil {
			return models.MediaRequest{}, err
		}
	}

	for _, seasonNumber := range seasons {
		if err := upsertMediaSeasonStatus(ctx, tx, media.ID, seasonNumber, models.MediaStatusPending); err != nil {
			return models.MediaRequest{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return models.MediaRequest{}, err
	}

	return GetRequestByID(ctx, pool, reqID)
}

const requestColumns = `mr.id, mr.media_id, mr.media_type, mr.status, mr.is4k, mr.seasons, mr.requested_by_id, mr.modified_by_id, mr.created_at, mr.updated_at`

func scanRequest(row pgx.Row) (models.MediaRequest, error) {
	var r models.MediaRequest
	var seasonsJSON []byte
	err := row.Scan(&r.ID, &r.MediaID, &r.MediaType, &r.Status, &r.Is4k, &seasonsJSON, &r.RequestedByID, &r.ModifiedByID, &r.CreatedAt, &r.UpdatedAt)
	if err != nil {
		return models.MediaRequest{}, err
	}
	if len(seasonsJSON) > 0 {
		json.Unmarshal(seasonsJSON, &r.Seasons)
	}
	return r, nil
}

func hydrateRequest(ctx context.Context, pool *pgxpool.Pool, r models.MediaRequest) (models.MediaRequest, error) {
	requester, err := GetUserByID(ctx, pool, r.RequestedByID)
	if err == nil {
		r.RequestedBy = requester.Public()
	}
	mediaRow := pool.QueryRow(ctx, `SELECT `+mediaColumns+` FROM media WHERE id = $1`, r.MediaID)
	if m, err := scanMedia(mediaRow); err == nil {
		r.Media = &m
	}
	return r, nil
}

func GetRequestByID(ctx context.Context, pool *pgxpool.Pool, id int) (models.MediaRequest, error) {
	row := pool.QueryRow(ctx, `SELECT `+requestColumns+` FROM media_request mr WHERE mr.id = $1`, id)
	r, err := scanRequest(row)
	if err != nil {
		if err == pgx.ErrNoRows {
			return models.MediaRequest{}, ErrNotFound
		}
		return models.MediaRequest{}, err
	}
	return hydrateRequest(ctx, pool, r)
}

// ListRequests returns requests ordered by creation date descending (most
// recent first), optionally filtered by status, with pagination.
func ListRequests(ctx context.Context, pool *pgxpool.Pool, filter string, skip, take int) ([]models.MediaRequest, int, error) {
	where := ""
	switch filter {
	case "pending":
		where = "WHERE mr.status = 1"
	case "approved":
		where = "WHERE mr.status = 2"
	case "declined":
		where = "WHERE mr.status = 3"
	case "processing":
		where = "WHERE mr.status = 2"
	case "available":
		where = "WHERE mr.status = 5"
	}

	var total int
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM media_request mr %s`, where)).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := pool.Query(ctx, fmt.Sprintf(`
		SELECT `+requestColumns+` FROM media_request mr %s
		ORDER BY mr.created_at DESC LIMIT $1 OFFSET $2`, where), take, skip)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var requests []models.MediaRequest
	for rows.Next() {
		r, err := scanRequest(rows)
		if err != nil {
			return nil, 0, err
		}
		requests = append(requests, r)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	for i, r := range requests {
		hydrated, err := hydrateRequest(ctx, pool, r)
		if err != nil {
			return nil, 0, err
		}
		requests[i] = hydrated
	}

	return requests, total, nil
}

// UpdateRequestStatus approves or declines a request, updating the backing
// media row's status to reflect it (PROCESSING on approve, back to UNKNOWN
// on decline if no other active request remains).
func UpdateRequestStatus(ctx context.Context, pool *pgxpool.Pool, requestID, status, modifiedByID int) (models.MediaRequest, error) {
	req, err := GetRequestByID(ctx, pool, requestID)
	if err != nil {
		return models.MediaRequest{}, err
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return models.MediaRequest{}, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `UPDATE media_request SET status = $2, modified_by_id = $3, updated_at = now() WHERE id = $1`, requestID, status, modifiedByID); err != nil {
		return models.MediaRequest{}, err
	}

	mediaStatus := models.MediaStatusPending
	if status == models.RequestStatusApproved {
		mediaStatus = models.MediaStatusProcessing
	} else if status == models.RequestStatusDeclined {
		var otherActive bool
		tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM media_request WHERE media_id = $1 AND id != $2 AND status IN (1,2))`, req.MediaID, requestID).Scan(&otherActive)
		if !otherActive {
			mediaStatus = models.MediaStatusUnknown
		} else {
			mediaStatus = models.MediaStatusPending
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE media SET status = $2, updated_at = now() WHERE id = $1`, req.MediaID, mediaStatus); err != nil {
		return models.MediaRequest{}, err
	}

	for _, seasonNumber := range req.Seasons {
		seasonStatus := mediaStatus
		if status == models.RequestStatusDeclined {
			var otherActiveForSeason bool
			tx.QueryRow(ctx, `
				SELECT EXISTS(SELECT 1 FROM media_request
					WHERE media_id = $1 AND id != $2 AND status IN (1,2) AND seasons @> to_jsonb($3::int))`,
				req.MediaID, requestID, seasonNumber,
			).Scan(&otherActiveForSeason)
			if !otherActiveForSeason {
				seasonStatus = models.MediaStatusUnknown
			} else {
				seasonStatus = models.MediaStatusPending
			}
		}
		if err := upsertMediaSeasonStatus(ctx, tx, req.MediaID, seasonNumber, seasonStatus); err != nil {
			return models.MediaRequest{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return models.MediaRequest{}, err
	}
	return GetRequestByID(ctx, pool, requestID)
}
