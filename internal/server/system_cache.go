package server

import (
	"errors"
	"net/http"
	"os"

	"castrarium/internal/auth"
	"castrarium/internal/cache"
)

// System > Cache (issue #362), as Seerr's Settings > Jobs & Cache (cache part): every cache with Hits, Misses, Keys, Key Size and
// Value Size and a Flush for each, plus the image cache on disk when Enable Image Caching is on. Admin only.

const diskImagesID = "disk-images"

// usage counts the files and bytes of the on-disk image cache.
func (d *imageDisk) usage() (files int, bytes int64) {
	if d == nil || d.dir == "" {
		return 0, 0
	}
	es, _ := os.ReadDir(d.dir)
	for _, e := range es {
		if i, err := e.Info(); err == nil && !e.IsDir() {
			files++
			bytes += i.Size()
		}
	}
	return files, bytes
}

func (s *Server) cacheRoutes(c *cache.Counted, disk *imageDisk) {
	s.mux.Handle("GET /api/v1/system/cache", need(func(w http.ResponseWriter, r *http.Request) {
		stats := []cache.Stat{}
		if c != nil {
			var err error
			if stats, err = c.Stats(r.Context()); err != nil {
				writeErr(w, http.StatusInternalServerError, "unable to read the caches")
				return
			}
		}
		files, bytes := disk.usage()
		writeJSON(w, http.StatusOK, map[string]any{"caches": stats,
			"imageCache": map[string]any{"id": diskImagesID, "enabled": disk.enabled(), "files": files, "bytes": bytes}})
	}, auth.Admin))
	s.mux.Handle("POST /api/v1/system/cache/{id}/flush", need(func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if id == diskImagesID {
			if disk == nil || disk.dir == "" {
				writeErr(w, http.StatusNotFound, "There is no such cache.")
				return
			}
			disk.clear()
			writeJSON(w, http.StatusOK, map[string]any{"name": "Image cache", "removed": 0})
			return
		}
		if c == nil {
			writeErr(w, http.StatusNotFound, "There is no such cache.")
			return
		}
		g, n, err := c.Flush(r.Context(), id)
		switch {
		case errors.Is(err, cache.ErrNoGroup):
			writeErr(w, http.StatusNotFound, "There is no such cache.")
		case err != nil:
			writeErr(w, http.StatusInternalServerError, "unable to flush the cache")
		default:
			writeJSON(w, http.StatusOK, map[string]any{"name": g.Name, "removed": n})
		}
	}, auth.Admin))
}
