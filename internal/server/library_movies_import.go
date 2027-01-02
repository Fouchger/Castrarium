// Parts of this file are a translation of Radarr (GPL-3.0), https://github.com/Radarr/Radarr:
// src/NzbDrone.Core/RootFolders/RootFolderService.cs (GetUnmappedFolders: the folders of a root folder that no
// movie uses) and src/NzbDrone.Core/MetadataSource/SkyHook/SkyHookProxy.cs (SearchForNewMovie: looking a movie up
// by the id or the title and year in its folder name). See THIRD_PARTY_LICENSES/radarr/NOTICE.md.

package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"castrarium/internal/tmdb"

	"github.com/jackc/pgx/v5"
)

// ---- unmapped folders ----

// mappedPaths is the set of folders a library movie already uses.
func (d *discoverAPI) mappedPaths(ctx context.Context) (map[string]bool, error) {
	rows, err := d.db.Query(ctx, `SELECT path FROM library_movies WHERE path IS NOT NULL`)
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

// unmappedFolders lists the immediate sub-folders of a root folder that no library movie uses, by name.
func unmappedFolders(root string, mapped map[string]bool) ([]string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		n := e.Name()
		if !e.IsDir() || strings.HasPrefix(n, ".") || specialFolders[strings.ToLower(n)] || mapped[filepath.Clean(filepath.Join(root, n))] {
			continue
		}
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out, nil
}

func (lm *libraryMovies) importFolders(w http.ResponseWriter, r *http.Request) {
	if mt := r.URL.Query().Get("mediaType"); mt != "" && mt != "movie" {
		writeErr(w, http.StatusBadRequest, "Only movie root folders are supported here.")
		return
	}
	ctx := r.Context()
	roots, err := lm.d.movieRoots(ctx)
	if err != nil {
		lm.d.dbFail(w, err, "retrieve the root folders")
		return
	}
	mapped, err := lm.d.mappedPaths(ctx)
	if err != nil {
		lm.d.dbFail(w, err, "retrieve the root folders")
		return
	}
	out := []map[string]any{}
	for _, root := range roots {
		e := map[string]any{"id": root.ID, "path": root.Path, "label": root.Label, "mediaType": "movie", "accessible": true,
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

// ---- looking folders up on TMDB ----

type movieCandidate struct {
	TmdbID     int64  `json:"tmdbId"`
	Title      string `json:"title"`
	Year       int    `json:"year"`
	PosterPath string `json:"posterPath"`
	Overview   string `json:"overview"`
	InLibrary  bool   `json:"inLibrary"`
}

func squashTitle(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

type tmdbResult struct {
	ID          int64   `json:"id"`
	Title       string  `json:"title"`
	ReleaseDate string  `json:"release_date"`
	PosterPath  *string `json:"poster_path"`
	Overview    string  `json:"overview"`
}

func (t tmdbResult) candidate() movieCandidate {
	c := movieCandidate{TmdbID: t.ID, Title: t.Title, Overview: t.Overview}
	if d := parseDay(t.ReleaseDate); d != nil {
		c.Year = d.Year()
	}
	if t.PosterPath != nil {
		c.PosterPath = *t.PosterPath
	}
	return c
}

// candidates finds up to five movies for what a folder name says: by its TMDB id, then its IMDb id, then the
// title and year. TMDB's answers are cached, so scrolling back through a big root folder costs nothing.
func (d *discoverAPI) candidates(ctx context.Context, t movieTerm, lang string) ([]movieCandidate, error) {
	if t.TmdbID > 0 {
		if m, err := d.movieDetailsIn(ctx, t.TmdbID, lang, false); err == nil {
			return []movieCandidate{{TmdbID: m.TmdbID, Title: m.Title, Year: m.Year, PosterPath: m.Poster, Overview: m.Overview}}, nil
		} else if !errors.Is(err, tmdb.ErrNotFound) {
			return nil, err
		}
	}
	var results []tmdbResult
	if t.ImdbID != "" {
		b, err := d.fetch(ctx, "/find/"+t.ImdbID, url.Values{"external_source": {"imdb_id"}, "language": {lang}}, tmdbStaticTTL)
		if err != nil && !errors.Is(err, tmdb.ErrNotFound) {
			return nil, err
		}
		var f struct {
			Movies []tmdbResult `json:"movie_results"`
		}
		if err == nil && json.Unmarshal(b, &f) == nil {
			results = f.Movies
		}
	}
	if len(results) == 0 && t.Title != "" {
		search := func(year int) ([]tmdbResult, error) {
			q := url.Values{"query": {t.Title}, "include_adult": {"false"}, "language": {lang}, "page": {"1"}}
			if year > 0 {
				q.Set("year", strconv.Itoa(year))
			}
			b, err := d.fetch(ctx, "/search/movie", q, tmdbStaticTTL)
			if err != nil {
				return nil, err
			}
			var s struct {
				Results []tmdbResult `json:"results"`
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

// bestCandidate picks the candidate to preselect: the one the folder named by id, or the one whose title matches
// and whose year agrees (a year apart is allowed); nil when nothing is that sure.
func bestCandidate(t movieTerm, c []movieCandidate) *movieCandidate {
	if len(c) == 0 {
		return nil
	}
	if t.TmdbID > 0 || t.ImdbID != "" {
		return &c[0]
	}
	nt := squashTitle(t.Title)
	for i := range c {
		diff := c[i].Year - t.Year
		if t.Year == 0 || c[i].Year == 0 || diff >= -1 && diff <= 1 {
			if squashTitle(c[i].Title) == nt {
				return &c[i]
			}
		}
	}
	return nil
}

// ---- the list for one root folder ----

func (lm *libraryMovies) importList(w http.ResponseWriter, r *http.Request) {
	rootID, ok := pathInt(w, r, "rootFolderId")
	if !ok {
		return
	}
	ctx, q := r.Context(), r.URL.Query()
	roots, err := lm.d.movieRoots(ctx)
	if err != nil {
		lm.d.dbFail(w, err, "retrieve the root folder")
		return
	}
	var root *rootRow
	for i := range roots {
		if roots[i].ID == rootID {
			root = &roots[i]
		}
	}
	if root == nil {
		writeErr(w, http.StatusNotFound, "Root folder not found.")
		return
	}
	page, _ := strconv.Atoi(q.Get("page"))
	size, _ := strconv.Atoi(q.Get("pageSize"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 25
	}
	mapped, err := lm.d.mappedPaths(ctx)
	if err != nil {
		lm.d.dbFail(w, err, "retrieve the root folder")
		return
	}
	names, err := unmappedFolders(root.Path, mapped)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "The root folder cannot be read.")
		return
	}
	// lookup=false: every folder, by name only, with no scan and no TMDB call. Library Import shows this at once and
	// then looks the folders up one at a time (importFolderLookup), as Sonarr's and Radarr's import pages do.
	if q.Get("lookup") == "false" {
		list := make([]map[string]any, 0, len(names))
		for _, name := range names {
			list = append(list, map[string]any{"folderName": name, "path": filepath.Join(root.Path, name), "parsed": parseMovieTerm(name)})
		}
		writeJSON(w, http.StatusOK, map[string]any{"total": len(list), "results": list})
		return
	}
	total := len(names)
	lo := min((page-1)*size, total)
	hi := min(lo+size, total)
	names = names[lo:hi]

	type item struct {
		out map[string]any
		c   []movieCandidate
	}
	items := make([]item, len(names))
	lookupFailed := false
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for i, name := range names {
		path := filepath.Join(root.Path, name)
		term := parseMovieTerm(name)
		o := map[string]any{"folderName": name, "path": path, "parsed": term, "quality": "Unknown", "size": int64(0), "fileCount": 0}
		items[i] = item{out: o}
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, path string, term movieTerm) {
			defer func() { <-sem; wg.Done() }()
			o := items[i].out
			if q, sz, n, ok := scanFolderFiles(roots, path); ok {
				o["quality"], o["size"], o["fileCount"] = q, sz, n
			}
			c, err := lm.d.candidates(ctx, term, queryLanguage(r))
			if err != nil {
				mu.Lock()
				lookupFailed = true
				mu.Unlock()
			}
			items[i].c = c
		}(i, path, term)
	}
	wg.Wait()
	// Which candidates are in the library already.
	var all []int64
	for _, it := range items {
		for _, c := range it.c {
			all = append(all, c.TmdbID)
		}
	}
	have := map[int64]bool{}
	if len(all) > 0 {
		if rows, err := lm.d.db.Query(ctx, `SELECT tmdb_id FROM library_movies WHERE tmdb_id = ANY($1)`, all); err == nil {
			for rows.Next() {
				var id int64
				if rows.Scan(&id) == nil {
					have[id] = true
				}
			}
			rows.Close()
		}
	}
	results := make([]map[string]any, 0, len(items))
	for i, it := range items {
		for j := range it.c {
			it.c[j].InLibrary = have[it.c[j].TmdbID]
		}
		cands := it.c
		if cands == nil {
			cands = []movieCandidate{}
		}
		it.out["candidates"] = cands
		it.out["selected"] = bestCandidate(parseMovieTerm(names[i]), cands)
		results = append(results, it.out)
	}
	pages := (total + size - 1) / size
	writeJSON(w, http.StatusOK, map[string]any{
		"pageInfo":     map[string]int{"page": page, "pages": pages, "pageSize": size, "results": total},
		"results":      results,
		"lookupFailed": lookupFailed,
	})
}

// ---- importing ----

type importItem struct {
	Path      string `json:"path"`
	TmdbID    int64  `json:"tmdbId"`
	Monitored *bool  `json:"monitored"` // older callers: true or false
	Monitor   string `json:"monitor"`   // Radarr's choices: movieOnly, movieAndCollection or none; wins over monitored
	// QualityProfileID is the profile to set; the kind's default when absent.
	QualityProfileID int64 `json:"qualityProfileId"`
	// MinimumAvailability is Library Import's default for the movie: announced (when absent), inCinemas or released.
	MinimumAvailability string `json:"minimumAvailability"`
}

// Radarr's Monitor choices for a movie added by import (NzbDrone.Core/Movies/MonitoringOptions.cs, MonitorTypes).
var movieMonitorModes = map[string]bool{"movieOnly": true, "movieAndCollection": true, "none": true}

// monitorMode is the Monitor choice of an item; without one, monitored decides (absent or true is Movie Only).
func (it importItem) monitorMode() string {
	switch {
	case it.Monitor != "":
		return it.Monitor
	case it.Monitored != nil && !*it.Monitored:
		return "none"
	}
	return "movieOnly"
}

const maxImportItems = 200

func (lm *libraryMovies) importMovies(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var in []importItem
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if len(in) == 0 || len(in) > maxImportItems {
		writeErr(w, http.StatusBadRequest, "Send between 1 and "+strconv.Itoa(maxImportItems)+" movies.")
		return
	}
	ctx := r.Context()
	roots, err := lm.d.movieRoots(ctx)
	if err != nil {
		lm.d.dbFail(w, err, "import the movies")
		return
	}
	results := make([]map[string]any, 0, len(in))
	for _, it := range in {
		res := map[string]any{"path": it.Path, "tmdbId": it.TmdbID}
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

// importOne makes one library movie from an existing folder. It moves and renames nothing.
func (lm *libraryMovies) importOne(ctx context.Context, roots []rootRow, it importItem) (int, string, int64) {
	d := lm.d
	if it.TmdbID <= 0 {
		return http.StatusBadRequest, "A TMDB id is required.", 0
	}
	mode := it.monitorMode()
	if !movieMonitorModes[mode] {
		return http.StatusBadRequest, "That is not a monitoring option.", 0
	}
	if it.MinimumAvailability != "" && !movieAvailability[it.MinimumAvailability] {
		return http.StatusBadRequest, "That is not a minimum availability.", 0
	}
	if msg, err := d.checkProfile(ctx, "movie", it.QualityProfileID); err != nil {
		return http.StatusInternalServerError, "Unable to import the movie.", 0
	} else if msg != "" {
		return http.StatusBadRequest, msg, 0
	}
	real, root, err := safeDirIn(roots, it.Path)
	switch {
	case errors.Is(err, errOutsideRoot):
		return http.StatusBadRequest, "The folder is not inside a movie root folder.", 0
	case os.IsNotExist(err):
		return http.StatusNotFound, "The folder does not exist.", 0
	case err != nil:
		return http.StatusBadRequest, "The folder cannot be read.", 0
	}
	_ = real
	path := filepath.Clean(it.Path)
	monitored := mode != "none"
	collection := mode == "movieAndCollection" // kept for a movie that belongs to a collection
	// A movie that was requested is already in the library without a folder: the import gives it the folder it found.
	var existing int64
	var existingPath *string
	switch err := d.db.QueryRow(ctx, `SELECT id, path FROM library_movies WHERE tmdb_id=$1`, it.TmdbID).Scan(&existing, &existingPath); {
	case err == nil && existingPath == nil:
		tag, err := d.db.Exec(ctx, `UPDATE library_movies SET root_folder_id=$2, path=$3, monitored=$4,
			collection_monitored = ($5 AND collection_tmdb_id IS NOT NULL) WHERE id=$1 AND path IS NULL`, existing, root.ID, path, monitored, collection)
		if isPathTaken(err) {
			return http.StatusConflict, "Another movie already uses this folder.", 0
		}
		if err != nil || tag.RowsAffected() == 0 {
			return http.StatusInternalServerError, "Unable to import the movie.", 0
		}
		if it.QualityProfileID > 0 {
			_, _ = d.db.Exec(ctx, `UPDATE library_movies SET profile_id=$2 WHERE id=$1`, existing, it.QualityProfileID)
		}
		if it.MinimumAvailability != "" {
			_, _ = d.db.Exec(ctx, `UPDATE library_movies SET minimum_availability=$2 WHERE id=$1`, existing, it.MinimumAvailability)
		}
		if err := d.scanMovie(ctx, existing); err != nil {
			d.log.Warn("library: scan after import failed", "movie", existing, "err", err)
		}
		return http.StatusCreated, "", existing
	case err == nil:
		return http.StatusConflict, "This movie is already in the library at " + *existingPath + ".", 0
	case !errors.Is(err, pgx.ErrNoRows):
		return http.StatusInternalServerError, "Unable to import the movie.", 0
	}
	var taken bool
	if err := d.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM library_movies WHERE path=$1)`, path).Scan(&taken); err != nil {
		return http.StatusInternalServerError, "Unable to import the movie.", 0
	}
	if taken {
		return http.StatusConflict, "Another movie already uses this folder.", 0
	}
	m, err := d.movieDetails(ctx, it.TmdbID, false)
	switch {
	case errors.Is(err, tmdb.ErrNotFound):
		return http.StatusNotFound, "TMDB does not know this movie.", 0
	case err != nil:
		d.log.Warn("library: tmdb lookup failed during import", "tmdbId", it.TmdbID, "err", err)
		return http.StatusBadGateway, "Unable to retrieve the movie from TMDB.", 0
	}
	id, created, err := d.insertMovie(ctx, m, "import", &root.ID, &path, monitored)
	switch {
	case errors.Is(err, errPathTaken):
		return http.StatusConflict, "This movie or folder is already in the library.", 0
	case err != nil:
		d.log.Warn("library: import failed", "err", err)
		return http.StatusInternalServerError, "Unable to import the movie.", 0
	case !created:
		return http.StatusConflict, "This movie or folder is already in the library.", 0
	}
	if it.QualityProfileID > 0 {
		_, _ = d.db.Exec(ctx, `UPDATE library_movies SET profile_id=$2 WHERE id=$1`, id, it.QualityProfileID)
	}
	if it.MinimumAvailability != "" {
		_, _ = d.db.Exec(ctx, `UPDATE library_movies SET minimum_availability=$2 WHERE id=$1`, id, it.MinimumAvailability)
	}
	if collection && m.CollID != nil {
		if _, err := d.db.Exec(ctx, `UPDATE library_movies SET collection_monitored=true WHERE id=$1`, id); err != nil {
			d.log.Warn("library: collection monitoring after import failed", "movie", id, "err", err)
		}
	}
	if err := d.scanMovie(ctx, id); err != nil {
		d.log.Warn("library: scan after import failed", "movie", id, "err", err)
	}
	return http.StatusCreated, "", id
}

// importLookup is GET /api/v1/libraryimport/lookup?term=: what Library Import's search box asks when a folder has no
// match or the wrong one. The term is a title (with an optional year), "tmdb:123" or an IMDb id like tt0133093.
func (lm *libraryMovies) importLookup(w http.ResponseWriter, r *http.Request) {
	term := strings.TrimSpace(r.URL.Query().Get("term"))
	if term == "" || len(term) > 200 {
		writeErr(w, http.StatusBadRequest, "Enter a title, an IMDb id or tmdb:<id>.")
		return
	}
	cands, err := lm.d.candidates(r.Context(), parseMovieTerm(strings.Replace(term, "tmdb:", "tmdb", 1)), queryLanguage(r))
	if err != nil {
		writeErr(w, http.StatusBadGateway, "TMDB could not be reached.")
		return
	}
	if cands == nil {
		cands = []movieCandidate{}
	}
	lm.d.markInLibrary(r.Context(), cands)
	writeJSON(w, http.StatusOK, cands)
}

// scanFolderFiles reads a movie folder's video files: the best quality found, their total size and how many there are.
func scanFolderFiles(roots []rootRow, path string) (quality string, size int64, count int, ok bool) {
	real, _, err := safeDirIn(roots, path)
	if err != nil {
		return "", 0, 0, false
	}
	files, err := findVideoFiles(real)
	if err != nil {
		return "", 0, 0, false
	}
	quality = "Unknown"
	rank := -1
	for _, f := range files {
		size += f.Size
		if rk := qualityRank(f.Q); rk > rank {
			quality, rank = f.Q.Quality, rk
		}
	}
	return quality, size, len(files), true
}

// importFolderLookup is GET /api/v1/libraryimport/folders/{rootFolderId}/lookup?name=<folder>: one folder of a root
// folder, scanned (quality, size) and looked up on TMDB. Library Import's "Find Movie" and "Search N Folders" call it.
func (lm *libraryMovies) importFolderLookup(w http.ResponseWriter, r *http.Request) {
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
	roots, err := lm.d.movieRoots(ctx)
	if err != nil {
		lm.d.dbFail(w, err, "retrieve the root folder")
		return
	}
	var root *rootRow
	for i := range roots {
		if roots[i].ID == rootID {
			root = &roots[i]
		}
	}
	if root == nil {
		writeErr(w, http.StatusNotFound, "Root folder not found.")
		return
	}
	path := filepath.Join(root.Path, name)
	if _, _, err := safeDirIn(roots, path); err != nil {
		writeErr(w, http.StatusNotFound, "The folder does not exist.")
		return
	}
	term := parseMovieTerm(name)
	o := map[string]any{"folderName": name, "path": path, "parsed": term, "quality": "Unknown", "size": int64(0), "fileCount": 0}
	if q, sz, n, ok := scanFolderFiles(roots, path); ok {
		o["quality"], o["size"], o["fileCount"] = q, sz, n
	}
	c, err := lm.d.candidates(ctx, term, queryLanguage(r))
	if err != nil {
		writeErr(w, http.StatusBadGateway, "TMDB could not be reached.")
		return
	}
	if c == nil {
		c = []movieCandidate{}
	}
	lm.d.markInLibrary(ctx, c)
	o["candidates"] = c
	o["selected"] = bestCandidate(term, c)
	writeJSON(w, http.StatusOK, o)
}

var languagePattern = regexp.MustCompile(`^[a-z]{2}(-[A-Z]{2})?$`)

// queryLanguage is the metadata language Library Import asks TMDB for (?language=fr, de-DE ...); English when absent or invalid.
func queryLanguage(r *http.Request) string {
	if l := r.URL.Query().Get("language"); languagePattern.MatchString(l) {
		return l
	}
	return "en"
}

// markInLibrary sets InLibrary on the candidates whose TMDB id is already a library movie (imported or requested).
func (d *discoverAPI) markInLibrary(ctx context.Context, c []movieCandidate) {
	if len(c) == 0 {
		return
	}
	ids := make([]int64, 0, len(c))
	for _, x := range c {
		ids = append(ids, x.TmdbID)
	}
	rows, err := d.db.Query(ctx, `SELECT tmdb_id FROM library_movies WHERE tmdb_id = ANY($1)`, ids)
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
