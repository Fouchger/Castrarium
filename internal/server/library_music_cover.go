package server

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"castrarium/internal/musicbrainz"

	"golang.org/x/sync/singleflight"
)

// Album covers are kept on disk, the way Lidarr keeps its MediaCover folder: the server downloads a cover from the
// Cover Art Archive once and serves it from there afterwards, so visitors never contact the archive and it sees
// only this server. A "no cover" answer is remembered for a day.

const coverNoneTTL = 24 * time.Hour

var coverFlight singleflight.Group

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

func (lm *libraryMusic) cover(w http.ResponseWriter, r *http.Request) {
	mbid := r.PathValue("mbid")
	size, _ := strconv.Atoi(r.PathValue("size"))
	if !musicbrainz.IsMBID(mbid) || !musicbrainz.CoverSizes[size] {
		writeErr(w, http.StatusNotFound, "Cover not found.")
		return
	}
	dir := lm.d.coverDir
	if dir == "" {
		dir = filepath.Join(os.TempDir(), "castrarium-covers")
	}
	base := filepath.Join(dir, mbid+"-"+strconv.Itoa(size))
	h := w.Header()
	h.Set("Cache-Control", "private, max-age=604800")
	for ext, ct := range coverExt {
		if f, err := os.Open(base + ext); err == nil {
			defer f.Close()
			h.Set("Content-Type", ct)
			http.ServeContent(w, r, "", time.Time{}, f)
			return
		}
	}
	if st, err := os.Stat(base + ".none"); err == nil && time.Since(st.ModTime()) < coverNoneTTL {
		h.Del("Cache-Control")
		writeErr(w, http.StatusNotFound, "No cover.")
		return
	}
	type got struct {
		b  []byte
		ct string
	}
	v, err, _ := coverFlight.Do(base, func() (any, error) {
		b, ct, err := lm.d.mb.Cover(r.Context(), mbid, size)
		if errors.Is(err, musicbrainz.ErrNotFound) {
			if os.MkdirAll(dir, 0o755) == nil {
				_ = os.WriteFile(base+".none", nil, 0o644)
			}
			return nil, err
		}
		if err != nil {
			return nil, err
		}
		if os.MkdirAll(dir, 0o755) == nil {
			tmp := base + ".tmp"
			if os.WriteFile(tmp, b, 0o644) == nil {
				_ = os.Rename(tmp, base+extOf(ct))
			}
		}
		return got{b, ct}, nil
	})
	h.Del("Cache-Control")
	if errors.Is(err, musicbrainz.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "No cover.")
		return
	}
	if err != nil {
		lm.d.log.Warn("library: could not fetch a cover", "mbid", mbid, "err", err)
		writeErr(w, http.StatusBadGateway, "The cover could not be fetched.")
		return
	}
	g := v.(got)
	h.Set("Content-Type", g.ct)
	h.Set("Cache-Control", "private, max-age=604800")
	_, _ = w.Write(g.b)
}
