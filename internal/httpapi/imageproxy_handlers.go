package httpapi

import (
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/Fouchger/Castrarium/internal/settingsapi"
	"github.com/go-chi/chi/v5"
)

var imageProxyClient = &http.Client{Timeout: 10 * time.Second}

// imageSegment is Seerr's allow-list for one path segment, including TMDB's
// duotone filter segment.
var imageSegment = regexp.MustCompile(`^([\w.-]+|(?i:w\d+_filter\(duotone,[\da-f]{6},[\da-f]{6}\)))$`)

func validImagePath(path string) bool {
	for _, segment := range strings.Split(path, "/") {
		if segment == "." || segment == ".." || !imageSegment.MatchString(segment) {
			return false
		}
	}
	return true
}

// handleImageProxy streams a TMDB/TVDB image through this app's own origin
// for GET /imageproxy/{provider}/*. The frontend's CachedImage component
// rewrites poster URLs to this path whenever Settings > cacheImages is on;
// before this handler existed the route didn't exist at all, so every
// poster 404s once that setting is enabled (#292).
func (s *Server) handleImageProxy(w http.ResponseWriter, r *http.Request) {
	var upstream string
	switch chi.URLParam(r, "provider") {
	case "tmdb":
		upstream = "https://image.tmdb.org/"
	case "tvdb":
		upstream = "https://artworks.thetvdb.com/"
	default:
		http.NotFound(w, r)
		return
	}

	// As Seerr: off unless image caching is enabled, and only image paths.
	settings, err := settingsapi.Get(r.Context(), s.DB)
	if err != nil || !settings.CacheImages {
		http.NotFound(w, r)
		return
	}
	path := chi.URLParam(r, "*")
	if !validImagePath(path) {
		http.NotFound(w, r)
		return
	}

	upstream += path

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

	contentType := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(contentType, "image/") {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox")
	w.Header().Set("Cache-Control", "public, max-age=604800")
	_, _ = io.Copy(w, resp.Body)
}
