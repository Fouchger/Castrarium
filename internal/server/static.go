package server

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
)

// staticHandler serves the UI from root with ETags and sensible cache headers.
// Paths without a file extension fall back to index.html so client-side routes work.
func staticHandler(root fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
			return
		}
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name == "" {
			name = "index.html"
		}
		data, err := fs.ReadFile(root, name)
		if err != nil && path.Ext(name) == "" {
			// "/login" serves login.html when that page exists.
			if d, e := fs.ReadFile(root, name+".html"); e == nil {
				data, err, name = d, nil, name+".html"
			} else if first, _, found := strings.Cut(name, "/"); found {
				// "/resetpassword/<token>" serves resetpassword.html.
				if d, e := fs.ReadFile(root, first+".html"); e == nil {
					data, err, name = d, nil, first+".html"
				}
			}
		}
		if err != nil {
			if path.Ext(name) != "" {
				http.NotFound(w, r)
				return
			}
			name = "index.html"
			if data, err = fs.ReadFile(root, name); err != nil {
				http.NotFound(w, r)
				return
			}
		}

		sum := sha256.Sum256(data)
		etag := `"` + hex.EncodeToString(sum[:8]) + `"`
		h := w.Header()
		h.Set("ETag", etag)
		switch path.Ext(name) {
		case ".html", ".js", ".css":
			h.Set("Cache-Control", "no-cache") // always revalidate; cheap 304 via ETag
		default:
			h.Set("Cache-Control", "public, max-age=3600")
		}
		if inm := r.Header.Get("If-None-Match"); inm == etag || inm == "W/"+etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		ct := mime.TypeByExtension(path.Ext(name))
		if ct == "" {
			ct = http.DetectContentType(data)
		}
		h.Set("Content-Type", ct)
		h.Set("Content-Length", strconv.Itoa(len(data)))
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write(data)
		}
	})
}
