// Parts of this file are a translation of Lidarr (GPL-3.0), https://github.com/Lidarr/Lidarr:
// src/NzbDrone.Core/RootFolders/RootFolderService.cs (GetUnmappedFolders: the folders of a root folder that no
// artist uses) and src/NzbDrone.Core/MetadataSource/SkyHook/SkyHookProxy.cs (looking an artist up by its
// MusicBrainz id or by name). See THIRD_PARTY_LICENSES/lidarr/NOTICE.md.

package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"castrarium/internal/musicbrainz"

	"github.com/jackc/pgx/v5"
)

// mappedMusicPaths is the set of folders a library artist already uses.
func (d *discoverAPI) mappedMusicPaths(ctx context.Context) (map[string]bool, error) {
	rows, err := d.db.Query(ctx, `SELECT path FROM library_artists WHERE path IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out[filepath.Clean(p)] = true
	}
	return out, rows.Err()
}

func (lm *libraryMusic) importFolders(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	roots, err := lm.d.musicRoots(ctx)
	if err != nil {
		lm.d.dbFail(w, err, "retrieve the root folders")
		return
	}
	mapped, err := lm.d.mappedMusicPaths(ctx)
	if err != nil {
		lm.d.dbFail(w, err, "retrieve the root folders")
		return
	}
	out := []map[string]any{}
	for _, root := range roots {
		e := map[string]any{"id": root.ID, "path": root.Path, "label": root.Label, "mediaType": "music", "accessible": true,
			"freeSpace": movieLibFreeSpace(root.Path), "unmappedFolders": 0}
		if names, err := unmappedFolders(root.Path, mapped); err != nil {
			e["accessible"] = false
		} else {
			e["unmappedFolders"] = len(names)
		}
		out = append(out, e)
	}
	writeJSON(w, http.StatusOK, out)
}

func (lm *libraryMusic) rootByID(w http.ResponseWriter, r *http.Request, id int64) ([]rootRow, *rootRow) {
	roots, err := lm.d.musicRoots(r.Context())
	if err != nil {
		lm.d.dbFail(w, err, "retrieve the root folder")
		return nil, nil
	}
	for i := range roots {
		if roots[i].ID == id {
			return roots, &roots[i]
		}
	}
	writeErr(w, http.StatusNotFound, "Root folder not found.")
	return nil, nil
}

// folderTerm is what a folder name says about the artist: its name, and a MusicBrainz id when it ends with one.
func folderTerm(name string) map[string]any {
	clean, mbid := stripMBID(name)
	return map[string]any{"title": clean, "mbid": mbid}
}

// importList is every unmapped folder of a root folder, by name only: no scan and no MusicBrainz call. Library Import
// shows it at once and looks the folders up one at a time (importFolderLookup).
func (lm *libraryMusic) importList(w http.ResponseWriter, r *http.Request) {
	rootID, ok := pathInt(w, r, "rootFolderId")
	if !ok {
		return
	}
	_, root := lm.rootByID(w, r, rootID)
	if root == nil {
		return
	}
	mapped, err := lm.d.mappedMusicPaths(r.Context())
	if err != nil {
		lm.d.dbFail(w, err, "retrieve the root folder")
		return
	}
	names, err := unmappedFolders(root.Path, mapped)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "The root folder cannot be read.")
		return
	}
	dups := duplicateFolders(names)
	queued := lm.queuedPaths(r.Context())
	list := make([]map[string]any, 0, len(names))
	for _, name := range names {
		row := map[string]any{"folderName": name, "path": filepath.Join(root.Path, name), "parsed": folderTerm(name)}
		if first, ok := dups[name]; ok {
			row["duplicateOf"] = first
		}
		if q, ok := queued[filepath.Join(root.Path, name)]; ok {
			row["queue"] = q
		}
		list = append(list, row)
	}
	writeJSON(w, http.StatusOK, map[string]any{"total": len(list), "results": list, "looseFiles": looseAudioFiles(root.Path)})
}

// ---- looking folders up on MusicBrainz ----

type artistCandidate struct {
	MBID           string `json:"mbid"`
	Name           string `json:"name"`
	Disambiguation string `json:"disambiguation"`
	ArtistType     string `json:"artistType"`
	Country        string `json:"country"`
	BeginYear      int    `json:"beginYear"`
	Score          int    `json:"score"`
	FromTags       bool   `json:"fromTags,omitempty"` // the files name this artist; MusicBrainz could not confirm it
	InLibrary      bool   `json:"inLibrary"`
	Cover          string `json:"cover"` // a server-made address for the artist's cover (see library_music_coverproxy.go)
}

func candidateOf(a musicbrainz.Artist) artistCandidate {
	score := a.Score
	if score == 0 {
		score = 100
	}
	return artistCandidate{MBID: a.MBID, Name: a.Name, Disambiguation: a.Disambiguation, ArtistType: a.Type, Country: a.Country, BeginYear: a.BeginYear, Score: score}
}

// artistCandidates finds up to five artists for what a folder name or a search box says: by MusicBrainz id, else by name.
func (d *discoverAPI) artistCandidates(ctx context.Context, term, mbid string) ([]artistCandidate, error) {
	if mbid != "" {
		a, err := d.mb.Artist(ctx, mbid)
		if err == nil {
			c := candidateOf(a)
			c.Cover = d.coverProxyURL(c.MBID)
			return []artistCandidate{c}, nil
		}
		if !errors.Is(err, musicbrainz.ErrNotFound) {
			return nil, err
		}
	}
	if strings.TrimSpace(term) == "" {
		return []artistCandidate{}, nil
	}
	found, err := d.mb.SearchArtists(ctx, term)
	if err != nil {
		return nil, err
	}
	if len(found) > 5 {
		found = found[:5]
	}
	out := make([]artistCandidate, 0, len(found))
	for _, a := range found {
		c := candidateOf(a)
		c.Cover = d.coverProxyURL(c.MBID)
		out = append(out, c)
	}
	return out, nil
}

// bestArtist picks the candidate whose name is the folder's. nil when none is.
func bestArtist(term string, c []artistCandidate) *artistCandidate {
	nt := normText(term)
	for i := range c {
		if normText(c[i].Name) == nt && !c[i].InLibrary {
			return &c[i]
		}
	}
	for i := range c {
		if normText(c[i].Name) == nt {
			return &c[i]
		}
	}
	// A near miss ("Nonexistent Qzx Band" against "NonExistent") is not picked for the user; they choose from the list.
	return nil
}

// markArtistsInLibrary sets InLibrary on the candidates whose MusicBrainz id is already a library artist.
func (d *discoverAPI) markArtistsInLibrary(ctx context.Context, c []artistCandidate) {
	if len(c) == 0 {
		return
	}
	ids := make([]string, 0, len(c))
	for _, x := range c {
		ids = append(ids, x.MBID)
	}
	rows, err := d.db.Query(ctx, `SELECT mbid FROM library_artists WHERE mbid = ANY($1)`, ids)
	if err != nil {
		return
	}
	defer rows.Close()
	have := map[string]bool{}
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			have[id] = true
		}
	}
	for i := range c {
		c[i].InLibrary = have[c[i].MBID]
	}
}

// scanMusicFolder reads an artist folder's audio files from their names: the best format found, their total size,
// how many there are and how many album folders they sit in.
func scanMusicFolder(roots []rootRow, path string) (quality string, size int64, count, albums int, ok bool) {
	real, _, err := safeDirIn(roots, path)
	if err != nil {
		return "", 0, 0, 0, false
	}
	files, err := findTrackFiles(real)
	if err != nil {
		return "", 0, 0, 0, false
	}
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
	return quality, size, len(files), len(seen), true
}

// importFolderLookup is GET /api/v1/libraryimport/music/folders/{rootFolderId}/lookup?name=<folder>: one folder of a
// root folder, scanned (quality, size, audio files) and looked up on MusicBrainz. "Find Artist" and "Search N Folders" call it.
func (lm *libraryMusic) importFolderLookup(w http.ResponseWriter, r *http.Request) {
	rootID, ok := pathInt(w, r, "rootFolderId")
	if !ok {
		return
	}
	name := r.URL.Query().Get("name")
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		writeErr(w, http.StatusBadRequest, "Give the name of a folder directly inside the root folder.")
		return
	}
	ctx := r.Context()
	roots, root := lm.rootByID(w, r, rootID)
	if root == nil {
		return
	}
	path := filepath.Join(root.Path, name)
	if _, _, err := safeDirIn(roots, path); err != nil {
		writeErr(w, http.StatusNotFound, "The folder does not exist.")
		return
	}
	term, mbid := stripMBID(name)
	o := map[string]any{"folderName": name, "path": path, "parsed": folderTerm(name), "quality": "Unknown", "size": int64(0), "fileCount": 0, "albumCount": 0}
	real, _, _ := safeDirIn(roots, path)
	files, _ := findTrackFiles(real)
	o["quality"], o["size"], o["fileCount"], o["albumCount"] = summariseTracks(files)
	kind := folderKind(real, files)
	o["kind"] = kind
	if kind != kindArtist {
		o["candidates"], o["selected"], o["message"] = []artistCandidate{}, nil, notArtistMessage[kind]
		writeJSON(w, http.StatusOK, o)
		return
	}
	// The tags come first: most tagged files name their artist by MusicBrainz id, which needs no search by name.
	tags := readFolderTags(real, files)
	useID := mbid
	if useID == "" && tags != nil {
		useID = tags.MBID
	}
	o["tagged"] = tags
	c, err := lm.d.artistCandidates(ctx, term, useID)
	if err != nil {
		lm.d.log.Warn("library import: musicbrainz lookup failed", "folder", name, "err", err)
		o["problem"] = mbProblem(err)
		c = []artistCandidate{}
		if tags != nil && useID == tags.MBID {
			// MusicBrainz cannot confirm it now, but the files name this artist: offer that, marked as from the tags.
			n := tags.Name
			if n == "" {
				n = term
			}
			c = []artistCandidate{{MBID: tags.MBID, Name: n, Score: 100, FromTags: true}}
		}
	}
	lm.d.markArtistsInLibrary(ctx, c)
	var sel *artistCandidate
	if tags != nil {
		for i := range c {
			if c[i].MBID == tags.MBID {
				sel = &c[i]
			}
		}
	}
	if sel == nil {
		sel = bestArtist(term, c)
	}
	o["candidates"] = c
	o["selected"] = sel
	writeJSON(w, http.StatusOK, o)
}

// importLookup is GET /api/v1/libraryimport/music/lookup?term=: what Library Import's search box asks when a folder
// has no match or the wrong one. The term is an artist name, "mbid:<id>" or a MusicBrainz id.
func (lm *libraryMusic) importLookup(w http.ResponseWriter, r *http.Request) {
	term := strings.TrimSpace(r.URL.Query().Get("term"))
	if term == "" || len(term) > 200 {
		writeErr(w, http.StatusBadRequest, "Enter an artist name or mbid:<id>.")
		return
	}
	mbid := ""
	if id := strings.TrimSpace(strings.TrimPrefix(strings.ToLower(term), "mbid:")); musicbrainz.IsMBID(id) {
		mbid = id
	}
	c, err := lm.d.artistCandidates(r.Context(), term, mbid)
	if err != nil {
		lm.d.log.Warn("library import: musicbrainz search failed", "err", err)
		writeErr(w, http.StatusBadGateway, mbProblem(err).Message)
		return
	}
	lm.d.markArtistsInLibrary(r.Context(), c)
	writeJSON(w, http.StatusOK, c)
}

// ---- importing ----

type artistImportItem struct {
	Path             string `json:"path"`
	MBID             string `json:"mbid"`
	Monitor          string `json:"monitor"`          // one of the Monitor choices; "all" when absent
	MonitorNewAlbums string `json:"monitorNewAlbums"` // "all" when absent
}

// Each artist reads its albums from MusicBrainz, which allows one request a second, so a call imports few of them.
const maxMusicImportItems = 10

func (lm *libraryMusic) importArtists(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var in []artistImportItem
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if len(in) == 0 || len(in) > maxMusicImportItems {
		writeErr(w, http.StatusBadRequest, "Send between 1 and "+strconv.Itoa(maxMusicImportItems)+" artists.")
		return
	}
	ctx := r.Context()
	roots, err := lm.d.musicRoots(ctx)
	if err != nil {
		lm.d.dbFail(w, err, "import the artists")
		return
	}
	results := make([]map[string]any, 0, len(in))
	for _, it := range in {
		it.MBID = strings.ToLower(it.MBID)
		res := map[string]any{"path": it.Path, "mbid": it.MBID}
		code, msg, id := lm.importOne(ctx, roots, it)
		res["status"] = code
		if id > 0 {
			res["id"] = id
		}
		if msg != "" {
			res["error"] = msg
		}
		results = append(results, res)
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

// importOne makes one library artist from an existing folder. It moves and renames nothing.
func (lm *libraryMusic) importOne(ctx context.Context, roots []rootRow, it artistImportItem) (int, string, int64) {
	var k musicbrainz.Kind
	return lm.importOneK(ctx, roots, it, &k)
}

// importOneKind is importOne that also says which kind of MusicBrainz failure (if any) made it fail.
func (lm *libraryMusic) importOneKind(ctx context.Context, roots []rootRow, it artistImportItem) (int, string, int64, musicbrainz.Kind) {
	var k musicbrainz.Kind
	code, msg, id := lm.importOneK(ctx, roots, it, &k)
	return code, msg, id, k
}

func (lm *libraryMusic) importOneK(ctx context.Context, roots []rootRow, it artistImportItem, kind *musicbrainz.Kind) (int, string, int64) {
	d := lm.d
	if !musicbrainz.IsMBID(it.MBID) {
		return http.StatusBadRequest, "A MusicBrainz id is required.", 0
	}
	mode := nonEmpty(it.Monitor, "all")
	if !monitorAlbumModes[mode] {
		return http.StatusBadRequest, "That is not a monitoring option.", 0
	}
	newAlbums := nonEmpty(it.MonitorNewAlbums, "all")
	if newAlbums != "all" && newAlbums != "none" {
		return http.StatusBadRequest, "monitorNewAlbums must be all or none.", 0
	}
	_, root, err := safeDirIn(roots, it.Path)
	switch {
	case errors.Is(err, errOutsideRoot):
		return http.StatusBadRequest, "The folder is not inside a music root folder.", 0
	case os.IsNotExist(err):
		return http.StatusNotFound, "The folder does not exist.", 0
	case err != nil:
		return http.StatusBadRequest, "The folder cannot be read.", 0
	}
	path := filepath.Clean(it.Path)
	finish := func(id int64, rgs []musicbrainz.ReleaseGroup, haveAlbums bool) (int, string, int64) {
		if _, err := d.db.Exec(ctx, `UPDATE library_artists SET monitor_new_albums=$2 WHERE id=$1`, id, newAlbums); err != nil {
			return http.StatusInternalServerError, "Unable to import the artist.", 0
		}
		if haveAlbums {
			if err := d.storeAlbums(ctx, id, rgs); err != nil {
				d.log.Warn("library: could not store albums during import", "artist", id, "err", err)
			}
		}
		if err := d.scanArtist(ctx, id); err != nil {
			d.log.Warn("library: scan after import failed", "artist", id, "err", err)
		}
		if err := d.applyAlbumMonitoring(ctx, id, mode); err != nil {
			d.log.Warn("library: monitoring after import failed", "artist", id, "err", err)
		}
		d.backfillTracks(id)
		return http.StatusCreated, "", id
	}
	var existing int64
	var existingPath *string
	switch err := d.db.QueryRow(ctx, `SELECT id, path FROM library_artists WHERE mbid=$1`, it.MBID).Scan(&existing, &existingPath); {
	case err == nil && existingPath == nil:
		tag, err := d.db.Exec(ctx, `UPDATE library_artists SET root_folder_id=$2, path=$3 WHERE id=$1 AND path IS NULL`, existing, root.ID, path)
		if isPathTaken(err) {
			return http.StatusConflict, "Another artist already uses this folder.", 0
		}
		if err != nil || tag.RowsAffected() == 0 {
			return http.StatusInternalServerError, "Unable to import the artist.", 0
		}
		return finish(existing, nil, false)
	case err == nil:
		return http.StatusConflict, "This artist is already in the library at " + *existingPath + ".", 0
	case !errors.Is(err, pgx.ErrNoRows):
		return http.StatusInternalServerError, "Unable to import the artist.", 0
	}
	var taken bool
	if err := d.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM library_artists WHERE path=$1)`, path).Scan(&taken); err != nil {
		return http.StatusInternalServerError, "Unable to import the artist.", 0
	}
	if taken {
		return http.StatusConflict, "Another artist already uses this folder.", 0
	}
	// A folder whose own file tags name this artist does not have to wait for MusicBrainz: it is imported from the tags
	// (when MusicBrainz is failing now, or just failed) and the worker reads the details later.
	var tags *folderTags
	if real, _, err := safeDirIn(roots, it.Path); err == nil {
		if files, _ := findTrackFiles(real); len(files) > 0 {
			if t := readFolderTags(real, files); t != nil && t.MBID == it.MBID {
				tags = t
			}
		}
	}
	fromTags := func(cause error) (int, string, int64) {
		id, err := lm.importFromTags(ctx, root.ID, path, filepath.Base(path), tags, cause, newAlbums, mode != "none")
		switch {
		case errors.Is(err, errPathTaken):
			return http.StatusConflict, "This artist or folder is already in the library.", 0
		case err != nil:
			d.log.Warn("library: import from tags failed", "err", err)
			return http.StatusInternalServerError, "Unable to import the artist.", 0
		case id == 0:
			return http.StatusConflict, "This artist or folder is already in the library.", 0
		}
		return finish(id, nil, false)
	}
	if tags != nil && lm.down.active() {
		return fromTags(nil)
	}
	a, rgs, err := d.artistDetails(ctx, it.MBID)
	switch {
	case errors.Is(err, musicbrainz.ErrNotFound):
		return http.StatusNotFound, "MusicBrainz does not know this artist.", 0
	case err != nil:
		d.log.Warn("library: musicbrainz lookup failed during import", "mbid", it.MBID, "err", err)
		if k := musicbrainz.KindOf(err); k != "" {
			*kind = k
			lm.down.mark()
			if tags != nil {
				return fromTags(err)
			}
		}
		if p := mbProblem(err); p != nil {
			return http.StatusBadGateway, p.Message, 0
		}
		return http.StatusBadGateway, "Unable to retrieve the artist from MusicBrainz.", 0
	}
	id, created, err := d.insertArtist(ctx, a, "import", &root.ID, &path, mode != "none", newAlbums)
	switch {
	case errors.Is(err, errPathTaken):
		return http.StatusConflict, "This artist or folder is already in the library.", 0
	case err != nil:
		d.log.Warn("library: import failed", "err", err)
		return http.StatusInternalServerError, "Unable to import the artist.", 0
	case !created:
		return http.StatusConflict, "This artist or folder is already in the library.", 0
	}
	return finish(id, rgs, true)
}
