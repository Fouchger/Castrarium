package httpapi

import (
	"context"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

// qbittorrent's own "finished" states — any state ending in "UP" means it's
// done downloading and is now seeding/queued-to-seed/paused-after-seeding.
var completedTorrentStates = map[string]bool{
	"uploading":  true,
	"stalledUP":  true,
	"pausedUP":   true,
	"queuedUP":   true,
	"forcedUP":   true,
	"checkingUP": true,
}

// CheckCompletedDownloads is this app's own, much smaller equivalent of
// Radarr's import pipeline: it does not move or rename any file — the file
// stays wherever qbittorrent's radarr-download category save path put it
// (see internal/qbittorrent/categories.go) — it only notices a grabbed
// torrent has finished, marks the movie as having a file (quality guessed
// from the original release title), logs an "imported" History event, and
// recategorizes the torrent to radarr-complete so it drops out of the
// Activity > Queue view. Registered as a scheduled job in cmd/server/main.go,
// where the Server struct (and its qbittorrent settings) don't exist yet, so
// this takes pool directly rather than being a Server method.
func CheckCompletedDownloads(ctx context.Context, pool *pgxpool.Pool) {
	client, err := qbittorrentClient(ctx)
	if err != nil {
		return // qbittorrent not reachable right now; try again next run
	}
	torrents, err := client.ListTorrents(ctx, radarrDownloadCategory)
	if err != nil {
		applog.Warnf("Movies", "CheckCompletedDownloads: listing torrents: %v", err)
		return
	}

	for _, t := range torrents {
		if t.Progress < 1 || !completedTorrentStates[t.State] {
			continue
		}

		history, err := db.FindGrabbedHistoryByHash(ctx, pool, t.Hash)
		if err != nil || history.MovieID == 0 {
			continue // not a release this app grabbed (or already imported and recategorized)
		}

		if err := db.MarkMovieImported(ctx, pool, history.MovieID, history.Quality); err != nil {
			applog.Warnf("Movies", "CheckCompletedDownloads: marking movie %d imported: %v", history.MovieID, err)
			continue
		}
		if err := db.AddDownloadHistory(ctx, pool, history.MovieID, models.DownloadEventImported, history.SourceTitle, history.Quality, t.Hash, history.IndexerName); err != nil {
			applog.Warnf("Movies", "CheckCompletedDownloads: recording import history: %v", err)
		}
		if err := client.SetTorrentCategory(ctx, t.Hash, radarrCompleteCategory); err != nil {
			applog.Warnf("Movies", "CheckCompletedDownloads: recategorizing torrent %s: %v", t.Hash, err)
		}
	}
}

// CheckCompletedEpisodeDownloads is CheckCompletedDownloads' episode-level
// counterpart (see issue #252): same noticing-a-finished-torrent logic,
// against sonarr-download/sonarr-complete rather than radarr's pair, and
// MarkEpisodeImported rather than MarkMovieImported. A season-pack
// release grabbed by GrabEpisodeRelease only marks the one episode it was
// grabbed for as imported -- this phase doesn't extract individual files
// out of a multi-file torrent.
func CheckCompletedEpisodeDownloads(ctx context.Context, pool *pgxpool.Pool) {
	client, err := qbittorrentClient(ctx)
	if err != nil {
		return // qbittorrent not reachable right now; try again next run
	}
	torrents, err := client.ListTorrents(ctx, sonarrDownloadCategory)
	if err != nil {
		applog.Warnf("Series", "CheckCompletedEpisodeDownloads: listing torrents: %v", err)
		return
	}

	for _, t := range torrents {
		if t.Progress < 1 || !completedTorrentStates[t.State] {
			continue
		}

		history, err := db.FindGrabbedHistoryByHash(ctx, pool, t.Hash)
		if err != nil || history.EpisodeID == 0 {
			continue // not a release this app grabbed (or already imported and recategorized)
		}

		if err := db.MarkEpisodeImported(ctx, pool, history.EpisodeID, history.Quality); err != nil {
			applog.Warnf("Series", "CheckCompletedEpisodeDownloads: marking episode %d imported: %v", history.EpisodeID, err)
			continue
		}
		if err := db.AddEpisodeDownloadHistory(ctx, pool, history.EpisodeID, models.DownloadEventImported, history.SourceTitle, history.Quality, t.Hash, history.IndexerName); err != nil {
			applog.Warnf("Series", "CheckCompletedEpisodeDownloads: recording import history: %v", err)
		}
		if err := client.SetTorrentCategory(ctx, t.Hash, sonarrCompleteCategory); err != nil {
			applog.Warnf("Series", "CheckCompletedEpisodeDownloads: recategorizing torrent %s: %v", t.Hash, err)
		}
	}
}
