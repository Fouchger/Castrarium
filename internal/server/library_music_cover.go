package server

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"github.com/jackc/pgx/v5"
	"time"

	"castrarium/internal/musicbrainz"
)

// Album covers are kept on disk the way Lidarr keeps its MediaCover folder (translated from Lidarr's
// MediaCoverService.cs and MediaCoverController.cs; see THIRD_PARTY_LICENSES/lidarr): one folder per library album,
// <cover dir>/albums/<album id>/cover-<size>.<ext>, filled by the server when an artist is added or refreshed, never
// when a page asks. The route serves only files that are already there, to signed-in users, and an album's folder is
// removed with the album. A "no cover" answer from the Cover Art Archive is kept as cover-<size>.none and tried again
// after a day, at the next refresh.

const coverNoneTTL = 24 * time.Hour

// musicCoversAsync makes the cover download after an artist is added or refreshed run in the background; the tests turn it off.
var musicCoversAsync = true

// coverExt maps the extension a stored cover has to its content type.
var coverExt = map[string]string{".jpg": "image/jpeg", ".png": "image/png", ".webp": "image/webp", ".gif": "image/gif"}

func extOf(ct string) string {
	for e, c := range coverExt {
		if c == ct {
			return e
		}
	}
	return ""
}

func (d *discoverAPI) coversRoot() string {
	if d.coverDir == "" {
		return filepath.Join(os.TempDir(), "castrarium-covers")
	}
	return d.coverDir
}

func (d *discoverAPI) albumCoverDir(albumID int64) string {
	return filepath.Join(d.coversRoot(), "albums", strconv.FormatInt(albumID, 10))
}

// ensureAlbumCovers downloads the covers an artist's albums are missing, at every size the UI uses. Errors are only logged.
func (d *discoverAPI) ensureAlbumCovers(artistID int64) {
	run := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		rows, err := d.db.Query(ctx, `SELECT id, cover_mbid FROM library_albums WHERE artist_id=$1 AND cover_mbid <> '' ORDER BY id`, artistID)
		if err != nil {
			return
		}
		type al struct {
			id   int64
			mbid string
		}
		var albums []al
		for rows.Next() {
			var a al
			if rows.Scan(&a.id, &a.mbid) == nil {
				albums = append(albums, a)
			}
		}
		rows.Close()
		for _, a := range albums {
			for size := range musicbrainz.CoverSizes {
				if ctx.Err() != nil {
					return
				}
				d.ensureCover(ctx, a.id, a.mbid, size)
			}
		}
	}
	if musicCoversAsync {
		go run()
	} else {
		run()
	}
}

func (d *discoverAPI) ensureCover(ctx context.Context, albumID int64, mbid string, size int) {
	dir := d.albumCoverDir(albumID)
	base := filepath.Join(dir, "cover-"+strconv.Itoa(size))
	for ext := range coverExt {
		if _, err := os.Stat(base + ext); err == nil {
			return
		}
	}
	if st, err := os.Stat(base + ".none"); err == nil && time.Since(st.ModTime()) < coverNoneTTL {
		return
	}
	b, ct, err := d.mb.Cover(ctx, mbid, size)
	if errors.Is(err, musicbrainz.ErrNotFound) {
		if os.MkdirAll(dir, 0o755) == nil {
			_ = os.WriteFile(base+".none", nil, 0o644)
		}
		return
	}
	if err != nil {
		d.log.Warn("library: could not fetch a cover", "album", albumID, "err", err)
		return
	}
	if os.MkdirAll(dir, 0o755) != nil {
		return
	}
	tmp := base + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		_ = os.Rename(tmp, base+extOf(ct))
		_ = os.Remove(base + ".none")
	}
}

// removeAlbumCovers deletes the cover folders of albums that are gone from the library.
func (d *discoverAPI) removeAlbumCovers(ids []int64) {
	for _, id := range ids {
		if err := os.RemoveAll(d.albumCoverDir(id)); err != nil {
			d.log.Warn("library: could not remove an album's covers", "album", id, "err", err)
		}
	}
}

// cleanCovers removes what the library no longer owns: files left by the older layout (<mbid>-<size> and .none files
// straight in the cover folder, keyed by MusicBrainz id) and folders of albums that no longer exist.
func (d *discoverAPI) cleanCovers(ctx context.Context) {
	root := d.coversRoot()
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() {
			_ = os.Remove(filepath.Join(root, e.Name()))
		}
	}
	albums, err := os.ReadDir(filepath.Join(root, "albums"))
	if err != nil {
		return
	}
	for _, e := range albums {
		id, err := strconv.ParseInt(e.Name(), 10, 64)
		if err == nil {
			var one int
			err = d.db.QueryRow(ctx, `SELECT 1 FROM library_albums WHERE id=$1`, id).Scan(&one)
			if err == nil {
				continue
			}
			if ctx.Err() != nil || !errors.Is(err, pgx.ErrNoRows) {
				return // the database could not answer: remove nothing
			}
		}
		_ = os.RemoveAll(filepath.Join(root, "albums", e.Name()))
	}
}

// coverAlbum serves an album's cover (GET /api/v1/library/covers/albums/{id}/{size}), from disk only.
func (lm *libraryMusic) coverAlbum(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	lm.serveCover(w, r, id)
}

// coverArtist serves an artist's cover, which is the cover of its latest album (GET /api/v1/library/covers/artists/{id}/{size}).
func (lm *libraryMusic) coverArtist(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	var albumID int64
	if err := lm.d.db.QueryRow(r.Context(), `SELECT a.id FROM library_artists r JOIN library_albums a ON a.artist_id=r.id AND a.mbid=r.cover_mbid WHERE r.id=$1`, id).Scan(&albumID); err != nil {
		writeErr(w, http.StatusNotFound, "Cover not found.")
		return
	}
	lm.serveCover(w, r, albumID)
}

func (lm *libraryMusic) serveCover(w http.ResponseWriter, r *http.Request, albumID int64) {
	size, _ := strconv.Atoi(r.PathValue("size"))
	if !musicbrainz.CoverSizes[size] {
		writeErr(w, http.StatusNotFound, "Cover not found.")
		return
	}
	base := filepath.Join(lm.d.albumCoverDir(albumID), "cover-"+strconv.Itoa(size))
	for ext, ct := range coverExt {
		f, err := os.Open(base + ext)
		if err != nil {
			continue
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil {
			continue
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Cache-Control", "private, max-age=86400")
		http.ServeContent(w, r, "", st.ModTime(), f)
		return
	}
	writeErr(w, http.StatusNotFound, "No cover.")
}
