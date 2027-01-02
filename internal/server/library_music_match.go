package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"castrarium/internal/jobs"
	"castrarium/internal/musicbrainz"

	"github.com/jackc/pgx/v5"
)

// Import now, match later. MusicBrainz allows one request a second and is often busy, so Library Import never makes an
// import wait for it:
//   - a folder whose files carry the artist's MusicBrainz id becomes an artist at once (its name from the tags); the
//     details and albums are read later by the worker below (library_artists.match_state);
//   - a folder without usable tags is queued (library_match_queue); the worker searches MusicBrainz for it slowly and
//     imports it when the answer is clear.
// Every failure is kept with its reason, retried later with a growing wait, and can be retried at once by the user.

// musicMatcherAsync starts the background worker; the tests turn it off and call matchOnce themselves.
var musicMatcherAsync = true

const (
	matchTick       = 3 * time.Second
	matchDownPause  = 60 * time.Second // after a failed request the worker and the import leave MusicBrainz alone this long
	maxQueueInserts = 500
)

// mbDown remembers that MusicBrainz just failed, so an import of tagged folders does not wait for more timeouts.
type mbDown struct{ until atomic.Int64 }

func (m *mbDown) mark()        { m.until.Store(time.Now().Add(matchDownPause).UnixNano()) }
func (m *mbDown) clear()       { m.until.Store(0) }
func (m *mbDown) active() bool { return time.Now().UnixNano() < m.until.Load() }

// matchBackoff is the wait before the next try after the attempts-th failure.
func matchBackoff(attempts int, k musicbrainz.Kind) time.Duration {
	if k == musicbrainz.KindBlocked {
		return time.Hour
	}
	if attempts < 1 {
		attempts = 1
	}
	if attempts > 7 {
		attempts = 7
	}
	d := 30 * time.Second << (attempts - 1)
	if d > 30*time.Minute {
		d = 30 * time.Minute
	}
	return d
}

// matchStateOf is the state shown for a request failure of kind k.
func matchStateOf(k musicbrainz.Kind) string {
	switch k {
	case musicbrainz.KindBlocked:
		return "blocked"
	case musicbrainz.KindTimeout, musicbrainz.KindNetwork:
		return "timeout"
	}
	return "busy"
}

func (lm *libraryMusic) startMatcher() {
	if !musicMatcherAsync {
		return
	}
	if lm.d.jobs == nil {
		return
	}
	lm.d.jobs.Register(jobs.Job{ID: "music-matcher", Name: "Match music artists and folders with MusicBrainz", Interval: matchTick, Run: func(ctx context.Context) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
		for lm.matchOnce(ctx) { // keep going while there is work; the client paces the requests itself
		}
	}})
}

// matchOnce does one piece of work that is due: read the details of a tag-made artist, or find the artist of a queued
// folder. It reports whether it did any, so the caller can go on.
func (lm *libraryMusic) matchOnce(ctx context.Context) bool {
	if lm.down.active() {
		return false
	}
	if lm.matchArtist(ctx) {
		return true
	}
	return lm.matchFolder(ctx)
}

func (lm *libraryMusic) matchArtist(ctx context.Context) bool {
	d := lm.d
	var id int64
	var mbid string
	var attempts int
	err := d.db.QueryRow(ctx, `SELECT id, mbid, match_attempts FROM library_artists
		WHERE match_state IN ('matching','busy','blocked','timeout') AND (match_next_at IS NULL OR match_next_at <= now())
		ORDER BY match_next_at NULLS FIRST, id LIMIT 1`).Scan(&id, &mbid, &attempts)
	if err != nil {
		return false
	}
	metaErr, _ := lm.refreshArtist(ctx, id, mbid)
	switch {
	case metaErr == nil:
		lm.down.clear()
		_, err = d.db.Exec(ctx, `UPDATE library_artists SET match_state='ready', match_note='', match_attempts=0, match_next_at=NULL WHERE id=$1`, id)
	case errors.Is(metaErr, musicbrainz.ErrNotFound):
		_, err = d.db.Exec(ctx, `UPDATE library_artists SET match_state='notfound', match_note=$2, match_next_at=NULL WHERE id=$1`, id,
			"MusicBrainz does not know the artist id in the file tags. Check the tags, or remove the artist and import the folder again.")
	default:
		p := mbProblem(metaErr)
		d.log.Warn("library: reading a tag-made artist from musicbrainz failed", "artist", id, "err", metaErr)
		if musicbrainz.KindOf(metaErr) != "" {
			lm.down.mark()
		}
		k := musicbrainz.KindOf(metaErr)
		_, err = d.db.Exec(ctx, `UPDATE library_artists SET match_state=$2, match_note=$3, match_attempts=match_attempts+1,
			match_next_at=now()+$4::float8 * interval '1 second' WHERE id=$1`, id, matchStateOf(k), p.Message, matchBackoff(attempts+1, k).Seconds())
	}
	if err != nil {
		d.log.Warn("library: could not save the match state", "artist", id, "err", err)
	}
	return true
}

func (lm *libraryMusic) matchFolder(ctx context.Context) bool {
	d := lm.d
	var q struct {
		ID, Root        int64
		Path, Name, Mon string
		NewAlbums       string
		Attempts        int
	}
	err := d.db.QueryRow(ctx, `SELECT id, root_folder_id, path, name, monitor, monitor_new_albums, attempts FROM library_match_queue
		WHERE state IN ('matching','busy','blocked','timeout') AND next_try_at <= now() ORDER BY next_try_at, id LIMIT 1`).
		Scan(&q.ID, &q.Root, &q.Path, &q.Name, &q.Mon, &q.NewAlbums, &q.Attempts)
	if err != nil {
		return false
	}
	fail := func(state, reason string, retryAfter time.Duration) {
		if _, err := d.db.Exec(ctx, `UPDATE library_match_queue SET state=$2, last_reason=$3, attempts=attempts+1,
			next_try_at=now()+$4::float8 * interval '1 second' WHERE id=$1`, q.ID, state, reason, retryAfter.Seconds()); err != nil {
			d.log.Warn("library: could not save the match state", "folder", q.Path, "err", err)
		}
	}
	term, mbid := stripMBID(q.Name)
	cands, err := d.artistCandidates(ctx, term, mbid)
	if err != nil {
		d.log.Warn("library: musicbrainz search for a queued folder failed", "folder", q.Path, "err", err)
		k := musicbrainz.KindOf(err)
		lm.down.mark()
		fail(matchStateOf(k), mbProblem(err).Message, matchBackoff(q.Attempts+1, k))
		return true
	}
	lm.down.clear()
	d.markArtistsInLibrary(ctx, cands)
	best := bestArtist(term, cands)
	if best == nil {
		reason := "MusicBrainz has no artist called \"" + term + "\". Search for it by hand on the import page."
		if len(cands) > 0 {
			reason = "MusicBrainz has no exact match for \"" + term + "\" (" + strconv.Itoa(len(cands)) + " near matches). Pick one on the import page."
		}
		fail("nomatch", reason, 0)
		return true
	}
	roots, err := d.musicRoots(ctx)
	if err != nil {
		return false
	}
	code, msg, _, kind := lm.importOneKind(ctx, roots, artistImportItem{Path: q.Path, MBID: best.MBID, Monitor: q.Mon, MonitorNewAlbums: q.NewAlbums})
	switch {
	case code == http.StatusCreated:
		_, _ = d.db.Exec(ctx, `DELETE FROM library_match_queue WHERE id=$1`, q.ID)
	case kind != "":
		lm.down.mark()
		fail(matchStateOf(kind), msg, matchBackoff(q.Attempts+1, kind))
	case code == http.StatusNotFound && strings.Contains(msg, "folder does not exist"):
		_, _ = d.db.Exec(ctx, `DELETE FROM library_match_queue WHERE id=$1`, q.ID)
	default:
		fail("nomatch", msg, 0)
	}
	return true
}

// ---- tag-made artists ----

// importFromTags makes the artist of a folder from its file tags without asking MusicBrainz: the id and name the files
// carry. cause is the MusicBrainz failure that made this necessary, or nil when it is done on purpose. The worker reads
// the details and albums later.
func (lm *libraryMusic) importFromTags(ctx context.Context, rootID int64, path, folder string, tags *folderTags, cause error, newAlbums string, monitored bool) (int64, error) {
	name := strings.TrimSpace(tags.Name)
	if name == "" {
		name, _ = stripMBID(folder)
	}
	state, note, next := "matching", "", 0.0
	if cause != nil {
		p := mbProblem(cause)
		k := musicbrainz.KindOf(cause)
		state, note, next = matchStateOf(k), p.Message, matchBackoff(1, k).Seconds()
	}
	var id int64
	err := lm.d.db.QueryRow(ctx, `INSERT INTO library_artists(mbid, name, sort_name, monitored, monitor_new_albums, root_folder_id, path, source,
		match_state, match_note, match_attempts, match_next_at)
		VALUES($1,$2,$3,$11,$4,$5,$6,'import',$7,$8,$9, CASE WHEN $9 > 0 THEN now()+$10::float8 * interval '1 second' END)
		ON CONFLICT (mbid) DO NOTHING RETURNING id`,
		tags.MBID, name, sortTitle(name), newAlbums, rootID, path, state, note, btoi(cause != nil), next, monitored).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if isPathTaken(err) {
		return 0, errPathTaken
	}
	return id, err
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ---- the queue, as the page sees it ----

type matchRow struct {
	Kind      string     `json:"kind"` // "folder" (queued) or "artist" (made from tags, details pending)
	ID        int64      `json:"id"`
	Name      string     `json:"name"`
	Path      string     `json:"path"`
	State     string     `json:"state"`
	Reason    string     `json:"reason,omitempty"`
	Attempts  int        `json:"attempts"`
	NextTryAt *time.Time `json:"nextTryAt,omitempty"`
}

// matchRows lists what is waiting for MusicBrainz: queued folders and artists whose details are still to come.
func (lm *libraryMusic) matchRows(ctx context.Context) ([]matchRow, error) {
	out := []matchRow{}
	rows, err := lm.d.db.Query(ctx, `SELECT 'folder', id, name, path, state, last_reason, attempts, CASE WHEN state='nomatch' THEN NULL ELSE next_try_at END
		FROM library_match_queue
		UNION ALL
		SELECT 'artist', id, name, COALESCE(path,''), match_state, match_note, match_attempts, match_next_at FROM library_artists WHERE match_state <> 'ready'
		ORDER BY 1, 2`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var m matchRow
		if err := rows.Scan(&m.Kind, &m.ID, &m.Name, &m.Path, &m.State, &m.Reason, &m.Attempts, &m.NextTryAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (lm *libraryMusic) matchList(w http.ResponseWriter, r *http.Request) {
	rows, err := lm.matchRows(r.Context())
	if err != nil {
		lm.d.dbFail(w, err, "retrieve the matching queue")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": rows, "mbBusy": lm.down.active()})
}

type queueItem struct {
	Path             string `json:"path"`
	Monitor          string `json:"monitor"`
	MonitorNewAlbums string `json:"monitorNewAlbums"`
}

// matchQueue adds folders to the queue: the worker finds their artists later.
func (lm *libraryMusic) matchQueue(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var in []queueItem
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if len(in) == 0 || len(in) > maxQueueInserts {
		writeErr(w, http.StatusBadRequest, "Send between 1 and "+strconv.Itoa(maxQueueInserts)+" folders.")
		return
	}
	ctx := r.Context()
	roots, err := lm.d.musicRoots(ctx)
	if err != nil {
		lm.d.dbFail(w, err, "queue the folders")
		return
	}
	mapped, err := lm.d.mappedMusicPaths(ctx)
	if err != nil {
		lm.d.dbFail(w, err, "queue the folders")
		return
	}
	queued, skipped := 0, []map[string]string{}
	for _, it := range in {
		mode, newAlbums := nonEmpty(it.Monitor, "all"), nonEmpty(it.MonitorNewAlbums, "all")
		skip := func(why string) { skipped = append(skipped, map[string]string{"path": it.Path, "reason": why}) }
		if !monitorAlbumModes[mode] || (newAlbums != "all" && newAlbums != "none") {
			skip("That is not a monitoring option.")
			continue
		}
		_, root, err := safeDirIn(roots, it.Path)
		if err != nil {
			skip("The folder is not inside a music root folder or cannot be read.")
			continue
		}
		path := filepath.Clean(it.Path)
		if mapped[path] {
			skip("An artist already uses this folder.")
			continue
		}
		_, err = lm.d.db.Exec(ctx, `INSERT INTO library_match_queue(root_folder_id, path, name, monitor, monitor_new_albums) VALUES($1,$2,$3,$4,$5)
			ON CONFLICT (path) DO UPDATE SET state='matching', attempts=0, next_try_at=now(), last_reason='', monitor=EXCLUDED.monitor, monitor_new_albums=EXCLUDED.monitor_new_albums`,
			root.ID, path, filepath.Base(path), mode, newAlbums)
		if err != nil {
			lm.d.dbFail(w, err, "queue the folders")
			return
		}
		queued++
	}
	writeJSON(w, http.StatusOK, map[string]any{"queued": queued, "skipped": skipped})
}

func (lm *libraryMusic) matchRetry(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	lm.down.clear()
	tag, err := lm.d.db.Exec(r.Context(), `UPDATE library_match_queue SET state='matching', attempts=0, next_try_at=now(), last_reason='' WHERE id=$1`, id)
	if err != nil {
		lm.d.dbFail(w, err, "retry the match")
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "That folder is not in the queue.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (lm *libraryMusic) matchRemove(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	if _, err := lm.d.db.Exec(r.Context(), `DELETE FROM library_match_queue WHERE id=$1`, id); err != nil {
		lm.d.dbFail(w, err, "remove the folder from the queue")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// artistMatchRetry asks for an artist's details again at once.
func (lm *libraryMusic) artistMatchRetry(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	lm.down.clear()
	tag, err := lm.d.db.Exec(r.Context(), `UPDATE library_artists SET match_state='matching', match_attempts=0, match_next_at=NULL, match_note=''
		WHERE id=$1 AND match_state <> 'ready'`, id)
	if err != nil {
		lm.d.dbFail(w, err, "retry the match")
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "That artist is not waiting for MusicBrainz.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// queuedPaths maps the folders in the queue to their state and reason, for the import list.
func (lm *libraryMusic) queuedPaths(ctx context.Context) map[string]map[string]any {
	out := map[string]map[string]any{}
	rows, err := lm.d.db.Query(ctx, `SELECT id, path, state, last_reason, CASE WHEN state='nomatch' THEN NULL ELSE next_try_at END FROM library_match_queue`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var p, st, reason string
		var next *time.Time
		if rows.Scan(&id, &p, &st, &reason, &next) == nil {
			out[p] = map[string]any{"id": id, "state": st, "reason": reason, "nextTryAt": next}
		}
	}
	return out
}
