// Parts of this file are a translation of Sonarr (GPL-3.0), https://github.com/Sonarr/Sonarr:
// src/NzbDrone.Core/Organizer/FileNameBuilder.cs (the tokens, CleanFileName, the season folder and the
// multi-episode ranges) and NamingConfig.cs (the default formats). See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.

// Package organize names episode files the way Sonarr does and moves them safely inside a series folder.
package organize

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Sonarr's default formats (NamingConfig.Default).
const (
	StandardEpisodeFormat = "{Series Title} - S{season:00}E{episode:00} - {Episode Title} {Quality Full}"
	DailyEpisodeFormat    = "{Series Title} - {Air-Date} - {Episode Title} {Quality Full}"
	AnimeEpisodeFormat    = "{Series Title} - S{season:00}E{episode:00} - {Episode Title} {Quality Full}"
	SeasonFolderFormat    = "Season {season}"
	SpecialsFolderFormat  = "Specials"
)

// Episode is what a file holds: one season and one or more episodes.
type Episode struct {
	Season  int
	Numbers []int    // episode numbers, ascending
	Titles  []string // the title of each episode, same order (may be shorter)
	AirDate string   // YYYY-MM-DD, for daily shows
}

// Series is what the names need to know about a series.
type Series struct {
	Title string
	Year  int
}

// Tokens expands a format. Supported: {Series Title}, {Series TitleYear}, {season}, {season:00}, {episode}, {episode:00},
// {Episode Title}, {Air-Date}, {Quality Full}, {Quality Title}. A multi-episode file uses Sonarr's prefixed range
// (S01E02-E03) and joins the titles with " + ".
func Format(format string, s Series, e Episode, quality string) string {
	var b strings.Builder
	for i := 0; i < len(format); i++ {
		if format[i] != '{' {
			b.WriteByte(format[i])
			continue
		}
		end := strings.IndexByte(format[i:], '}')
		if end < 0 {
			b.WriteString(format[i:])
			break
		}
		tok := format[i+1 : i+end]
		i += end
		b.WriteString(token(tok, s, e, quality))
	}
	return Clean(b.String())
}

func token(tok string, s Series, e Episode, quality string) string {
	name, pad := tok, ""
	if k := strings.IndexByte(tok, ':'); k >= 0 {
		name, pad = tok[:k], tok[k+1:]
	}
	num := func(n int) string {
		if w := len(pad); w > 0 && strings.Trim(pad, "0") == "" {
			return fmt.Sprintf("%0*d", w, n)
		}
		return strconv.Itoa(n)
	}
	switch strings.ToLower(name) {
	case "series title":
		return s.Title
	case "series titleyear":
		if s.Year > 0 {
			return fmt.Sprintf("%s (%d)", s.Title, s.Year)
		}
		return s.Title
	case "season":
		return num(e.Season)
	case "episode":
		if len(e.Numbers) == 0 {
			return ""
		}
		out := num(e.Numbers[0])
		if len(e.Numbers) > 1 {
			// PrefixedRange: the first and the last, the last with its own "E" (S01E02-E03)
			out += "-E" + num(e.Numbers[len(e.Numbers)-1])
		}
		return out
	case "episode title":
		return strings.Join(nonEmpty(e.Titles), " + ")
	case "air-date":
		return e.AirDate
	case "quality full", "quality title":
		if quality == "" || quality == "Unknown" {
			return ""
		}
		return quality
	}
	return "{" + tok + "}"
}

func nonEmpty(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}

// badChars and goodChars are Sonarr's replacement of characters a file name cannot hold.
var badChars = []string{`\`, `/`, `<`, `>`, `?`, `*`, `|`, `"`}
var goodChars = []string{"+", "+", "", "", "!", "-", "", ""}

// Clean makes a string fit for one path segment (Sonarr's CleanFileName with smart colon replacement) and drops
// the double spaces an empty token leaves behind.
func Clean(name string) string {
	name = strings.ReplaceAll(name, ": ", " - ")
	name = strings.ReplaceAll(name, ":", "-")
	for i, bad := range badChars {
		name = strings.ReplaceAll(name, bad, goodChars[i])
	}
	name = strings.Join(strings.Fields(name), " ")
	name = strings.ReplaceAll(name, " - -", " -")
	name = strings.TrimRight(name, " -")
	name = strings.TrimLeft(name, " .")
	name = strings.TrimRight(name, " .")
	return name
}

// SeasonFolder is the folder of a season: "Season 1", and "Specials" for season 0.
func SeasonFolder(season int) string {
	if season == 0 {
		return SpecialsFolderFormat
	}
	return Format(SeasonFolderFormat, Series{}, Episode{Season: season}, "")
}

// maxName is the most bytes a file name may have on common file systems, with room for the extension.
const maxName = 240

// EpisodeFile is the path of an episode file relative to the series folder: "Season 1/Show - S01E02 - Title WEBDL-1080p.mkv",
// or just the file name when useSeasonFolder is false. ext includes the dot. daily picks the daily format when the
// episode has an air date.
func EpisodeFile(s Series, e Episode, quality, ext string, useSeasonFolder, daily bool) string {
	format := StandardEpisodeFormat
	if daily && e.AirDate != "" {
		format = DailyEpisodeFormat
	}
	name := Format(format, s, e, quality)
	for len(name)+len(ext) > maxName && utf8.RuneCountInString(name) > 1 {
		r := []rune(name)
		name = strings.TrimRight(string(r[:len(r)-1]), " ")
	}
	if name == "" {
		return ""
	}
	if useSeasonFolder {
		return SeasonFolder(e.Season) + "/" + name + ext
	}
	return name + ext
}
