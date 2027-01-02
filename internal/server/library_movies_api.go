package server

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"castrarium/internal/auth"
)

// The movie library: Castrarium's own list of movies, read from the movie root folders and from approved
// requests. Library only: nothing here downloads, searches indexers or talks to a Radarr.

type libraryMovies struct {
	d *discoverAPI

	mu      sync.Mutex
	refresh refreshState
}

type refreshState struct {
	Running    bool       `json:"running"`
	Total      int        `json:"total"`
	Done       int        `json:"done"`
	Errors     int        `json:"errors"`
	StartedAt  *time.Time `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt"`
}

// movieBackfillDelay is how long after start the one-time fill of the newer movie details waits.
var movieBackfillDelay = 2 * time.Minute

func newLibraryMovies(d *discoverAPI) *libraryMovies {
	lm := &libraryMovies{d: d}
	go lm.backfillDetails(movieBackfillDelay)
	return lm
}

// backfillDetails refreshes the movies added before migration 0023 (they have no original title, rating or popularity yet)
// once, shortly after start, so the Movies page has those columns without anyone pressing Update All. A movie TMDB cannot
// answer for is tried again at the next start only.
func (lm *libraryMovies) backfillDetails(delay time.Duration) {
	time.Sleep(delay)
	if lm.d == nil || lm.d.db == nil {
		return
	}
	var n int
	if err := lm.d.db.QueryRow(context.Background(), `SELECT count(*) FROM library_movies WHERE original_title=$1`, "").Scan(&n); err != nil || n == 0 {
		return
	}
	lm.mu.Lock()
	if lm.refresh.Running {
		lm.mu.Unlock()
		return
	}
	now := time.Now()
	lm.refresh = refreshState{Running: true, StartedAt: &now}
	lm.mu.Unlock()
	lm.d.log.Info("library: filling in movie details", "movies", n)
	lm.runRefresh()
}

func (lm *libraryMovies) routes(mux *http.ServeMux) {
	// Reading needs any signed-in user; changing things needs ManageSettings (Admin has every permission).
	read := func(f http.HandlerFunc) http.Handler { return need(f) }
	write := func(f http.HandlerFunc) http.Handler { return need(f, auth.ManageSettings) }
	mux.Handle("GET /api/v1/library/movies", read(lm.list))
	mux.Handle("GET /api/v1/library/movies/lookup", read(lm.lookup))
	mux.Handle("GET /api/v1/library/movies/refresh/status", read(lm.refreshStatus))
	mux.Handle("POST /api/v1/library/movies/refresh", write(lm.refreshAll))
	mux.Handle("GET /api/v1/library/movies/{id}", read(lm.get))
	mux.Handle("PUT /api/v1/library/movies/{id}", write(lm.update))
	mux.Handle("DELETE /api/v1/library/movies/{id}", write(lm.remove))
	mux.Handle("POST /api/v1/library/movies/{id}/refresh", write(lm.refreshOne))
	mux.Handle("POST /api/v1/library/movies/{id}/files/delete", write(lm.filesDelete))
	mux.Handle("GET /api/v1/library/movies/{id}/rename", read(lm.renamePreview))
	mux.Handle("POST /api/v1/library/movies/{id}/rename", write(lm.renameApply))

	mux.Handle("GET /api/v1/libraryimport/folders", read(lm.importFolders))
	mux.Handle("GET /api/v1/libraryimport/folders/{rootFolderId}/movies", write(lm.importList))
	mux.Handle("POST /api/v1/libraryimport/movies", write(lm.importMovies))
	mux.Handle("GET /api/v1/libraryimport/lookup", write(lm.importLookup))
	mux.Handle("GET /api/v1/libraryimport/folders/{rootFolderId}/lookup", write(lm.importFolderLookup))
}

// ---- SQL ----

// requestedSQL is true for a movie somebody asked for (an approved or completed request) and for one made from a request.
const requestedSQL = `(m.source = 'request' OR EXISTS (SELECT 1 FROM media_requests r WHERE r.media_type='movie' AND r.tmdb_id = m.tmdb_id AND r.status IN (2,5)))`

const movieSelect = `SELECT m.id, m.tmdb_id, m.imdb_id, m.title, m.year, m.overview, m.runtime, m.certification, m.genres, m.studio,
	m.original_language, m.collection_tmdb_id, m.collection_name, m.poster_path, m.backdrop_path, m.monitored, m.root_folder_id, m.path,
	m.source, m.added_at, m.release_date, m.digital_release, m.physical_release, m.rating::float8, m.popularity, m.original_title, COALESCE(fs.n,0), COALESCE(fs.sz,0), ` + requestedSQL + `, COALESCE(m.profile_id,0), COALESCE(qp.name,''), m.minimum_availability, m.tags
	FROM library_movies m LEFT JOIN (SELECT movie_id, count(*) n, sum(size) sz FROM library_movie_files GROUP BY movie_id) fs ON fs.movie_id = m.id
	LEFT JOIN quality_profiles qp ON qp.id = m.profile_id`

type movieRow struct {
	ID, TMDB         int64
	Imdb, Title      string
	Year, Runtime    int
	Overview, Cert   string
	Genres           []string
	Studio, Lang     string
	CollID           *int64
	CollName         string
	Poster, Backdrop string
	Monitored        bool
	RootID           *int64
	Path             *string
	Source           string
	Added            time.Time
	Release          *time.Time
	Digital          *time.Time
	Physical         *time.Time
	Rating           *float64
	Popularity       *float64
	OrigTitle        string
	Files            int64
	Size             int64
	Requested        bool
	ProfileID        int64
	ProfileName      string
	MinAvail         string
	Tags             []string
	Quality          string
	RequestCount     int
	RequestBy        []string
	FileList         []map[string]any
	RequestDetail    []map[string]any
}

type pgRows interface {
	Scan(dest ...any) error
}

func scanMovieRow(r pgRows) (movieRow, error) {
	var m movieRow
	err := r.Scan(&m.ID, &m.TMDB, &m.Imdb, &m.Title, &m.Year, &m.Overview, &m.Runtime, &m.Cert, &m.Genres, &m.Studio, &m.Lang,
		&m.CollID, &m.CollName, &m.Poster, &m.Backdrop, &m.Monitored, &m.RootID, &m.Path, &m.Source, &m.Added, &m.Release, &m.Digital, &m.Physical, &m.Rating, &m.Popularity, &m.OrigTitle,
		&m.Files, &m.Size, &m.Requested, &m.ProfileID, &m.ProfileName, &m.MinAvail, &m.Tags)
	return m, err
}

func (m movieRow) status() string {
	switch {
	case m.Files > 0:
		return "downloaded"
	case m.Requested:
		return "requested"
	}
	return "missing"
}

func (m movieRow) json() map[string]any {
	var coll any
	if m.CollID != nil {
		coll = map[string]any{"tmdbId": *m.CollID, "name": m.CollName}
	}
	var rel any
	if m.Release != nil {
		rel = m.Release.Format("2006-01-02")
	}
	var quality any
	if m.Quality != "" {
		quality = m.Quality
	}
	by := m.RequestBy
	if by == nil {
		by = []string{}
	}
	o := map[string]any{"id": m.ID, "tmdbId": m.TMDB, "imdbId": m.Imdb, "title": m.Title, "year": m.Year, "overview": m.Overview,
		"runtime": m.Runtime, "certification": m.Cert, "genres": nzStrings(m.Genres), "studio": m.Studio, "originalLanguage": m.Lang,
		"collection": coll, "posterPath": m.Poster, "backdropPath": m.Backdrop, "monitored": m.Monitored, "rootFolderId": m.RootID,
		"path": m.Path, "source": m.Source, "status": m.status(), "sizeOnDisk": m.Size, "hasFile": m.Files > 0, "quality": quality,
		"addedAt": m.Added, "releaseDate": rel, "digitalRelease": day(m.Digital), "physicalRelease": day(m.Physical), "rating": m.Rating, "popularity": m.Popularity, "originalTitle": m.OrigTitle, "qualityProfileId": nilIfZero(m.ProfileID), "qualityProfileName": nilIfEmpty(m.ProfileName), "requested": map[string]any{"count": m.RequestCount, "by": by}}
	o["minimumAvailability"], o["tags"] = m.MinAvail, nzStrings(m.Tags)
	if m.FileList != nil {
		o["files"] = m.FileList
	}
	if m.RequestDetail != nil {
		o["requests"] = m.RequestDetail
	}
	return o
}

// decorate adds the best file quality and the requests to the rows (one query each, however many rows).
func (lm *libraryMovies) decorate(ctx context.Context, rows []*movieRow, detail bool) error {
	if len(rows) == 0 {
		return nil
	}
	ids, tmdbs := make([]int64, len(rows)), make([]int64, len(rows))
	byID, byTMDB := map[int64]*movieRow{}, map[int64]*movieRow{}
	for i, m := range rows {
		ids[i], tmdbs[i] = m.ID, m.TMDB
		byID[m.ID], byTMDB[m.TMDB] = m, m
		if detail {
			m.FileList, m.RequestDetail = []map[string]any{}, []map[string]any{}
		}
	}
	fr, err := lm.d.db.Query(ctx, `SELECT id, movie_id, relative_path, size, quality, resolution, source_tag, video_codec, audio_codec, languages, release_group, date_added
		FROM library_movie_files WHERE movie_id = ANY($1) ORDER BY movie_id, relative_path`, ids)
	if err != nil {
		return err
	}
	bestRank := map[int64]int{}
	for fr.Next() {
		var id, mid, size int64
		var rel, q, res, src, vc, ac, grp string
		var langs []string
		var added time.Time
		if err := fr.Scan(&id, &mid, &rel, &size, &q, &res, &src, &vc, &ac, &langs, &grp, &added); err != nil {
			fr.Close()
			return err
		}
		m := byID[mid]
		rk := qualityRank(fileQuality{Resolution: res, Source: src})
		if r, seen := bestRank[mid]; !seen || rk > r {
			bestRank[mid], m.Quality = rk, q
		}
		if detail {
			m.FileList = append(m.FileList, map[string]any{"id": id, "relativePath": rel, "size": size, "quality": q, "resolution": res,
				"source": src, "videoCodec": vc, "audioCodec": ac, "languages": nzStrings(langs), "releaseGroup": grp, "dateAdded": added})
		}
	}
	fr.Close()
	if err := fr.Err(); err != nil {
		return err
	}
	canNames := false
	if who := callerOf(ctx); who != nil {
		canNames = canViewAllRequests(who.User.Permissions)
	}
	rr, err := lm.d.db.Query(ctx, `SELECT r.id, r.tmdb_id, r.status, r.created_at, `+dispExpr("u")+`
		FROM media_requests r JOIN users u ON u.id = r.requested_by
		WHERE r.media_type='movie' AND r.tmdb_id = ANY($1) AND r.status IN (2,5) ORDER BY r.id`, tmdbs)
	if err != nil {
		return err
	}
	defer rr.Close()
	for rr.Next() {
		var id, tmdb int64
		var st int
		var created time.Time
		var who string
		if err := rr.Scan(&id, &tmdb, &st, &created, &who); err != nil {
			return err
		}
		m := byTMDB[tmdb]
		m.RequestCount++
		if canNames { // requesters' names are shown only to those who may see all requests
			m.RequestBy = append(m.RequestBy, who)
		}
		if detail {
			e := map[string]any{"id": id, "status": st, "createdAt": created}
			if canNames {
				e["requestedBy"] = who
			}
			m.RequestDetail = append(m.RequestDetail, e)
		}
	}
	return rr.Err()
}

// ---- list ----

var movieSortSQL = map[string]string{
	"title": "m.sort_title", "added": "m.added_at", "year": "m.year", "size": "COALESCE(fs.sz,0)", "release": "m.release_date", "qualityProfile": "lower(qp.name)",
}

func (lm *libraryMovies) list(w http.ResponseWriter, r *http.Request) {
	ctx, q := r.Context(), r.URL.Query()
	lm.d.ensureRequestedMovies(ctx)
	page, _ := strconv.Atoi(q.Get("page"))
	size, _ := strconv.Atoi(q.Get("pageSize"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 200 {
		size = 50
	}
	var where []string
	var args []any
	switch q.Get("filter") {
	case "monitored":
		where = append(where, "m.monitored")
	case "unmonitored":
		where = append(where, "NOT m.monitored")
	case "missing":
		where = append(where, "COALESCE(fs.n,0) = 0 AND m.monitored")
	case "downloaded":
		where = append(where, "COALESCE(fs.n,0) > 0")
	case "requested":
		where = append(where, "COALESCE(fs.n,0) = 0 AND "+requestedSQL)
	}
	if s := strings.TrimSpace(q.Get("q")); s != "" {
		args = append(args, "%"+strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)+"%")
		where = append(where, "m.title ILIKE $"+strconv.Itoa(len(args)))
	}
	cond := ""
	if len(where) > 0 {
		cond = " WHERE " + strings.Join(where, " AND ")
	}
	col, ok := movieSortSQL[q.Get("sort")]
	if !ok {
		col = movieSortSQL["title"]
	}
	dir := "ASC"
	if strings.EqualFold(q.Get("dir"), "desc") {
		dir = "DESC"
	}
	var total int64
	if err := lm.d.db.QueryRow(ctx, `SELECT count(*) FROM library_movies m LEFT JOIN (SELECT movie_id, count(*) n, sum(size) sz FROM library_movie_files GROUP BY movie_id) fs ON fs.movie_id = m.id`+cond, args...).Scan(&total); err != nil {
		lm.d.dbFail(w, err, "retrieve the movies")
		return
	}
	args = append(args, size, (page-1)*size)
	rows, err := lm.d.db.Query(ctx, movieSelect+cond+` ORDER BY `+col+` `+dir+` NULLS LAST, m.id LIMIT $`+strconv.Itoa(len(args)-1)+` OFFSET $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		lm.d.dbFail(w, err, "retrieve the movies")
		return
	}
	var list []*movieRow
	for rows.Next() {
		m, err := scanMovieRow(rows)
		if err != nil {
			rows.Close()
			lm.d.dbFail(w, err, "retrieve the movies")
			return
		}
		list = append(list, &m)
	}
	rows.Close()
	if err := lm.decorate(ctx, list, false); err != nil {
		lm.d.dbFail(w, err, "retrieve the movies")
		return
	}
	out := []map[string]any{}
	for _, m := range list {
		out = append(out, m.json())
	}
	pages := (total + int64(size) - 1) / int64(size)
	writeJSON(w, http.StatusOK, map[string]any{"pageInfo": map[string]int64{"page": int64(page), "pages": pages, "pageSize": int64(size), "results": total}, "results": out})
}

// loadMovie reads one movie with its files and requests.
func (lm *libraryMovies) loadMovie(ctx context.Context, id int64) (*movieRow, error) {
	m, err := scanMovieRow(lm.d.db.QueryRow(ctx, movieSelect+` WHERE m.id=$1`, id))
	if err != nil {
		return nil, err
	}
	if err := lm.decorate(ctx, []*movieRow{&m}, true); err != nil {
		return nil, err
	}
	return &m, nil
}

func (lm *libraryMovies) writeMovie(w http.ResponseWriter, r *http.Request, id int64, code int) {
	m, err := lm.loadMovie(r.Context(), id)
	if err != nil {
		lm.d.dbFail(w, err, "retrieve the movie")
		return
	}
	writeJSON(w, code, m.json())
}

func (lm *libraryMovies) exists(w http.ResponseWriter, r *http.Request, id int64) bool {
	var one int
	if err := lm.d.db.QueryRow(r.Context(), `SELECT 1 FROM library_movies WHERE id=$1`, id).Scan(&one); err != nil {
		writeErr(w, http.StatusNotFound, "Movie not found.")
		return false
	}
	return true
}

func (lm *libraryMovies) get(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok || !lm.exists(w, r, id) {
		return
	}
	lm.writeMovie(w, r, id, http.StatusOK)
}

func (lm *libraryMovies) lookup(w http.ResponseWriter, r *http.Request) {
	tmdb, err := strconv.ParseInt(r.URL.Query().Get("tmdbId"), 10, 64)
	if err != nil || tmdb <= 0 {
		writeErr(w, http.StatusBadRequest, "tmdbId is required.")
		return
	}
	var id int64
	if err := lm.d.db.QueryRow(r.Context(), `SELECT id FROM library_movies WHERE tmdb_id=$1`, tmdb).Scan(&id); err != nil {
		writeErr(w, http.StatusNotFound, "Movie not found.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "tmdbId": tmdb})
}

// ---- edit ----

type movieEdit struct {
	Monitored    *bool   `json:"monitored"`
	RootFolderID *int64  `json:"rootFolderId"`
	Path         *string `json:"path"`
	MoveFiles    bool    `json:"moveFiles"` // move the folder to the new root folder or path
	// QualityProfileID sets the quality profile; 0 clears it.
	QualityProfileID *int64 `json:"qualityProfileId"`
	// MinimumAvailability is when the movie counts as available: announced, inCinemas or released.
	MinimumAvailability *string `json:"minimumAvailability"`
	// Tags replaces the movie's tags (lower-case, sorted, no duplicates).
	Tags *[]string `json:"tags"`
}

// movieAvailability is Radarr's MovieStatusType choices a movie can be set to.
var movieAvailability = map[string]bool{"announced": true, "inCinemas": true, "released": true}

func (lm *libraryMovies) update(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok || !lm.exists(w, r, id) {
		return
	}
	var in movieEdit
	if !decode(w, r, &in) {
		return
	}
	ctx := r.Context()
	roots, err := lm.d.movieRoots(ctx)
	if err != nil {
		lm.d.dbFail(w, err, "update the movie")
		return
	}
	var wantRoot *rootRow
	if in.RootFolderID != nil {
		for i := range roots {
			if roots[i].ID == *in.RootFolderID {
				wantRoot = &roots[i]
			}
		}
		if wantRoot == nil {
			writeErr(w, http.StatusBadRequest, "That is not a movie root folder.")
			return
		}
	}
	setPath, newPath := false, (*string)(nil)
	if in.Path != nil {
		setPath = true
		if p := strings.TrimSpace(*in.Path); p != "" {
			root, ok := containingRoot(roots, p)
			if !ok {
				writeErr(w, http.StatusBadRequest, "The path must be inside a movie root folder.")
				return
			}
			if wantRoot != nil && wantRoot.ID != root.ID {
				writeErr(w, http.StatusBadRequest, "The path is not inside the chosen root folder.")
				return
			}
			wantRoot = &root
			c := filepath.Clean(p)
			newPath = &c
		}
	}
	// Move Files: the folder goes to the new root folder or path first; nothing else changes if it cannot
	movedFrom, movedTo := "", ""
	if in.MoveFiles && (wantRoot != nil || setPath) {
		var cur *string
		if err := lm.d.db.QueryRow(ctx, `SELECT path FROM library_movies WHERE id=$1`, id).Scan(&cur); err != nil {
			lm.d.dbFail(w, err, "update the movie")
			return
		}
		if dest := moveTarget(cur, wantRoot, newPath); dest != "" {
			var taken bool
			if err := lm.d.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM library_movies WHERE path=$1 AND id<>$2)`, dest, id).Scan(&taken); err != nil {
				lm.d.dbFail(w, err, "update the movie")
				return
			}
			if taken {
				writeErr(w, http.StatusConflict, "Another movie already uses this path.")
				return
			}
			if msg, code := moveFolder(roots, *cur, dest); msg != "" {
				writeErr(w, code, msg)
				return
			}
			movedFrom, movedTo = *cur, dest
			setPath, newPath = true, &dest
			if root, ok := containingRoot(roots, dest); ok {
				wantRoot = &root
			}
		}
	}
	if in.QualityProfileID != nil {
		var profile any
		if *in.QualityProfileID > 0 {
			msg, err := lm.d.checkProfile(ctx, "movie", *in.QualityProfileID)
			if err != nil {
				lm.d.dbFail(w, err, "update the movie")
				return
			}
			if msg != "" {
				writeErr(w, http.StatusBadRequest, msg)
				return
			}
			profile = *in.QualityProfileID
		}
		if _, err := lm.d.db.Exec(ctx, `UPDATE library_movies SET profile_id=$2 WHERE id=$1`, id, profile); err != nil {
			lm.d.dbFail(w, err, "update the movie")
			return
		}
	}
	if in.MinimumAvailability != nil {
		if !movieAvailability[*in.MinimumAvailability] {
			writeErr(w, http.StatusBadRequest, "That is not a minimum availability.")
			return
		}
		if _, err := lm.d.db.Exec(ctx, `UPDATE library_movies SET minimum_availability=$2 WHERE id=$1`, id, *in.MinimumAvailability); err != nil {
			lm.d.dbFail(w, err, "update the movie")
			return
		}
	}
	if in.Tags != nil {
		if _, err := lm.d.db.Exec(ctx, `UPDATE library_movies SET tags=$2 WHERE id=$1`, id, cleanTags(*in.Tags)); err != nil {
			lm.d.dbFail(w, err, "update the movie")
			return
		}
	}
	if in.Monitored != nil {
		if _, err := lm.d.db.Exec(ctx, `UPDATE library_movies SET monitored=$2 WHERE id=$1`, id, *in.Monitored); err != nil {
			lm.d.dbFail(w, err, "update the movie")
			return
		}
	}
	if wantRoot != nil || setPath {
		var rid *int64
		if wantRoot != nil {
			rid = &wantRoot.ID
		}
		_, err := lm.d.db.Exec(ctx, `UPDATE library_movies SET root_folder_id = COALESCE($2, root_folder_id),
			path = CASE WHEN $3 THEN $4 ELSE path END WHERE id=$1`, id, rid, setPath, newPath)
		if movedFrom != "" && err != nil {
			undoMove(roots, movedFrom, movedTo)
		}
		if isPathTaken(err) {
			writeErr(w, http.StatusConflict, "Another movie already uses this path.")
			return
		}
		if err != nil {
			lm.d.dbFail(w, err, "update the movie")
			return
		}
		if err := lm.d.scanMovie(ctx, id); err != nil {
			lm.d.log.Warn("library: scan failed", "movie", id, "err", err)
		}
	}
	lm.writeMovie(w, r, id, http.StatusOK)
}

// ---- delete ----

func (lm *libraryMovies) remove(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	ctx := r.Context()
	var path *string
	if err := lm.d.db.QueryRow(ctx, `SELECT path FROM library_movies WHERE id=$1`, id).Scan(&path); err != nil {
		writeErr(w, http.StatusNotFound, "Movie not found.")
		return
	}
	deleteFiles := r.URL.Query().Get("deleteFiles") == "true"
	if deleteFiles && path != nil {
		real, _, err := lm.d.safeDir(ctx, *path)
		switch {
		case err == nil:
			// Never take another movie's folder with this one's.
			var nested bool
			if err := lm.d.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM library_movies WHERE id<>$1 AND path IS NOT NULL AND (path = $2 OR starts_with(path, $3)))`,
				id, *path, strings.TrimRight(*path, `/\`)+string(filepath.Separator)).Scan(&nested); err != nil {
				lm.d.dbFail(w, err, "remove the movie")
				return
			}
			if nested {
				writeErr(w, http.StatusConflict, "Another movie lives inside this folder.")
				return
			}
			if err := removeOrRecycleAll(lm.d.mediaMgmt(ctx, "movie"), real); err != nil {
				lm.d.log.Warn("library: could not remove a movie folder", "movie", id, "err", err)
				writeErr(w, http.StatusInternalServerError, "Unable to remove the movie's folder.")
				return
			}
		case os.IsNotExist(err):
			// already gone
		default:
			writeErr(w, http.StatusBadRequest, "The movie's folder is not inside a movie root folder, so its files were not removed.")
			return
		}
	}
	// Only the library row goes; requests are left as they are.
	if _, err := lm.d.db.Exec(ctx, `DELETE FROM library_movies WHERE id=$1`, id); err != nil {
		lm.d.dbFail(w, err, "remove the movie")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- refresh ----

// refreshMovie re-reads the movie's metadata from TMDB (when it can) and rescans its folder.
func (lm *libraryMovies) refreshMovie(ctx context.Context, id, tmdb int64) (metaErr, scanErr error) {
	if m, err := lm.d.movieDetails(ctx, tmdb, true); err != nil {
		metaErr = err
	} else if err := lm.d.updateMovieMeta(ctx, id, m); err != nil {
		metaErr = err
	}
	scanErr = lm.d.scanMovie(ctx, id)
	return
}

func (lm *libraryMovies) refreshOne(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	var tmdb int64
	if err := lm.d.db.QueryRow(r.Context(), `SELECT tmdb_id FROM library_movies WHERE id=$1`, id).Scan(&tmdb); err != nil {
		writeErr(w, http.StatusNotFound, "Movie not found.")
		return
	}
	metaErr, scanErr := lm.refreshMovie(r.Context(), id, tmdb)
	if scanErr != nil {
		lm.d.log.Warn("library: scan failed", "movie", id, "err", scanErr)
		writeErr(w, http.StatusInternalServerError, "Unable to scan the movie's folder.")
		return
	}
	if metaErr != nil {
		lm.d.fail(w, metaErr, "the title")
		return
	}
	lm.writeMovie(w, r, id, http.StatusOK)
}

func (lm *libraryMovies) refreshStatus(w http.ResponseWriter, r *http.Request) {
	lm.mu.Lock()
	s := lm.refresh
	lm.mu.Unlock()
	writeJSON(w, http.StatusOK, s)
}

// refreshAll starts a refresh of every movie in the background; asking again while one runs changes nothing.
func (lm *libraryMovies) refreshAll(w http.ResponseWriter, r *http.Request) {
	lm.d.ensureRequestedMovies(r.Context())
	lm.mu.Lock()
	if lm.refresh.Running {
		s := lm.refresh
		lm.mu.Unlock()
		writeJSON(w, http.StatusAccepted, s)
		return
	}
	now := time.Now()
	lm.refresh = refreshState{Running: true, StartedAt: &now}
	lm.mu.Unlock()
	go lm.runRefresh()
	lm.mu.Lock()
	s := lm.refresh
	lm.mu.Unlock()
	writeJSON(w, http.StatusAccepted, s)
}

func (lm *libraryMovies) runRefresh() {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Hour)
	defer cancel()
	finish := func() {
		now := time.Now()
		lm.mu.Lock()
		lm.refresh.Running, lm.refresh.FinishedAt = false, &now
		lm.mu.Unlock()
	}
	defer finish()
	rows, err := lm.d.db.Query(ctx, `SELECT id, tmdb_id FROM library_movies ORDER BY id`)
	if err != nil {
		lm.d.log.Warn("library: refresh failed", "err", err)
		lm.mu.Lock()
		lm.refresh.Errors++
		lm.mu.Unlock()
		return
	}
	type item struct{ id, tmdb int64 }
	var items []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.id, &it.tmdb) == nil {
			items = append(items, it)
		}
	}
	rows.Close()
	lm.mu.Lock()
	lm.refresh.Total = len(items)
	lm.mu.Unlock()
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for _, it := range items {
		sem <- struct{}{}
		wg.Add(1)
		go func(it item) {
			defer func() { <-sem; wg.Done() }()
			metaErr, scanErr := lm.refreshMovie(ctx, it.id, it.tmdb)
			lm.mu.Lock()
			lm.refresh.Done++
			if metaErr != nil || scanErr != nil {
				lm.refresh.Errors++
			}
			lm.mu.Unlock()
		}(it)
	}
	wg.Wait()
}
