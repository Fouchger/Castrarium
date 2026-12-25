package autosearch

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/indexers"
	"github.com/Fouchger/Castrarium/internal/jobqueue"
	"github.com/Fouchger/Castrarium/internal/models"
)

// TypeSearchEpisode is autosearch.go's TypeSearchMovie, for an episode
// instead (see issue #252): search, select and grab for a single episode.
const TypeSearchEpisode = "episode:autosearch"

type episodeSearchPayload struct {
	EpisodeID int `json:"episodeId"`
}

// GrabEpisodeFunc hands a selected release to the existing episode grab
// path (internal/httpapi.GrabEpisodeRelease) -- same function-value
// indirection GrabFunc uses, and for the same reason (see autosearch.go's
// doc comment).
type GrabEpisodeFunc func(ctx context.Context, episodeID int, downloadURL, title, indexerName string) error

// EnqueueEpisode submits a search+grab task for one episode. Both the
// manual "Search" trigger (internal/httpapi) and the periodic scan
// (cmd/server) call this rather than searching inline.
func EnqueueEpisode(q *jobqueue.Queue, episodeID int) error {
	body, err := json.Marshal(episodeSearchPayload{EpisodeID: episodeID})
	if err != nil {
		return fmt.Errorf("autosearch: encoding episode payload: %w", err)
	}
	return q.Enqueue(asynq.NewTask(TypeSearchEpisode, body))
}

// RegisterEpisodeHandler wires TypeSearchEpisode to a handler that
// searches, selects and grabs for the task's episode. Call before
// queue.Start.
func RegisterEpisodeHandler(q *jobqueue.Queue, pool *pgxpool.Pool, grab GrabEpisodeFunc) {
	q.RegisterHandler(TypeSearchEpisode, func(ctx context.Context, t *asynq.Task) error {
		var p episodeSearchPayload
		if err := json.Unmarshal(t.Payload(), &p); err != nil {
			return fmt.Errorf("autosearch: decoding episode payload: %w", err)
		}
		return searchAndGrabEpisode(ctx, pool, p.EpisodeID, grab)
	})
}

func searchAndGrabEpisode(ctx context.Context, pool *pgxpool.Pool, episodeID int, grab GrabEpisodeFunc) error {
	episode, err := db.GetEpisodeByID(ctx, pool, episodeID)
	if err != nil {
		return fmt.Errorf("autosearch: loading episode %d: %w", episodeID, err)
	}
	// Same cutoff-unmet carve-out as the movie gate above (see issue #263):
	// an episode that already has a file is still worth searching when that
	// file's quality is below its series' cutoff.
	wantsUpgrade := episode.HasFile && models.IsCutoffUnmet(episode.FileQuality, episode.QualityCutoff)
	if !episode.Monitored || (episode.HasFile && !wantsUpgrade) {
		// Not an error — the file may have arrived, monitoring been turned
		// off, or the cutoff already met, between enqueue and this task
		// actually running.
		applog.Infof("AutoSearch", "skipping %s S%02dE%02d: no longer wanted", episode.SeriesTitle, episode.SeasonNumber, episode.EpisodeNumber)
		return nil
	}

	indexerList, err := db.ListIndexers(ctx, pool)
	if err != nil {
		return fmt.Errorf("autosearch: listing indexers: %w", err)
	}

	// SxxEyy, the way a person searching for one specific episode would
	// type it -- an indexer that does season-pack results for this show
	// will typically still surface them against this same query.
	query := fmt.Sprintf("%s S%02dE%02d", episode.SeriesTitle, episode.SeasonNumber, episode.EpisodeNumber)

	var candidates []candidate
	for _, ix := range indexerList {
		if !ix.Enabled {
			continue
		}
		releases, err := indexers.Search(ctx, indexers.Target{
			BaseURL:    ix.BaseURL,
			APIPath:    ix.APIPath,
			APIKey:     ix.APIKey,
			Categories: ix.Categories,
		}, query, nil)
		if err != nil {
			// One indexer being down shouldn't fail the whole search — log
			// and keep checking the rest, same as the movie autosearch.
			applog.Warnf("AutoSearch", "searching %s for %q: %v", ix.Name, query, err)
			continue
		}
		for _, rel := range releases {
			candidates = append(candidates, candidate{release: rel, indexerName: ix.Name})
		}
	}

	best, ok := selectBestEpisodeRelease(episode, candidates)
	if !ok {
		applog.Infof("AutoSearch", "no matching release for %s S%02dE%02d (%d indexers, %d candidates)", episode.SeriesTitle, episode.SeasonNumber, episode.EpisodeNumber, len(indexerList), len(candidates))
		return nil
	}

	if err := grab(ctx, episodeID, best.release.DownloadURL, best.release.Title, best.indexerName); err != nil {
		return fmt.Errorf("autosearch: grabbing %q from %s: %w", best.release.Title, best.indexerName, err)
	}
	applog.Infof("AutoSearch", "grabbed %q from %s for %s S%02dE%02d", best.release.Title, best.indexerName, episode.SeriesTitle, episode.SeasonNumber, episode.EpisodeNumber)
	return nil
}
