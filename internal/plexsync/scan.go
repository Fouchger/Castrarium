// Package plexsync implements the Setup wizard / Plex settings page's
// "Manual Library Scan": for each enabled library, it walks every movie/show
// Plex knows about, matches it to a TMDB ID from its GUIDs, and marks the
// corresponding Media row AVAILABLE — the Go equivalent of upstream's
// plexFullScanner (server/lib/scanners/plex). Per-season/episode
// availability tracking, 4k detection, and the Jellyfin/Radarr/Sonarr/HAMA
// branches of the real scanner are not ported; this covers the core
// Plex-to-TMDB movie/show matching that makes scanned titles show up as
// available in Discover and search.
package plexsync

import (
	"context"
	"fmt"
	"regexp"
	"sync"
	"time"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/notifications"
	"github.com/Fouchger/Castrarium/internal/plexapi"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
	"github.com/Fouchger/Castrarium/internal/tmdb"
	"github.com/jackc/pgx/v5/pgxpool"
)

const bundleSize = 50

var (
	imdbRegex = regexp.MustCompile(`imdb://(tt[0-9]+)`)
	tmdbRegex = regexp.MustCompile(`tmdb://([0-9]+)`)
	tvdbRegex = regexp.MustCompile(`tvdb://([0-9]+)`)
)

type LibrarySummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Status struct {
	Running        bool             `json:"running"`
	Progress       int              `json:"progress"`
	Total          int              `json:"total"`
	CurrentLibrary *LibrarySummary  `json:"currentLibrary,omitempty"`
	Libraries      []LibrarySummary `json:"libraries"`
}

var (
	mu         sync.Mutex
	state      Status
	cancelFunc context.CancelFunc
)

// Get returns the scan's current status, polled by the settings page.
func Get() Status {
	mu.Lock()
	defer mu.Unlock()
	return state
}

// Start kicks off a scan in the background unless one is already running.
func Start(pool *pgxpool.Pool, token string, plex settingsapi.PlexSettings) error {
	mu.Lock()
	if state.Running {
		mu.Unlock()
		return nil
	}

	var libs []LibrarySummary
	for _, l := range plex.Libraries {
		if l.Enabled {
			libs = append(libs, LibrarySummary{ID: l.ID, Name: l.Name})
		}
	}
	if len(libs) == 0 {
		mu.Unlock()
		return fmt.Errorf("no enabled libraries to scan")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancelFunc = cancel
	state = Status{Running: true, Libraries: libs}
	mu.Unlock()

	go run(ctx, pool, token, plex, libs)
	return nil
}

// Cancel stops a running scan, if any.
func Cancel() {
	mu.Lock()
	cf := cancelFunc
	mu.Unlock()
	if cf != nil {
		cf()
	}
}

func run(ctx context.Context, pool *pgxpool.Pool, token string, plex settingsapi.PlexSettings, libs []LibrarySummary) {
	counts := make([]int, len(libs))
	total := 0
	client := plexapi.NewServerClient(plex.IP, plex.Port, plex.UseSSL, token)
	for i, l := range libs {
		n, err := client.GetLibraryItemCount(l.ID)
		if err != nil {
			n = 0
		}
		counts[i] = n
		total += n
	}

	mu.Lock()
	state.Total = total
	mu.Unlock()

	progress := 0
	for i, l := range libs {
		if ctx.Err() != nil {
			finish()
			return
		}

		lib := l
		mu.Lock()
		state.CurrentLibrary = &lib
		mu.Unlock()

		// Each item's own `type` attribute (set per-item below, as the
		// first page comes back) says movie vs. show, so this only needs
		// a starting guess for an empty library.
		mediaType := "movie"

		for start := 0; ; start += bundleSize {
			if ctx.Err() != nil {
				finish()
				return
			}

			items, err := libraryPage(ctx, client, l.ID, start)
			if err != nil {
				applog.Errorf("Plex Scan", "library %q: items %d-%d were not scanned: %v", l.Name, start+1, start+bundleSize, err)
				// Carry on with later pages when the library is known to
				// have them; without a count there is no telling.
				if start+bundleSize < counts[i] {
					continue
				}
				break
			}
			if len(items) == 0 {
				break
			}

			for _, item := range items {
				if ctx.Err() != nil {
					finish()
					return
				}
				if item.Type == "show" {
					mediaType = "tv"
				} else if item.Type == "movie" {
					mediaType = "movie"
				}
				processItem(ctx, pool, mediaType, item)
				progress++
				mu.Lock()
				state.Progress = progress
				mu.Unlock()
			}

			if len(items) < bundleSize {
				break
			}
		}
	}

	finish()
}

const pageAttempts = 3

var pageRetryDelay = 2 * time.Second

// libraryPage fetches one page of a library, retrying a failed request.
func libraryPage(ctx context.Context, client *plexapi.ServerClient, libraryID string, start int) ([]plexapi.LibraryItem, error) {
	var err error
	for attempt := 1; attempt <= pageAttempts; attempt++ {
		var items []plexapi.LibraryItem
		if items, _, err = client.GetLibraryContents(libraryID, start, bundleSize); err == nil {
			return items, nil
		}
		if attempt < pageAttempts {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(pageRetryDelay):
			}
		}
	}
	return nil, err
}

// processItem resolves one Plex library item to a TMDB ID and marks it
// AVAILABLE. Failures (no GUID match, TMDB lookup error) are swallowed —
// one unmatched title shouldn't abort the whole scan, mirroring upstream's
// per-item try/catch in PlexScanner.processItem().
func processItem(ctx context.Context, pool *pgxpool.Pool, mediaType string, item plexapi.LibraryItem) {
	tmdbID := resolveTmdbID(mediaType, item)
	if tmdbID == 0 {
		return
	}
	media, changed, err := db.MarkMediaAvailable(ctx, pool, mediaType, tmdbID)
	if err != nil || media.Status != models.MediaStatusAvailable {
		return
	}
	CompleteAndNotify(ctx, pool, mediaType, tmdbID, changed)
}

// CompleteAndNotify completes the requests a title now fulfils (see
// db.CompleteRequests) and sends MEDIA_AVAILABLE for each, one at a time so
// each requester gets their own per-user agent (Discord mention/Pushbullet/
// Pushover), not just the shared admin agents. A completed request is never
// announced again. Both the Plex scan and the import paths call it.
func CompleteAndNotify(ctx context.Context, pool *pgxpool.Pool, mediaType string, tmdbID int, newlyAvailable bool) {
	defer func() {
		if r := recover(); r != nil {
			applog.Errorf("Requests", "CompleteAndNotify: recovered from panic: %v", r)
		}
	}()

	requests, err := db.CompleteRequests(ctx, pool, mediaType, tmdbID, newlyAvailable)
	if err != nil {
		applog.Warnf("Requests", "completing requests for %s %d: %v", mediaType, tmdbID, err)
	}
	if len(requests) == 0 {
		return
	}
	media := models.Media{MediaType: mediaType, TmdbID: tmdbID}
	title := fmt.Sprintf("%s #%d", media.MediaType, media.TmdbID)
	var posterPath string
	if media.MediaType == "movie" {
		if d, err := tmdb.GetMovieDetails(media.TmdbID); err == nil {
			title = d.Title
			posterPath = d.PosterPath
		}
	} else if d, err := tmdb.GetTvDetails(media.TmdbID); err == nil {
		title = d.Name
		posterPath = d.PosterPath
	}
	var image string
	if posterPath != "" {
		image = "https://image.tmdb.org/t/p/w600_and_h900_bestv2" + posterPath
	}

	for _, req := range requests {
		notifications.Notify(ctx, pool, notifications.TypeMediaAvailable, notifications.Payload{
			Subject:     title + " is now available!",
			Message:     fmt.Sprintf("%s is now available.", title),
			Image:       image,
			MediaType:   media.MediaType,
			MediaTmdbID: media.TmdbID,
			RequestID:   req.ID,
			RequestedBy: req.RequestedBy,
			NotifyUser:  &models.User{ID: req.RequestedBy.ID, Email: req.RequestedBy.Email},
		})
	}
}

// resolveTmdbID mirrors upstream's getMediaIds(): prefer a direct tmdb://
// GUID, then resolve an imdb:// or tvdb:// GUID through TMDB's find-by-
// external-id endpoint. It checks the item's extended Guid list first, then
// falls back to its single legacy `guid` attribute (older Plex agents).
func resolveTmdbID(mediaType string, item plexapi.LibraryItem) int {
	refs := make([]string, 0, len(item.Guids)+1)
	for _, g := range item.Guids {
		refs = append(refs, g.ID)
	}
	refs = append(refs, item.Guid)

	for _, ref := range refs {
		if m := tmdbRegex.FindStringSubmatch(ref); m != nil {
			return atoi(m[1])
		}
	}
	for _, ref := range refs {
		if m := imdbRegex.FindStringSubmatch(ref); m != nil {
			movieID, tvID, err := tmdb.FindByExternalID(m[1], "imdb_id")
			if err != nil {
				continue
			}
			if mediaType == "tv" && tvID != 0 {
				return tvID
			}
			if mediaType != "tv" && movieID != 0 {
				return movieID
			}
		}
	}
	for _, ref := range refs {
		if m := tvdbRegex.FindStringSubmatch(ref); m != nil {
			_, tvID, err := tmdb.FindByExternalID(m[1], "tvdb_id")
			if err != nil {
				continue
			}
			return tvID
		}
	}
	return 0
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int(c-'0')
	}
	return n
}

func finish() {
	mu.Lock()
	defer mu.Unlock()
	state.Running = false
	state.CurrentLibrary = nil
}
