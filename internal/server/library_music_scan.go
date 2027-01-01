// Parts of this file are a translation of Lidarr (GPL-3.0), https://github.com/Lidarr/Lidarr:
// src/NzbDrone.Core/Parser/Parser.cs and Parser/QualityParser.cs (track numbers and audio formats in a file name),
// src/NzbDrone.Core/Music/Services/RefreshArtistService.cs and RefreshAlbumService.cs (what a refresh keeps and what it adds),
// src/NzbDrone.Core/Music/Model/MonitoringOptions (what each "Monitor" choice selects).
// See THIRD_PARTY_LICENSES/lidarr/NOTICE.md.

package server

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"castrarium/internal/musicbrainz"

	"github.com/jackc/pgx/v5"
)

func (d *discoverAPI) musicRoots(ctx context.Context) ([]rootRow, error) {
	return d.rootsOf(ctx, "music")
}

// ---- artists and albums from MusicBrainz ----

// excludedSecondary are the album kinds the standard metadata profile leaves out (Lidarr's "Standard" profile).
var excludedSecondary = map[string]bool{"compilation": true, "soundtrack": true, "spokenword": true, "interview": true, "audiobook": true,
	"live": true, "remix": true, "dj-mix": true, "mixtape/street": true, "demo": true, "audio drama": true, "field recording": true}

var includedPrimary = map[string]bool{"Album": true, "EP": true, "Single": true}

// standardAlbums keeps the release groups of the standard metadata profile: albums, EPs and singles that are not
// live, compilation, remix, soundtrack and so on.
func standardAlbums(in []musicbrainz.ReleaseGroup) []musicbrainz.ReleaseGroup {
	out := make([]musicbrainz.ReleaseGroup, 0, len(in))
	for _, g := range in {
		if !includedPrimary[g.PrimaryType] {
			continue
		}
		skip := false
		for _, s := range g.SecondaryTypes {
			if excludedSecondary[strings.ToLower(s)] {
				skip = true
			}
		}
		if !skip {
			out = append(out, g)
		}
	}
	return out
}

// artistDetails reads an artist and its albums from MusicBrainz.
func (d *discoverAPI) artistDetails(ctx context.Context, mbid string) (musicbrainz.Artist, []musicbrainz.ReleaseGroup, error) {
	a, err := d.mb.Artist(ctx, mbid)
	if err != nil {
		return a, nil, err
	}
	rgs, err := d.mb.ReleaseGroups(ctx, mbid)
	if err != nil {
		return a, nil, err
	}
	return a, standardAlbums(rgs), nil
}

func artistStatus(a musicbrainz.Artist) string {
	if a.Ended {
		return "ended"
	}
	return "continuing"
}

// insertArtist adds an artist to the library. created is false when its MusicBrainz id is already there.
func (d *discoverAPI) insertArtist(ctx context.Context, a musicbrainz.Artist, source string, rootID *int64, path *string, monitored bool, newAlbums string) (id int64, created bool, err error) {
	err = d.db.QueryRow(ctx, `INSERT INTO library_artists(mbid, name, sort_name, disambiguation, artist_type, overview, status, genres, rating, rating_votes,
		country, begin_year, end_year, monitored, monitor_new_albums, root_folder_id, path, source, metadata_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18, now())
		ON CONFLICT (mbid) DO NOTHING RETURNING id`,
		a.MBID, a.Name, nonEmpty(a.SortName, sortTitle(a.Name)), a.Disambiguation, a.Type, a.Overview, artistStatus(a), nzStrings(a.Genres), a.Rating, a.Votes,
		a.Country, a.BeginYear, a.EndYear, monitored, newAlbums, rootID, path, source).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if isPathTaken(err) {
		return 0, false, errPathTaken
	}
	return id, err == nil, err
}

// updateArtistMeta writes fresh MusicBrainz metadata over a library artist.
func (d *discoverAPI) updateArtistMeta(ctx context.Context, id int64, a musicbrainz.Artist) error {
	_, err := d.db.Exec(ctx, `UPDATE library_artists SET name=$2, sort_name=$3, disambiguation=$4, artist_type=$5, overview=$6, status=$7, genres=$8,
		rating=$9, rating_votes=$10, country=$11, begin_year=$12, end_year=$13, metadata_at=now() WHERE id=$1`,
		id, a.Name, nonEmpty(a.SortName, sortTitle(a.Name)), a.Disambiguation, a.Type, a.Overview, artistStatus(a), nzStrings(a.Genres), a.Rating, a.Votes,
		a.Country, a.BeginYear, a.EndYear)
	return err
}

// storeAlbums makes the albums of an artist match MusicBrainz's. New albums are monitored when the artist is and
// "monitor new albums" says so; the monitoring of albums that are already there is left alone, and so are their
// tracks. Albums MusicBrainz no longer lists are removed, except those with files, and an empty list removes none. The artist's cover is the cover of its latest released album.
func (d *discoverAPI) storeAlbums(ctx context.Context, id int64, rgs []musicbrainz.ReleaseGroup) error {
	var monitored bool
	var newAlbums string
	if err := d.db.QueryRow(ctx, `SELECT monitored, monitor_new_albums FROM library_artists WHERE id=$1`, id).Scan(&monitored, &newAlbums); err != nil {
		return err
	}
	mon := monitored && newAlbums == "all"
	tx, err := d.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	mbids := []string{}
	var removed []int64 // albums MusicBrainz no longer lists: their covers go too
	for _, g := range rgs {
		mbids = append(mbids, g.MBID)
		if _, err := tx.Exec(ctx, `INSERT INTO library_albums(artist_id, mbid, title, primary_type, secondary_types, release_date, rating, rating_votes, genres, cover_mbid, monitored)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$2,$10)
			ON CONFLICT (artist_id, mbid) DO UPDATE SET title=EXCLUDED.title, primary_type=EXCLUDED.primary_type, secondary_types=EXCLUDED.secondary_types,
			  release_date=EXCLUDED.release_date, rating=EXCLUDED.rating, rating_votes=EXCLUDED.rating_votes, genres=EXCLUDED.genres`,
			id, g.MBID, g.Title, g.PrimaryType, nzStrings(g.SecondaryTypes), g.Date, g.Rating, g.Votes, nzStrings(g.Genres), mon); err != nil {
			return err
		}
	}
	// An artist with no standard album (only live records and compilations, say) simply has none. But an empty list
	// never removes the albums already known: a hiccup of the service looks the same, and they are kept until a real list says otherwise.
	if len(rgs) > 0 {
		rm, err := tx.Query(ctx, `DELETE FROM library_albums a WHERE a.artist_id=$1 AND NOT (a.mbid = ANY($2))
			AND NOT EXISTS (SELECT 1 FROM library_track_files f WHERE f.album_id = a.id) RETURNING a.id`, id, mbids)
		if err != nil {
			return err
		}
		for rm.Next() {
			var gone int64
			if err := rm.Scan(&gone); err != nil {
				rm.Close()
				return err
			}
			removed = append(removed, gone)
		}
		rm.Close()
		if err := rm.Err(); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE library_artists SET cover_mbid = COALESCE((SELECT mbid FROM library_albums WHERE artist_id=$1
		ORDER BY (release_date IS NULL OR release_date > current_date), release_date DESC, id LIMIT 1), '') WHERE id=$1`, id); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	d.removeAlbumCovers(removed)
	d.ensureAlbumCovers(id) // like Lidarr: covers are fetched when an artist is added or refreshed, never on request
	return nil
}

// ---- tracklists, read the first time they are needed ----

var trackLocks sync.Map // album id -> *sync.Mutex

// ensureTracks reads and stores the tracklist of an album unless that is done. An album with no release on
// MusicBrainz is marked done with no tracks. Files already found for the album are linked to their tracks.
func (d *discoverAPI) ensureTracks(ctx context.Context, albumID int64) error {
	mu, _ := trackLocks.LoadOrStore(albumID, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	defer mu.(*sync.Mutex).Unlock()
	var mbid string
	var artistID int64
	var done bool
	if err := d.db.QueryRow(ctx, `SELECT mbid, artist_id, tracks_fetched FROM library_albums WHERE id=$1`, albumID).Scan(&mbid, &artistID, &done); err != nil {
		return err
	}
	if done {
		return nil
	}
	tracks, err := d.mb.Tracklist(ctx, mbid)
	if err != nil && !errors.Is(err, musicbrainz.ErrNotFound) {
		return err
	}
	tx, err := d.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var total int64
	for _, t := range tracks {
		total += int64(t.DurationMs)
		if _, err := tx.Exec(ctx, `INSERT INTO library_tracks(album_id, artist_id, mbid, disc, number, title, duration_ms) VALUES($1,$2,$3,$4,$5,$6,$7)
			ON CONFLICT (album_id, disc, number) DO UPDATE SET mbid=EXCLUDED.mbid, title=EXCLUDED.title, duration_ms=EXCLUDED.duration_ms`,
			albumID, artistID, t.MBID, t.Disc, t.Number, t.Title, t.DurationMs); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE library_track_files f SET track_id = t.id FROM library_tracks t
		WHERE f.album_id=$1 AND t.album_id=f.album_id AND t.disc=f.disc AND t.number=f.number`, albumID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE library_albums SET tracks_fetched=true, duration_ms=$2 WHERE id=$1`, albumID, total); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// musicBackfillAsync makes backfillTracks run in the background; the tests turn it off to run it in line.
var musicBackfillAsync = true

// backfillTracks reads the tracklists of the albums of an artist that have files, one request pair at a time
// (MusicBrainz allows one request a second), so progress can count the tracks. Errors are only logged.
func (d *discoverAPI) backfillTracks(artistID int64) {
	run := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		rows, err := d.db.Query(ctx, `SELECT a.id FROM library_albums a WHERE a.artist_id=$1 AND NOT a.tracks_fetched
			AND EXISTS(SELECT 1 FROM library_track_files f WHERE f.album_id=a.id) ORDER BY a.release_date DESC NULLS LAST, a.id`, artistID)
		if err != nil {
			return
		}
		var ids []int64
		for rows.Next() {
			var id int64
			if rows.Scan(&id) == nil {
				ids = append(ids, id)
			}
		}
		rows.Close()
		for _, id := range ids {
			if err := d.ensureTracks(ctx, id); err != nil {
				d.log.Warn("library: could not read a tracklist", "album", id, "err", err)
				if ctx.Err() != nil {
					return
				}
			}
		}
	}
	if musicBackfillAsync {
		go run()
	} else {
		run()
	}
}

// ---- monitoring (Lidarr's "Monitor" choices) ----

var monitorAlbumModes = map[string]bool{"all": true, "future": true, "missing": true, "existing": true, "latest": true, "first": true, "none": true}

// applyAlbumMonitoring sets which albums of an artist are monitored, the way Lidarr's Monitor choices do. "none"
// unmonitors the artist; every other choice monitors it.
func (d *discoverAPI) applyAlbumMonitoring(ctx context.Context, id int64, mode string) error {
	if !monitorAlbumModes[mode] {
		return errors.New("unknown monitoring option")
	}
	has := `EXISTS(SELECT 1 FROM library_track_files f WHERE f.album_id=a.id)`
	var cond string
	switch mode {
	case "all":
		cond = `true`
	case "future":
		cond = `(a.release_date IS NULL OR a.release_date >= current_date)`
	case "missing":
		cond = `NOT ` + has
	case "existing":
		cond = has
	case "latest":
		cond = `a.id = (SELECT p.id FROM library_albums p WHERE p.artist_id=a.artist_id ORDER BY (p.release_date IS NULL OR p.release_date > current_date),
			CASE WHEN p.release_date <= current_date THEN current_date - p.release_date ELSE p.release_date - current_date END, p.id LIMIT 1)`
	case "first":
		cond = `a.id = (SELECT p.id FROM library_albums p WHERE p.artist_id=a.artist_id ORDER BY p.release_date NULLS LAST, p.id LIMIT 1)`
	case "none":
		cond = `false`
	}
	tx, err := d.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `UPDATE library_albums a SET monitored = (`+cond+`) WHERE a.artist_id=$1`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE library_artists SET monitored=$2 WHERE id=$1`, id, mode != "none"); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ---- track numbers and formats in file names ----

var audioFormats = map[string]string{".flac": "FLAC", ".mp3": "MP3", ".m4a": "AAC", ".aac": "AAC", ".ogg": "OGG Vorbis", ".oga": "OGG Vorbis",
	".opus": "Opus", ".wav": "WAV", ".wma": "WMA", ".ape": "APE", ".alac": "ALAC", ".wv": "WavPack", ".aiff": "AIFF", ".aif": "AIFF"}

var audioRank = map[string]int{"FLAC": 90, "ALAC": 85, "WAV": 80, "AIFF": 80, "APE": 75, "WavPack": 75, "Opus": 60, "OGG Vorbis": 55, "AAC": 50, "MP3": 50, "WMA": 40}

func audioQuality(name string) (string, bool) {
	q, ok := audioFormats[strings.ToLower(filepath.Ext(name))]
	return q, ok
}

var (
	reDiscTrack   = regexp.MustCompile(`(?i)^(?:cd|disc|disk|d)\s?(\d{1,2})[-._ ]+(\d{1,3})(?:\D|$)`)
	reDiscDashNum = regexp.MustCompile(`^(\d{1,2})[-.](\d{1,3})(?:\D|$)`)
	reThreeDigits = regexp.MustCompile(`^([1-9])(\d{2})(?:\D|$)`)
	reTrackOnly   = regexp.MustCompile(`^(\d{1,3})(?:\D|$)`)
	reArtistAlbum = regexp.MustCompile(`^.+? - (\d{1,3}) - `) // Lidarr's own names: "Artist - Album - 01 - Title"
	reDiscDir     = regexp.MustCompile(`(?i)^(?:cd|disc|disk)\s*[-_. ]?\s*(\d{1,2})(?:\D.*)?$`)
)

// parseTrackNumber finds the disc and track number a file name starts with: "01 - Title", "1-05 Title", "CD2-03",
// "101 Title" (disc 1, track 1). dirDisc is the disc a "CD 2" folder gives, or -1.
func parseTrackNumber(name string, dirDisc int) (disc, number int, ok bool) {
	name = strings.TrimSpace(strings.TrimSuffix(name, filepath.Ext(name)))
	if m := reDiscTrack.FindStringSubmatch(name); m != nil {
		disc, _ = strconv.Atoi(m[1])
		number, _ = strconv.Atoi(m[2])
		return disc, number, number > 0
	}
	if m := reDiscDashNum.FindStringSubmatch(name); m != nil {
		disc, _ = strconv.Atoi(m[1])
		number, _ = strconv.Atoi(m[2])
		return disc, number, disc > 0 && number > 0
	}
	if dirDisc < 0 {
		if m := reThreeDigits.FindStringSubmatch(name); m != nil {
			disc, _ = strconv.Atoi(m[1])
			number, _ = strconv.Atoi(m[2])
			return disc, number, number > 0
		}
	}
	if m := reTrackOnly.FindStringSubmatch(name); m != nil {
		number, _ = strconv.Atoi(m[1])
		disc = 1
		if dirDisc > 0 {
			disc = dirDisc
		}
		return disc, number, number > 0
	}
	// "Artist - Album - 01 - Title", the name Castrarium gives a file when it renames it
	if m := reArtistAlbum.FindStringSubmatch(name); m != nil {
		number, _ = strconv.Atoi(m[1])
		disc = 1
		if dirDisc > 0 {
			disc = dirDisc
		}
		return disc, number, number > 0
	}
	return 0, 0, false
}

func discOfDir(name string) int {
	if m := reDiscDir.FindStringSubmatch(name); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return -1
}

type foundTrackFile struct {
	Rel         string
	AlbumFolder string
	Disc        int
	Number      int
	Size        int64
	Quality     string
}

// findTrackFiles walks dir (a real path inside a root folder) for an artist's audio files. A file counts when it is
// inside an album folder (dir/<Album>/[CD 1/]<NN Title>.<ext>) and its name starts with a track number. Links are
// not followed and not listed, and folders that start with a dot are skipped.
func findTrackFiles(dir string) ([]foundTrackFile, error) {
	var out []foundTrackFile
	err := filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			if p == dir {
				return err
			}
			return nil
		}
		if e.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if e.IsDir() {
			if p != dir && strings.HasPrefix(e.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		q, ok := audioQuality(e.Name())
		if !ok {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return nil
		}
		parts := strings.Split(filepath.ToSlash(rel), "/")
		if len(parts) < 2 {
			return nil // loose in the artist's folder: no album to put it in
		}
		dirDisc := -1
		for _, mid := range parts[1 : len(parts)-1] {
			if n := discOfDir(mid); n > 0 {
				dirDisc = n
			}
		}
		disc, number, ok := parseTrackNumber(e.Name(), dirDisc)
		if !ok {
			return nil
		}
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		out = append(out, foundTrackFile{Rel: filepath.ToSlash(rel), AlbumFolder: parts[0], Disc: disc, Number: number, Size: info.Size(), Quality: q})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Rel < out[j].Rel })
	return out, err
}

// ---- matching album folders to albums ----

var (
	reTrailingBrackets = regexp.MustCompile(`\s*[\[(][^\])]*[\])]\s*$`)
	reLeadingYear      = regexp.MustCompile(`^[\[(]?((?:19|20)\d{2})(?:-\d{2}(?:-\d{2})?)?[\])]?\s*[-._ ]+\s*`)
	reYear             = regexp.MustCompile(`\b((?:19|20)\d{2})\b`)
	reMBIDSuffix       = regexp.MustCompile(`(?i)\s*[\[(]\s*(` + `[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}` + `)\s*[\])]\s*$`)
	reNonAlnum         = regexp.MustCompile(`[^\p{L}\p{N}]+`)
)

// normText lowercases a title and keeps only its letters and digits, single-spaced.
func normText(s string) string {
	return strings.TrimSpace(reNonAlnum.ReplaceAllString(strings.ToLower(s), " "))
}

// stripMBID takes a trailing "(<musicbrainz id>)" off a folder name.
func stripMBID(name string) (clean, mbid string) {
	if m := reMBIDSuffix.FindStringSubmatch(name); m != nil {
		return strings.TrimSpace(reMBIDSuffix.ReplaceAllString(name, "")), strings.ToLower(m[1])
	}
	return strings.TrimSpace(name), ""
}

// albumFolderTitle reduces an album folder name to its title and the year it names: "Ghost Stories [2014-05-19]"
// and "2014 - Ghost Stories (FLAC)" both give "Ghost Stories", 2014. A leading "Artist - " is dropped.
func albumFolderTitle(folder, artist string) (title string, year int) {
	s := strings.TrimSpace(folder)
	for {
		m := reTrailingBrackets.FindString(s)
		if m == "" {
			break
		}
		if y := reYear.FindString(m); y != "" && year == 0 {
			year, _ = strconv.Atoi(y)
		}
		s = strings.TrimSpace(strings.TrimSuffix(s, m))
	}
	if m := reLeadingYear.FindStringSubmatch(s); m != nil {
		year, _ = strconv.Atoi(m[1])
		s = strings.TrimSpace(strings.TrimPrefix(s, m[0]))
	}
	if na := normText(artist); na != "" {
		for _, sep := range []string{" - ", " – ", " — "} {
			if i := strings.Index(s, sep); i > 0 && normText(s[:i]) == na {
				s = strings.TrimSpace(s[i+len(sep):])
				break
			}
		}
	}
	return s, year
}

type albumRef struct {
	ID    int64
	Title string
	Year  int
}

// matchAlbum picks the album a folder holds: the same title wins, then a title that starts with or holds the
// folder's (or the other way round); a year that agrees breaks ties. It returns 0 when nothing fits.
func matchAlbum(folder, artist string, albums []albumRef) int64 {
	title, year := albumFolderTitle(folder, artist)
	if id := matchAlbumTitle(normText(title), year, albums); id != 0 {
		return id
	}
	// "1999" or "2001 A Space Odyssey": the folder name as it is may be the title
	return matchAlbumTitle(normText(folder), year, albums)
}

func matchAlbumTitle(nt string, year int, albums []albumRef) int64 {
	if nt == "" {
		return 0
	}
	var best int64
	bestScore, bestGap := 0, 0
	for _, a := range albums {
		na := normText(a.Title)
		score := 0
		switch {
		case na == nt:
			score = 4
		case len(nt) >= 4 && (strings.HasPrefix(na, nt+" ") || strings.HasPrefix(nt, na+" ")):
			score = 2
		case len(nt) >= 4 && len(na) >= 4 && (strings.Contains(" "+na+" ", " "+nt+" ") || strings.Contains(" "+nt+" ", " "+na+" ")):
			score = 1
		}
		if score == 0 {
			continue
		}
		if year > 0 && a.Year == year {
			score += 2
		}
		gap := len(na) - len(nt)
		if gap < 0 {
			gap = -gap
		}
		if score > bestScore || (score == bestScore && gap < bestGap) {
			best, bestScore, bestGap = a.ID, score, gap
		}
	}
	return best
}

// artistFolderName is the folder Castrarium would give an artist in a root folder: its name.
func artistFolderName(name string) string { return folderName(name, 0) }

// scanArtist reads the artist's folder and makes library_track_files match it. An artist without a path looks in
// its root folder for "<Name>" (or "<Name> (<musicbrainz id>)") and uses it when it is there; nothing is ever
// created on disk. Files are linked to the tracks of their album when the tracklist is already stored.
func (d *discoverAPI) scanArtist(ctx context.Context, id int64) error {
	var path *string
	var rootID *int64
	var name string
	if err := d.db.QueryRow(ctx, `SELECT path, root_folder_id, name FROM library_artists WHERE id=$1`, id).Scan(&path, &rootID, &name); err != nil {
		return err
	}
	roots, err := d.musicRoots(ctx)
	if err != nil {
		return err
	}
	if path == nil && rootID != nil {
		for _, r := range roots {
			if r.ID != *rootID {
				continue
			}
			entries, _ := os.ReadDir(r.Path)
			for _, en := range entries {
				if !en.IsDir() || strings.HasPrefix(en.Name(), ".") {
					continue
				}
				clean, _ := stripMBID(en.Name())
				if normText(clean) != normText(artistFolderName(name)) && normText(clean) != normText(name) {
					continue
				}
				cand := filepath.Join(r.Path, en.Name())
				if real, _, err := safeDirIn(roots, cand); err == nil && real != "" {
					var used bool
					if err := d.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM library_artists WHERE path=$1 AND id<>$2)`, cand, id).Scan(&used); err == nil && !used {
						if _, err := d.db.Exec(ctx, `UPDATE library_artists SET path=$2 WHERE id=$1`, id, cand); err == nil {
							path = &cand
						}
					}
				}
				break
			}
		}
	}
	var files []foundTrackFile
	if path != nil {
		real, _, err := safeDirIn(roots, *path)
		switch {
		case err == nil:
			if files, err = findTrackFiles(real); err != nil {
				return err
			}
		case errors.Is(err, os.ErrNotExist) || errors.Is(err, fs.ErrNotExist):
			// the folder is gone: the artist has no files
		default:
			return err
		}
	}
	rows, err := d.db.Query(ctx, `SELECT id, title, COALESCE(EXTRACT(year FROM release_date)::int, 0) FROM library_albums WHERE artist_id=$1`, id)
	if err != nil {
		return err
	}
	var albums []albumRef
	for rows.Next() {
		var a albumRef
		if err := rows.Scan(&a.ID, &a.Title, &a.Year); err != nil {
			rows.Close()
			return err
		}
		albums = append(albums, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	byFolder := map[string]int64{}
	tx, err := d.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	rels := []string{}
	for _, f := range files {
		aid, seen := byFolder[f.AlbumFolder]
		if !seen {
			aid = matchAlbum(f.AlbumFolder, name, albums)
			byFolder[f.AlbumFolder] = aid
		}
		if aid == 0 {
			continue
		}
		rels = append(rels, f.Rel)
		if _, err := tx.Exec(ctx, `INSERT INTO library_track_files(artist_id, album_id, track_id, disc, number, relative_path, size, quality)
			VALUES($1,$2,(SELECT t.id FROM library_tracks t WHERE t.album_id=$2 AND t.disc=$3 AND t.number=$4),$3,$4,$5,$6,$7)
			ON CONFLICT (artist_id, relative_path) DO UPDATE SET album_id=EXCLUDED.album_id, track_id=EXCLUDED.track_id, disc=EXCLUDED.disc,
			  number=EXCLUDED.number, size=EXCLUDED.size, quality=EXCLUDED.quality`,
			id, aid, f.Disc, f.Number, f.Rel, f.Size, f.Quality); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM library_track_files WHERE artist_id=$1 AND NOT (relative_path = ANY($2))`, id, rels); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE library_artists SET last_scan_at=now() WHERE id=$1`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
