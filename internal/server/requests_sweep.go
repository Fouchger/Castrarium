package server

import (
	"context"
	"time"
)

// Request states that follow the library and the downloads (issue #94, decided by Fouchger):
//
//   - Completed: an approved request whose title is now in the library (a series request: its seasons are) is done, as in
//     Seerr. A title that was completed and is no longer in the library shows as Deleted (Seerr's DELETED media status,
//     see mediaStatusSQL and titleState.status), and the Requests page's deleted filter lists those requests.
//   - Failed: an approved request fails when its download failed and nothing is downloading or in the library for it, for
//     movies and series alike (a movie whose TMDB page is gone fails as before, see ensureRequestedMovies). Retry puts it
//     back to approved; only a download that failed after the last change to the request fails it again.
//
// The sweep is two statements; it runs when the Requests page reads, and after a library scan.

// libraryHasSQL is true when the title of request alias r is in the library (an override, a media-server item or a movie file).
const libraryHasSQL = `(EXISTS (SELECT 1 FROM media_overrides mo WHERE mo.media_type=r.media_type AND mo.tmdb_id=r.tmdb_id)
	OR EXISTS (SELECT 1 FROM media_items mi WHERE mi.media_type=r.media_type AND mi.tmdb_id=r.tmdb_id)
	OR (r.media_type='movie' AND EXISTS (SELECT 1 FROM library_movies lm JOIN library_movie_files lf ON lf.movie_id = lm.id WHERE lm.tmdb_id=r.tmdb_id)))`

// seasonsInLibrarySQL is the seasons of request alias r's series that are in the library or marked available.
const seasonsInLibrarySQL = `ARRAY(SELECT s.season_number FROM media_item_seasons s JOIN media_items mi ON mi.id = s.media_item_id
		WHERE mi.media_type='tv' AND mi.tmdb_id=r.tmdb_id
	UNION SELECT unnest(mo.seasons) FROM media_overrides mo WHERE mo.media_type='tv' AND mo.tmdb_id=r.tmdb_id)`

const completeRequestsSQL = `UPDATE media_requests r SET status=5, updated_at=now() WHERE r.status=2 AND (
	(r.media_type='movie' AND ` + libraryHasSQL + `)
	OR (r.media_type='tv' AND cardinality(r.seasons) > 0 AND r.seasons <@ ` + seasonsInLibrarySQL + `)
	OR (r.media_type='tv' AND cardinality(r.seasons) = 0 AND ` + libraryHasSQL + `))`

const failRequestsSQL = `UPDATE media_requests r SET status=4, updated_at=now() WHERE r.status=2 AND r.media_type IN ('movie','tv')
	AND NOT ` + libraryHasSQL + `
	AND EXISTS (SELECT 1 FROM downloads d WHERE d.media_type=r.media_type AND d.tmdb_id=r.tmdb_id AND d.state='failed' AND d.updated_at > r.updated_at)
	AND NOT EXISTS (SELECT 1 FROM downloads d WHERE d.media_type=r.media_type AND d.tmdb_id=r.tmdb_id AND d.state NOT IN ('failed','removed'))`

// syncRequests brings the states of requests in line with the library and the downloads.
func (d *discoverAPI) syncRequests(ctx context.Context) {
	if d == nil || d.db == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	for _, q := range []string{completeRequestsSQL, failRequestsSQL} {
		if _, err := d.db.Exec(ctx, q); err != nil {
			d.log.Warn("requests: could not update request states", "err", err)
			return
		}
	}
}
