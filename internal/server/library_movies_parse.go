// Parts of this file are a translation of Radarr (GPL-3.0), https://github.com/Radarr/Radarr:
// src/NzbDrone.Core/MetadataSource/SkyHook/SkyHookProxy.cs (SearchForNewMovie: reading imdb:/tmdb: ids and
// "title year" terms), src/NzbDrone.Core/Parser/QualityParser.cs (quality from the source and resolution tags of
// a release name) and src/NzbDrone.Core/MediaFiles/DiskScanService.cs (which files and folders count as extras).
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.

package server

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ---- reading a folder name ----

var (
	imdbIDPattern = regexp.MustCompile(`(?i)\btt\d{7,9}\b`)
	tmdbIDPattern = regexp.MustCompile(`(?i)(?:\btmdb(?:id)?[-_=: ]*|\{tmdb-)(\d+)`)
	yearPattern   = regexp.MustCompile(`\b(?:19|20)\d{2}\b`)
	releaseTags   = regexp.MustCompile(`(?i)\b(?:2160p|1080p|1080i|720p|576p|480p|4k|uhd|bluray|blu-ray|bdrip|brrip|webrip|web-dl|webdl|hdtv|dvdrip|remux|x264|x265|h264|h265|hevc)\b.*$`)
	bracketed     = regexp.MustCompile(`[\[{][^\]}]*[\]}]`)
)

// movieTerm is what a folder name asks for: an id, or a title and year. An id wins over the title.
type movieTerm struct {
	Title  string `json:"title"`
	Year   int    `json:"year"`
	ImdbID string `json:"imdbId"`
	TmdbID int64  `json:"tmdbId"`
}

func parseMovieTerm(name string) movieTerm {
	var out movieTerm
	if id := imdbIDPattern.FindString(name); id != "" {
		out.ImdbID = strings.ToLower(id)
	}
	if m := tmdbIDPattern.FindStringSubmatch(name); m != nil {
		out.TmdbID, _ = strconv.ParseInt(m[1], 10, 64)
	}
	title := bracketed.ReplaceAllString(name, " ")
	title = strings.NewReplacer(".", " ", "_", " ").Replace(title)
	title = imdbIDPattern.ReplaceAllString(title, " ")
	title = releaseTags.ReplaceAllString(title, "")
	// The last year-like number is the release year, unless it is the whole title ("1923") or too far
	// ahead to be one ("Blade Runner 2049").
	if years := yearPattern.FindAllStringIndex(title, -1); len(years) > 0 {
		last := years[len(years)-1]
		year, _ := strconv.Atoi(title[last[0]:last[1]])
		if before := strings.Trim(title[:last[0]], " ([-"); before != "" && year <= time.Now().Year()+2 {
			out.Year = year
			title = before
		}
	}
	out.Title = strings.Trim(strings.Join(strings.Fields(title), " "), " ([-")
	return out
}

// sortTitle drops a leading article so "The Matrix" sorts under M.
func sortTitle(t string) string {
	l := strings.ToLower(strings.TrimSpace(t))
	for _, a := range []string{"the ", "an ", "a "} {
		if strings.HasPrefix(l, a) && len(l) > len(a) {
			return l[len(a):]
		}
	}
	return l
}

// ---- files on disk ----

var videoExtensions = map[string]bool{
	".mkv": true, ".mp4": true, ".avi": true, ".m4v": true, ".mov": true, ".ts": true, ".wmv": true, ".m2ts": true, ".mpg": true, ".mpeg": true,
}

var (
	excludedSubFolders = regexp.MustCompile(`(?i)(?:/|^)(?:@eadir|\.@__thumb|plex versions|\.[^/]+|extras?|extrafanart|behind the scenes|deleted scenes|featurettes|interviews|other|scenes|samples?|shorts|trailers)/`)
	excludedExtraFiles = regexp.MustCompile(`(?i)(?:-(?:trailer|other|behindthescenes|deleted|featurette|interview|scene|short)\.[^.]+$)|^\._|(?:^|[-._ ])(?:sample|trailer)(?:[-._ ]|\.[^.]+$)`)
)

// isMovieFile reports whether the file at rel (slash-separated, relative to the movie folder) is the movie
// itself and not an extra, a trailer or a sample.
func isMovieFile(rel string) bool {
	rel = filepath.ToSlash(rel)
	if !videoExtensions[strings.ToLower(filepath.Ext(rel))] {
		return false
	}
	if excludedSubFolders.MatchString(rel) {
		return false
	}
	return !excludedExtraFiles.MatchString(filepath.Base(rel))
}

// specialFolders are never offered for import.
var specialFolders = map[string]bool{
	"$recycle.bin": true, "system volume information": true, "recycler": true, "lost+found": true, "@eadir": true,
}

// ---- quality from a file name ----

type fileQuality struct {
	Quality    string // Radarr's names: Bluray-1080p, WEBDL-2160p, Remux-1080p, HDTV-720p, DVD, Unknown
	Resolution string // 2160p 1080p 720p 576p 480p, or ""
	Source     string // Bluray, Remux, WEBDL, WEBRip, HDTV, DVD, CAM, TELESYNC, ""
	VideoCodec string
	AudioCodec string
	Languages  []string
	Group      string
}

var (
	reRes2160 = regexp.MustCompile(`(?i)\b(?:2160p|4k|uhd)\b`)
	reRes1080 = regexp.MustCompile(`(?i)\b1080[pi]\b`)
	reRes720  = regexp.MustCompile(`(?i)\b720p\b`)
	reRes576  = regexp.MustCompile(`(?i)\b576p\b`)
	reRes480  = regexp.MustCompile(`(?i)\b480p\b`)
	reRemux   = regexp.MustCompile(`(?i)\bremux\b`)
	reBluray  = regexp.MustCompile(`(?i)\b(?:blu-?ray|bdrip|brrip|bd25|bd50)\b`)
	reWebDL   = regexp.MustCompile(`(?i)\bweb[-. ]?dl\b|\bwebhd\b`)
	reWebRip  = regexp.MustCompile(`(?i)\bweb-?rip\b`)
	reWebBare = regexp.MustCompile(`(?i)\bweb\b`)
	reHDTV    = regexp.MustCompile(`(?i)\b(?:hdtv|pdtv|tvrip)\b`)
	reDVD     = regexp.MustCompile(`(?i)\b(?:dvd|dvdrip|dvd-?r|dvd5|dvd9)\b`)
	reCam     = regexp.MustCompile(`(?i)\b(?:cam|hdcam)\b`)
	reTS      = regexp.MustCompile(`(?i)\b(?:telesync|hdts|pdvd)\b`)
	reGroup   = regexp.MustCompile(`-([A-Za-z0-9]{2,15})$`)
	langNames = map[string]string{
		"german": "German", "french": "French", "spanish": "Spanish", "italian": "Italian", "japanese": "Japanese",
		"korean": "Korean", "russian": "Russian", "multi": "Multi", "hindi": "Hindi", "dutch": "Dutch",
	}
)

var videoCodecs = []struct {
	re   *regexp.Regexp
	name string
}{
	{regexp.MustCompile(`(?i)\b(?:x265|h[. ]?265|hevc)\b`), "x265"},
	{regexp.MustCompile(`(?i)\b(?:x264|h[. ]?264|avc)\b`), "x264"},
	{regexp.MustCompile(`(?i)\bav1\b`), "AV1"},
	{regexp.MustCompile(`(?i)\bxvid\b`), "XviD"},
	{regexp.MustCompile(`(?i)\bvc-?1\b`), "VC-1"},
}

var audioCodecs = []struct {
	re   *regexp.Regexp
	name string
}{
	{regexp.MustCompile(`(?i)\batmos\b`), "Atmos"},
	{regexp.MustCompile(`(?i)\btruehd\b`), "TrueHD"},
	{regexp.MustCompile(`(?i)\bdts[-. ]?(?:hd[-. ]?ma|hd[-. ]?mastering)\b`), "DTS-HD MA"},
	{regexp.MustCompile(`(?i)\bdts[-. ]?x\b`), "DTS-X"},
	{regexp.MustCompile(`(?i)\bdts\b`), "DTS"},
	{regexp.MustCompile(`(?i)\b(?:ddp|dd\+|e-?ac-?3)`), "EAC3"},
	{regexp.MustCompile(`(?i)\b(?:dd|ac-?3)[ .]?[257]`), "AC3"},
	{regexp.MustCompile(`(?i)\bflac\b`), "FLAC"},
	{regexp.MustCompile(`(?i)\baac\b`), "AAC"},
	{regexp.MustCompile(`(?i)\bopus\b`), "Opus"},
}

// parseQuality reads the quality tags of a file name (extension already removed or not).
func parseQuality(name string) fileQuality {
	name = filepath.Base(name)
	if ext := filepath.Ext(name); videoExtensions[strings.ToLower(ext)] {
		name = strings.TrimSuffix(name, ext)
	}
	var q fileQuality
	n := strings.NewReplacer("_", " ").Replace(name)
	switch {
	case reRes2160.MatchString(n):
		q.Resolution = "2160p"
	case reRes1080.MatchString(n):
		q.Resolution = "1080p"
	case reRes720.MatchString(n):
		q.Resolution = "720p"
	case reRes576.MatchString(n):
		q.Resolution = "576p"
	case reRes480.MatchString(n):
		q.Resolution = "480p"
	}
	switch {
	case reRemux.MatchString(n):
		q.Source = "Remux"
	case reBluray.MatchString(n):
		q.Source = "Bluray"
	case reWebRip.MatchString(n):
		q.Source = "WEBRip"
	case reWebDL.MatchString(n), reWebBare.MatchString(n):
		q.Source = "WEBDL"
	case reHDTV.MatchString(n):
		q.Source = "HDTV"
	case reDVD.MatchString(n):
		q.Source = "DVD"
	case reTS.MatchString(n):
		q.Source = "TELESYNC"
	case reCam.MatchString(n):
		q.Source = "CAM"
	}
	switch {
	case q.Source == "DVD" && q.Resolution == "":
		q.Quality = "DVD"
	case q.Source == "CAM" || q.Source == "TELESYNC":
		q.Quality = q.Source
	case q.Source != "" && q.Resolution != "":
		q.Quality = q.Source + "-" + q.Resolution
	case q.Resolution != "":
		q.Quality = q.Resolution // a resolution without a source: Radarr files it under the resolution alone
	case q.Source != "":
		q.Quality = q.Source
	default:
		q.Quality = "Unknown"
	}
	for _, c := range videoCodecs {
		if c.re.MatchString(n) {
			q.VideoCodec = c.name
			break
		}
	}
	for _, c := range audioCodecs {
		if c.re.MatchString(n) {
			q.AudioCodec = c.name
			break
		}
	}
	q.Languages = []string{}
	for _, l := range langList {
		if l.re.MatchString(n) {
			q.Languages = append(q.Languages, l.name)
		}
	}
	if g := reGroup.FindStringSubmatch(name); g != nil {
		if _, isLang := langNames[strings.ToLower(g[1])]; !isLang && !notGroups[strings.ToLower(g[1])] {
			q.Group = g[1]
		}
	}
	return q
}

// qualityRank orders qualities so the best file of a movie can be named.
func qualityRank(q fileQuality) int {
	res := map[string]int{"2160p": 40, "1080p": 30, "720p": 20, "576p": 12, "480p": 10}[q.Resolution]
	src := map[string]int{"Remux": 6, "Bluray": 5, "WEBDL": 4, "WEBRip": 3, "HDTV": 2, "DVD": 1}[q.Source]
	return res + src
}

// notGroups are tag fragments that follow a hyphen in a name but are not a release group ("WEB-DL").
var notGroups = map[string]bool{"2160p": true, "1080p": true, "720p": true, "576p": true, "480p": true, "dl": true, "rip": true, "ray": true, "hd": true, "dts": true, "ma": true, "x": true}

var langList = func() []struct {
	re   *regexp.Regexp
	name string
} {
	var out []struct {
		re   *regexp.Regexp
		name string
	}
	for _, w := range []string{"german", "french", "spanish", "italian", "japanese", "korean", "russian", "multi", "hindi", "dutch"} {
		out = append(out, struct {
			re   *regexp.Regexp
			name string
		}{regexp.MustCompile(`(?i)\b` + w + `\b`), langNames[w]})
	}
	return out
}()
