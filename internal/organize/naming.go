// Parts of this file are a translation of Sonarr (GPL-3.0), https://github.com/Sonarr/Sonarr:
// src/NzbDrone.Core/Organizer/FileNameBuilder.cs (the tokens, CleanFileName, the season folder and the
// multi-episode styles) and NamingConfig.cs (the default formats, the colon replacement), and of Radarr (GPL-3.0),
// https://github.com/Radarr/Radarr: src/NzbDrone.Core/Organizer/FileNameBuilder.cs and NamingConfig.cs (the movie
// formats and tokens). See THIRD_PARTY_LICENSES/sonarr/NOTICE.md and THIRD_PARTY_LICENSES/radarr/NOTICE.md.

// Package organize names episode, movie and track files the way Sonarr, Radarr and Lidarr do and moves them safely
// inside a folder.
package organize

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Episode is what a file holds: one season and one or more episodes.
type Episode struct {
	Season  int
	Numbers []int    // episode numbers, ascending
	Titles  []string // the title of each episode, same order (may be shorter)
	AirDate string   // YYYY-MM-DD, for daily shows
	Anime   bool     // the series is anime: the anime format is used
}

// Series is what the names need to know about a series.
type Series struct {
	Title string
	Year  int
}

// Movie is what the movie names need to know.
type Movie struct {
	Title  string
	Year   int
	ImdbID string // "tt0133093"; empty when unknown
	TmdbID int64
}

// Options are the two switches of CleanFileName: whether illegal characters are replaced (or just dropped) and what a
// colon becomes.
type Options struct {
	ReplaceIllegal bool
	Colon          string // one of ColonModes
}

// ColonModes are Sonarr's colon replacement formats.
var ColonModes = []string{"delete", "dash", "spaceDash", "spaceDashSpace", "smart"}

// MultiEpisodeStyles are Sonarr's multi-episode styles.
var MultiEpisodeStyles = []string{"extend", "duplicate", "repeat", "scene", "range", "prefixedRange"}

var defaultOptions = Options{ReplaceIllegal: true, Colon: "smart"}

// expand replaces each {token} of a format by what handler returns for it, then cleans the result.
func expand(format string, o Options, handler func(tok string) string) string {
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
	return cleanWith(b.String(), o)
}

// Tokens of a format: the names between braces, with any ":00" padding removed and lower-cased.
func Tokens(format string) []string {
	var out []string
	for i := 0; i < len(format); i++ {
		if format[i] != '{' {
			continue
		}
		end := strings.IndexByte(format[i:], '}')
		if end < 0 {
			break
		}
		name, _, _ := strings.Cut(format[i+1:i+end], ":")
		out = append(out, strings.ToLower(name))
		i += end
	}
	return out
}

var (
	seasonEpisodePattern = regexp.MustCompile(`(?i)s?\{season(?::(0+))?\}([-._ ]?[ex])\{episode(?::(0+))?\}`)
)

// episodeFormat turns the season-episode part of a format ("S{season:00}E{episode:00}") into the literal for these
// episodes in the given multi-episode style, like Sonarr does; the rest of the format is expanded normally.
func episodeFormat(format string, e Episode, style string) string {
	if len(e.Numbers) == 0 {
		return format
	}
	return seasonEpisodePattern.ReplaceAllStringFunc(format, func(m string) string {
		sub := seasonEpisodePattern.FindStringSubmatch(m)
		prefixS := ""
		if strings.HasPrefix(strings.ToLower(m), "s") {
			prefixS = m[:1]
		}
		pad := func(n int, z string) string {
			if z != "" {
				return fmt.Sprintf("%0*d", len(z), n)
			}
			return strconv.Itoa(n)
		}
		sep := sub[2]
		ep := func(n int) string { return pad(n, sub[3]) }
		one := func(n int) string { return prefixS + pad(e.Season, sub[1]) + sep + ep(n) }
		first, last := e.Numbers[0], e.Numbers[len(e.Numbers)-1]
		out := one(first)
		if len(e.Numbers) == 1 {
			return out
		}
		switch style {
		case "duplicate":
			for _, n := range e.Numbers[1:] {
				out += "." + one(n)
			}
		case "repeat":
			for _, n := range e.Numbers[1:] {
				out += sep + ep(n)
			}
		case "scene":
			for _, n := range e.Numbers[1:] {
				out += "-" + sep + ep(n)
			}
		case "range":
			out += "-" + ep(last)
		case "extend":
			for _, n := range e.Numbers[1:] {
				out += "-" + ep(n)
			}
		default: // prefixedRange
			out += "-" + sep + ep(last)
		}
		return out
	})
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
	case "series cleantitle":
		return cleanTitle(s.Title)
	case "series titleyear":
		if s.Year > 0 {
			return fmt.Sprintf("%s (%d)", s.Title, s.Year)
		}
		return s.Title
	case "season":
		return num(e.Season)
	case "episode": // a format with no season-episode pattern: the first episode
		if len(e.Numbers) == 0 {
			return ""
		}
		return num(e.Numbers[0])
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

// cleanWith makes a string fit for one path segment (Sonarr's CleanFileName) and drops the double spaces an empty
// token leaves behind.
func cleanWith(name string, o Options) string {
	switch {
	case !o.ReplaceIllegal || o.Colon == "delete":
		name = strings.ReplaceAll(name, ":", "")
	case o.Colon == "dash":
		name = strings.ReplaceAll(name, ":", "-")
	case o.Colon == "spaceDash":
		name = strings.ReplaceAll(name, ":", " -")
	case o.Colon == "spaceDashSpace":
		name = strings.ReplaceAll(name, ":", " - ")
	default: // smart
		name = strings.ReplaceAll(name, ": ", " - ")
		name = strings.ReplaceAll(name, ":", "-")
	}
	for i, bad := range badChars {
		if o.ReplaceIllegal {
			name = strings.ReplaceAll(name, bad, goodChars[i])
		} else {
			name = strings.ReplaceAll(name, bad, "")
		}
	}
	name = strings.Join(strings.Fields(name), " ")
	name = strings.ReplaceAll(name, " - -", " -")
	name = strings.TrimRight(name, " -")
	name = strings.TrimLeft(name, " .")
	name = strings.TrimRight(name, " .")
	return name
}

// Clean makes a string fit for one path segment with Sonarr's default settings (smart colon replacement).
func Clean(name string) string { return cleanWith(name, defaultOptions) }

// cleanTitle is Radarr's CleanTitle: the title without the characters a name cannot hold.
func cleanTitle(t string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			return -1
		}
		return r
	}, t)
}

// maxName is the most bytes a file name may have on common file systems, with room for the extension.
const maxName = 240

func shorten(name, ext string) string {
	for len(name)+len(ext) > maxName && utf8.RuneCountInString(name) > 1 {
		r := []rune(name)
		name = strings.TrimRight(string(r[:len(r)-1]), " ")
	}
	return name
}
