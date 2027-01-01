// Parts of this file are a translation of Lidarr (GPL-3.0), https://github.com/Lidarr/Lidarr:
// src/NzbDrone.Core/Organizer/FileNameBuilder.cs and NamingConfig.cs (the track and artist formats and their
// tokens). See THIRD_PARTY_LICENSES/lidarr/NOTICE.md.

package organize

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Lidarr's default formats (NamingConfig.Default). The album folder and the file name are cleaned one path segment at a time.
const (
	AlbumFolderFormat     = "{Album Title} ({Release Year})"
	TrackFileFormat       = "{Artist Name} - {Album Title} - {track:00} - {Track Title}"
	MultiDiscFolderFormat = "{Medium Format} {medium:00}"
	ArtistFolderFormat    = "{Artist Name}"
)

// Track is what the music names need to know about one audio file.
type Track struct {
	Artist, Album, Title string
	Year                 int // release year of the album, 0 when unknown
	Disc, Number         int
	MultiDisc            bool // the album has more than one disc: the file goes in a "Disc 01" folder
}

// mediumFormat is the {Medium Format} token. Lidarr fills it with the medium's format ("CD", "Vinyl"); Castrarium does
// not read that, so it is "Disc", which its scan also reads back as a disc folder.
const mediumFormat = "Disc"

func musicName(format string, t Track) string {
	out := expand(format, func(tok string) string {
		name, spec, _ := strings.Cut(tok, ":")
		switch strings.ToLower(name) {
		case "artist name":
			return t.Artist
		case "artist cleanname":
			return cleanTitle(t.Artist)
		case "album title":
			return t.Album
		case "album cleantitle":
			return cleanTitle(t.Album)
		case "release year":
			if t.Year > 0 {
				return strconv.Itoa(t.Year)
			}
			return ""
		case "track title":
			return t.Title
		case "track cleantitle":
			return cleanTitle(t.Title)
		case "track":
			return pad(t.Number, spec)
		case "medium":
			return pad(t.Disc, spec)
		case "medium format":
			return mediumFormat
		}
		return "{" + tok + "}"
	})
	return Clean(strings.ReplaceAll(out, "()", ""))
}

func pad(n int, spec string) string {
	if spec == "" {
		return strconv.Itoa(n)
	}
	return fmt.Sprintf("%0*d", len(spec), n)
}

// TrackPath is where a track goes inside the artist's folder: "Album (2019)/[Disc 01/]Artist - Album - 01 - Title.flac".
// ext includes the dot. It is empty when the track has no title or the album no name.
func TrackPath(t Track, ext string) string {
	if strings.TrimSpace(t.Title) == "" || strings.TrimSpace(t.Album) == "" || t.Number <= 0 {
		return ""
	}
	dir := musicName(AlbumFolderFormat, t)
	if t.MultiDisc {
		dir += "/" + musicName(MultiDiscFolderFormat, t)
	}
	name := musicName(TrackFileFormat, t)
	for len(name)+len(ext) > maxName && utf8.RuneCountInString(name) > 1 {
		r := []rune(name)
		name = strings.TrimRight(string(r[:len(r)-1]), " ")
	}
	if dir == "" || name == "" {
		return ""
	}
	return dir + "/" + name + ext
}

// ArtistFolder is the name of an artist's folder: "Artist".
func ArtistFolder(name string) string { return musicName(ArtistFolderFormat, Track{Artist: name}) }
