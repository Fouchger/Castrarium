package server

import (
	"context"
	"time"

	"castrarium/internal/jobs"
	"castrarium/internal/store"
)

// registerJobs lists the jobs of the discover side on System > Jobs (issue #361).
func (d *discoverAPI) registerJobs(users *store.Users, open func(string) (string, error), clientID func(context.Context) string, discoverURL string) {
	if d.jobs == nil {
		return
	}
	d.jobs.Register(jobs.Job{ID: "blocklist-tags", Name: "Blocklist titles with the Blocklisted Tags", Interval: 24 * time.Hour, Run: func(ctx context.Context) {
		if d.settings == nil || d.db == nil || d.tm == nil {
			return
		}
		if m, err := d.settings.Main(ctx); err == nil && len(cleanTagList(m.BlocklistedTags)) > 0 {
			d.runTagBlocklist(ctx)
		}
	}})
	d.jobs.Register(jobs.Job{ID: "watchlist-sync", Name: "Plex watchlist sync (Auto-Request)", Interval: watchlistEvery, Run: func(ctx context.Context) {
		d.syncWatchlists(ctx, users, open, clientID, discoverURL)
	}})
}

