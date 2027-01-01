// Parts of this file are a translation of Sonarr (GPL-3.0), https://github.com/Sonarr/Sonarr:
// src/NzbDrone.Core/Organizer/FileNameBuilder.cs (the tokens, CleanFileName, the season folder and the
// multi-episode ranges) and NamingConfig.cs (the default formats), and of Radarr (GPL-3.0),
// https://github.com/Radarr/Radarr: src/NzbDrone.Core/Organizer/FileNameBuilder.cs and NamingConfig.cs (the movie
// formats and tokens). See THIRD_PARTY_LICENSES/sonarr/NOTICE.md and THIRD_PARTY_LICENSES/radarr/NOTICE.md.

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
	return expand(format, func(tok string) string { return token(tok, s, e, quality) })
}

// expand replaces each {token} of a format by what handler returns for it, then cleans the result.
func expand(format string, handler func(tok string) string) string {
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
		b.WriteString(handler(tok))
	}
	return Clean(b.String())
}

// Radarr's default formats (NamingConfig.Default) and the movie tokens ({Movie Title}, {Movie CleanTitle},
// {Release Year}, {Quality Full}, {Quality Title}).
const (
	StandardMovieFormat = "{Movie Title} ({Release Year}) {Quality Full}"
	MovieFolderFormat   = "{Movie Title} ({Release Year})"
)

// Movie is what the movie names need to know.
type Movie struct {
	Title string
	Year  int
}

// MovieName expands a movie format. A movie without a year drops the " ()" the empty year token leaves behind.
func MovieName(format string, m Movie, quality string) string {
	out := expand(format, func(tok string) string {
		switch strings.ToLower(tok) {
		case "movie title":
			return m.Title
		case "movie cleantitle":
			return cleanTitle(m.Title)
		case "release year":
			if m.Year > 0 {
				return strconv.Itoa(m.Year)
			}
			return ""
		case "quality full", "quality title":
			if quality == "" || quality == "Unknown" {
				return ""
			}
			return quality
		}
		return "{" + tok + "}"
	})
	return Clean(strings.ReplaceAll(out, "()", ""))
}

// cleanTitle is Radarr's CleanTitle: the title without the characters a name cannot hold.
func cleanTitle(t string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			return -1
		}
		return r
	}, t)
}

// MovieFile is the name of a movie's file inside its folder: "Title (2010) Bluray-1080p.mkv". ext includes the dot.
func MovieFile(m Movie, quality, ext string) string {
	name := MovieName(StandardMovieFormat, m, quality)
	for len(name)+len(ext) > maxName && utf8.RuneCountInString(name) > 1 {
		r := []rune(name)
		name = strings.TrimRight(string(r[:len(r)-1]), " ")
	}
	if name == "" {
		return ""
	}
	return name + ext
}

// MovieFolder is the name of a movie's folder: "Title (2010)".
func MovieFolder(m Movie) string { return MovieName(MovieFolderFormat, m, "") }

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
