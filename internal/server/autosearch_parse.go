package server

import (
	"regexp"
	"strconv"
	"strings"
)

// Reading release names for the automatic search (issue #136). A release name is a title followed by tags
// ("The.Matrix.1999.1080p.BluRay.x264-GRP", "Breaking.Bad.S01E02.720p.HDTV"). Only the title, the year and the
// season/episode numbers are read here; quality comes from parseQuality.

var (
	reQualityTag = regexp.MustCompile(`(?i)\b(?:2160p|1080p|720p|576p|480p|4k|uhd|blu-?ray|bdrip|brrip|web-?dl|web-?rip|webrip|hdtv|dvdrip|dvd|remux|hdrip|hdcam|cam|telesync|proper|repack|internal|complete)\b`)
	reRelYear    = regexp.MustCompile(`\b(19\d\d|20\d\d)\b`)
	reSxE        = regexp.MustCompile(`(?i)\bS(\d{1,2})[ ._-]?E(\d{1,3})((?:[ ._-]?-?[ ._-]?E?\d{1,3}){0,12})`)
	reEpTail     = regexp.MustCompile(`(?i)(-?)[ ._-]?(E?)(\d{1,3})`)
	re1x02       = regexp.MustCompile(`(?i)\b(\d{1,2})x(\d{2,3})\b`)
	reSeasonPack = regexp.MustCompile(`(?i)\b(?:S(\d{1,2})|Season[ ._]?(\d{1,2}))\b`)
	reMultiSeas  = regexp.MustCompile(`(?i)\bS\d{1,2}[ ._]?-[ ._]?S?\d{1,2}\b|\bseasons?[ ._]?\d+[ ._]?(?:-|to)[ ._]?\d+\b|\bcomplete[ ._]series\b`)
	reAnd        = strings.NewReplacer("&", " and ")
	reNotAlnum   = regexp.MustCompile(`[^\p{L}\p{N}]+`)
)

// releaseTitleKey is a title as the comparison sees it: lower case, "&" as "and", no punctuation or spaces.
func releaseTitleKey(s string) string {
	s = strings.ToLower(reAnd.Replace(s))
	return reNotAlnum.ReplaceAllString(s, "")
}

// sameTitle says whether a title read from a release name is the library's title; a year the release adds
// ("Show 2008") is ignored when the library title has none.
func sameTitle(fromRelease, library string) bool {
	a, b := releaseTitleKey(fromRelease), releaseTitleKey(library)
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	if m := reRelYear.FindAllStringIndex(fromRelease, -1); len(m) > 0 {
		last := m[len(m)-1]
		if strings.TrimSpace(fromRelease[last[1]:]) == "" {
			return releaseTitleKey(fromRelease[:last[0]]) == b
		}
	}
	return false
}

// movieRelease reads the title and the year of a movie release name: the title is what comes before the last year that
// stands before the first quality tag.
func movieRelease(name string) (title string, year int, ok bool) {
	n := strings.NewReplacer(".", " ", "_", " ").Replace(name)
	limit := len(n)
	if loc := reQualityTag.FindStringIndex(n); loc != nil {
		limit = loc[0]
	}
	ys := reRelYear.FindAllStringIndex(n[:limit], -1)
	if len(ys) == 0 {
		return "", 0, false
	}
	last := ys[len(ys)-1]
	title = strings.TrimSpace(strings.Trim(strings.TrimSpace(n[:last[0]]), "([-"))
	year, _ = strconv.Atoi(n[last[0]:last[1]])
	if strings.TrimSpace(title) == "" {
		return "", 0, false
	}
	return title, year, true
}

// tvRelease is what a series release name says: the title, the season, the episodes (none for a season pack).
type tvRelease struct {
	Title    string
	Season   int
	Episodes []int
	Pack     bool // a whole season
}

// episodeRelease reads a series release name: one episode (S01E02), several (S01E01E02, S01E01-E03, 1x02), or a season pack
// (S01, Season 1). A name covering several seasons is not read (ok is false).
func episodeRelease(name string) (tvRelease, bool) {
	n := strings.NewReplacer(".", " ", "_", " ").Replace(name)
	if reMultiSeas.MatchString(n) {
		return tvRelease{}, false
	}
	if m := reSxE.FindStringSubmatchIndex(n); m != nil {
		season, _ := strconv.Atoi(n[m[2]:m[3]])
		first, _ := strconv.Atoi(n[m[4]:m[5]])
		eps := []int{first}
		tail := n[m[6]:m[7]]
		prev := first
		for _, t := range reEpTail.FindAllStringSubmatch(tail, -1) {
			v, _ := strconv.Atoi(t[3])
			if t[1] == "-" && t[2] == "" && v > prev && v-prev < 60 { // E01-03 : a range
				for x := prev + 1; x <= v; x++ {
					eps = append(eps, x)
				}
			} else if t[1] == "-" && t[2] != "" && v > prev && v-prev < 60 { // E01-E03 : a range
				for x := prev + 1; x <= v; x++ {
					eps = append(eps, x)
				}
			} else if t[2] != "" { // E01E02
				eps = append(eps, v)
			} else {
				break
			}
			prev = v
		}
		return tvRelease{Title: strings.TrimSpace(n[:m[0]]), Season: season, Episodes: eps}, true
	}
	if m := re1x02.FindStringSubmatchIndex(n); m != nil {
		season, _ := strconv.Atoi(n[m[2]:m[3]])
		ep, _ := strconv.Atoi(n[m[4]:m[5]])
		return tvRelease{Title: strings.TrimSpace(n[:m[0]]), Season: season, Episodes: []int{ep}}, true
	}
	if m := reSeasonPack.FindStringSubmatchIndex(n); m != nil {
		s := ""
		if m[2] >= 0 {
			s = n[m[2]:m[3]]
		} else {
			s = n[m[4]:m[5]]
		}
		season, _ := strconv.Atoi(s)
		return tvRelease{Title: strings.TrimSpace(n[:m[0]]), Season: season, Pack: true}, true
	}
	return tvRelease{}, false
}
