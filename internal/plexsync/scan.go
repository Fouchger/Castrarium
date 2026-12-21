// Package plexsync tracks the Setup wizard / Plex settings page's "Manual
// Library Scan", the Go equivalent of upstream's plexFullScanner progress
// reporting (server/lib/scanners/plex). It counts each enabled library's
// items on the Plex server and walks a progress bar across them; it does
// not yet match titles against TMDB or write Media rows — that's the
// separate content-availability scanning work, still unported.
package plexsync

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/Fouchger/Castrarium/internal/plexapi"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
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
func Start(token string, plex settingsapi.PlexSettings) error {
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

	go run(ctx, token, plex, libs)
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

func run(ctx context.Context, token string, plex settingsapi.PlexSettings, libs []LibrarySummary) {
	counts := make([]int, len(libs))
	total := 0
	for i, l := range libs {
		client := plexapi.NewServerClient(plex.IP, plex.Port, plex.UseSSL, token)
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
		select {
		case <-ctx.Done():
			finish()
			return
		default:
		}

		lib := l
		mu.Lock()
		state.CurrentLibrary = &lib
		mu.Unlock()

		// A brief pause per library so the progress bar and "current
		// library" badge are visible to the user, since counting items
		// (rather than fully scanning their content) finishes near
		// instantly otherwise.
		select {
		case <-ctx.Done():
			finish()
			return
		case <-time.After(300 * time.Millisecond):
		}

		progress += counts[i]
		mu.Lock()
		state.Progress = progress
		mu.Unlock()
	}

	finish()
}

func finish() {
	mu.Lock()
	defer mu.Unlock()
	state.Running = false
	state.CurrentLibrary = nil
}
