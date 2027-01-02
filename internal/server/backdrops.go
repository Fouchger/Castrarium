package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"castrarium/internal/cache"
	"castrarium/internal/tmdb"

	"golang.org/x/sync/singleflight"
)

const (
	backdropsKey      = "tmdb:backdrops:v1"
	backdropsTTL      = time.Hour
	backdropsFailTTL  = 5 * time.Minute
	tmdbImageBase     = "https://image.tmdb.org"
	imageTTL          = 7 * 24 * time.Hour
	maxProxiedImage   = 5 << 20
	imageProxyTimeout = 15 * time.Second
)

// backdropsHandler serves GET /api/v1/backdrops: the backdrop paths of this week's
// trending titles. It is public (the setup and login screens use it before any sign-in).
// With no TMDB key, or when TMDB fails, it returns an empty list so the UI keeps a plain background.
func backdropsHandler(tm *tmdb.Client, blobs cache.Blobs, log *slog.Logger) http.HandlerFunc {
	var sf singleflight.Group
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=300")
		if !tm.Enabled() {
			writeJSON(w, http.StatusOK, []string{})
			return
		}
		body, ok := blobs.Get(r.Context(), backdropsKey)
		if !ok {
			v, _, _ := sf.Do(backdropsKey, func() (any, error) {
				// Detached from the request so one client leaving does not cancel the fetch for others.
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				paths, err := tm.TrendingBackdrops(ctx)
				if err != nil {
					log.Warn("tmdb backdrops unavailable", "err", err)
					blobs.Set(ctx, backdropsKey, []byte("[]"), backdropsFailTTL)
					return []byte("[]"), nil
				}
				b, _ := json.Marshal(paths)
				blobs.Set(ctx, backdropsKey, b, backdropsTTL)
				return b, nil
			})
			body = v.([]byte)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}
}

var (
	imageSizes   = map[string]bool{"w300": true, "w780": true, "w1280": true, "original": true}
	imageFileRe  = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}\.(jpg|jpeg|png|webp)$`)
	errBadUpstrm = errors.New("bad upstream image")
)

type proxiedImage struct {
	ctype string
	body  []byte
}

// imageProxyHandler serves GET /imageproxy/tmdb/t/p/{size}/{file}. It fetches the image from
// the fixed TMDB image host, validates it, caches it, and serves it from our own origin.
// Only whitelisted sizes and plain file names are accepted, so it cannot be pointed elsewhere.
func imageProxyHandler(base string, blobs cache.Blobs, hc *http.Client, log *slog.Logger) http.HandlerFunc {
	return imageProxyHandlerWith(base, blobs, hc, log, nil)
}

// imageProxyHandlerWith is the same with an optional disk cache (Settings > General > Enable Image Caching) that is
// read and written while its switch is on, besides the fast cache.
func imageProxyHandlerWith(base string, blobs cache.Blobs, hc *http.Client, log *slog.Logger, disk *imageDisk) http.HandlerFunc {
	if hc == nil {
		hc = &http.Client{
			Timeout:       imageProxyTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}
	base = strings.TrimRight(base, "/")
	var sf singleflight.Group
	return func(w http.ResponseWriter, r *http.Request) {
		size, file := r.PathValue("size"), r.PathValue("file")
		if !imageSizes[size] || !imageFileRe.MatchString(file) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid image path"})
			return
		}
		key := "img:tmdb:" + size + ":" + file
		var img proxiedImage
		if raw, ok := blobs.Get(r.Context(), key); ok {
			if i := bytes.IndexByte(raw, '\n'); i > 0 {
				img = proxiedImage{ctype: string(raw[:i]), body: raw[i+1:]}
			}
		}
		if img.body == nil && disk.enabled() {
			if raw, ok := disk.get(key); ok {
				if i := bytes.IndexByte(raw, '\n'); i > 0 {
					img = proxiedImage{ctype: string(raw[:i]), body: raw[i+1:]}
					blobs.Set(r.Context(), key, raw, imageTTL)
				}
			}
		}
		if img.body == nil {
			v, err, _ := sf.Do(key, func() (any, error) {
				ctx, cancel := context.WithTimeout(context.Background(), imageProxyTimeout)
				defer cancel()
				got, err := fetchImage(ctx, hc, base+"/t/p/"+size+"/"+file)
				if err != nil {
					return nil, err
				}
				raw := append([]byte(got.ctype+"\n"), got.body...)
				blobs.Set(ctx, key, raw, imageTTL)
				if disk.enabled() {
					disk.put(key, raw)
				}
				return got, nil
			})
			if err != nil {
				if errors.Is(err, errNotFound) {
					writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
					return
				}
				log.Warn("image proxy failed", "size", size, "file", file, "err", err)
				writeJSON(w, http.StatusBadGateway, map[string]string{"error": "bad gateway"})
				return
			}
			img = v.(proxiedImage)
		}
		h := w.Header()
		h.Set("Content-Type", img.ctype)
		h.Set("Cache-Control", "public, max-age=604800")
		_, _ = w.Write(img.body)
	}
}

var errNotFound = errors.New("image not found")

func fetchImage(ctx context.Context, hc *http.Client, u string) (proxiedImage, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return proxiedImage{}, err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return proxiedImage{}, errors.New("upstream request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return proxiedImage{}, errNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return proxiedImage{}, errBadUpstrm
	}
	ctype := resp.Header.Get("Content-Type")
	switch strings.ToLower(strings.TrimSpace(strings.SplitN(ctype, ";", 2)[0])) {
	case "image/jpeg", "image/png", "image/webp":
	default:
		return proxiedImage{}, errBadUpstrm
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxProxiedImage+1))
	if err != nil || len(body) > maxProxiedImage || len(body) == 0 {
		return proxiedImage{}, errBadUpstrm
	}
	return proxiedImage{ctype: strings.SplitN(ctype, ";", 2)[0], body: body}, nil
}
