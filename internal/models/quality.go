package models

import (
	"regexp"
	"strings"
)

// QualityLadder is a fixed, worst-to-best ordering of the quality labels
// this app recognizes (the same labels Castrarium's Plex scan already
// surfaces, e.g. "Bluray-2160p", "WEBDL-1080p" — see internal/plexsync).
// A Quality Profile's cutoff, and a movie's own file quality, are always
// one of these. "Unknown" ranks below everything, including no file at all
// being worse than any known quality.
// QualityUnknown is QualityLadder's own bottom rung, named for callers
// that want to default to it without repeating the string literal.
const QualityUnknown = "Unknown"

var QualityLadder = []string{
	QualityUnknown,
	"SDTV",
	"DVD",
	"HDTV-720p",
	"WEBRip-720p",
	"WEBDL-720p",
	"Bluray-720p",
	"HDTV-1080p",
	"WEBRip-1080p",
	"WEBDL-1080p",
	"Bluray-1080p",
	"Remux-1080p",
	"HDTV-2160p",
	"WEBRip-2160p",
	"WEBDL-2160p",
	"Bluray-2160p",
	"Remux-2160p",
}

// QualityRank returns quality's position in QualityLadder (higher is
// better), or 0 ("Unknown") if it isn't recognized.
func QualityRank(quality string) int {
	for i, q := range QualityLadder {
		if strings.EqualFold(q, quality) {
			return i
		}
	}
	return 0
}

// IsCutoffUnmet reports whether fileQuality ranks below cutoff -- the one
// comparison ListCutoffUnmetMovies/ListCutoffUnmetEpisodes use for
// reporting, and internal/autosearch's eligibility gate uses to decide
// whether an already-downloaded item is still worth an automatic
// re-search (see issue #263).
func IsCutoffUnmet(fileQuality, cutoff string) bool {
	return QualityRank(fileQuality) < QualityRank(cutoff)
}

var qualityPattern = regexp.MustCompile(`(?i)(bluray|blu-ray|remux|web-?dl|webrip|web|hdtv|dvd)[^a-z0-9]{0,3}(2160p|1080p|720p|4k)`)

// ParseQuality does a best-effort guess at a release's quality from its
// title or filename, the same kind of source tagging a torrent/NZB release
// name usually carries (e.g. "Movie.Name.2024.2160p.BluRay.x265-GROUP").
// Returns "Unknown" if nothing recognizable is found — this is not a full
// release-name parser, just enough to rank a grabbed release against a
// Quality Profile's cutoff.
func ParseQuality(title string) string {
	m := qualityPattern.FindStringSubmatch(title)
	if m == nil {
		return "Unknown"
	}
	source := strings.ToLower(m[1])
	resolution := strings.ToLower(m[2])
	if resolution == "4k" {
		resolution = "2160p"
	}

	switch {
	case strings.HasPrefix(source, "bluray") || strings.HasPrefix(source, "blu-ray"):
		if resolution == "2160p" {
			return "Bluray-2160p"
		}
		return "Bluray-" + resolution
	case source == "remux":
		if resolution == "2160p" {
			return "Remux-2160p"
		}
		return "Remux-1080p"
	case source == "webrip":
		return "WEBRip-" + resolution
	case strings.HasPrefix(source, "web"):
		return "WEBDL-" + resolution
	case source == "hdtv":
		return "HDTV-" + resolution
	case source == "dvd":
		return "DVD"
	}
	return "Unknown"
}
