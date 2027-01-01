// Parts of this file are a translation of Lidarr (GPL-3.0), https://github.com/Lidarr/Lidarr:
// src/NzbDrone.Core/Organizer/FileNameBuilder.cs and NamingConfig.cs (the track and artist formats and their
// tokens). See THIRD_PARTY_LICENSES/lidarr/NOTICE.md.

package organize

import (
	"fmt"
	"strconv"
	"strings"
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

func (n Naming) musicName(format string, t Track) string {
	out := expand(format, n.opts(), func(tok string) string {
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
	return cleanWith(strings.ReplaceAll(out, "()", ""), n.opts())
}

func pad(n int, spec string) string {
	if spec == "" {
		return strconv.Itoa(n)
	}
	return fmt.Sprintf("%0*d", len(spec), n)
}
