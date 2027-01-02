package server

import (
	"context"
	"errors"
	"fmt"
	"time"

	"castrarium/internal/tmdb"
)

// maxPickupPerCall bounds the TMDB lookups one ensureRequestedMovies call makes.
const maxPickupPerCall = 25

// ensureRequestedMovies puts every approved or completed movie request into the library as a monitored entry
// without a file (source 'request'), once per TMDB id. It goes to the first movie root folder when there is
// one, with no path: nothing is created on disk, and scanMovie adopts "<root>/Title (Year)" if it appears.
// Requests stay in Castrarium's database only; nothing is sent to a Radarr. Entries made while TMDB was out of
// reach carry a placeholder title and are completed on a later call or a refresh.
func (d *discoverAPI) ensureRequestedMovies(ctx context.Context) {
	if d == nil || d.db == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	rows, err := d.db.Query(ctx, `SELECT DISTINCT r.tmdb_id FROM media_requests r
		WHERE r.media_type='movie' AND r.status IN (2,5) AND NOT EXISTS (SELECT 1 FROM library_movies m WHERE m.tmdb_id = r.tmdb_id)
		ORDER BY r.tmdb_id LIMIT $1`, maxPickupPerCall)
	if err != nil {
		d.log.Warn("library: request pickup failed", "err", err)
		return
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	var rootID *int64
	if len(ids) > 0 {
		var rid int64
		if err := d.db.QueryRow(ctx, `SELECT id FROM root_folders WHERE media_type='movie' ORDER BY id LIMIT 1`).Scan(&rid); err == nil {
			rootID = &rid
		}
	}
	for _, id := range ids {
		m, err := d.movieDetails(ctx, id, false)
		if errors.Is(err, tmdb.ErrNotFound) {
			// TMDB no longer has the movie: nothing can be done for it, so the request is marked failed (Retry puts it back).
			if _, e := d.db.Exec(ctx, `UPDATE media_requests SET status=$1, updated_at=now() WHERE media_type='movie' AND tmdb_id=$2 AND status=$3`, reqFailed, id, reqApproved); e != nil {
				d.log.Warn("library: could not mark a request failed", "tmdbId", id, "err", e)
			}
			continue
		}
		if err != nil {
			d.log.Warn("library: could not read a requested movie from TMDB", "tmdbId", id, "err", err)
			m = movieMeta{TmdbID: id, Title: fmt.Sprintf("Movie %d", id), Genres: []string{}}
		}
		if mid, created, err := d.insertMovie(ctx, m, "request", rootID, nil, true); err != nil {
			d.log.Warn("library: could not add a requested movie", "tmdbId", id, "err", err)
		} else if created {
			d.copyRequestProfile(ctx, "library_movies", "movie", id, mid)
			if d.added != nil {
				go d.added("movie", mid)
			}
		}
	}
	// Placeholders from an earlier TMDB failure.
	rows, err = d.db.Query(ctx, `SELECT id, tmdb_id FROM library_movies WHERE metadata_at IS NULL AND source='request' ORDER BY id LIMIT $1`, maxPickupPerCall)
	if err != nil {
		return
	}
	type ph struct{ id, tmdb int64 }
	var phs []ph
	for rows.Next() {
		var p ph
		if rows.Scan(&p.id, &p.tmdb) == nil {
			phs = append(phs, p)
		}
	}
	rows.Close()
	for _, p := range phs {
		if m, err := d.movieDetails(ctx, p.tmdb, false); err == nil {
			_ = d.updateMovieMeta(ctx, p.id, m)
		}
	}
}

// movieLibraryUsesRootPath is the rootFolderInUse hook of the root-folder API: a root folder that a library
// movie belongs to cannot be removed or changed to another kind.
func (d *discoverAPI) movieLibraryUsesRootPath(ctx context.Context, path string) (bool, error) {
	var used bool
	err := d.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM library_movies m JOIN root_folders rf ON rf.id = m.root_folder_id WHERE rf.path = $1)`, path).Scan(&used)
	return used, err
}
