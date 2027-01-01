package server

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/musicbrainz"
)

// The music library: Castrarium's own list of artists and albums, read from the music root folders. Library only:
// nothing here downloads, searches indexers or talks to a Lidarr.

type libraryMusic struct {
	d    *discoverAPI
	down mbDown // MusicBrainz failed a moment ago (see library_music_match.go)

	mu      sync.Mutex
	refresh refreshState
}

func newLibraryMusic(d *discoverAPI) *libraryMusic {
	lm := &libraryMusic{d: d}
	lm.startMatcher()
	return lm
}

// maxArtistIDs is how many artists one bulk request may name: the ids have to fit the 16 KB JSON body.
const maxArtistIDs = 2000

func (lm *libraryMusic) routes(mux *http.ServeMux) {
	read := func(f http.HandlerFunc) http.Handler { return need(f) }
	write := func(f http.HandlerFunc) http.Handler { return need(f, auth.ManageSettings) }
	mux.Handle("GET /api/v1/library/artists", read(lm.list))
	mux.Handle("GET /api/v1/library/artists/lookup", read(lm.lookup))
	mux.Handle("GET /api/v1/library/artists/refresh/status", read(lm.refreshStatus))
	mux.Handle("POST /api/v1/library/artists/refresh", write(lm.refreshAll))
	mux.Handle("PUT /api/v1/library/artists/editor", write(lm.editor))
	mux.Handle("POST /api/v1/library/artists/editor/delete", write(lm.editorDelete))
	mux.Handle("PUT /api/v1/library/artists/editor/monitoring", write(lm.editorMonitoring))
	mux.Handle("GET /api/v1/library/artists/{id}", read(lm.get))
	mux.Handle("PUT /api/v1/library/artists/{id}", write(lm.update))
	mux.Handle("DELETE /api/v1/library/artists/{id}", write(lm.remove))
	mux.Handle("POST /api/v1/library/artists/{id}/refresh", write(lm.refreshOne))
	mux.Handle("GET /api/v1/library/artists/{id}/rename", read(lm.renamePreview))
	mux.Handle("POST /api/v1/library/artists/{id}/rename", write(lm.renameApply))
	mux.Handle("PUT /api/v1/library/artists/{id}/monitoring", write(lm.monitoring))
	mux.Handle("PUT /api/v1/library/artists/{id}/albums/monitor", write(lm.monitorAlbums))
	mux.Handle("GET /api/v1/library/covers/albums/{id}/{size}", read(lm.coverAlbum))
	mux.Handle("GET /api/v1/library/covers/artists/{id}/{size}", read(lm.coverArtist))
	mux.Handle("GET /api/v1/library/cover-proxy/{hash}", read(lm.coverProxy))
	mux.Handle("GET /api/v1/library/albums/{id}", read(lm.getAlbum))
	mux.Handle("PUT /api/v1/library/albums/{id}/monitor", write(lm.monitorAlbum))

	mux.Handle("GET /api/v1/libraryimport/music/folders", read(lm.importFolders))
	mux.Handle("GET /api/v1/libraryimport/music/folders/{rootFolderId}/artists", write(lm.importList))
	mux.Handle("GET /api/v1/libraryimport/music/folders/{rootFolderId}/lookup", write(lm.importFolderLookup))
	mux.Handle("GET /api/v1/libraryimport/music/lookup", write(lm.importLookup))
	mux.Handle("POST /api/v1/libraryimport/music", write(lm.importArtists))
	mux.Handle("GET /api/v1/libraryimport/music/queue", write(lm.matchList))
	mux.Handle("POST /api/v1/libraryimport/music/queue", write(lm.matchQueue))
	mux.Handle("POST /api/v1/libraryimport/music/queue/{id}/retry", write(lm.matchRetry))
	mux.Handle("DELETE /api/v1/libraryimport/music/queue/{id}", write(lm.matchRemove))
	mux.Handle("POST /api/v1/library/artists/{id}/match/retry", write(lm.artistMatchRetry))
}

// ---- SQL ----

// albumStatsSQL has one row per album with its track counts. When an album's tracklist is not read yet (or MusicBrainz
// has none), the tracks it should have are unknown and the files found stand for them, so the album counts as complete.
// total is the tracks the album has, have the ones with a file, fcount the files by disc and number, sz their size.
func albumStatsSQL(where string) string {
	return `SELECT a.id, a.artist_id, a.monitored, a.release_date rdate,
		CASE WHEN a.tracks_fetched AND t.n > 0 THEN t.n ELSE f.fcount END total,
		CASE WHEN a.tracks_fetched AND t.n > 0 THEN f.matched ELSE f.fcount END have, f.fcount, f.sz
		FROM library_albums a
		CROSS JOIN LATERAL (SELECT count(*) n FROM library_tracks x WHERE x.album_id=a.id) t
		CROSS JOIN LATERAL (SELECT count(DISTINCT (y.disc, y.number)) fcount, count(DISTINCT y.track_id) matched, COALESCE(sum(y.size),0) sz
		  FROM library_track_files y WHERE y.album_id=a.id) f ` + where
}

const artistSelect = `SELECT a.id, a.mbid, a.name, a.sort_name, a.disambiguation, a.artist_type, a.overview, a.status, a.genres, a.rating::float8, a.rating_votes,
	a.country, a.begin_year, a.end_year, a.cover_mbid, a.monitored, a.monitor_new_albums, a.root_folder_id, a.path, a.tags, a.source, a.added_at,
	COALESCE(st.albums,0), COALESCE(st.album_files,0), COALESCE(st.tracks,0), COALESCE(st.have,0), COALESCE(st.total,0), st.next, st.prev, COALESCE(fs.sz,0)
	FROM library_artists a
	LEFT JOIN (SELECT s.artist_id, count(*) FILTER (WHERE s.monitored OR s.fcount > 0) albums, count(*) FILTER (WHERE s.fcount > 0) album_files,
	    COALESCE(sum(s.total) FILTER (WHERE (s.monitored AND (s.rdate IS NULL OR s.rdate <= current_date)) OR s.fcount > 0),0) tracks,
	    COALESCE(sum(s.have),0) have, COALESCE(sum(s.total),0) total,
	    min(s.rdate) FILTER (WHERE s.rdate >= current_date) next, max(s.rdate) FILTER (WHERE s.rdate < current_date) prev
	  FROM (` + `%STATS%` + `) s GROUP BY s.artist_id) st ON st.artist_id = a.id
	LEFT JOIN (SELECT artist_id, sum(size) sz FROM library_track_files GROUP BY artist_id) fs ON fs.artist_id = a.id`

var artistSelectSQL = strings.Replace(artistSelect, "%STATS%", albumStatsSQL(""), 1)

type artistRow struct {
	ID                               int64
	MBID, Name, SortName, Disamb     string
	Type, Overview, Status           string
	Genres                           []string
	Rating                           float64
	Votes                            int
	Country                          string
	Begin, End                       int
	Cover                            string
	Monitored                        bool
	NewAlbums                        string
	RootID                           *int64
	Path                             *string
	Tags                             []string
	Source                           string
	Added                            time.Time
	Albums, AlbumFiles, Tracks, Have int64
	Total                            int64
	Next, Prev                       *time.Time
	Size                             int64
	Quality                          string
	MatchState, MatchNote            string
	MatchNext                        *time.Time
	AlbumList                        []map[string]any
}

func scanArtistRow(r pgRows) (artistRow, error) {
	var a artistRow
	err := r.Scan(&a.ID, &a.MBID, &a.Name, &a.SortName, &a.Disamb, &a.Type, &a.Overview, &a.Status, &a.Genres, &a.Rating, &a.Votes, &a.Country,
		&a.Begin, &a.End, &a.Cover, &a.Monitored, &a.NewAlbums, &a.RootID, &a.Path, &a.Tags, &a.Source, &a.Added,
		&a.Albums, &a.AlbumFiles, &a.Tracks, &a.Have, &a.Total, &a.Next, &a.Prev, &a.Size)
	return a, err
}

func (a artistRow) json() map[string]any {
	var quality any
	if a.Quality != "" {
		quality = a.Quality
	}
	o := map[string]any{"id": a.ID, "mbid": a.MBID, "name": a.Name, "sortName": a.SortName, "disambiguation": a.Disamb, "artistType": a.Type,
		"overview": a.Overview, "status": a.Status, "genres": nzStrings(a.Genres), "rating": a.Rating, "ratingVotes": a.Votes, "country": a.Country,
		"beginYear": a.Begin, "endYear": a.End, "coverMbid": a.Cover, "monitored": a.Monitored, "monitorNewAlbums": a.NewAlbums, "rootFolderId": a.RootID,
		"path": a.Path, "tags": nzStrings(a.Tags), "source": a.Source, "addedAt": a.Added, "albumCount": a.Albums, "albumFileCount": a.AlbumFiles,
		"trackCount": a.Tracks, "trackFileCount": a.Have, "totalTrackCount": a.Total, "sizeOnDisk": a.Size, "nextAlbum": day(a.Next), "lastAlbum": day(a.Prev),
		"quality": quality, "requested": false, "matchState": nonEmpty(a.MatchState, "ready"), "matchNote": a.MatchNote, "matchNextAt": a.MatchNext}
	if a.AlbumList != nil {
		o["albums"] = a.AlbumList
	}
	return o
}

type albumRow struct {
	ID, ArtistID       int64
	MBID, Title, Type  string
	Secondary          []string
	Release            *time.Time
	Rating             float64
	Votes              int
	Genres             []string
	Cover              string
	Monitored, Fetched bool
	DurationMs         int64
	Total, Have        int64
	Size               int64
}

const albumSelect = `SELECT a.id, a.artist_id, a.mbid, a.title, a.primary_type, a.secondary_types, a.release_date, a.rating::float8, a.rating_votes, a.genres,
	a.cover_mbid, a.monitored, a.tracks_fetched, a.duration_ms, s.total, s.have, s.sz FROM library_albums a JOIN (%STATS%) s ON s.id = a.id`

func albumSelectSQL(where string) string {
	return strings.Replace(albumSelect, "%STATS%", albumStatsSQL(where), 1)
}

func scanAlbumRow(r pgRows) (albumRow, error) {
	var a albumRow
	err := r.Scan(&a.ID, &a.ArtistID, &a.MBID, &a.Title, &a.Type, &a.Secondary, &a.Release, &a.Rating, &a.Votes, &a.Genres, &a.Cover, &a.Monitored,
		&a.Fetched, &a.DurationMs, &a.Total, &a.Have, &a.Size)
	return a, err
}

func (a albumRow) json() map[string]any {
	return map[string]any{"id": a.ID, "mbid": a.MBID, "title": a.Title, "albumType": a.Type, "secondaryTypes": nzStrings(a.Secondary), "releaseDate": day(a.Release),
		"rating": a.Rating, "ratingVotes": a.Votes, "genres": nzStrings(a.Genres), "coverMbid": a.Cover, "monitored": a.Monitored, "trackCount": a.Total,
		"trackFileCount": a.Have, "totalTrackCount": a.Total, "sizeOnDisk": a.Size, "tracksFetched": a.Fetched, "durationMs": a.DurationMs}
}

// albumOrder is the order albums are listed in: newest first, undated ones last.
const albumOrder = ` ORDER BY a.release_date DESC NULLS LAST, a.id DESC`

func (lm *libraryMusic) loadAlbums(ctx context.Context, artistID int64) ([]albumRow, error) {
	rows, err := lm.d.db.Query(ctx, albumSelectSQL(`WHERE a.artist_id=$1`)+albumOrder, artistID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []albumRow
	for rows.Next() {
		a, err := scanAlbumRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// decorate adds the best file quality to the rows (one query); with detail it adds the albums of the one row too.
func (lm *libraryMusic) decorate(ctx context.Context, rows []*artistRow, detail bool) error {
	if len(rows) == 0 {
		return nil
	}
	ids := make([]int64, len(rows))
	byID := map[int64]*artistRow{}
	for i, a := range rows {
		ids[i], byID[a.ID] = a.ID, a
	}
	fr, err := lm.d.db.Query(ctx, `SELECT DISTINCT artist_id, quality FROM library_track_files WHERE artist_id = ANY($1)`, ids)
	if err != nil {
		return err
	}
	best := map[int64]int{}
	for fr.Next() {
		var id int64
		var q string
		if err := fr.Scan(&id, &q); err != nil {
			fr.Close()
			return err
		}
		if rk := audioRank[q]; rk >= best[id] {
			best[id], byID[id].Quality = rk, q
		}
	}
	fr.Close()
	if err := fr.Err(); err != nil {
		return err
	}
	mr, err := lm.d.db.Query(ctx, `SELECT id, match_state, match_note, match_next_at FROM library_artists WHERE id = ANY($1) AND match_state <> 'ready'`, ids)
	if err != nil {
		return err
	}
	for mr.Next() {
		var id int64
		var st, note string
		var next *time.Time
		if err := mr.Scan(&id, &st, &note, &next); err != nil {
			mr.Close()
			return err
		}
		byID[id].MatchState, byID[id].MatchNote, byID[id].MatchNext = st, note, next
	}
	mr.Close()
	if err := mr.Err(); err != nil {
		return err
	}
	if !detail {
		return nil
	}
	albums, err := lm.loadAlbums(ctx, rows[0].ID)
	if err != nil {
		return err
	}
	rows[0].AlbumList = make([]map[string]any, 0, len(albums))
	for _, a := range albums {
		rows[0].AlbumList = append(rows[0].AlbumList, a.json())
	}
	return nil
}

// ---- list ----

// list returns every artist: the page sorts, filters and groups them itself, like Lidarr's.
func (lm *libraryMusic) list(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rows, err := lm.d.db.Query(ctx, artistSelectSQL+` ORDER BY a.sort_name, a.id`)
	if err != nil {
		lm.d.dbFail(w, err, "retrieve the artists")
		return
	}
	var list []*artistRow
	for rows.Next() {
		a, err := scanArtistRow(rows)
		if err != nil {
			rows.Close()
			lm.d.dbFail(w, err, "retrieve the artists")
			return
		}
		list = append(list, &a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		lm.d.dbFail(w, err, "retrieve the artists")
		return
	}
	if err := lm.decorate(ctx, list, false); err != nil {
		lm.d.dbFail(w, err, "retrieve the artists")
		return
	}
	out := make([]map[string]any, 0, len(list))
	for _, a := range list {
		out = append(out, a.json())
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": out})
}

func (lm *libraryMusic) loadArtist(ctx context.Context, id int64) (*artistRow, error) {
	a, err := scanArtistRow(lm.d.db.QueryRow(ctx, artistSelectSQL+` WHERE a.id=$1`, id))
	if err != nil {
		return nil, err
	}
	if err := lm.decorate(ctx, []*artistRow{&a}, true); err != nil {
		return nil, err
	}
	return &a, nil
}

func (lm *libraryMusic) writeArtist(w http.ResponseWriter, r *http.Request, id int64, code int) {
	a, err := lm.loadArtist(r.Context(), id)
	if err != nil {
		lm.d.dbFail(w, err, "retrieve the artist")
		return
	}
	writeJSON(w, code, a.json())
}

func (lm *libraryMusic) exists(w http.ResponseWriter, r *http.Request, id int64) bool {
	var one int
	if err := lm.d.db.QueryRow(r.Context(), `SELECT 1 FROM library_artists WHERE id=$1`, id).Scan(&one); err != nil {
		writeErr(w, http.StatusNotFound, "Artist not found.")
		return false
	}
	return true
}

func (lm *libraryMusic) get(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok || !lm.exists(w, r, id) {
		return
	}
	lm.writeArtist(w, r, id, http.StatusOK)
}

func (lm *libraryMusic) lookup(w http.ResponseWriter, r *http.Request) {
	mbid := strings.ToLower(r.URL.Query().Get("mbid"))
	if !musicbrainz.IsMBID(mbid) {
		writeErr(w, http.StatusBadRequest, "mbid is required.")
		return
	}
	var id int64
	if err := lm.d.db.QueryRow(r.Context(), `SELECT id FROM library_artists WHERE mbid=$1`, mbid).Scan(&id); err != nil {
		writeErr(w, http.StatusNotFound, "Artist not found.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "mbid": mbid})
}

// ---- album ----

func (lm *libraryMusic) getAlbum(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	// The tracklist is read from MusicBrainz and stored the first time, but only for someone who may change the
	// library: a plain read by anyone else changes nothing.
	fetch := false
	if me := identityOf(r); me != nil {
		fetch = auth.Has(me.User.Permissions, auth.ManageSettings)
	}
	lm.writeAlbum(w, r, id, http.StatusOK, fetch)
}

// writeAlbum reads the album's tracklist from MusicBrainz the first time when fetch is set (a failure leaves
// tracksFetched false and the tracks empty) and answers with the album, its artist, tracks, files and the albums on
// either side of it.
func (lm *libraryMusic) writeAlbum(w http.ResponseWriter, r *http.Request, id int64, code int, fetch bool) {
	ctx := r.Context()
	var one int
	if err := lm.d.db.QueryRow(ctx, `SELECT 1 FROM library_albums WHERE id=$1`, id).Scan(&one); err != nil {
		writeErr(w, http.StatusNotFound, "Album not found.")
		return
	}
	if fetch {
		if err := lm.d.ensureTracks(ctx, id); err != nil {
			lm.d.log.Warn("library: could not read a tracklist", "album", id, "err", err)
		}
	}
	a, err := scanAlbumRow(lm.d.db.QueryRow(ctx, albumSelectSQL(`WHERE a.id=$1`), id))
	if err != nil {
		lm.d.dbFail(w, err, "retrieve the album")
		return
	}
	o := a.json()
	var aname, ambid string
	var apath *string
	if err := lm.d.db.QueryRow(ctx, `SELECT name, mbid, path FROM library_artists WHERE id=$1`, a.ArtistID).Scan(&aname, &ambid, &apath); err != nil {
		lm.d.dbFail(w, err, "retrieve the album")
		return
	}
	o["artist"] = map[string]any{"id": a.ArtistID, "name": aname, "mbid": ambid, "path": apath}
	tr, err := lm.d.db.Query(ctx, `SELECT t.id, t.disc, t.number, t.title, t.duration_ms, f.id, f.quality, f.size, f.relative_path
		FROM library_tracks t LEFT JOIN LATERAL (SELECT f.id, f.quality, f.size, f.relative_path FROM library_track_files f
		  WHERE f.track_id=t.id ORDER BY f.id LIMIT 1) f ON true
		WHERE t.album_id=$1 ORDER BY t.disc, t.number`, id)
	if err != nil {
		lm.d.dbFail(w, err, "retrieve the album")
		return
	}
	tracks := []map[string]any{}
	for tr.Next() {
		var fid, fsz *int64
		var disc, number, dur int
		var title string
		var fq, fp *string
		var tidv int64
		if err := tr.Scan(&tidv, &disc, &number, &title, &dur, &fid, &fq, &fsz, &fp); err != nil {
			tr.Close()
			lm.d.dbFail(w, err, "retrieve the album")
			return
		}
		t := map[string]any{"id": tidv, "disc": disc, "number": number, "title": title, "durationMs": dur, "hasFile": fid != nil}
		if fid != nil {
			t["file"] = map[string]any{"id": *fid, "quality": *fq, "size": *fsz, "relativePath": *fp}
		}
		tracks = append(tracks, t)
	}
	tr.Close()
	if err := tr.Err(); err != nil {
		lm.d.dbFail(w, err, "retrieve the album")
		return
	}
	o["tracks"] = tracks
	fr, err := lm.d.db.Query(ctx, `SELECT id, track_id, disc, number, relative_path, size, quality, date_added FROM library_track_files WHERE album_id=$1 ORDER BY disc, number, id`, id)
	if err != nil {
		lm.d.dbFail(w, err, "retrieve the album")
		return
	}
	files := []map[string]any{}
	for fr.Next() {
		var fid, size int64
		var trackID *int64
		var disc, number int
		var rel, q string
		var added time.Time
		if err := fr.Scan(&fid, &trackID, &disc, &number, &rel, &size, &q, &added); err != nil {
			fr.Close()
			lm.d.dbFail(w, err, "retrieve the album")
			return
		}
		files = append(files, map[string]any{"id": fid, "trackId": trackID, "disc": disc, "number": number, "relativePath": rel, "size": size, "quality": q, "dateAdded": added})
	}
	fr.Close()
	o["files"] = files
	o["prevAlbumId"], o["nextAlbumId"] = nil, nil
	sib, err := lm.d.db.Query(ctx, `SELECT a.id FROM library_albums a WHERE a.artist_id=$1`+albumOrder, a.ArtistID)
	if err == nil {
		var ids []int64
		for sib.Next() {
			var x int64
			if sib.Scan(&x) == nil {
				ids = append(ids, x)
			}
		}
		sib.Close()
		for i, x := range ids {
			if x == id {
				if i > 0 {
					o["prevAlbumId"] = ids[i-1]
				}
				if i < len(ids)-1 {
					o["nextAlbumId"] = ids[i+1]
				}
			}
		}
	}
	writeJSON(w, code, o)
}

func (lm *libraryMusic) monitorAlbum(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	var in struct {
		Monitored bool `json:"monitored"`
	}
	if !decode(w, r, &in) {
		return
	}
	var artistID int64
	if err := lm.d.db.QueryRow(r.Context(), `UPDATE library_albums SET monitored=$2 WHERE id=$1 RETURNING artist_id`, id, in.Monitored).Scan(&artistID); err != nil {
		writeErr(w, http.StatusNotFound, "Album not found.")
		return
	}
	if in.Monitored {
		if _, err := lm.d.db.Exec(r.Context(), `UPDATE library_artists SET monitored=true WHERE id=$1`, artistID); err != nil {
			lm.d.dbFail(w, err, "update the album")
			return
		}
	}
	lm.writeAlbum(w, r, id, http.StatusOK, false)
}

func (lm *libraryMusic) monitorAlbums(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok || !lm.exists(w, r, id) {
		return
	}
	var in struct {
		AlbumIDs  []int64 `json:"albumIds"`
		Monitored bool    `json:"monitored"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.AlbumIDs) == 0 {
		writeErr(w, http.StatusBadRequest, "Choose at least one album.")
		return
	}
	ctx := r.Context()
	if _, err := lm.d.db.Exec(ctx, `UPDATE library_albums SET monitored=$3 WHERE artist_id=$1 AND id = ANY($2)`, id, in.AlbumIDs, in.Monitored); err != nil {
		lm.d.dbFail(w, err, "update the albums")
		return
	}
	if in.Monitored {
		if _, err := lm.d.db.Exec(ctx, `UPDATE library_artists SET monitored=true WHERE id=$1`, id); err != nil {
			lm.d.dbFail(w, err, "update the albums")
			return
		}
	}
	lm.writeArtist(w, r, id, http.StatusOK)
}

// ---- edit ----

type artistEdit struct {
	Monitored        *bool     `json:"monitored"`
	MonitorNewAlbums *string   `json:"monitorNewAlbums"`
	RootFolderID     *int64    `json:"rootFolderId"`
	Path             *string   `json:"path"`
	MoveFiles        bool      `json:"moveFiles"` // move the folder to the new root folder or path
	Tags             *[]string `json:"tags"`
}

// validateArtistEdit checks what an edit says apart from any one artist: the monitoring option and the root folder.
func validateArtistEdit(in artistEdit, roots []rootRow) (bad string, status int) {
	if in.MonitorNewAlbums != nil && *in.MonitorNewAlbums != "all" && *in.MonitorNewAlbums != "none" {
		return "monitorNewAlbums must be all or none.", http.StatusBadRequest
	}
	if in.RootFolderID != nil {
		for _, r := range roots {
			if r.ID == *in.RootFolderID {
				return "", 0
			}
		}
		return "That is not a music root folder.", http.StatusBadRequest
	}
	return "", 0
}

// outsideRoot says whether an artist's folder lies outside a root folder (an artist without a folder does not).
func outsideRoot(path *string, root rootRow) bool {
	return path != nil && !within(filepath.Clean(root.Path), filepath.Clean(*path))
}

// applyEdit validates and writes the changes of one artist. It returns a message for a bad request and an error for a failure.
func (lm *libraryMusic) applyEdit(ctx context.Context, id int64, in artistEdit, roots []rootRow) (bad string, status int, err error) {
	if bad, status := validateArtistEdit(in, roots); bad != "" {
		return bad, status, nil
	}
	var wantRoot *rootRow
	if in.RootFolderID != nil {
		for i := range roots {
			if roots[i].ID == *in.RootFolderID {
				wantRoot = &roots[i]
			}
		}
		if in.Path == nil && !in.MoveFiles {
			// Changing only the root must not leave the artist's folder outside it.
			var cur *string
			if err := lm.d.db.QueryRow(ctx, `SELECT path FROM library_artists WHERE id=$1`, id).Scan(&cur); err == nil && outsideRoot(cur, *wantRoot) {
				return "The artist's folder is not inside that root folder. Give a path inside it too.", http.StatusBadRequest, nil
			}
		}
	}
	setPath, newPath := false, (*string)(nil)
	if in.Path != nil {
		setPath = true
		if p := strings.TrimSpace(*in.Path); p != "" {
			root, ok := containingRoot(roots, p)
			if !ok {
				return "The path must be inside a music root folder.", http.StatusBadRequest, nil
			}
			if wantRoot != nil && wantRoot.ID != root.ID {
				return "The path is not inside the chosen root folder.", http.StatusBadRequest, nil
			}
			wantRoot = &root
			c := filepath.Clean(p)
			newPath = &c
		}
	}
	// Move Files: the folder goes to the new root folder or path first; nothing else changes if it cannot
	movedFrom, movedTo := "", ""
	if in.MoveFiles && (wantRoot != nil || setPath) {
		var cur *string
		if err := lm.d.db.QueryRow(ctx, `SELECT path FROM library_artists WHERE id=$1`, id).Scan(&cur); err != nil {
			return "", 0, err
		}
		if dest := moveTarget(cur, wantRoot, newPath); dest != "" {
			var taken bool
			if err := lm.d.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM library_artists WHERE path=$1 AND id<>$2)`, dest, id).Scan(&taken); err != nil {
				return "", 0, err
			}
			if taken {
				return "Another artist already uses this path.", http.StatusConflict, nil
			}
			if msg, code := moveFolder(roots, *cur, dest); msg != "" {
				return msg, code, nil
			}
			movedFrom, movedTo = *cur, dest
			setPath, newPath = true, &dest
			if root, ok := containingRoot(roots, dest); ok {
				wantRoot = &root
			}
		}
	}
	var tags []string
	if in.Tags != nil {
		tags = cleanTags(*in.Tags)
	}
	if _, err := lm.d.db.Exec(ctx, `UPDATE library_artists SET monitored = COALESCE($2, monitored), monitor_new_albums = COALESCE($3, monitor_new_albums),
		tags = CASE WHEN $4::text[] IS NULL THEN tags ELSE $4 END WHERE id=$1`,
		id, in.Monitored, in.MonitorNewAlbums, nilIfNoTags(in.Tags, tags)); err != nil {
		return "", 0, err
	}
	if in.Monitored != nil && !*in.Monitored {
		// an unmonitored artist has no monitored albums
		if _, err := lm.d.db.Exec(ctx, `UPDATE library_albums SET monitored=false WHERE artist_id=$1`, id); err != nil {
			return "", 0, err
		}
	}
	if wantRoot != nil || setPath {
		var rid *int64
		if wantRoot != nil {
			rid = &wantRoot.ID
		}
		_, err := lm.d.db.Exec(ctx, `UPDATE library_artists SET root_folder_id = COALESCE($2, root_folder_id), path = CASE WHEN $3 THEN $4 ELSE path END WHERE id=$1`,
			id, rid, setPath, newPath)
		if movedFrom != "" && err != nil {
			undoMove(roots, movedFrom, movedTo)
		}
		if isPathTaken(err) {
			return "Another artist already uses this path.", http.StatusConflict, nil
		}
		if err != nil {
			return "", 0, err
		}
		if err := lm.d.scanArtist(ctx, id); err != nil {
			lm.d.log.Warn("library: scan failed", "artist", id, "err", err)
		}
	}
	return "", 0, nil
}

func (lm *libraryMusic) update(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok || !lm.exists(w, r, id) {
		return
	}
	var in artistEdit
	if !decode(w, r, &in) {
		return
	}
	ctx := r.Context()
	roots, err := lm.d.musicRoots(ctx)
	if err != nil {
		lm.d.dbFail(w, err, "update the artist")
		return
	}
	bad, code, err := lm.applyEdit(ctx, id, in, roots)
	if err != nil {
		lm.d.dbFail(w, err, "update the artist")
		return
	}
	if bad != "" {
		writeErr(w, code, bad)
		return
	}
	lm.writeArtist(w, r, id, http.StatusOK)
}

// editor is Lidarr's Select Artists bar: the same edit for many artists, and tags that are added, removed or replaced.
func (lm *libraryMusic) editor(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ArtistIDs []int64 `json:"artistIds"`
		artistEdit
		ApplyTags string `json:"applyTags"` // add, remove or replace (the default)
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.ArtistIDs) == 0 || len(in.ArtistIDs) > maxArtistIDs {
		writeErr(w, http.StatusBadRequest, "Choose between 1 and "+strconv.Itoa(maxArtistIDs)+" artists.")
		return
	}
	if in.ApplyTags != "" && in.ApplyTags != "add" && in.ApplyTags != "remove" && in.ApplyTags != "replace" {
		writeErr(w, http.StatusBadRequest, "applyTags must be add, remove or replace.")
		return
	}
	ctx := r.Context()
	roots, err := lm.d.musicRoots(ctx)
	if err != nil {
		lm.d.dbFail(w, err, "update the artists")
		return
	}
	// Check the whole request before changing anything.
	probe := in.artistEdit
	probe.Path = nil
	if bad, code := validateArtistEdit(probe, roots); bad != "" {
		writeErr(w, code, bad)
		return
	}
	rows, err := lm.d.db.Query(ctx, `SELECT id, path FROM library_artists WHERE id = ANY($1)`, in.ArtistIDs)
	if err != nil {
		lm.d.dbFail(w, err, "update the artists")
		return
	}
	known := map[int64]*string{}
	for rows.Next() {
		var id int64
		var p *string
		if err := rows.Scan(&id, &p); err != nil {
			rows.Close()
			lm.d.dbFail(w, err, "update the artists")
			return
		}
		known[id] = p
	}
	rows.Close()
	if in.RootFolderID != nil {
		for _, r := range roots {
			if r.ID != *in.RootFolderID {
				continue
			}
			outside := 0
			for _, p := range known {
				if outsideRoot(p, r) {
					outside++
				}
			}
			if outside > 0 && !in.MoveFiles {
				writeErr(w, http.StatusBadRequest, strconv.Itoa(outside)+" of the artists have a folder outside that root folder. Nothing was changed.")
				return
			}
		}
	}
	var given []string
	if in.Tags != nil {
		given = cleanTags(*in.Tags)
	}
	updated := 0
	for _, id := range in.ArtistIDs {
		if _, ok := known[id]; !ok {
			continue
		}
		edit := in.artistEdit
		edit.Path = nil // one path cannot belong to many artists
		if in.Tags != nil && (in.ApplyTags == "add" || in.ApplyTags == "remove") {
			var cur []string
			if err := lm.d.db.QueryRow(ctx, `SELECT tags FROM library_artists WHERE id=$1`, id).Scan(&cur); err != nil {
				continue
			}
			var merged []string
			if in.ApplyTags == "add" {
				merged = append(cur, given...)
			} else {
				drop := map[string]bool{}
				for _, t := range given {
					drop[t] = true
				}
				for _, t := range cur {
					if !drop[t] {
						merged = append(merged, t)
					}
				}
			}
			edit.Tags = &merged
		}
		bad, code, err := lm.applyEdit(ctx, id, edit, roots)
		if err != nil {
			lm.d.dbFail(w, err, "update the artists")
			return
		}
		if bad != "" {
			writeErr(w, code, bad)
			return
		}
		updated++
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": updated})
}

// editorMonitoring is Artist Monitoring for many artists in one request: {artistIds, monitor}.
func (lm *libraryMusic) editorMonitoring(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ArtistIDs []int64 `json:"artistIds"`
		Monitor   string  `json:"monitor"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.ArtistIDs) == 0 || len(in.ArtistIDs) > maxArtistIDs {
		writeErr(w, http.StatusBadRequest, "Choose between 1 and "+strconv.Itoa(maxArtistIDs)+" artists.")
		return
	}
	if in.Monitor != "noChange" && !monitorAlbumModes[in.Monitor] {
		writeErr(w, http.StatusBadRequest, "That is not a monitoring option.")
		return
	}
	ctx := r.Context()
	rows, err := lm.d.db.Query(ctx, `SELECT id FROM library_artists WHERE id = ANY($1)`, in.ArtistIDs)
	if err != nil {
		lm.d.dbFail(w, err, "update the monitoring")
		return
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			lm.d.dbFail(w, err, "update the monitoring")
			return
		}
		ids = append(ids, id)
	}
	rows.Close()
	updated := 0
	if in.Monitor != "noChange" {
		for _, id := range ids {
			if err := lm.d.applyAlbumMonitoring(ctx, id, in.Monitor); err != nil {
				lm.d.dbFail(w, err, "update the monitoring")
				return
			}
			updated++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": updated})
}

// monitoring is Lidarr's "Artist Monitoring" dialog.
func (lm *libraryMusic) monitoring(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok || !lm.exists(w, r, id) {
		return
	}
	var in struct {
		Monitor string `json:"monitor"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Monitor != "noChange" {
		if !monitorAlbumModes[in.Monitor] {
			writeErr(w, http.StatusBadRequest, "That is not a monitoring option.")
			return
		}
		if err := lm.d.applyAlbumMonitoring(r.Context(), id, in.Monitor); err != nil {
			lm.d.dbFail(w, err, "update the monitoring")
			return
		}
	}
	lm.writeArtist(w, r, id, http.StatusOK)
}

// ---- delete ----

// deleteArtist removes an artist from the library, and with deleteFiles its folder. msg is set for a refusal.
func (lm *libraryMusic) deleteArtist(ctx context.Context, id int64, deleteFiles bool) (msg string, code int, err error) {
	var path *string
	if err := lm.d.db.QueryRow(ctx, `SELECT path FROM library_artists WHERE id=$1`, id).Scan(&path); err != nil {
		return "Artist not found.", http.StatusNotFound, nil
	}
	if deleteFiles && path != nil {
		roots, err := lm.d.musicRoots(ctx)
		if err != nil {
			return "", 0, err
		}
		real, _, err := safeDirIn(roots, *path)
		switch {
		case err == nil:
			// Never take another artist's folder with this one's.
			// ...and not the folder of another artist that holds this one's: this folder may be inside theirs.
			var nested bool
			if err := lm.d.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM library_artists WHERE id<>$1 AND path IS NOT NULL AND (path = $2 OR starts_with(path, $3) OR starts_with($2, rtrim(path, $5) || $4)))`,
				id, *path, strings.TrimRight(*path, `/\`)+string(filepath.Separator), string(filepath.Separator), `/\`).Scan(&nested); err != nil {
				return "", 0, err
			}
			if nested {
				return "Another artist lives inside this folder.", http.StatusConflict, nil
			}
			if err := os.RemoveAll(real); err != nil {
				lm.d.log.Warn("library: could not remove an artist folder", "artist", id, "err", err)
				return "Unable to remove the artist's folder.", http.StatusInternalServerError, nil
			}
		case os.IsNotExist(err):
			// already gone
		default:
			return "The artist's folder is not inside a music root folder, so its files were not removed.", http.StatusBadRequest, nil
		}
	}
	var albumIDs []int64
	if rows, qerr := lm.d.db.Query(ctx, `SELECT id FROM library_albums WHERE artist_id=$1`, id); qerr == nil {
		for rows.Next() {
			var a int64
			if rows.Scan(&a) == nil {
				albumIDs = append(albumIDs, a)
			}
		}
		rows.Close()
	}
	if _, err = lm.d.db.Exec(ctx, `DELETE FROM library_artists WHERE id=$1`, id); err == nil {
		lm.d.removeAlbumCovers(albumIDs)
	}
	return "", 0, err
}

func (lm *libraryMusic) remove(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	msg, code, err := lm.deleteArtist(r.Context(), id, r.URL.Query().Get("deleteFiles") == "true")
	if err != nil {
		lm.d.dbFail(w, err, "remove the artist")
		return
	}
	if msg != "" {
		writeErr(w, code, msg)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (lm *libraryMusic) editorDelete(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ArtistIDs   []int64 `json:"artistIds"`
		DeleteFiles bool    `json:"deleteFiles"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.ArtistIDs) == 0 || len(in.ArtistIDs) > maxArtistIDs {
		writeErr(w, http.StatusBadRequest, "Choose between 1 and "+strconv.Itoa(maxArtistIDs)+" artists.")
		return
	}
	removed := 0
	failed := []string{}
	for _, id := range in.ArtistIDs {
		msg, _, err := lm.deleteArtist(r.Context(), id, in.DeleteFiles)
		if err != nil {
			lm.d.dbFail(w, err, "remove the artist")
			return
		}
		if msg != "" {
			failed = append(failed, msg)
			continue
		}
		removed++
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": removed, "errors": failed})
}

// ---- refresh ----

func mbFail(w http.ResponseWriter, d *discoverAPI, err error, what string) {
	if errors.Is(err, musicbrainz.ErrNotFound) {
		writeErr(w, http.StatusNotFound, what+" not found.")
		return
	}
	d.log.Warn("musicbrainz request failed", "what", what, "err", err)
	writeErr(w, http.StatusBadGateway, "Unable to retrieve "+what+" from MusicBrainz.")
}

// refreshArtist re-reads the artist's metadata and albums from MusicBrainz (when it can) and rescans its folder.
func (lm *libraryMusic) refreshArtist(ctx context.Context, id int64, mbid string) (metaErr, scanErr error) {
	if a, rgs, err := lm.d.artistDetails(musicbrainz.Fresh(ctx), mbid); err != nil {
		metaErr = err
	} else if err := lm.d.updateArtistMeta(ctx, id, a); err != nil {
		metaErr = err
	} else if err := lm.d.storeAlbums(ctx, id, rgs); err != nil {
		metaErr = err
	}
	scanErr = lm.d.scanArtist(ctx, id)
	if scanErr == nil {
		lm.d.backfillTracks(id)
	}
	return
}

func (lm *libraryMusic) refreshOne(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	var mbid string
	if err := lm.d.db.QueryRow(r.Context(), `SELECT mbid FROM library_artists WHERE id=$1`, id).Scan(&mbid); err != nil {
		writeErr(w, http.StatusNotFound, "Artist not found.")
		return
	}
	metaErr, scanErr := lm.refreshArtist(r.Context(), id, mbid)
	if scanErr != nil {
		lm.d.log.Warn("library: scan failed", "artist", id, "err", scanErr)
		writeErr(w, http.StatusInternalServerError, "Unable to scan the artist's folder.")
		return
	}
	if metaErr != nil {
		mbFail(w, lm.d, metaErr, "the artist")
		return
	}
	lm.writeArtist(w, r, id, http.StatusOK)
}

func (lm *libraryMusic) refreshStatus(w http.ResponseWriter, r *http.Request) {
	lm.mu.Lock()
	s := lm.refresh
	lm.mu.Unlock()
	writeJSON(w, http.StatusOK, s)
}

// refreshAll starts a refresh of every artist in the background; asking again while one runs changes nothing.
func (lm *libraryMusic) refreshAll(w http.ResponseWriter, r *http.Request) {
	lm.mu.Lock()
	if lm.refresh.Running {
		s := lm.refresh
		lm.mu.Unlock()
		writeJSON(w, http.StatusAccepted, s)
		return
	}
	now := time.Now()
	lm.refresh = refreshState{Running: true, StartedAt: &now}
	s := lm.refresh
	lm.mu.Unlock()
	go lm.runRefresh()
	writeJSON(w, http.StatusAccepted, s)
}

func (lm *libraryMusic) runRefresh() {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Hour)
	defer cancel()
	defer func() {
		now := time.Now()
		lm.mu.Lock()
		lm.refresh.Running, lm.refresh.FinishedAt = false, &now
		lm.mu.Unlock()
	}()
	rows, err := lm.d.db.Query(ctx, `SELECT id, mbid FROM library_artists ORDER BY id`)
	if err != nil {
		lm.d.log.Warn("library: artist refresh failed", "err", err)
		lm.mu.Lock()
		lm.refresh.Errors++
		lm.mu.Unlock()
		return
	}
	type item struct {
		id   int64
		mbid string
	}
	var items []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.id, &it.mbid) == nil {
			items = append(items, it)
		}
	}
	rows.Close()
	lm.mu.Lock()
	lm.refresh.Total = len(items)
	lm.mu.Unlock()
	// MusicBrainz allows one request a second for everybody, so the artists go one after the other.
	for _, it := range items {
		metaErr, scanErr := lm.refreshArtist(ctx, it.id, it.mbid)
		lm.mu.Lock()
		lm.refresh.Done++
		if metaErr != nil || scanErr != nil {
			lm.refresh.Errors++
		}
		lm.mu.Unlock()
	}
	lm.d.cleanCovers(ctx) // leftovers of deleted albums, and files of the older layout
}

// musicLibraryUsesRootPath reports whether a library artist belongs to the root folder at path.
func (d *discoverAPI) musicLibraryUsesRootPath(ctx context.Context, path string) (bool, error) {
	var used bool
	err := d.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM library_artists a JOIN root_folders rf ON rf.id = a.root_folder_id WHERE rf.path = $1)`, path).Scan(&used)
	return used, err
}
