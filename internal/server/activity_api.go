package server

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"castrarium/internal/auth"

	"github.com/jackc/pgx/v5"
)

// Activity: the History and Blocklist pages and the actions of the Queue page (issue #506, slice S2b of #137). The queue
// itself, the downloads table and the poller belong to downloadsAPI; this adds what is read from download_history, the
// list of blocked releases, and removing downloads. Everything needs Manage Downloads. The pages are one page each with a
// Movies / Series / All type filter (type=movie, tv or empty).

type activityAPI struct{ dl *downloadsAPI }

func newActivityAPI(dl *downloadsAPI) *activityAPI { return &activityAPI{dl: dl} }

func (a *activityAPI) routes(mux *http.ServeMux) {
	const p = auth.ManageDownloads
	mux.Handle("GET /api/v1/activity/history", need(a.history, p))
	mux.Handle("GET /api/v1/activity/blocklist", need(a.blocklist, p))
	mux.Handle("POST /api/v1/activity/blocklist", need(a.block, p))
	mux.Handle("POST /api/v1/activity/blocklist/clear", need(a.clearBlocklist, p))
	mux.Handle("DELETE /api/v1/activity/blocklist/{id}", need(a.unblock, p))
	mux.Handle("POST /api/v1/activity/queue/remove", need(a.removeDownloads, p))
	mux.Handle("POST /api/v1/activity/queue/import", need(a.importDownloads, p))
	mux.Handle("POST /api/v1/activity/queue/grab", need(a.grabDownloads, p))
}

var (
	reEpisode = regexp.MustCompile(`(?i)\bS(\d{1,2})[ ._-]?((?:E\d{1,3}(?:[ ._-]?E?\d{1,3})*)?)\b`)
)

// episodesOf reads "S01E02" or "S01" from a release title; "" when there is none.
func episodesOf(title string) string {
	m := reEpisode.FindStringSubmatch(title)
	if m == nil {
		return ""
	}
	return strings.ToUpper(strings.NewReplacer(" ", "", ".", "", "_", "", "-", "").Replace(m[0]))
}

// typeArg is the media type of a type filter: "" for All, "movie" or "tv". Anything else is false.
func typeArg(r *http.Request) (string, bool) {
	switch t := r.URL.Query().Get("type"); t {
	case "", "all":
		return "", true
	case "movie", "tv":
		return t, true
	case "series":
		return "tv", true
	case "movies":
		return "movie", true
	}
	return "", false
}

// pageArgs reads page (from 1) and pageSize (default 20, at most 200).
func pageArgs(r *http.Request) (limit, offset int) {
	limit, _ = strconv.Atoi(r.URL.Query().Get("pageSize"))
	if limit < 1 || limit > 200 {
		limit = 20
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	return limit, (page - 1) * limit
}

// what a release title says about its quality, for the Quality column.
func qualityOf(title string) string {
	if q := parseQuality(title); q.Quality != "" && q.Quality != "Unknown" {
		return q.Quality
	}
	return "Unknown"
}

// libraryTitle is the title of the library entry a download belongs to, or "" when it is not in the library.
const libraryTitle = `COALESCE(CASE WHEN x.media_type='movie' THEN (SELECT title FROM library_movies WHERE tmdb_id=x.tmdb_id)
	WHEN x.media_type='tv' THEN (SELECT title FROM library_series WHERE tmdb_id=x.tmdb_id) END, '')`

func (a *activityAPI) history(w http.ResponseWriter, r *http.Request) {
	kind, ok := typeArg(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "type is movie, tv or all.")
		return
	}
	event := r.URL.Query().Get("event")
	// tmdbId narrows the history to one title (the movie page's History)
	tmdb, _ := strconv.ParseInt(r.URL.Query().Get("tmdbId"), 10, 64)
	limit, offset := pageArgs(r)
	var total int
	if err := a.dl.db.QueryRow(r.Context(), `SELECT count(*) FROM download_history x WHERE ($1='' OR x.media_type=$1) AND ($2='' OR x.event=$2) AND ($3=0 OR x.tmdb_id=$3)`, kind, event, tmdb).Scan(&total); err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read the history")
		return
	}
	rows, err := a.dl.db.Query(r.Context(), `SELECT x.id, x.download_id, x.event, x.title, x.media_type, x.tmdb_id, x.indexer, x.details, x.created_at, `+libraryTitle+`,
		COALESCE(d.category,''), COALESCE(d.size,0)
		FROM download_history x LEFT JOIN downloads d ON d.id=x.download_id
		WHERE ($1='' OR x.media_type=$1) AND ($2='' OR x.event=$2) AND ($5=0 OR x.tmdb_id=$5) ORDER BY x.created_at DESC, x.id DESC LIMIT $3 OFFSET $4`, kind, event, limit, offset, tmdb)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read the history")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	formats := loadFormats(r.Context(), a.dl.db)
	for rows.Next() {
		var id, size int64
		var dl, tmdb *int64
		var ev, title, mt, indexer, details, name, cat string
		var at time.Time
		if err := rows.Scan(&id, &dl, &ev, &title, &mt, &tmdb, &indexer, &details, &at, &name, &cat, &size); err != nil {
			writeErr(w, http.StatusInternalServerError, "unable to read the history")
			return
		}
		items = append(items, map[string]any{"id": id, "downloadId": dl, "event": ev, "sourceTitle": title, "mediaType": mt, "tmdbId": tmdb, "indexer": indexer,
			"details": details, "date": at, "title": name, "episodes": episodesOf(title), "quality": qualityOf(title), "category": cat, "size": size, "languages": parseQuality(title).Languages,
			"formats": formatNames(formats, releaseInfo{Title: title, Indexer: indexer, Size: size})})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": offset/limit + 1, "pageSize": limit})
}

func (a *activityAPI) blocklist(w http.ResponseWriter, r *http.Request) {
	kind, ok := typeArg(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "type is movie, tv or all.")
		return
	}
	limit, offset := pageArgs(r)
	var total int
	if err := a.dl.db.QueryRow(r.Context(), `SELECT count(*) FROM release_blocklist x WHERE ($1='' OR x.media_type=$1)`, kind).Scan(&total); err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read the blocklist")
		return
	}
	rows, err := a.dl.db.Query(r.Context(), `SELECT x.id, x.info_hash, x.title, x.media_type, x.tmdb_id, x.indexer, x.reason, x.created_at, `+libraryTitle+`
		FROM release_blocklist x WHERE ($1='' OR x.media_type=$1) ORDER BY x.created_at DESC, x.id DESC LIMIT $2 OFFSET $3`, kind, limit, offset)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read the blocklist")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	formats := loadFormats(r.Context(), a.dl.db)
	for rows.Next() {
		var id int64
		var tmdb *int64
		var hash, title, mt, indexer, reason, name string
		var at time.Time
		if err := rows.Scan(&id, &hash, &title, &mt, &tmdb, &indexer, &reason, &at, &name); err != nil {
			writeErr(w, http.StatusInternalServerError, "unable to read the blocklist")
			return
		}
		items = append(items, map[string]any{"id": id, "infoHash": hash, "sourceTitle": title, "mediaType": mt, "tmdbId": tmdb, "indexer": indexer, "reason": reason,
			"date": at, "title": name, "quality": qualityOf(title), "languages": parseQuality(title).Languages,
			"formats": formatNames(formats, releaseInfo{Title: title, Indexer: indexer})})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": offset/limit + 1, "pageSize": limit})
}

// blockDownload puts the release of a download on the blocklist (once: the torrent hash is unique).
func (a *activityAPI) blockDownload(ctx context.Context, id int64, reason string) (bool, error) {
	tag, err := a.dl.db.Exec(ctx, `INSERT INTO release_blocklist(info_hash, title, media_type, tmdb_id, indexer, reason)
		SELECT info_hash, title, media_type, tmdb_id, indexer, $2 FROM downloads WHERE id=$1 ON CONFLICT (info_hash) DO NOTHING`, id, reason)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() > 0 {
		a.dl.history(ctx, id, "blocklisted", reason)
	}
	return tag.RowsAffected() > 0, nil
}

type blockRequest struct {
	DownloadID int64  `json:"downloadId"`
	Reason     string `json:"reason"`
}

func (a *activityAPI) block(w http.ResponseWriter, r *http.Request) {
	var in blockRequest
	if !decode(w, r, &in) {
		return
	}
	if in.DownloadID <= 0 || len(in.Reason) > 500 {
		writeErr(w, http.StatusBadRequest, "A blocklist entry needs downloadId and a reason of at most 500 characters.")
		return
	}
	var one int
	if err := a.dl.db.QueryRow(r.Context(), `SELECT 1 FROM downloads WHERE id=$1`, in.DownloadID).Scan(&one); err != nil {
		writeErr(w, http.StatusNotFound, "That download does not exist.")
		return
	}
	added, err := a.blockDownload(r.Context(), in.DownloadID, in.Reason)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to save the blocklist entry")
		return
	}
	if !added {
		writeErr(w, http.StatusConflict, "That release is already on the blocklist.")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true})
}

func (a *activityAPI) unblock(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	tag, err := a.dl.db.Exec(r.Context(), `DELETE FROM release_blocklist WHERE id=$1`, id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to remove the blocklist entry")
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "That blocklist entry does not exist.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// clearBlocklist removes every entry of the type filter (all of them when it is All).
func (a *activityAPI) clearBlocklist(w http.ResponseWriter, r *http.Request) {
	kind, ok := typeArg(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "type is movie, tv or all.")
		return
	}
	tag, err := a.dl.db.Exec(r.Context(), `DELETE FROM release_blocklist WHERE ($1='' OR media_type=$1)`, kind)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to clear the blocklist")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": tag.RowsAffected()})
}

type idsRequest struct {
	IDs       []int64 `json:"ids"`
	Blocklist bool    `json:"blocklist"`
}

func (in idsRequest) valid() bool { return len(in.IDs) > 0 && len(in.IDs) <= 500 }

// removeDownloads takes downloads out of the queue: the torrent goes from qBittorrent (by its own tag only), the record is
// kept as removed with a line of history, and with blocklist the release is blocked so the next grab skips it.
func (a *activityAPI) removeDownloads(w http.ResponseWriter, r *http.Request) {
	var in idsRequest
	if !decode(w, r, &in) {
		return
	}
	if !in.valid() {
		writeErr(w, http.StatusBadRequest, "ids needs 1 to 500 download ids.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	rows, err := a.dl.db.Query(ctx, `SELECT id, info_hash, state FROM downloads WHERE id = ANY($1) AND state NOT IN ('removed', 'imported')`, in.IDs)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read the downloads")
		return
	}
	type row struct {
		id          int64
		hash, state string
	}
	var found []row
	for rows.Next() {
		var x row
		if rows.Scan(&x.id, &x.hash, &x.state) == nil {
			found = append(found, x)
		}
	}
	rows.Close()
	if len(found) == 0 {
		writeErr(w, http.StatusNotFound, "Those downloads are not in the queue.")
		return
	}
	// qBittorrent first: when it cannot be reached nothing changes, so the queue still shows what is really there.
	d, err := a.dl.set.Downloaders(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	if d.QBT.PassEnc != "" {
		c := a.dl.client2(d)
		if err := c.Login(ctx); err != nil {
			a.dl.setHealth(err)
			writeErr(w, http.StatusBadGateway, downloaderMessage(err))
			return
		}
		// Finished files stay for the importer; anything else goes with its partial data.
		var withFiles, keepFiles []string
		for _, x := range found {
			if x.state == "completed" || x.state == "importing" {
				keepFiles = append(keepFiles, x.hash)
			} else {
				withFiles = append(withFiles, x.hash)
			}
		}
		for _, job := range []struct {
			hashes []string
			files  bool
		}{{withFiles, true}, {keepFiles, false}} {
			if len(job.hashes) == 0 {
				continue
			}
			if err := c.Delete(ctx, job.hashes, job.files); err != nil {
				a.dl.setHealth(err)
				writeErr(w, http.StatusBadGateway, downloaderMessage(err))
				return
			}
		}
		a.dl.setHealth(nil)
	}
	blocked := 0
	for _, x := range found {
		if in.Blocklist {
			if ok, err := a.blockDownload(ctx, x.id, "Removed from the queue and blocklisted."); err == nil && ok {
				blocked++
			}
		}
		if _, err := a.dl.db.Exec(ctx, `UPDATE downloads SET state='removed', error='Removed from the queue.', updated_at=now() WHERE id=$1`, x.id); err != nil {
			a.dl.log.Warn("activity: could not mark a download removed", "id", x.id, "err", err)
			continue
		}
		a.dl.history(ctx, x.id, "removed", "Removed from the queue.")
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": len(found), "blocklisted": blocked})
}

// importDownloads asks for a finished (or failed-to-import) download to be imported again: it goes back to completed, where
// the importer picks it up.
func (a *activityAPI) importDownloads(w http.ResponseWriter, r *http.Request) {
	var in idsRequest
	if !decode(w, r, &in) {
		return
	}
	if !in.valid() {
		writeErr(w, http.StatusBadRequest, "ids needs 1 to 500 download ids.")
		return
	}
	tag, err := a.dl.db.Exec(r.Context(), `UPDATE downloads SET state='completed', error='', updated_at=now() WHERE id = ANY($1) AND state IN ('completed', 'failed') AND progress >= 1`, in.IDs)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to queue the import")
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, http.StatusConflict, "Only downloads that have finished can be imported.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"queued": tag.RowsAffected()})
}

// blockedHash reports whether a torrent hash is on the release blocklist. The grab uses it to skip blocked releases.
func blockedHash(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, hash string) bool {
	var one int
	return q.QueryRow(ctx, `SELECT 1 FROM release_blocklist WHERE info_hash=$1`, strings.ToLower(hash)).Scan(&one) == nil
}

// grabDownloads is "Grab Selected": the selected downloads start now, whatever qBittorrent's queue limits say (force start).
// Castrarium sends a release to qBittorrent as soon as it is chosen, so there is no delayed release to grab; a queued, paused
// or stalled download is the one that can be pushed.
func (a *activityAPI) grabDownloads(w http.ResponseWriter, r *http.Request) {
	var in idsRequest
	if !decode(w, r, &in) {
		return
	}
	if !in.valid() {
		writeErr(w, http.StatusBadRequest, "ids needs 1 to 500 download ids.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	rows, err := a.dl.db.Query(ctx, `SELECT info_hash FROM downloads WHERE id = ANY($1) AND state IN ('queued', 'paused', 'stalled', 'downloading')`, in.IDs)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read the downloads")
		return
	}
	var hashes []string
	for rows.Next() {
		var h string
		if rows.Scan(&h) == nil {
			hashes = append(hashes, h)
		}
	}
	rows.Close()
	if len(hashes) == 0 {
		writeErr(w, http.StatusConflict, "Only downloads that are still waiting or running can be started now.")
		return
	}
	d, err := a.dl.set.Downloaders(ctx)
	if err != nil || d.QBT.PassEnc == "" {
		writeErr(w, http.StatusConflict, "Set up the downloader first (Settings > Downloaders).")
		return
	}
	c := a.dl.client2(d)
	if err := c.Login(ctx); err != nil {
		a.dl.setHealth(err)
		writeErr(w, http.StatusBadGateway, downloaderMessage(err))
		return
	}
	if err := c.ForceStart(ctx, hashes, true); err != nil {
		a.dl.setHealth(err)
		writeErr(w, http.StatusBadGateway, downloaderMessage(err))
		return
	}
	a.dl.setHealth(nil)
	writeJSON(w, http.StatusOK, map[string]any{"started": len(hashes)})
}
