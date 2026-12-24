// Package blocklist implements the Go equivalent of upstream's
// BlocklistedTagProcessor job: it blocklists every movie/TV title matching
// an admin-configured list of TMDB keyword ("tag") IDs.
package blocklist

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
	"github.com/Fouchger/Castrarium/internal/tmdb"
	"github.com/jackc/pgx/v5/pgxpool"
)

const tmdbAPIDelay = 250 * time.Millisecond

// ProcessBlocklistedTags re-scans every configured blocklisted tag and
// blocklists the movies/TV shows TMDB returns for it, mirroring upstream's
// BlocklistedTagProcessor.run(): it first clears every previously
// tag-sourced blocklist entry, so a tag removed from settings stops
// blocking its titles, then re-adds matches for the tags still configured.
// Pages are capped at Main.BlocklistedTagsLimit per tag, same as upstream.
func ProcessBlocklistedTags(ctx context.Context, pool *pgxpool.Pool) {
	settings, err := settingsapi.Get(ctx, pool)
	if err != nil {
		applog.Warnf("Blocklist", "unable to load settings: %v", err)
		return
	}

	if err := db.ClearTagBlocklistEntries(ctx, pool); err != nil {
		applog.Warnf("Blocklist", "unable to clear previous tag entries: %v", err)
		return
	}

	tags := strings.Split(settings.BlocklistedTags, ",")
	pageLimit := settings.BlocklistedTagsLimit
	if pageLimit <= 0 {
		pageLimit = 50
	}

	var validTags []string
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag == "" {
			continue
		}
		keywordID, err := strconv.Atoi(tag)
		if err != nil {
			applog.Warnf("Blocklist", "skipping invalid keyword id %q", tag)
			continue
		}
		if _, err := tmdb.GetKeywordDetails(keywordID); err != nil {
			applog.Warnf("Blocklist", "skipping unknown keyword id %d: %v", keywordID, err)
			continue
		}
		validTags = append(validTags, tag)

		processType(ctx, pool, tag, pageLimit, settings.BlocklistLanguage, true)
		processType(ctx, pool, tag, pageLimit, settings.BlocklistLanguage, false)
	}

	cleaned := strings.Join(validTags, ",")
	if cleaned != settings.BlocklistedTags {
		settings.BlocklistedTags = cleaned
		if err := settingsapi.Save(ctx, pool, settings); err != nil {
			applog.Warnf("Blocklist", "unable to save cleaned tag list: %v", err)
		}
	}
}

func processType(ctx context.Context, pool *pgxpool.Pool, tag string, pageLimit int, language string, isMovie bool) {
	for page := 1; page <= pageLimit; page++ {
		opts := tmdb.DiscoverOptions{Page: page, Keywords: tag, Language: language}
		var result tmdb.PageResult
		var err error
		mediaType := "tv"
		if isMovie {
			mediaType = "movie"
			result, err = tmdb.GetDiscoverMovies(opts)
		} else {
			result, err = tmdb.GetDiscoverTv(opts)
		}
		if err != nil {
			applog.Warnf("Blocklist", "discover %s page %d for tag %s: %v", mediaType, page, tag, err)
			break
		}

		for _, r := range result.Results {
			title := r.Title
			if title == "" {
				title = r.Name
			}
			if err := addTagBlocklistEntry(ctx, pool, mediaType, r.ID, title, tag); err != nil {
				applog.Warnf("Blocklist", "adding %s %d to blocklist: %v", mediaType, r.ID, err)
			}
		}

		time.Sleep(tmdbAPIDelay)

		if page >= result.TotalPages {
			break
		}
	}
}

func addTagBlocklistEntry(ctx context.Context, pool *pgxpool.Pool, mediaType string, tmdbID int, title, tag string) error {
	return db.AddTagBlocklistEntry(ctx, pool, mediaType, tmdbID, title, tag)
}
