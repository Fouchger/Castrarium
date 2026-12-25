package db

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// setOpenMediaStatus moves a media row to a request-driven status, leaving
// titles that are (partly) available or blocklisted as they are.
func setOpenMediaStatus(ctx context.Context, tx pgx.Tx, mediaID, status int) error {
	_, err := tx.Exec(ctx, `UPDATE media SET status = $2, updated_at = now() WHERE id = $1 AND status NOT IN ($3, $4, $5)`,
		mediaID, status, models.MediaStatusPartiallyAvailable, models.MediaStatusAvailable, models.MediaStatusBlocklisted)
	return err
}

// resetMediaStatus returns a media row to UNKNOWN once nothing is waiting on
// it. Only PENDING and PROCESSING come from requests, so only they revert.
func resetMediaStatus(ctx context.Context, tx pgx.Tx, mediaID int, is4k bool) error {
	field := "status"
	if is4k {
		field = "status4k"
	}
	_, err := tx.Exec(ctx, `UPDATE media SET `+field+` = $2, updated_at = now() WHERE id = $1 AND `+field+` IN ($3, $4)`,
		mediaID, models.MediaStatusUnknown, models.MediaStatusPending, models.MediaStatusProcessing)
	return err
}

// activeRequestSeasons returns the season list of each request for a title
// that is neither declined nor completed.
func activeRequestSeasons(ctx context.Context, tx pgx.Tx, mediaID int) ([][]int, error) {
	rows, err := tx.Query(ctx, `SELECT seasons FROM media_request WHERE media_id = $1 AND status NOT IN ($2, $3)`,
		mediaID, models.RequestStatusDeclined, models.RequestStatusCompleted)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out [][]int
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var seasons []int
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &seasons); err != nil {
				return nil, err
			}
		}
		out = append(out, seasons)
	}
	return out, rows.Err()
}

// unrequestedSeasons drops the seasons already covered by an active request,
// as Seerr does. ok is false when nothing new is left to ask for. An empty
// season list means the whole title.
func unrequestedSeasons(mediaType string, wanted []int, active [][]int) (left []int, ok bool) {
	if len(active) == 0 {
		return wanted, true
	}
	if mediaType != "tv" || len(wanted) == 0 {
		return nil, false
	}
	covered := map[int]bool{}
	for _, seasons := range active {
		if len(seasons) == 0 {
			return nil, false
		}
		for _, n := range seasons {
			covered[n] = true
		}
	}
	for _, n := range wanted {
		if !covered[n] {
			left = append(left, n)
		}
	}
	return left, len(left) > 0
}

// CompleteRequests marks the pending and approved requests that are now
// fulfilled as COMPLETED and returns them, so each is announced only once.
//
// A movie is fulfilled when its media row is AVAILABLE. A series in the
// library is fulfilled per request, when every requested season has files
// and no aired episode of it is missing. A series known only to Plex has no
// season detail, so it is fulfilled when Plex first reports it
// (newlyAvailable).
func CompleteRequests(ctx context.Context, pool *pgxpool.Pool, mediaType string, tmdbID int, newlyAvailable bool) ([]models.MediaRequest, error) {
	media, err := GetMediaByTmdb(ctx, pool, mediaType, tmdbID)
	if err == ErrNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	requests, err := GetActiveRequestsForMedia(ctx, pool, media.ID)
	if err != nil || len(requests) == 0 {
		return nil, err
	}

	seriesID := 0
	if mediaType == "tv" {
		err := pool.QueryRow(ctx, `SELECT id FROM series_library WHERE tmdb_id = $1`, tmdbID).Scan(&seriesID)
		if err != nil && err != pgx.ErrNoRows {
			return nil, err
		}
	}

	var done []models.MediaRequest
	for _, req := range requests {
		var fulfilled bool
		switch {
		case mediaType == "movie":
			fulfilled = media.Status == models.MediaStatusAvailable
		case seriesID == 0:
			fulfilled = newlyAvailable
		default:
			if fulfilled, err = seasonsOnDisk(ctx, pool, seriesID, req.Seasons); err != nil {
				return done, err
			}
		}
		if !fulfilled {
			continue
		}
		// The status condition makes concurrent callers complete it once.
		tag, err := pool.Exec(ctx, `UPDATE media_request SET status = $2, updated_at = now() WHERE id = $1 AND status IN ($3, $4)`,
			req.ID, models.RequestStatusCompleted, models.RequestStatusPending, models.RequestStatusApproved)
		if err != nil {
			return done, err
		}
		if tag.RowsAffected() == 0 {
			continue
		}
		if len(req.Seasons) > 0 {
			if _, err := pool.Exec(ctx, `UPDATE media_season SET status = $2, updated_at = now() WHERE media_id = $1 AND season_number = ANY($3)`,
				media.ID, models.MediaStatusAvailable, int32s(req.Seasons)); err != nil {
				return done, err
			}
		}
		req.Status = models.RequestStatusCompleted
		done = append(done, req)
	}
	return done, nil
}

// seasonsOnDisk reports whether each season (all regular seasons if none are
// named) has at least one file and no aired episode without one.
func seasonsOnDisk(ctx context.Context, pool *pgxpool.Pool, seriesID int, seasons []int) (bool, error) {
	var ok bool
	err := pool.QueryRow(ctx, `
		SELECT count(*) > 0 AND bool_and(has_any AND NOT missing) FROM (
			SELECT w.n,
				COALESCE(bool_or(e.has_file), false) AS has_any,
				COALESCE(bool_or(e.air_date <= CURRENT_DATE AND NOT e.has_file), false) AS missing
			FROM (
				SELECT unnest($2::int[]) AS n
				UNION
				SELECT season_number FROM season WHERE series_id = $1 AND season_number > 0 AND cardinality($2::int[]) = 0
			) w
			LEFT JOIN season s ON s.series_id = $1 AND s.season_number = w.n
			LEFT JOIN episode e ON e.season_id = s.id
			GROUP BY w.n
		) per_season`, seriesID, int32s(seasons)).Scan(&ok)
	return ok, err
}

func int32s(in []int) []int32 {
	out := make([]int32, len(in))
	for i, n := range in {
		out[i] = int32(n)
	}
	return out
}

// MonitorRequestedSeasons applies an approved request's seasons to a library
// series. A series added by the request monitors only those seasons; one
// that was already there additionally monitors them. No seasons means every
// regular season.
func MonitorRequestedSeasons(ctx context.Context, pool *pgxpool.Pool, seriesID int, seasons []int, newlyAdded bool) error {
	if len(seasons) == 0 {
		if newlyAdded {
			return nil // AddSeason's defaults already monitor them all
		}
		rows, err := pool.Query(ctx, `SELECT season_number FROM season WHERE series_id = $1 AND season_number > 0`, seriesID)
		if err != nil {
			return err
		}
		all, err := pgx.CollectRows(rows, pgx.RowTo[int])
		if err != nil {
			return err
		}
		seasons = all
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	wanted := int32s(slices.Clone(seasons))
	if newlyAdded {
		if _, err := tx.Exec(ctx, `UPDATE season SET monitored = (season_number = ANY($2)) WHERE series_id = $1`, seriesID, wanted); err != nil {
			return err
		}
	} else if _, err := tx.Exec(ctx, `UPDATE season SET monitored = true WHERE series_id = $1 AND season_number = ANY($2)`, seriesID, wanted); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE episode e SET monitored = s.monitored FROM season s
		WHERE e.season_id = s.id AND s.series_id = $1 AND ($2 OR s.season_number = ANY($3))`,
		seriesID, newlyAdded, wanted); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE series_library SET monitored = true WHERE id = $1`, seriesID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// RootFolderUsage counts library entries per root folder, for movies and for
// series.
func RootFolderUsage(ctx context.Context, pool *pgxpool.Pool) (movies, series map[string]int, err error) {
	count := func(query string) (map[string]int, error) {
		rows, err := pool.Query(ctx, query)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := map[string]int{}
		for rows.Next() {
			var path string
			var n int
			if err := rows.Scan(&path, &n); err != nil {
				return nil, err
			}
			out[path] = n
		}
		return out, rows.Err()
	}
	if movies, err = count(`SELECT root_folder, count(*) FROM movie_library GROUP BY root_folder`); err != nil {
		return nil, nil, err
	}
	series, err = count(`SELECT root_folder, count(*) FROM series_library GROUP BY root_folder`)
	return movies, series, err
}
