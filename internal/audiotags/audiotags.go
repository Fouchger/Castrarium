// Package audiotags reads the few tags Library Import needs from an audio file: the MusicBrainz ids that Picard and
// other taggers write, and the artist, album artist and album names. It reads ID3v2 (MP3), FLAC, Ogg (Vorbis and
// Opus) and MP4 (M4A) and needs no dependency. It only reads; a damaged or untagged file is an error the caller
// treats as "no tags".
package audiotags

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Tags are the values found in one file. An id is a lower-case MusicBrainz id or empty.
type Tags struct {
	ArtistID       string // MUSICBRAINZ_ARTISTID (the track artist; the first one when several are listed)
	AlbumArtistID  string // MUSICBRAINZ_ALBUMARTISTID
	AlbumID        string // MUSICBRAINZ_ALBUMID (the release)
	ReleaseGroupID string // MUSICBRAINZ_RELEASEGROUPID
	Artist         string
	AlbumArtist    string
	Album          string
}

// ErrUnsupported means the extension is not one of the formats above.
var ErrUnsupported = errors.New("audiotags: unsupported file type")

// ErrNoTags means the file is readable but holds no tag block.
var ErrNoTags = errors.New("audiotags: no tags")

var uuidRe = regexp.MustCompile(`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`)

// fields collects raw values under canonical keys while a format is parsed.
type fields map[string]string

const (
	kArtistID      = "artistid"
	kAlbumArtistID = "albumartistid"
	kAlbumID       = "albumid"
	kRGID          = "rgid"
	kArtist        = "artist"
	kAlbumArtist   = "albumartist"
	kAlbum         = "album"
)

// set keeps the first value of a key, so a second tag block does not override the first.
func (f fields) set(key, value string) {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\x00", ""))
	if key == "" || value == "" {
		return
	}
	if _, ok := f[key]; !ok {
		f[key] = value
	}
}

func (f fields) tags() Tags {
	id := func(k string) string { return strings.ToLower(uuidRe.FindString(f[k])) }
	return Tags{
		ArtistID: id(kArtistID), AlbumArtistID: id(kAlbumArtistID), AlbumID: id(kAlbumID), ReleaseGroupID: id(kRGID),
		Artist: f[kArtist], AlbumArtist: f[kAlbumArtist], Album: f[kAlbum],
	}
}

// vorbisKeys and textKeys map the names each format uses to the canonical keys.
var vorbisKeys = map[string]string{
	"MUSICBRAINZ_ARTISTID": kArtistID, "MUSICBRAINZ_ALBUMARTISTID": kAlbumArtistID, "MUSICBRAINZ_ALBUMID": kAlbumID,
	"MUSICBRAINZ_RELEASEGROUPID": kRGID, "ARTIST": kArtist, "ALBUMARTIST": kAlbumArtist, "ALBUM": kAlbum,
}

var describedKeys = map[string]string{
	"musicbrainz artist id": kArtistID, "musicbrainz album artist id": kAlbumArtistID, "musicbrainz album id": kAlbumID,
	"musicbrainz release group id": kRGID,
}

// Read reads the tags of the file at path.
func Read(path string) (Tags, error) {
	f, err := os.Open(path)
	if err != nil {
		return Tags{}, err
	}
	defer f.Close()
	return ReadFrom(f, filepath.Ext(path))
}

// ReadFrom reads tags from r, whose type is given by its extension (".mp3", ".flac", ".ogg", ".opus", ".m4a").
func ReadFrom(r io.ReadSeeker, ext string) (Tags, error) {
	fl := fields{}
	var err error
	switch strings.ToLower(ext) {
	case ".mp3":
		err = readID3(r, fl)
	case ".flac":
		err = readFLAC(r, fl)
	case ".ogg", ".oga", ".opus":
		err = readOgg(r, fl)
	case ".m4a", ".m4b", ".mp4", ".aac":
		err = readMP4(r, fl)
	default:
		return Tags{}, ErrUnsupported
	}
	if err != nil {
		return Tags{}, err
	}
	return fl.tags(), nil
}
