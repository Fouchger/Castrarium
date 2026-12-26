package httpapi

import (
	"io"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
)

var imageProxyClient = &http.Client{Timeout: 10 * time.Second}

// handleImageProxy streams a TMDB/TVDB image through this app's own origin
// for GET /imageproxy/{provider}/*. The frontend's CachedImage component
// rewrites poster URLs to this path whenever Settings > cacheImages is on;
// before this handler existed the route didn't exist at all, so every
// poster 404s once that setting is enabled (#292).
func (s *Server) handleImageProxy(w http.ResponseWriter, r *http.Request) {
	path := chi.URLParam(r, "*")

	var upstream string
	switch chi.URLParam(r, "provider") {
	case "tmdb":
		upstream = "https://image.tmdb.org/" + path
	case "tvdb":
		upstream = "https://artworks.thetvdb.com/" + path
	default:
		http.NotFound(w, r)
		return
	}

	resp, err := imageProxyClient.Get(upstream)
	if err != nil {
		http.Error(w, "unable to fetch image", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		w.WriteHeader(resp.StatusCode)
		return
	}

	if ct := resp.Header.Get("Content-Type"); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.Header().Set("Cache-Control", "public, max-age=604800")
	_, _ = io.Copy(w, resp.Body)
}
