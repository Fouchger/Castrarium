// Parts of this file are a translation of Sonarr, Radarr and Lidarr (GPL-3.0), src/NzbDrone.Core/Organizer/NamingConfig.cs
// (the settings and their default formats) and FileNameBuilder.cs. See THIRD_PARTY_LICENSES/*/NOTICE.md.

package organize

import (
	"fmt"
	"strconv"
	"strings"
)

// Naming is the naming settings of one app (series, movies or music): the same fields Sonarr, Radarr and Lidarr have
// on their Media Management page. Only the fields of the app are used.
type Naming struct {
	Rename         bool   `json:"rename"` // Rename Episodes / Movies / Tracks: for files Castrarium imports; Preview Rename always works
	ReplaceIllegal bool   `json:"replaceIllegalCharacters"`
	Colon          string `json:"colonReplacement"`

	// series (Sonarr)
	MultiEpisodeStyle string `json:"multiEpisodeStyle,omitempty"`
	StandardEpisode   string `json:"standardEpisodeFormat,omitempty"`
	DailyEpisode      string `json:"dailyEpisodeFormat,omitempty"`
	AnimeEpisode      string `json:"animeEpisodeFormat,omitempty"`
	SeriesFolder      string `json:"seriesFolderFormat,omitempty"`
	SeasonFolder      string `json:"seasonFolderFormat,omitempty"`
	SpecialsFolder    string `json:"specialsFolderFormat,omitempty"`

	// movies (Radarr)
	StandardMovie string `json:"standardMovieFormat,omitempty"`
	MovieFolder   string `json:"movieFolderFormat,omitempty"`

	// music (Lidarr)
	StandardTrack  string `json:"standardTrackFormat,omitempty"`
	MultiDiscTrack string `json:"multiDiscTrackFormat,omitempty"`
	ArtistFolder   string `json:"artistFolderFormat,omitempty"`
}

// MediaTypes are the apps that have naming settings.
var MediaTypes = []string{"series", "movie", "music"}

// Default returns the defaults of an app (NamingConfig.Default in Sonarr, Radarr and Lidarr).
func Default(media string) Naming {
	n := Naming{Rename: true, ReplaceIllegal: true, Colon: "smart"}
	switch media {
	case "series":
		n.MultiEpisodeStyle = "prefixedRange"
		n.StandardEpisode = "{Series Title} - S{season:00}E{episode:00} - {Episode Title} {Quality Full}"
		n.DailyEpisode = "{Series Title} - {Air-Date} - {Episode Title} {Quality Full}"
		n.AnimeEpisode = "{Series Title} - S{season:00}E{episode:00} - {Episode Title} {Quality Full}"
		n.SeriesFolder = "{Series Title}"
		n.SeasonFolder = "Season {season}"
		n.SpecialsFolder = "Specials"
	case "movie":
		n.StandardMovie = "{Movie Title} ({Release Year}) {Quality Full}"
		n.MovieFolder = "{Movie Title} ({Release Year}) ({ImdbId})"
	case "music":
		n.StandardTrack = "{Album Title} ({Release Year})/{Artist Name} - {Album Title} - {track:00} - {Track Title}"
		n.MultiDiscTrack = "{Album Title} ({Release Year})/{Medium Format} {medium:00}/{Artist Name} - {Album Title} - {track:00} - {Track Title}"
		n.ArtistFolder = "{Artist Name}"
	}
	return n
}

func (n Naming) opts() Options { return Options{ReplaceIllegal: n.ReplaceIllegal, Colon: n.Colon} }

var allowedTokens = map[string][]string{
	"series": {"series title", "series cleantitle", "series titleyear", "season", "episode", "episode title", "air-date", "quality full", "quality title"},
	"movie":  {"movie title", "movie cleantitle", "release year", "imdbid", "tmdbid", "quality full", "quality title"},
	"music":  {"artist name", "artist cleanname", "album title", "album cleantitle", "release year", "track title", "track cleantitle", "track", "medium", "medium format"},
}

func has(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// formatCheck says what is wrong with one format, or "" when it is fine. needs lists the tokens of which at least one
// must appear (so a renamed file can be read back by the scan), folder says the format may hold "/".
func formatCheck(media, label, format string, folder bool, needAll ...string) string {
	format = strings.TrimSpace(format)
	if format == "" {
		return label + " cannot be empty."
	}
	if len(format) > 300 {
		return label + " is too long."
	}
	if strings.Count(format, "{") != strings.Count(format, "}") {
		return label + " has an unclosed { or }."
	}
	if !folder && strings.ContainsAny(format, `/\`) {
		return label + " cannot contain a slash."
	}
	if strings.Contains(format, "..") || strings.HasPrefix(format, "/") || strings.Contains(format, `\`) {
		return label + " cannot contain \"..\", a leading slash or a backslash."
	}
	toks := Tokens(format)
	for _, t := range toks {
		if !has(allowedTokens[media], t) {
			return fmt.Sprintf("%s has a token that is not known: {%s}.", label, t)
		}
	}
	for _, need := range needAll {
		if !has(toks, need) {
			return fmt.Sprintf("%s needs the {%s} token, so Castrarium can read the file again.", label, need)
		}
	}
	return ""
}

// Validate returns what is wrong with the settings of an app, or "" when they are fine.
func (n Naming) Validate(media string) string {
	if !has(ColonModes, n.Colon) {
		return "Colon replacement must be one of: " + strings.Join(ColonModes, ", ") + "."
	}
	check := func(msgs ...string) string {
		for _, m := range msgs {
			if m != "" {
				return m
			}
		}
		return ""
	}
	switch media {
	case "series":
		if !has(MultiEpisodeStyles, n.MultiEpisodeStyle) {
			return "Multi-episode style must be one of: " + strings.Join(MultiEpisodeStyles, ", ") + "."
		}
		return check(
			formatCheck(media, "Standard episode format", n.StandardEpisode, false, "season", "episode"),
			formatCheck(media, "Daily episode format", n.DailyEpisode, false, "air-date"),
			formatCheck(media, "Anime episode format", n.AnimeEpisode, false, "season", "episode"),
			formatCheck(media, "Series folder format", n.SeriesFolder, false),
			formatCheck(media, "Season folder format", n.SeasonFolder, false, "season"),
			formatCheck(media, "Specials folder format", n.SpecialsFolder, false))
	case "movie":
		return check(
			formatCheck(media, "Standard movie format", n.StandardMovie, false, "movie title"),
			formatCheck(media, "Movie folder format", n.MovieFolder, false))
	case "music":
		return check(
			formatCheck(media, "Standard track format", n.StandardTrack, true, "track"),
			formatCheck(media, "Multi-disc track format", n.MultiDiscTrack, true, "track", "medium"),
			formatCheck(media, "Artist folder format", n.ArtistFolder, false))
	}
	return "Unknown media type."
}

// ---- series ----

// Format expands a series format for one file: the season-episode part follows the multi-episode style.
func (n Naming) Format(format string, s Series, e Episode, quality string) string {
	style := n.MultiEpisodeStyle
	if style == "" {
		style = "prefixedRange"
	}
	format = episodeFormat(format, e, style)
	return expand(format, n.opts(), func(tok string) string { return token(tok, s, e, quality) })
}

// SeasonFolderName is the folder of a season, or the specials folder for season 0.
func (n Naming) SeasonFolderName(season int) string {
	if season == 0 {
		return cleanWith(n.SpecialsFolder, n.opts())
	}
	return n.Format(n.SeasonFolder, Series{}, Episode{Season: season}, "")
}

// EpisodeFile is the path of an episode file relative to the series folder: "Season 1/Show - S01E02 - Title WEBDL-1080p.mkv",
// or just the file name when useSeasonFolder is false. ext includes the dot. daily picks the daily format when the
// episode has an air date.
func (n Naming) EpisodeFile(s Series, e Episode, quality, ext string, useSeasonFolder, daily bool) string {
	format := n.StandardEpisode
	if daily && e.AirDate != "" {
		format = n.DailyEpisode
	}
	if e.Anime && !(daily && e.AirDate != "") {
		format = n.AnimeEpisode
	}
	name := shorten(n.Format(format, s, e, quality), ext)
	if name == "" {
		return ""
	}
	if useSeasonFolder {
		if dir := n.SeasonFolderName(e.Season); dir != "" {
			return dir + "/" + name + ext
		}
	}
	return name + ext
}

// ---- movies ----

// MovieName expands a movie format. A movie without a year drops the " ()" the empty year token leaves behind.
func (n Naming) MovieName(format string, m Movie, quality string) string {
	out := expand(format, n.opts(), func(tok string) string {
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
		case "imdbid":
			return m.ImdbID
		case "tmdbid":
			if m.TmdbID > 0 {
				return strconv.FormatInt(m.TmdbID, 10)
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
	return cleanWith(strings.ReplaceAll(out, "()", ""), n.opts())
}

// MovieFile is the name of a movie's file inside its folder: "Title (2010) Bluray-1080p.mkv". ext includes the dot.
func (n Naming) MovieFile(m Movie, quality, ext string) string {
	name := shorten(n.MovieName(n.StandardMovie, m, quality), ext)
	if name == "" {
		return ""
	}
	return name + ext
}

// MovieFolderName is the name of a movie's folder: "Title (2010) (tt1375666)".
func (n Naming) MovieFolderName(m Movie) string { return n.MovieName(n.MovieFolder, m, "") }

// ---- music ----

// TrackPath is where a track goes inside the artist's folder: "Album (2019)/[Disc 01/]Artist - Album - 01 - Title.flac".
// ext includes the dot. It is empty when the track has no title or the album no name. The format may hold "/" for
// folders; each part is cleaned on its own.
func (n Naming) TrackPath(t Track, ext string) string {
	if strings.TrimSpace(t.Title) == "" || strings.TrimSpace(t.Album) == "" || t.Number <= 0 {
		return ""
	}
	format := n.StandardTrack
	if t.MultiDisc {
		format = n.MultiDiscTrack
	}
	parts := strings.Split(format, "/")
	for i, p := range parts {
		out := n.musicName(p, t)
		if i == len(parts)-1 {
			out = shorten(out, ext)
		}
		if out == "" {
			return ""
		}
		parts[i] = out
	}
	return strings.Join(parts, "/") + ext
}

// ArtistFolderName is the name of an artist's folder.
func (n Naming) ArtistFolderName(name string) string {
	return n.musicName(n.ArtistFolder, Track{Artist: name})
}
