package server

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"castrarium/internal/jobs"

	"github.com/jackc/pgx/v5"
)

// The import step of the download pipeline (#138): a download the poller has marked completed is copied into the library
// (library_import_downloads.go) and marked imported, or marked failed with the reason. Only rows Castrarium made are
// touched (they are the rows of the downloads table, and every torrent behind them carries the castrarium tag); the
// files in the downloads folder are left as they are so the torrent keeps seeding.

// downloadsFolder is where qBittorrent and Castrarium both mount the downloads; an import never reads outside it.
const downloadsFolder = "/data/downloads"

// errTorrentGone means qBittorrent no longer has the torrent of a download.
var errTorrentGone = errors.New("the torrent is not in qBittorrent any more")

type downloadImporter struct {
	dl   *downloadsAPI
	lib  *discoverAPI
	base string // the downloads folder
	// nameOf is the name of a download's torrent, which is the file or folder inside its save path.
	nameOf func(ctx context.Context, id int64, hash string) (string, error)
}

func newDownloadImporter(dl *downloadsAPI, lib *discoverAPI) *downloadImporter {
	i := &downloadImporter{dl: dl, lib: lib, base: downloadsFolder}
	i.nameOf = i.qbitName
	return i
}

// qbitName asks qBittorrent for the torrent of a download: among Castrarium's own torrents, the one with its hash. (A release
// grabbed again while qBittorrent still has it carries the tag of its first grab, so the hash is what identifies it.)
func (i *downloadImporter) qbitName(ctx context.Context, id int64, hash string) (string, error) {
	d, err := i.dl.set.Downloaders(ctx)
	if err != nil {
		return "", err
	}
	c := i.dl.client2(d)
	if err := c.Login(ctx); err != nil {
		return "", err
	}
	ts, err := c.Torrents(ctx, downloadTag)
	if err != nil {
		return "", err
	}
	for _, t := range ts {
		if strings.EqualFold(t.Hash, hash) {
			return t.Name, nil
		}
	}
	return "", errTorrentGone
}

// register puts the importer on System > Jobs. An import that was interrupted (the server stopped in the middle of
// it) goes back to completed at start; the copy never overwrites, so doing it again is safe.
func (i *downloadImporter) register(m *jobs.Manager) {
	_, _ = i.dl.db.Exec(context.Background(), `UPDATE downloads SET state='completed', updated_at=now() WHERE state='importing'`)
	m.Register(jobs.Job{ID: "import-downloads", Name: "Import finished downloads into the library", Interval: 15 * time.Second, Run: func(ctx context.Context) {
		c, cancel := context.WithTimeout(ctx, 30*time.Minute)
		defer cancel()
		for i.importOne(c) {
		}
	}})
}

// importOne takes the oldest completed movie or series download and imports it. It returns false when there was nothing to
// do, or when qBittorrent could not be asked (the download stays completed and is tried again later).
func (i *downloadImporter) importOne(ctx context.Context) bool {
	db := i.dl.db
	var id int64
	var kind, hash, save string
	var tmdb *int64
	err := db.QueryRow(ctx, `UPDATE downloads SET state='importing', updated_at=now() WHERE id=(
			SELECT id FROM downloads WHERE state='completed' AND media_type IN ('movie','tv') ORDER BY completed_at, id LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING id, media_type, info_hash, save_path, tmdb_id`).Scan(&id, &kind, &hash, &save, &tmdb)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			i.dl.log.Warn("downloads: could not look for a completed download", "err", err)
		}
		return false
	}
	fail := func(msg string) bool {
		_, _ = db.Exec(context.WithoutCancel(ctx), `UPDATE downloads SET state='failed', error=$2, updated_at=now() WHERE id=$1`, id, msg)
		i.dl.history(ctx, id, "failed", msg)
		return true
	}
	name, err := i.nameOf(ctx, id, hash)
	switch {
	case errors.Is(err, errTorrentGone):
		return fail("The torrent is not in qBittorrent any more, so there is nothing to import.")
	case err != nil:
		i.dl.log.Warn("downloads: could not ask qBittorrent for a completed download", "download", id, "err", err)
		_, _ = db.Exec(context.WithoutCancel(ctx), `UPDATE downloads SET state='completed', updated_at=now() WHERE id=$1`, id)
		return false
	}
	if tmdb == nil {
		return fail("The download is not linked to a title.")
	}
	table := "library_movies"
	if kind == "tv" {
		table = "library_series"
	}
	var target int64
	if err := db.QueryRow(ctx, `SELECT id FROM `+table+` WHERE tmdb_id=$1`, *tmdb).Scan(&target); err != nil {
		return fail("The title is not in the library.")
	}
	src := filepath.Join(save, name)
	var res importResult
	if kind == "tv" {
		res, err = i.lib.importSeriesDownload(ctx, target, i.base, src)
	} else {
		res, err = i.lib.importMovieDownload(ctx, target, i.base, src)
	}
	switch {
	case errors.Is(err, errNothingToImport):
		return fail("The download holds no video file that belongs to this title.")
	case err != nil:
		i.dl.log.Warn("downloads: import failed", "download", id, "err", err)
		return fail("The files could not be copied into the library: " + err.Error())
	case len(res.Imported) == 0 && !anySkipped(res, "exists"):
		return fail("No file of the download matches an episode of this series.")
	}
	details := fmt.Sprintf("%d file(s) copied into the library", len(res.Imported))
	if n := len(res.Skipped); n > 0 {
		details += fmt.Sprintf(", %d left alone", n)
	}
	_, _ = db.Exec(context.WithoutCancel(ctx), `UPDATE downloads SET state='imported', error='', updated_at=now() WHERE id=$1`, id)
	i.dl.history(ctx, id, "imported", details)
	return true
}

func anySkipped(r importResult, reason string) bool {
	for _, s := range r.Skipped {
		if s.Reason == reason {
			return true
		}
	}
	return false
}
