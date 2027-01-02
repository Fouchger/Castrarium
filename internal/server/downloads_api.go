package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/cardigann"
	"castrarium/internal/indexers"
	"castrarium/internal/qbittorrent"
	"castrarium/internal/secrets"
	"castrarium/internal/store"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Downloads: what Castrarium sends to qBittorrent and how it is getting on. Grabbing and the queue need Manage Downloads.
// Castrarium touches only its own torrents: every one it adds carries the tag "castrarium", and it lists and removes by that
// tag only. The downloader itself is set up in Settings > Downloaders (issue #135).

const downloadTag = "castrarium"

// How often the poller looks: while something is downloading, and when nothing is.
var pollBusy, pollIdle = 5 * time.Second, 30 * time.Second

type downloadsAPI struct {
	db     *pgxpool.Pool
	set    *store.Settings
	box    *secrets.Box
	client *indexers.Client
	log    *slog.Logger
	httpc  *http.Client

	// viaDefinition gets a release of a definition-based indexer through that indexer's own session (set by the server).
	viaDefinition func(ctx context.Context, indexerID int64, link string) (*cardigann.Download, error)

	mu     sync.Mutex
	health struct {
		sync.Mutex
		ok    bool
		err   string
		since time.Time
	}
}

func newDownloadsAPI(db *pgxpool.Pool, set *store.Settings, box *secrets.Box, client *indexers.Client, log *slog.Logger) *downloadsAPI {
	return &downloadsAPI{db: db, set: set, box: box, client: client, log: log}
}

func (a *downloadsAPI) routes(mux *http.ServeMux) {
	const p = auth.ManageDownloads
	mux.Handle("GET /api/v1/download", need(a.queue, p))
	mux.Handle("POST /api/v1/download/grab", need(a.grab, p))
}

// categoryFor is the qBittorrent category a kind goes into: the "<app>-download" category of the tracker the release came
// from when that tracker has its own (torrentleech_radarr-download) and the page lists it, otherwise the plain one.
func categoryFor(d store.Downloaders, mediaType, definitionID string) string {
	app := map[string]string{"movie": "radarr", "tv": "sonarr", "music": "lidarr"}[mediaType]
	for _, tc := range qbittorrent.TrackerCategories(definitionID) {
		if !strings.HasSuffix(tc.Name, "_"+app+"-download") {
			continue
		}
		for _, c := range d.Categories {
			if c.Name == tc.Name {
				return c.Name
			}
		}
	}
	for _, c := range d.Categories {
		if c.Name == app+"-download" {
			return c.Name
		}
	}
	return ""
}

func (a *downloadsAPI) client2(d store.Downloaders) *qbittorrent.Client {
	pass := ""
	if d.QBT.PassEnc != "" && a.box != nil {
		pass, _ = a.box.Open(d.QBT.PassEnc)
	}
	return qbittorrent.New(d.QBT.URL, d.QBT.User, pass, a.httpc)
}

// ---- remembering a search's releases ----

// rememberReleases keeps what a search returned for a while, with the download link sealed, so a grab can name a release
// by indexer and id. Rows older than two hours go.
func (a *downloadsAPI) rememberReleases(ctx context.Context, results []indexers.Result) {
	if a == nil || a.db == nil || a.box == nil || len(results) == 0 {
		return
	}
	ctx = context.WithoutCancel(ctx)
	batch := &pgx.Batch{}
	for _, r := range results {
		if r.GUID == "" || (r.DownloadURL == "" && r.MagnetURL == "" && r.InfoHash == "") {
			continue
		}
		enc := ""
		if r.DownloadURL != "" {
			var err error
			if enc, err = a.box.Seal(r.DownloadURL); err != nil {
				continue
			}
		}
		raw, err := json.Marshal(r)
		if err != nil {
			continue
		}
		batch.Queue(`INSERT INTO recent_releases(indexer_id, guid, result, download_enc, created_at) VALUES($1,$2,$3,$4,now())
			ON CONFLICT (indexer_id, guid) DO UPDATE SET result=EXCLUDED.result, download_enc=EXCLUDED.download_enc, created_at=now()`, r.IndexerID, r.GUID, raw, enc)
	}
	batch.Queue(`DELETE FROM recent_releases WHERE created_at < now() - interval '2 hours'`)
	res := a.db.SendBatch(ctx, batch)
	for i := 0; i < batch.Len(); i++ {
		if _, err := res.Exec(); err != nil {
			a.log.Warn("downloads: could not remember a search result", "err", err)
			break
		}
	}
	_ = res.Close()
}

// ---- grab ----

type grabRequest struct {
	IndexerID int64  `json:"indexerId"`
	GUID      string `json:"guid"`
	MediaType string `json:"mediaType"`
	TmdbID    int64  `json:"tmdbId"`
}

func (a *downloadsAPI) grab(w http.ResponseWriter, r *http.Request) {
	var in grabRequest
	if !decode(w, r, &in) {
		return
	}
	if in.IndexerID <= 0 || in.GUID == "" || len(in.GUID) > 2000 || (in.MediaType != "movie" && in.MediaType != "tv" && in.MediaType != "music") || in.TmdbID < 0 {
		writeErr(w, http.StatusBadRequest, "A grab needs indexerId, guid and mediaType (movie, tv or music).")
		return
	}
	if a.box == nil {
		writeErr(w, http.StatusServiceUnavailable, "secret storage is not available")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	d, err := a.set.Downloaders(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	if d.QBT.PassEnc == "" {
		writeErr(w, http.StatusConflict, "Set up the downloader first (Settings > Downloaders).")
		return
	}
	// A tracker with categories of its own files its downloads there; an indexer that is gone, or has none, uses the plain ones.
	var definitionID, indexerProtocol string
	_ = a.db.QueryRow(ctx, `SELECT definition_id, protocol FROM indexers WHERE id=$1`, in.IndexerID).Scan(&definitionID, &indexerProtocol)
	category := categoryFor(d, in.MediaType, definitionID)
	if category == "" {
		writeErr(w, http.StatusConflict, "There is no download category for this kind in Settings > Downloaders.")
		return
	}
	var raw []byte
	var enc string
	err = a.db.QueryRow(ctx, `SELECT result, download_enc FROM recent_releases WHERE indexer_id=$1 AND guid=$2`, in.IndexerID, in.GUID).Scan(&raw, &enc)
	if errors.Is(err, pgx.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "That release is not in a recent search any more. Search again, then grab it.")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read the release")
		return
	}
	var rel indexers.Result
	if err := json.Unmarshal(raw, &rel); err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read the release")
		return
	}
	if rel.Protocol != "" && rel.Protocol != "torrent" && rel.Protocol != indexers.Torznab {
		writeErr(w, http.StatusConflict, "Only torrents can be downloaded for now (usenet is not supported yet).")
		return
	}
	var link string
	if enc != "" {
		if link, err = a.box.Open(enc); err != nil {
			writeErr(w, http.StatusInternalServerError, "unable to read the release")
			return
		}
	}
	// What to add, and its hash: a magnet as it is, otherwise the torrent file fetched here (the indexer's key never goes to qBittorrent).
	add := qbittorrent.AddOptions{Category: category, Tags: []string{downloadTag}}
	hash := strings.ToLower(rel.InfoHash)
	switch {
	case rel.MagnetURL != "":
		add.Magnet = rel.MagnetURL
		if h := indexers.MagnetHash(rel.MagnetURL); h != "" {
			hash = h
		}
	case strings.HasPrefix(link, "magnet:"):
		add.Magnet = link
		if h := indexers.MagnetHash(link); h != "" {
			hash = h
		}
	case link != "" && indexerProtocol == indexers.Cardigann && a.viaDefinition != nil:
		// A definition-based indexer: its own session gets the file, and a detail page is followed to the real link.
		got, err := a.viaDefinition(ctx, in.IndexerID, link)
		if err != nil {
			writeErr(w, http.StatusBadGateway, "Could not get the torrent from the indexer: "+err.Error())
			return
		}
		if got.Magnet != "" {
			add.Magnet = got.Magnet
			if h := indexers.MagnetHash(got.Magnet); h != "" {
				hash = h
			}
			break
		}
		add.Torrent = got.File
		if hash, err = indexers.TorrentInfoHash(got.File); err != nil {
			writeErr(w, http.StatusBadGateway, "The indexer's file is not a torrent.")
			return
		}
	case link != "" && a.client == nil:
		writeErr(w, http.StatusServiceUnavailable, "indexer downloads are not available")
		return
	case link != "":
		file, err := a.client.FetchTorrent(ctx, link)
		if err != nil {
			writeErr(w, http.StatusBadGateway, "Could not get the torrent from the indexer: "+err.Error())
			return
		}
		add.Torrent = file
		if hash, err = indexers.TorrentInfoHash(file); err != nil {
			writeErr(w, http.StatusBadGateway, "The indexer's file is not a torrent.")
			return
		}
	case hash != "":
		add.Magnet = "magnet:?xt=urn:btih:" + hash + "&dn=" + rel.Title
	default:
		writeErr(w, http.StatusConflict, "This release has no link Castrarium can download from.")
		return
	}
	if len(hash) != 40 {
		writeErr(w, http.StatusBadGateway, "The release has no usable info hash.")
		return
	}
	if blockedHash(ctx, a.db, hash) {
		writeErr(w, http.StatusConflict, "This release was blocked. Remove it from the Blocklist to grab it.")
		return
	}
	user := identityOf(r).User.ID
	var tmdb *int64
	if in.TmdbID > 0 {
		tmdb = &in.TmdbID
	}
	// The row first: the unique hash is what stops the same torrent being added twice.
	a.mu.Lock()
	defer a.mu.Unlock()
	var id int64
	err = a.db.QueryRow(ctx, `INSERT INTO downloads(media_type, tmdb_id, title, indexer_id, indexer, protocol, info_hash, category, size, requested_by)
		VALUES($1,$2,$3,$4,$5,'torrent',$6,$7,$8,$9) RETURNING id`, in.MediaType, tmdb, rel.Title, in.IndexerID, rel.Indexer, hash, category, rel.Size, user).Scan(&id)
	if err != nil {
		var ex interface{ SQLState() string }
		if errors.As(err, &ex) && ex.SQLState() == "23505" {
			writeErr(w, http.StatusConflict, "That torrent is already being downloaded.")
			return
		}
		writeErr(w, http.StatusInternalServerError, "unable to save the download")
		return
	}
	fail := func(code int, msg string) {
		_, _ = a.db.Exec(context.WithoutCancel(ctx), `UPDATE downloads SET state='failed', error=$2, updated_at=now() WHERE id=$1`, id, msg)
		a.history(ctx, id, "failed", msg)
		writeErr(w, code, msg)
	}
	c := a.client2(d)
	if err := c.Login(ctx); err != nil {
		a.setHealth(err)
		fail(http.StatusBadGateway, downloaderMessage(err))
		return
	}
	want := make([]qbittorrent.Category, 0, len(d.Categories))
	for _, cat := range d.Categories {
		if cat.Name == category {
			want = append(want, qbittorrent.Category{Name: cat.Name, SavePath: cat.SavePath})
		}
	}
	if _, _, err := c.EnsureCategories(ctx, want); err != nil {
		a.setHealth(err)
		fail(http.StatusBadGateway, downloaderMessage(err))
		return
	}
	add.Tags = []string{downloadTag, downloadTag + ":" + strconv.FormatInt(id, 10)}
	if err := c.Add(ctx, add); err != nil {
		a.setHealth(err)
		fail(http.StatusBadGateway, downloaderMessage(err))
		return
	}
	a.setHealth(nil)
	a.history(ctx, id, "grabbed", "")
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "infoHash": hash, "category": category})
}

func downloaderMessage(err error) string {
	switch {
	case errors.Is(err, qbittorrent.ErrUnreachable):
		return "The downloader is not reachable. Is the VPN up? (Settings > Downloaders > Test)"
	case errors.Is(err, qbittorrent.ErrLogin):
		return "qBittorrent refused the saved user name and password (Settings > Downloaders)."
	}
	return "The downloader did not accept the torrent: " + err.Error()
}

func (a *downloadsAPI) history(ctx context.Context, id int64, event, details string) {
	_, err := a.db.Exec(context.WithoutCancel(ctx), `INSERT INTO download_history(download_id, event, title, media_type, tmdb_id, indexer, details)
		SELECT id, $2, title, media_type, tmdb_id, indexer, $3 FROM downloads WHERE id=$1`, id, event, details)
	if err != nil {
		a.log.Warn("downloads: could not write history", "err", err)
	}
}

func (a *downloadsAPI) setHealth(err error) {
	a.health.Lock()
	defer a.health.Unlock()
	was := a.health.ok
	a.health.ok = err == nil
	a.health.err = ""
	if err != nil {
		a.health.err = downloaderMessage(err)
	}
	if was != a.health.ok || a.health.since.IsZero() {
		a.health.since = time.Now()
	}
}

// ---- the queue ----

func (a *downloadsAPI) queue(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("type")
	if kind != "" && kind != "movie" && kind != "tv" && kind != "music" {
		writeErr(w, http.StatusBadRequest, "type is movie, tv or music.")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT id, media_type, tmdb_id, title, indexer, info_hash, category, state, progress, size, save_path, error, added_at, completed_at, eta, speed
		FROM downloads WHERE state NOT IN ('removed', 'imported') AND ($1='' OR media_type=$1) ORDER BY added_at DESC, id DESC LIMIT 500`, kind)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read the queue")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, size int64
		var tmdb *int64
		var mt, title, indexer, hash, cat, state, save, errText string
		var progress float32
		var added time.Time
		var done *time.Time
		var eta int
		var speed int64
		if err := rows.Scan(&id, &mt, &tmdb, &title, &indexer, &hash, &cat, &state, &progress, &size, &save, &errText, &added, &done, &eta, &speed); err != nil {
			writeErr(w, http.StatusInternalServerError, "unable to read the queue")
			return
		}
		items = append(items, map[string]any{"id": id, "mediaType": mt, "tmdbId": tmdb, "title": title, "indexer": indexer, "infoHash": hash, "category": cat,
			"state": state, "progress": progress, "size": size, "savePath": save, "error": errText, "added": added, "completed": done,
			"eta": eta, "speed": speed, "languages": parseQuality(title).Languages})
	}
	a.health.Lock()
	h := map[string]any{"reachable": a.health.ok, "error": a.health.err, "since": a.health.since}
	if a.health.since.IsZero() {
		h["reachable"] = nil // not looked at yet (or the downloader is not set up): unknown, not "down"
	}
	a.health.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "downloader": h})
}

// ---- the poller ----

var stateOf = map[string]string{
	"error": "failed", "missingFiles": "failed",
	"uploading": "completed", "stalledUP": "completed", "pausedUP": "completed", "stoppedUP": "completed", "queuedUP": "completed", "forcedUP": "completed", "checkingUP": "completed",
	"downloading": "downloading", "forcedDL": "downloading", "metaDL": "downloading", "forcedMetaDL": "downloading", "checkingDL": "downloading", "allocating": "downloading", "moving": "downloading", "checkingResumeData": "downloading",
	"stalledDL": "stalled", "pausedDL": "paused", "stoppedDL": "paused", "queuedDL": "queued",
}

// pollOnce reads Castrarium's own torrents from qBittorrent and updates the rows. It returns whether something is still active.
func (a *downloadsAPI) pollOnce(ctx context.Context) (active bool) {
	var n int
	counted := a.db.QueryRow(ctx, `SELECT count(*) FROM downloads WHERE state IN ('queued','downloading','stalled','paused')`).Scan(&n)
	d, err := a.set.Downloaders(ctx)
	if err != nil || d.QBT.PassEnc == "" {
		return counted == nil && n > 0
	}
	c := a.client2(d)
	if counted != nil || n == 0 {
		// Nothing is downloading: one sign-in is enough to know whether the downloader can be reached, so the queue page does
		// not have to guess before the first grab.
		a.setHealth(c.Login(ctx))
		return false
	}
	ts, err := func() ([]qbittorrent.Torrent, error) {
		if err := c.Login(ctx); err != nil {
			return nil, err
		}
		return c.Torrents(ctx, downloadTag)
	}()
	if err != nil {
		a.setHealth(err)
		return true
	}
	a.setHealth(nil)
	byHash := map[string]qbittorrent.Torrent{}
	for _, t := range ts {
		byHash[strings.ToLower(t.Hash)] = t
	}
	rows, err := a.db.Query(ctx, `SELECT id, info_hash, state FROM downloads WHERE state IN ('queued','downloading','stalled','paused')`)
	if err != nil {
		return true
	}
	type row struct {
		id          int64
		hash, state string
	}
	var live []row
	for rows.Next() {
		var x row
		if rows.Scan(&x.id, &x.hash, &x.state) == nil {
			live = append(live, x)
		}
	}
	rows.Close()
	for _, x := range live {
		t, ok := byHash[x.hash]
		if !ok {
			// Gone from qBittorrent: somebody removed it there. The record stays, marked removed, with a line of history.
			_, _ = a.db.Exec(ctx, `UPDATE downloads SET state='removed', error='It was removed in qBittorrent.', updated_at=now() WHERE id=$1`, x.id)
			a.history(ctx, x.id, "removed", "It was removed in qBittorrent.")
			continue
		}
		st := stateOf[t.State]
		if st == "" {
			st = "downloading"
		}
		if st == "completed" && t.Progress < 1 {
			st = "downloading"
		}
		errText := ""
		if st == "failed" {
			errText = "qBittorrent reports: " + t.State
		}
		eta := int(t.ETA)
		if t.ETA >= 8640000 || t.ETA < 0 || st != "downloading" {
			eta = -1
		}
		_, _ = a.db.Exec(ctx, `UPDATE downloads SET state=$2, progress=$3, size=CASE WHEN $4>0 THEN $4 ELSE size END, save_path=$5, error=$6, updated_at=now(), eta=$7, speed=$8,
			completed_at=CASE WHEN $2='completed' AND completed_at IS NULL THEN now() ELSE completed_at END WHERE id=$1`, x.id, st, float32(t.Progress), t.Size, t.SavePath, errText, eta, t.DLSpeed)
		if st != x.state && (st == "completed" || st == "failed") {
			a.history(ctx, x.id, st, errText)
		}
		if st == "downloading" || st == "queued" || st == "stalled" || st == "paused" {
			active = true
		}
	}
	return active
}

// run polls until ctx ends.
func (a *downloadsAPI) run(ctx context.Context) {
	wait := pollIdle
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		c, cancel := context.WithTimeout(ctx, 20*time.Second)
		if a.pollOnce(c) {
			wait = pollBusy
		} else {
			wait = pollIdle
		}
		cancel()
	}
}
