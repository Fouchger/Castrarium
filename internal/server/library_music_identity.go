package server

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"castrarium/internal/audiotags"
	"castrarium/internal/musicbrainz"
)

// What Library Import learns from a folder on disk, with no MusicBrainz call: whether it is an artist folder at all,
// and which artist its files say they belong to (the MusicBrainz ids Picard and other taggers write).

const (
	kindArtist  = "artist"  // album folders with audio in them
	kindLibrary = "library" // holds artist folders: it is a library folder, not an artist
	kindEmpty   = "empty"   // no audio the scanner can use
)

// folderKind tells an artist folder from a library folder: an artist folder has its audio in album folders
// (artist/album/track, with disc folders allowed), a library folder has artist folders whose albums hold the audio
// one level deeper. dir is a real path inside a root folder.
func folderKind(dir string, files []foundTrackFile) string {
	if looksLikeLibrary(dir) {
		return kindLibrary
	}
	if len(files) == 0 {
		return kindEmpty
	}
	return kindArtist
}

func looksLikeLibrary(dir string) bool {
	children, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, a := range children {
		if !a.IsDir() || strings.HasPrefix(a.Name(), ".") {
			continue
		}
		grand, err := os.ReadDir(filepath.Join(dir, a.Name()))
		if err != nil {
			continue
		}
		direct := false
		for _, g := range grand {
			if !g.IsDir() {
				if _, ok := audioQuality(g.Name()); ok {
					direct = true
					break
				}
			}
		}
		if direct {
			continue // an album: its audio is right here
		}
		for _, g := range grand {
			if !g.IsDir() || strings.HasPrefix(g.Name(), ".") || discOfDir(g.Name()) > 0 {
				continue
			}
			sub, err := os.ReadDir(filepath.Join(dir, a.Name(), g.Name()))
			if err != nil {
				continue
			}
			for _, f := range sub {
				if _, ok := audioQuality(f.Name()); ok && !f.IsDir() {
					return true // artist/album/track one level below where an artist's albums would be
				}
			}
		}
	}
	return false
}

// looseAudioFiles counts audio files sitting directly in a root folder: they belong to no artist.
func looseAudioFiles(root string) int {
	entries, err := os.ReadDir(root)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		if !e.IsDir() {
			if _, ok := audioQuality(e.Name()); ok {
				n++
			}
		}
	}
	return n
}

// folderTags is what the tags of an artist folder say.
type folderTags struct {
	MBID   string `json:"mbid"`   // the artist id most files agree on
	Name   string `json:"name"`   // the artist name the same files carry
	Albums int    `json:"albums"` // album folders that carried an artist id
	Tagged int    `json:"tagged"` // album folders read
	Read   int    `json:"read"`   // album folders a file was read from
}

const maxTagAlbums = 8 // one file from each of this many album folders is read

// readFolderTags reads the tags of the first track of each album folder (up to maxTagAlbums of them) and takes the
// artist id that most of them carry, preferring the album artist id. nil when no file has one.
func readFolderTags(dir string, files []foundTrackFile) *folderTags {
	seen := map[string]bool{}
	votes := map[string]int{}
	names := map[string]map[string]int{}
	out := &folderTags{}
	for _, f := range files {
		if len(seen) >= maxTagAlbums {
			break
		}
		if seen[f.AlbumFolder] {
			continue
		}
		seen[f.AlbumFolder] = true
		t, err := audiotags.Read(filepath.Join(dir, filepath.FromSlash(f.Rel)))
		if err != nil {
			if !errors.Is(err, audiotags.ErrNoTags) && !errors.Is(err, audiotags.ErrUnsupported) && !os.IsNotExist(err) {
				continue
			}
			out.Read++
			continue
		}
		out.Read++
		id, name := t.AlbumArtistID, t.AlbumArtist
		if id == "" {
			id, name = t.ArtistID, t.Artist
		}
		if id == "" {
			continue
		}
		out.Tagged++
		votes[id]++
		if names[id] == nil {
			names[id] = map[string]int{}
		}
		names[id][name]++
	}
	if len(votes) == 0 {
		return nil
	}
	best, most := "", 0
	ids := make([]string, 0, len(votes))
	for id := range votes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if votes[id] > most {
			best, most = id, votes[id]
		}
	}
	out.MBID, out.Albums = best, most
	bn := 0
	for n, c := range names[best] {
		if c > bn || (c == bn && n < out.Name) {
			out.Name, bn = n, c
		}
	}
	return out
}

// ---- duplicates ----

var reArtistSplit = regexp.MustCompile(`(?i)\s*(?:&|\+|;|,|/|\band\b|\bfeat\.?|\bfeaturing\b|\bwith\b|\bvs\.?)\s*`)

// artistKey is the same for "Bryan Adams & Hans Zimmer" and "Bryan Adams; Hans Zimmer": the names of the artists in a
// folder name, lower-cased, without punctuation and in sorted order.
func artistKey(folder string) string {
	clean, _ := stripMBID(folder)
	var parts []string
	for _, p := range reArtistSplit.Split(clean, -1) {
		if n := strings.ReplaceAll(normText(p), " ", ""); n != "" {
			parts = append(parts, n)
		}
	}
	sort.Strings(parts)
	return strings.Join(parts, "|")
}

// duplicateFolders maps a folder name to the earlier folder whose artist key is the same. Folders come in name order.
func duplicateFolders(names []string) map[string]string {
	first := map[string]string{}
	dup := map[string]string{}
	for _, n := range names {
		k := artistKey(n)
		if k == "" {
			continue
		}
		if f, ok := first[k]; ok {
			dup[n] = f
		} else {
			first[k] = n
		}
	}
	return dup
}

// ---- what went wrong with MusicBrainz, in words ----

// problem is a MusicBrainz failure shown to the user: a kind the page can style and a sentence.
type problem struct {
	Kind    string `json:"kind"`
	Status  int    `json:"status,omitempty"`
	Message string `json:"message"`
}

// mbProblem turns a MusicBrainz error into a problem, or nil for an error that is not a failed request.
func mbProblem(err error) *problem {
	if err == nil {
		return nil
	}
	k := musicbrainz.KindOf(err)
	p := &problem{Kind: string(k), Status: musicbrainz.StatusOf(err)}
	switch k {
	case musicbrainz.KindBusy:
		p.Message = "MusicBrainz is busy (it answered 503, which it does when it is overloaded or throttling this address). Try again in a minute."
	case musicbrainz.KindRateLimited:
		p.Message = "MusicBrainz says there were too many requests (429). Wait a minute and try again."
	case musicbrainz.KindBlocked:
		p.Message = "MusicBrainz refused the request (403): it is blocking this address or client."
	case musicbrainz.KindTimeout:
		p.Message = "MusicBrainz did not answer in time. Try again."
	case musicbrainz.KindNetwork:
		p.Message = "MusicBrainz cannot be reached from here: the server has no route to musicbrainz.org."
	case musicbrainz.KindOther:
		p.Message = "MusicBrainz answered with an unexpected status (" + strconv.Itoa(p.Status) + ")."
	default:
		p.Kind, p.Message = "other", "The lookup failed."
	}
	return p
}

// notArtistMessage says why a folder is not offered as an artist.
var notArtistMessage = map[string]string{
	kindLibrary: "This folder holds artist folders, so it is not an artist. Add it as a root folder in Settings > Folders and import from there.",
	kindEmpty:   "No usable audio here. A file has to sit in an album folder (artist/album/01 track.flac) and start with its track number.",
}

// summariseTracks is the best format, the total size, the file count and the album folder count of an artist's files.
func summariseTracks(files []foundTrackFile) (quality string, size int64, count, albums int) {
	quality = "Unknown"
	rank := -1
	seen := map[string]bool{}
	for _, f := range files {
		size += f.Size
		seen[f.AlbumFolder] = true
		if rk := audioRank[f.Quality]; rk > rank {
			quality, rank = f.Quality, rk
		}
	}
	return quality, size, len(files), len(seen)
}
