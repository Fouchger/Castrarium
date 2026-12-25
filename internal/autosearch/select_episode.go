package autosearch

import (
	"regexp"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/models"
)

var (
	// seasonEpisodePattern matches a single-episode release's own SxxEyy
	// marker, same convention internal/httpapi's episodeFilePattern (for
	// Library Import) and series_library_import_handlers.go use.
	seasonEpisodePattern = regexp.MustCompile(`(?i)s(\d{1,2})e(\d{1,3})`)

	// seasonPackPattern matches a whole-season release's own "Sxx" marker
	// (e.g. "Show.Name.S05.COMPLETE.1080p...") -- checked only once
	// seasonEpisodePattern has already failed to match, so a release that
	// does carry an explicit episode number is never miscounted as a pack.
	seasonPackPattern = regexp.MustCompile(`(?i)\bs(?:eason)?\.?\s?(\d{1,2})\b`)
)

// episodeMatches accepts either a single-episode release naming this exact
// episode, or a season-pack release for this episode's season -- per issue
// #252's scope ("searches ... for a matching release (season-pack or
// single-episode)"). A release with no season/episode marker at all is
// rejected rather than guessed at.
func episodeMatches(seasonNumber, episodeNumber int, releaseTitle string) bool {
	if m := seasonEpisodePattern.FindStringSubmatch(releaseTitle); m != nil {
		s, _ := strconv.Atoi(m[1])
		e, _ := strconv.Atoi(m[2])
		return s == seasonNumber && e == episodeNumber
	}
	if m := seasonPackPattern.FindStringSubmatch(releaseTitle); m != nil {
		s, _ := strconv.Atoi(m[1])
		return s == seasonNumber
	}
	return false
}

// selectBestEpisodeRelease is selectBestRelease's episode-level
// counterpart: drop releases with a title mismatch, a season/episode
// mismatch, or a quality below the episode's series' quality profile
// cutoff, then take the highest-ranked survivor (size as a tiebreak).
// titleMatches is reused as-is from select.go -- it compares a plain
// title string against a release's name part, nothing movie-specific.
func selectBestEpisodeRelease(episode models.Episode, candidates []candidate) (candidate, bool) {
	cutoffRank := models.QualityRank(episode.QualityCutoff)

	var best candidate
	bestRank := -1
	found := false
	for _, c := range candidates {
		if !titleMatches(episode.SeriesTitle, c.release.Title) {
			continue
		}
		if !episodeMatches(episode.SeasonNumber, episode.EpisodeNumber, c.release.Title) {
			continue
		}
		rank := models.QualityRank(models.ParseQuality(c.release.Title))
		if rank < cutoffRank {
			continue
		}
		if !found || rank > bestRank || (rank == bestRank && c.release.Size > best.release.Size) {
			best, bestRank, found = c, rank, true
		}
	}
	return best, found
}
