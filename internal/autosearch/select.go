package autosearch

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/Fouchger/Castrarium/internal/indexers"
	"github.com/Fouchger/Castrarium/internal/models"
)

// candidate pairs a release with the indexer it came from — Release itself
// doesn't carry that (see internal/indexers.Release), but GrabFunc needs it
// for History, the same way the manual search modal does.
type candidate struct {
	release     indexers.Release
	indexerName string
}

var (
	nonAlnum   = regexp.MustCompile(`[^a-z0-9]+`)
	yearInName = regexp.MustCompile(`\b(19|20)\d{2}\b`)
	stopWords  = map[string]bool{"the": true, "a": true, "an": true, "and": true, "of": true}

	// titleBreak marks where a release's name ends and its year/source/
	// resolution/codec tags begin, e.g. the "2024" or "2160p" in
	// "Movie.Name.2024.2160p.BluRay.x265-GROUP". Everything before the
	// first match is the part compared against the movie's own title.
	titleBreak = regexp.MustCompile(`(?i)(19|20)\d{2}|2160p|1080p|720p|480p|4k|bluray|blu-ray|remux|web-?dl|webrip|\bweb\b|hdtv|dvdrip|x264|x265|h264|h265`)
)

func normalize(s string) string {
	return strings.TrimSpace(nonAlnum.ReplaceAllString(strings.ToLower(s), " "))
}

// significantWords drops words too short or too common to tell one title
// from another (so "The Matrix" and "the", "a" don't trip up a comparison
// on their own), joined back into a single space-separated string.
func significantWords(normalized string) string {
	var kept []string
	for _, w := range strings.Fields(normalized) {
		if len(w) <= 2 || stopWords[w] {
			continue
		}
		kept = append(kept, w)
	}
	return strings.Join(kept, " ")
}

// titleMatches compares the movie's title against the release's *name
// part* — everything before its first year/source/resolution/codec tag —
// rather than a plain substring check, so "The Matrix" doesn't wrongly
// match a release of "The Matrix Reloaded" just because every word of the
// shorter title also appears in the longer one.
func titleMatches(movieTitle, releaseTitle string) bool {
	namePart := releaseTitle
	if loc := titleBreak.FindStringIndex(releaseTitle); loc != nil {
		namePart = releaseTitle[:loc[0]]
	}
	want := significantWords(normalize(movieTitle))
	got := significantWords(normalize(namePart))
	if want == "" {
		// A title with nothing but short/stop words (rare) — fall back to
		// a plain equality check on the normalized name part.
		return normalize(namePart) == normalize(movieTitle)
	}
	return got == want
}

// yearMatches rejects a *clear* mismatch — a different year explicitly
// present in the release's title — per #246's scope ("reject ... clearly
// wrong (title/year mismatch)"). A release with no year token at all isn't
// rejected on this basis alone: plenty of real releases omit it.
func yearMatches(movieYear int, releaseTitle string) bool {
	if movieYear == 0 {
		return true
	}
	years := yearInName.FindAllString(releaseTitle, -1)
	if len(years) == 0 {
		return true
	}
	want := strconv.Itoa(movieYear)
	for _, y := range years {
		if y == want {
			return true
		}
	}
	return false
}

// selectBestRelease applies #246's scoring/selection: drop releases with a
// clear title/year mismatch or a quality below the movie's profile cutoff,
// then take the highest-ranked survivor — size as a tiebreak, since a
// larger file at the same quality label is usually the less recompressed,
// more complete encode.
func selectBestRelease(movie models.MovieLibraryEntry, candidates []candidate) (candidate, bool) {
	cutoffRank := models.QualityRank(movie.QualityCutoff)

	var best candidate
	bestRank := -1
	found := false
	for _, c := range candidates {
		if !titleMatches(movie.Title, c.release.Title) {
			continue
		}
		if !yearMatches(movie.Year, c.release.Title) {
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
