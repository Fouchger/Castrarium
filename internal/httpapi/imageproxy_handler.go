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

var imageProxyHosts = map[string]string{
	"tmdb": "https://image.tmdb.org",
	"tvdb": "https://artworks.thetvdb.com",
}

// imageSegment is upstream's allow-list for one path segment, including
// TMDB's duotone filter segment.
var imageSegment = regexp.MustCompile(`^([\w.-]+|(?i:w\d+_filter\(duotone,[\da-f]{6},[\da-f]{6}\)))$`)

var imageClient = &http.Client{
	Timeout: 30 * time.Second,
	// A redirect could leave the two hosts above.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

const maxImageBytes = 20 << 20

// imageProxyURL maps /imageproxy/{type}/{path} to the image it stands for.
func imageProxyURL(kind, imagePath string) (string, bool) {
	host, ok := imageProxyHosts[kind]
	if !ok || imagePath == "" {
		return "", false
	}
	for _, segment := range strings.Split(imagePath, "/") {
		if segment == "." || segment == ".." || !imageSegment.MatchString(segment) {
			return "", false
		}
	}
	return host + "/" + imagePath, true
}

// handleImageProxy serves TMDB and TVDB artwork through this server when
// "Enable Image Caching" is on. Unlike upstream it keeps no copy on disk;
// browsers cache the response.
func (s *Server) handleImageProxy(w http.ResponseWriter, r *http.Request) {
	settings, err := settingsapi.Get(r.Context(), s.DB)
	if err != nil || !settings.CacheImages {
		writeError(w, http.StatusNotFound, "Image caching is disabled.")
		return
	}
	target, ok := imageProxyURL(chi.URLParam(r, "type"), chi.URLParam(r, "*"))
	if !ok {
		writeError(w, http.StatusBadRequest, "Invalid image path.")
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, target, nil)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid image path.")
		return
	}
	resp, err := imageClient.Do(req)
	if err != nil {
		writeError(w, http.StatusBadGateway, "Unable to fetch the image.")
		return
	}
	defer resp.Body.Close()
	contentType := resp.Header.Get("Content-Type")
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(contentType, "image/") {
		writeError(w, http.StatusNotFound, "Image not found.")
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "public, max-age=604800")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// An SVG opened directly must not run script on this origin.
	w.Header().Set("Content-Security-Policy", "sandbox")
	_, _ = io.Copy(w, io.LimitReader(resp.Body, maxImageBytes))
}
