// Parts of this file are a translation of Sonarr (GPL-3.0), https://github.com/Sonarr/Sonarr:
// src/NzbDrone.Core/RootFolders/RootFolderService.cs (GetUnmappedFolders: the folders of a root folder that no
// series uses) and src/NzbDrone.Core/MetadataSource/SkyHook/SkyHookProxy.cs (looking a series up by the id or the
// title and year in its folder name). See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.

package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"castrarium/internal/tmdb"

	"github.com/jackc/pgx/v5"
)

// mappedSeriesPaths is the set of folders a library series already uses.
func (d *discoverAPI) mappedSeriesPaths(ctx context.Context) (map[string]bool, error) {
	rows, err := d.db.Query(ctx, `SELECT path FROM library_series WHERE path IS NOT NULL`)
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

func (ls *librarySeries) importFolders(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	roots, err := ls.d.tvRoots(ctx)
	if err != nil {
		ls.d.dbFail(w, err, "retrieve the root folders")
		return
	}
	mapped, err := ls.d.mappedSeriesPaths(ctx)
	if err != nil {
		ls.d.dbFail(w, err, "retrieve the root folders")
		return
	}
	out := []map[string]any{}
	for _, root := range roots {
		e := map[string]any{"id": root.ID, "path": root.Path, "label": root.Label, "mediaType": "tv", "accessible": true,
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

func (ls *librarySeries) rootByID(w http.ResponseWriter, r *http.Request, id int64) ([]rootRow, *rootRow) {
	roots, err := ls.d.tvRoots(r.Context())
	if err != nil {
		ls.d.dbFail(w, err, "retrieve the root folder")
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

// importList is every unmapped folder of a root folder, by name only: no scan and no TMDB call. Library Import shows
// it at once and looks the folders up one at a time (importFolderLookup), as Sonarr's import page does.
func (ls *librarySeries) importList(w http.ResponseWriter, r *http.Request) {
	rootID, ok := pathInt(w, r, "rootFolderId")
	if !ok {
		return
	}
	_, root := ls.rootByID(w, r, rootID)
	if root == nil {
		return
	}
	mapped, err := ls.d.mappedSeriesPaths(r.Context())
	if err != nil {
		ls.d.dbFail(w, err, "retrieve the root folder")
		return
	}
	names, err := unmappedFolders(root.Path, mapped)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "The root folder cannot be read.")
		return
	}
	list := make([]map[string]any, 0, len(names))
	for _, name := range names {
		list = append(list, map[string]any{"folderName": name, "path": filepath.Join(root.Path, name), "parsed": parseMovieTerm(name)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"total": len(list), "results": list})
}

// ---- looking folders up on TMDB ----

type tmdbTVResult struct {
	ID           int64   `json:"id"`
	Name         string  `json:"name"`
	FirstAirDate string  `json:"first_air_date"`
	PosterPath   *string `json:"poster_path"`
	Overview     string  `json:"overview"`
}

func (t tmdbTVResult) candidate() movieCandidate {
	c := movieCandidate{TmdbID: t.ID, Title: t.Name, Overview: t.Overview}
	if d := parseDay(t.FirstAirDate); d != nil {
		c.Year = d.Year()
	}
	if t.PosterPath != nil {
		c.PosterPath = *t.PosterPath
	}
	return c
}

// seriesCandidates finds up to five series for what a folder name says: by its TMDB id, then its IMDb id, then the title and year.
func (d *discoverAPI) seriesCandidates(ctx context.Context, t movieTerm, lang string) ([]movieCandidate, error) {
	if t.TmdbID > 0 {
		if m, err := d.seriesDetails(ctx, t.TmdbID, lang, false, false); err == nil {
			return []movieCandidate{{TmdbID: m.TmdbID, Title: m.Title, Year: m.Year, PosterPath: m.Poster, Overview: m.Overview}}, nil
		} else if !errors.Is(err, tmdb.ErrNotFound) {
			return nil, err
		}
	}
	var results []tmdbTVResult
	if t.ImdbID != "" {
		b, err := d.fetch(ctx, "/find/"+t.ImdbID, url.Values{"external_source": {"imdb_id"}, "language": {lang}}, tmdbStaticTTL)
		if err != nil && !errors.Is(err, tmdb.ErrNotFound) {
			return nil, err
		}
		var f struct {
			TV []tmdbTVResult `json:"tv_results"`
		}
		if err == nil && json.Unmarshal(b, &f) == nil {
			results = f.TV
		}
	}
	if len(results) == 0 && t.Title != "" {
		search := func(year int) ([]tmdbTVResult, error) {
			q := url.Values{"query": {t.Title}, "include_adult": {"false"}, "language": {lang}, "page": {"1"}}
			if year > 0 {
				q.Set("first_air_date_year", strconv.Itoa(year))
			}
			b, err := d.fetch(ctx, "/search/tv", q, tmdbStaticTTL)
			if err != nil {
				return nil, err
			}
			var s struct {
				Results []tmdbTVResult `json:"results"`
			}
			if err := json.Unmarshal(b, &s); err != nil {
				return nil, err
			}
			return s.Results, nil
		}
		var err error
		if results, err = search(t.Year); err != nil {
			return nil, err
		}
		if len(results) == 0 && t.Year > 0 {
			if results, err = search(0); err != nil {
				return nil, err
			}
		}
	}
	if len(results) > 5 {
		results = results[:5]
	}
	out := make([]movieCandidate, 0, len(results))
	for _, r := range results {
		if r.ID > 0 {
			out = append(out, r.candidate())
		}
	}
	return out, nil
}

// markSeriesInLibrary sets InLibrary on the candidates whose TMDB id is already a library series.
func (d *discoverAPI) markSeriesInLibrary(ctx context.Context, c []movieCandidate) {
	if len(c) == 0 {
		return
	}
	ids := make([]int64, 0, len(c))
	for _, x := range c {
		ids = append(ids, x.TmdbID)
	}
	rows, err := d.db.Query(ctx, `SELECT tmdb_id FROM library_series WHERE tmdb_id = ANY($1)`, ids)
	if err != nil {
		return
	}
	defer rows.Close()
	have := map[int64]bool{}
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			have[id] = true
		}
	}
	for i := range c {
		c[i].InLibrary = have[c[i].TmdbID]
	}
}

// scanSeriesFolder reads a series folder's episode files: the best quality found, their total size, how many there
// are and how many seasons they cover.
func scanSeriesFolder(roots []rootRow, path string) (quality string, size int64, count, seasons int, ok bool) {
	real, _, err := safeDirIn(roots, path)
	if err != nil {
		return "", 0, 0, 0, false
	}
	files, err := findEpisodeFiles(real)
	if err != nil {
		return "", 0, 0, 0, false
	}
	quality = "Unknown"
	rank := -1
	seen := map[int]bool{}
	for _, f := range files {
		size += f.Size
		seen[f.Season] = true
		if rk := qualityRank(f.Q); rk > rank {
			quality, rank = f.Q.Quality, rk
		}
	}
	return quality, size, len(files), len(seen), true
}

// importFolderLookup is GET /api/v1/libraryimport/series/folders/{rootFolderId}/lookup?name=<folder>: one folder of a
// root folder, scanned (quality, size, episode files) and looked up on TMDB. "Find Series" and "Search N Folders" call it.
func (ls *librarySeries) importFolderLookup(w http.ResponseWriter, r *http.Request) {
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
	roots, root := ls.rootByID(w, r, rootID)
	if root == nil {
		return
	}
	path := filepath.Join(root.Path, name)
	if _, _, err := safeDirIn(roots, path); err != nil {
		writeErr(w, http.StatusNotFound, "The folder does not exist.")
		return
	}
	term := parseMovieTerm(name)
	o := map[string]any{"folderName": name, "path": path, "parsed": term, "quality": "Unknown", "size": int64(0), "fileCount": 0, "seasonCount": 0}
	if q, sz, n, sc, ok := scanSeriesFolder(roots, path); ok {
		o["quality"], o["size"], o["fileCount"], o["seasonCount"] = q, sz, n, sc
	}
	c, err := ls.d.seriesCandidates(ctx, term, queryLanguage(r))
	if err != nil {
		writeErr(w, http.StatusBadGateway, "TMDB could not be reached.")
		return
	}
	if c == nil {
		c = []movieCandidate{}
	}
	ls.d.markSeriesInLibrary(ctx, c)
	o["candidates"] = c
	o["selected"] = bestCandidate(term, c)
	writeJSON(w, http.StatusOK, o)
}

// importLookup is GET /api/v1/libraryimport/series/lookup?term=: what Library Import's search box asks when a folder
// has no match or the wrong one. The term is a title (with an optional year), "tmdb:123" or an IMDb id.
func (ls *librarySeries) importLookup(w http.ResponseWriter, r *http.Request) {
	term := strings.TrimSpace(r.URL.Query().Get("term"))
	if term == "" || len(term) > 200 {
		writeErr(w, http.StatusBadRequest, "Enter a title, an IMDb id or tmdb:<id>.")
		return
	}
	cands, err := ls.d.seriesCandidates(r.Context(), parseMovieTerm(strings.Replace(term, "tmdb:", "tmdb", 1)), queryLanguage(r))
	if err != nil {
		writeErr(w, http.StatusBadGateway, "TMDB could not be reached.")
		return
	}
	if cands == nil {
		cands = []movieCandidate{}
	}
	ls.d.markSeriesInLibrary(r.Context(), cands)
	writeJSON(w, http.StatusOK, cands)
}

// ---- importing ----

type seriesImportItem struct {
	Path         string `json:"path"`
	TmdbID       int64  `json:"tmdbId"`
	Monitor      string `json:"monitor"`      // one of the Monitor choices; "all" when absent
	SeasonFolder *bool  `json:"seasonFolder"` // true when absent
	SeriesType   string `json:"seriesType"`   // standard when absent
	Language     string `json:"language"`     // en when absent
	// QualityProfileID is the profile to set; the kind's default when absent.
	QualityProfileID int64 `json:"qualityProfileId"`
}

func (ls *librarySeries) importSeries(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var in []seriesImportItem
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if len(in) == 0 || len(in) > maxSeriesImportItems {
		writeErr(w, http.StatusBadRequest, "Send between 1 and "+strconv.Itoa(maxSeriesImportItems)+" series.")
		return
	}
	ctx := r.Context()
	roots, err := ls.d.tvRoots(ctx)
	if err != nil {
		ls.d.dbFail(w, err, "import the series")
		return
	}
	results := make([]map[string]any, 0, len(in))
	for _, it := range in {
		res := map[string]any{"path": it.Path, "tmdbId": it.TmdbID}
		code, msg, id := ls.importOne(ctx, roots, it)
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

// A series reads every season from TMDB, so a call imports fewer of them than movies.
const maxSeriesImportItems = 25

// importOne makes one library series from an existing folder. It moves and renames nothing.
func (ls *librarySeries) importOne(ctx context.Context, roots []rootRow, it seriesImportItem) (int, string, int64) {
	d := ls.d
	if it.TmdbID <= 0 {
		return http.StatusBadRequest, "A TMDB id is required.", 0
	}
	mode := nonEmpty(it.Monitor, "all")
	if !monitorModes[mode] {
		return http.StatusBadRequest, "That is not a monitoring option.", 0
	}
	stype := nonEmpty(it.SeriesType, "standard")
	if stype != "standard" && stype != "daily" && stype != "anime" {
		return http.StatusBadRequest, "The series type must be standard, daily or anime.", 0
	}
	lang := nonEmpty(it.Language, "en")
	if !reLangCode.MatchString(lang) {
		return http.StatusBadRequest, "That is not a language code.", 0
	}
	if msg, err := ls.d.checkProfile(ctx, "tv", it.QualityProfileID); err != nil {
		return http.StatusInternalServerError, "Unable to import the series.", 0
	} else if msg != "" {
		return http.StatusBadRequest, msg, 0
	}
	_, root, err := safeDirIn(roots, it.Path)
	switch {
	case errors.Is(err, errOutsideRoot):
		return http.StatusBadRequest, "The folder is not inside a series root folder.", 0
	case os.IsNotExist(err):
		return http.StatusNotFound, "The folder does not exist.", 0
	case err != nil:
		return http.StatusBadRequest, "The folder cannot be read.", 0
	}
	path := filepath.Clean(it.Path)
	seasonFolder := it.SeasonFolder == nil || *it.SeasonFolder
	finish := func(id int64, m seriesMeta) (int, string, int64) {
		if _, err := d.db.Exec(ctx, `UPDATE library_series SET season_folder=$2, series_type=$3, language=$4 WHERE id=$1`, id, seasonFolder, stype, lang); err != nil {
			return http.StatusInternalServerError, "Unable to import the series.", 0
		}
		if it.QualityProfileID > 0 {
			_, _ = d.db.Exec(ctx, `UPDATE library_series SET profile_id=$2 WHERE id=$1`, id, it.QualityProfileID)
		}
		if m.HaveSeasons {
			if err := d.storeEpisodes(ctx, id, m); err != nil {
				d.log.Warn("library: could not store episodes during import", "series", id, "err", err)
			}
		}
		if err := d.scanSeries(ctx, id); err != nil {
			d.log.Warn("library: scan after import failed", "series", id, "err", err)
		}
		if err := d.applyMonitoring(ctx, id, mode); err != nil {
			d.log.Warn("library: monitoring after import failed", "series", id, "err", err)
		}
		return http.StatusCreated, "", id
	}
	// A series that was requested is already in the library without a folder: the import gives it the folder it found.
	var existing int64
	var existingPath *string
	switch err := d.db.QueryRow(ctx, `SELECT id, path FROM library_series WHERE tmdb_id=$1`, it.TmdbID).Scan(&existing, &existingPath); {
	case err == nil && existingPath == nil:
		tag, err := d.db.Exec(ctx, `UPDATE library_series SET root_folder_id=$2, path=$3 WHERE id=$1 AND path IS NULL`, existing, root.ID, path)
		if isPathTaken(err) {
			return http.StatusConflict, "Another series already uses this folder.", 0
		}
		if err != nil || tag.RowsAffected() == 0 {
			return http.StatusInternalServerError, "Unable to import the series.", 0
		}
		// Its episodes may be missing (the read from TMDB failed when the request was picked up): read them now.
		var have int
		_ = d.db.QueryRow(ctx, `SELECT count(*) FROM library_episodes WHERE series_id=$1`, existing).Scan(&have)
		var meta seriesMeta
		if have == 0 {
			if m, err := d.seriesDetails(ctx, it.TmdbID, lang, true, false); err == nil {
				meta = m
			} else {
				d.log.Warn("library: could not read the episodes of a requested series", "tmdbId", it.TmdbID, "err", err)
			}
		}
		return finish(existing, meta)
	case err == nil:
		return http.StatusConflict, "This series is already in the library at " + *existingPath + ".", 0
	case !errors.Is(err, pgx.ErrNoRows):
		return http.StatusInternalServerError, "Unable to import the series.", 0
	}
	var taken bool
	if err := d.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM library_series WHERE path=$1)`, path).Scan(&taken); err != nil {
		return http.StatusInternalServerError, "Unable to import the series.", 0
	}
	if taken {
		return http.StatusConflict, "Another series already uses this folder.", 0
	}
	m, err := d.seriesDetails(ctx, it.TmdbID, lang, true, false)
	switch {
	case errors.Is(err, tmdb.ErrNotFound):
		return http.StatusNotFound, "TMDB does not know this series.", 0
	case err != nil:
		d.log.Warn("library: tmdb lookup failed during import", "tmdbId", it.TmdbID, "err", err)
		return http.StatusBadGateway, "Unable to retrieve the series from TMDB.", 0
	}
	id, created, err := d.insertSeries(ctx, m, "import", &root.ID, &path, mode != "none", lang)
	switch {
	case errors.Is(err, errPathTaken):
		return http.StatusConflict, "This series or folder is already in the library.", 0
	case err != nil:
		d.log.Warn("library: import failed", "err", err)
		return http.StatusInternalServerError, "Unable to import the series.", 0
	case !created:
		return http.StatusConflict, "This series or folder is already in the library.", 0
	}
	return finish(id, m)
}
