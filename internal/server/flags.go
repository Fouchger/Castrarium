package server

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"time"

	"golang.org/x/sync/singleflight"

	"castrarium/internal/cache"
)

const (
	flagBase = "https://flagcdn.com/"
	flagTTL  = 24 * time.Hour // flags are looked up again once a day
)

var (
	flagFileRe = regexp.MustCompile(`^[a-z]{2}\.png$`)
	flagSizes  = map[string]bool{"16x12": true, "32x24": true, "48x36": true}
)

// flagProxyHandler serves GET /imageproxy/flags/{file} (for example "us.png"). The flag is looked up on
// flagcdn.com the first time it is needed, kept in the cache for a day, and served from our own origin, so
// the browser never contacts a third party.
func flagProxyHandler(blobs cache.Blobs, hc *http.Client, log *slog.Logger) http.HandlerFunc {
	if hc == nil {
		hc = &http.Client{Timeout: imageProxyTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	var sf singleflight.Group
	return func(w http.ResponseWriter, r *http.Request) {
		size, file := r.PathValue("size"), r.PathValue("file")
		if !flagSizes[size] || !flagFileRe.MatchString(file) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid flag"})
			return
		}
		key := "img:flag:" + size + ":" + file
		var img proxiedImage
		if raw, ok := blobs.Get(r.Context(), key); ok {
			if i := bytes.IndexByte(raw, '\n'); i > 0 {
				img = proxiedImage{ctype: string(raw[:i]), body: raw[i+1:]}
			}
		}
		if img.body == nil {
			v, err, _ := sf.Do(key, func() (any, error) {
				ctx, cancel := context.WithTimeout(context.Background(), imageProxyTimeout)
				defer cancel()
				got, err := fetchImage(ctx, hc, flagBase+size+"/"+file)
				if err != nil {
					return nil, err
				}
				blobs.Set(ctx, key, append([]byte(got.ctype+"\n"), got.body...), flagTTL)
				return got, nil
			})
			if err != nil {
				if errors.Is(err, errNotFound) {
					writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
					return
				}
				log.Warn("flag proxy failed", "size", size, "file", file, "err", err)
				writeJSON(w, http.StatusBadGateway, map[string]string{"error": "bad gateway"})
				return
			}
			img = v.(proxiedImage)
		}
		h := w.Header()
		h.Set("Content-Type", img.ctype)
		h.Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(img.body)
	}
}
