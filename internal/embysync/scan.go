// Package embysync mirrors internal/jellyfinsync for an Emby server (#297):
// the Emby settings page's "Manual Library Scan" walks every movie/show Emby
// knows about, matches it to a TMDB ID from its ProviderIds, and marks the
// corresponding Media row AVAILABLE. It uses internal/embyapi (itself a thin
// alias over internal/jellyfinapi, since the two servers' APIs are
// identical here) rather than duplicating jellyfinsync's matching logic,
// because the scan state (what's running, its progress) is still legitimately
// per-server-type and cannot be shared with jellyfinsync's own package-level
// state without wrongly coupling two independently configured servers.
package embysync

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/embyapi"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/plexsync"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
	"github.com/Fouchger/Castrarium/internal/tmdb"
	"github.com/jackc/pgx/v5/pgxpool"
)

const bundleSize = 50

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
func Start(pool *pgxpool.Pool, serverURL, token string, emby settingsapi.EmbySettings) error {
	mu.Lock()
	if state.Running {
		mu.Unlock()
		return nil
	}

	var libs []LibrarySummary
	for _, l := range emby.Libraries {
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

	go run(ctx, pool, serverURL, token, libs)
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

func run(ctx context.Context, pool *pgxpool.Pool, serverURL, token string, libs []LibrarySummary) {
	client := embyapi.NewClient(serverURL)

	counts := make([]int, len(libs))
	total := 0
	for i, l := range libs {
		// Limit=0 asks Emby for just the TotalRecordCount, no items.
		_, n, err := client.GetItems(token, l.ID, 0, 0)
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

		// Each item's own `type` field says Movie vs. Series, so this only
		// needs a starting guess for an empty library.
		mediaType := "movie"

		for start := 0; ; start += bundleSize {
			if ctx.Err() != nil {
				finish()
				return
			}

			items, err := libraryPage(ctx, client, token, l.ID, start)
			if err != nil {
				applog.Errorf("Emby Scan", "library %q: items %d-%d were not scanned: %v", l.Name, start+1, start+bundleSize, err)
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
				if item.Type == "Series" {
					mediaType = "tv"
				} else if item.Type == "Movie" {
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
func libraryPage(ctx context.Context, client *embyapi.Client, token, libraryID string, start int) ([]embyapi.Item, error) {
	var err error
	for attempt := 1; attempt <= pageAttempts; attempt++ {
		var items []embyapi.Item
		if items, _, err = client.GetItems(token, libraryID, start, bundleSize); err == nil {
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

// processItem resolves one Emby library item to a TMDB ID and marks it
// AVAILABLE, mirroring jellyfinsync's own processItem. One unmatched title
// shouldn't abort the whole scan, so failures here are swallowed too.
// CompleteAndNotify lives in plexsync since it has no Plex-specific logic
// (it only touches db/tmdb/notifications) and is already shared by every
// media-server sync package.
func processItem(ctx context.Context, pool *pgxpool.Pool, mediaType string, item embyapi.Item) {
	tmdbID := resolveTmdbID(mediaType, item)
	if tmdbID == 0 {
		return
	}
	media, changed, err := db.MarkMediaAvailable(ctx, pool, mediaType, tmdbID)
	if err != nil || media.Status != models.MediaStatusAvailable {
		return
	}
	plexsync.CompleteAndNotify(ctx, pool, mediaType, tmdbID, changed)
}

// resolveTmdbID mirrors jellyfinsync's own resolveTmdbID: Emby's
// ProviderIds map gives structured external IDs directly, with no GUID
// string to parse like Plex's guid/Guids fields.
func resolveTmdbID(mediaType string, item embyapi.Item) int {
	if raw, ok := item.ProviderIds["Tmdb"]; ok {
		if id, err := strconv.Atoi(raw); err == nil && id != 0 {
			return id
		}
	}
	if raw, ok := item.ProviderIds["Imdb"]; ok {
		movieID, tvID, err := tmdb.FindByExternalID(raw, "imdb_id")
		if err == nil {
			if mediaType == "tv" && tvID != 0 {
				return tvID
			}
			if mediaType != "tv" && movieID != 0 {
				return movieID
			}
		}
	}
	if raw, ok := item.ProviderIds["Tvdb"]; ok {
		if _, tvID, err := tmdb.FindByExternalID(raw, "tvdb_id"); err == nil {
			return tvID
		}
	}
	return 0
}

func finish() {
	mu.Lock()
	defer mu.Unlock()
	state.Running = false
	state.CurrentLibrary = nil
}
