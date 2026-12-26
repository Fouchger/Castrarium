package httpapi

import (
	"net/http"
	"os"
	"time"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/dockerctl"
	"github.com/Fouchger/Castrarium/internal/githubrepo"
	"github.com/Fouchger/Castrarium/internal/version"
)

type aboutRelease struct {
	TagName     string    `json:"tagName"`
	Name        string    `json:"name"`
	URL         string    `json:"url"`
	PublishedAt time.Time `json:"publishedAt"`
	Prerelease  bool      `json:"prerelease"`
}

type aboutResponse struct {
	CommitSHA       string         `json:"commitSha"`
	LatestCommitSHA string         `json:"latestCommitSha,omitempty"`
	UpdateAvailable bool           `json:"updateAvailable"`
	TotalMediaItems int            `json:"totalMediaItems"`
	TotalRequests   int            `json:"totalRequests"`
	DataDirectory   string         `json:"dataDirectory"`
	TimeZone        string         `json:"timeZone"`
	Releases        []aboutRelease `json:"releases"`
}

// handleAbout implements GET /api/v1/settings/about: the data behind
// Settings > About (see SettingsLayout's menuAbout route). Shares its
// version/update-available fields with /api/v1/status (handleStatus)
// rather than calling that endpoint, since both just read
// version.CommitSHA and githubrepo.LatestCommitSHA directly.
func (s *Server) handleAbout(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	resp := aboutResponse{
		CommitSHA:     version.CommitSHA,
		TimeZone:      timeZone(),
		DataDirectory: dataDirectory(),
	}

	if version.CommitSHA != "local" {
		if latest, err := githubrepo.LatestCommitSHA(ctx); err == nil {
			resp.LatestCommitSHA = latest
			resp.UpdateAvailable = latest != version.CommitSHA
		}
	}

	if count, err := db.CountMedia(ctx, s.DB); err == nil {
		resp.TotalMediaItems = count
	}
	if count, err := db.CountMediaRequests(ctx, s.DB); err == nil {
		resp.TotalRequests = count
	}

	// An empty list, not null, when GitHub cannot be reached (rate limiting).
	resp.Releases = []aboutRelease{}
	if releases, err := githubrepo.Releases(ctx); err == nil {
		resp.Releases = make([]aboutRelease, len(releases))
		for i, rel := range releases {
			resp.Releases[i] = aboutRelease{
				TagName:     rel.TagName,
				Name:        rel.Name,
				URL:         rel.URL,
				PublishedAt: rel.PublishedAt,
				Prerelease:  rel.Prerelease,
			}
		}
	}

	writeJSON(w, http.StatusOK, resp)
}

// timeZone reports the TZ this build is running under, falling back to
// Go's own notion of local time when it's unset (e.g. a bare `docker run`
// without the image's usual TZ env var).
func timeZone() string {
	if tz := os.Getenv("TZ"); tz != "" {
		return tz
	}
	return time.Local.String()
}

// dataDirectory reports the real host path everything (appdata, .env,
// docker-compose.yml) lives under, same as internal/dockerctl's own
// sibling-container recreate uses — not dockerctl.ProjectDir()'s
// in-container /workspace view of it, which means nothing to a user
// reading Settings > About from their browser.
func dataDirectory() string {
	if dir := os.Getenv("CASTRARIUM_HOST_DIR"); dir != "" {
		return dir
	}
	return dockerctl.ProjectDir()
}
