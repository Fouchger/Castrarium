package server

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ---- root folders and path safety ----

var (
	errOutsideRoot = errors.New("path is not inside a movie root folder")
	errPathTaken   = errors.New("another movie already uses this path")
)

type rootRow struct {
	ID    int64
	Path  string
	Label string
}

// movieRoots lists the registered root folders of the movie kind, oldest first.
func (d *discoverAPI) movieRoots(ctx context.Context) ([]rootRow, error) {
	rows, err := d.db.Query(ctx, `SELECT id, path, label FROM root_folders WHERE media_type='movie' ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []rootRow
	for rows.Next() {
		var r rootRow
		if err := rows.Scan(&r.ID, &r.Path, &r.Label); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func hasDotDot(p string) bool {
	for _, part := range strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == '\\' }) {
		if part == ".." {
			return true
		}
	}
	return false
}

// within reports whether p is strictly inside root (both clean and absolute).
func within(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return !filepath.IsAbs(rel)
}

// containingRoot finds the movie root folder a path lies strictly inside. The check is on the text of the path;
// safeDir adds the check on the real path.
func containingRoot(roots []rootRow, p string) (rootRow, bool) {
	if p == "" || hasDotDot(p) || !filepath.IsAbs(p) {
		return rootRow{}, false
	}
	c := filepath.Clean(p)
	for _, r := range roots {
		if within(filepath.Clean(r.Path), c) {
			return r, true
		}
	}
	return rootRow{}, false
}

// safeDir returns the real path of an existing directory that lies inside a registered movie root folder, after
// links are resolved. Nothing is read or removed outside the root folders: every disk access of the library goes
// through here first.
func (d *discoverAPI) safeDir(ctx context.Context, p string) (real string, root rootRow, err error) {
	roots, err := d.movieRoots(ctx)
	if err != nil {
		return "", rootRow{}, err
	}
	return safeDirIn(roots, p)
}

func safeDirIn(roots []rootRow, p string) (string, rootRow, error) {
	root, ok := containingRoot(roots, p)
	if !ok {
		return "", rootRow{}, errOutsideRoot
	}
	real, err := filepath.EvalSymlinks(filepath.Clean(p))
	if err != nil {
		return "", root, err
	}
	realRoot, err := filepath.EvalSymlinks(filepath.Clean(root.Path))
	if err != nil {
		return "", root, err
	}
	if !within(realRoot, real) {
		return "", root, errOutsideRoot
	}
	st, err := os.Stat(real)
	if err != nil {
		return "", root, err
	}
	if !st.IsDir() {
		return "", root, errors.New("not a directory")
	}
	return real, root, nil
}

// ---- TMDB metadata ----

type movieMeta struct {
	TmdbID        int64
	ImdbID        string
	Title         string
	Year          int
	Overview      string
	Runtime       int
	Release       *time.Time
	OrigTitle     string
	Rating        *float64
	Popularity    *float64
	Digital       *time.Time
	Physical      *time.Time
	Certification string
	Genres        []string
	Studio        string
	Language      string
	CollID        *int64
	CollName      string
	Poster        string
	Backdrop      string
}

type tmdbMovie struct {
	ID                  int64                   `json:"id"`
	ImdbID              string                  `json:"imdb_id"`
	Title               string                  `json:"title"`
	Overview            string                  `json:"overview"`
	Runtime             *int                    `json:"runtime"`
	ReleaseDate         string                  `json:"release_date"`
	OriginalTitle       string                  `json:"original_title"`
	VoteAverage         float64                 `json:"vote_average"`
	VoteCount           int                     `json:"vote_count"`
	Popularity          float64                 `json:"popularity"`
	OriginalLanguage    string                  `json:"original_language"`
	PosterPath          *string                 `json:"poster_path"`
	BackdropPath        *string                 `json:"backdrop_path"`
	Genres              []struct{ Name string } `json:"genres"`
	ProductionCompanies []struct{ Name string } `json:"production_companies"`
	Collection          *struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"belongs_to_collection"`
	ReleaseDates struct {
		Results []struct {
			ISO   string `json:"iso_3166_1"`
			Dates []struct {
				Certification string `json:"certification"`
				Type          int    `json:"type"`
				Date          string `json:"release_date"`
			} `json:"release_dates"`
		} `json:"results"`
	} `json:"release_dates"`
}

func parseDay(s string) *time.Time {
	if len(s) >= 10 {
		if t, err := time.Parse("2006-01-02", s[:10]); err == nil {
			return &t
		}
	}
	return nil
}

func earlier(a, b *time.Time) *time.Time {
	if a == nil || (b != nil && b.Before(*a)) {
		return b
	}
	return a
}

func metaFromTMDB(b []byte) (movieMeta, error) {
	var t tmdbMovie
	if err := json.Unmarshal(b, &t); err != nil {
		return movieMeta{}, err
	}
	if t.ID <= 0 || t.Title == "" {
		return movieMeta{}, errors.New("tmdb: not a movie")
	}
	pop := t.Popularity
	m := movieMeta{OrigTitle: t.OriginalTitle, Popularity: &pop, TmdbID: t.ID, ImdbID: t.ImdbID, Title: t.Title, Overview: t.Overview, Language: t.OriginalLanguage, Release: parseDay(t.ReleaseDate), Genres: []string{}}
	if t.Runtime != nil {
		m.Runtime = *t.Runtime
	}
	if m.Release != nil {
		m.Year = m.Release.Year()
	}
	if t.VoteCount > 0 {
		v := t.VoteAverage
		m.Rating = &v
	}
	if t.PosterPath != nil {
		m.Poster = *t.PosterPath
	}
	if t.BackdropPath != nil {
		m.Backdrop = *t.BackdropPath
	}
	for _, g := range t.Genres {
		m.Genres = append(m.Genres, g.Name)
	}
	if len(t.ProductionCompanies) > 0 {
		m.Studio = t.ProductionCompanies[0].Name
	}
	if t.Collection != nil && t.Collection.ID > 0 {
		id := t.Collection.ID
		m.CollID, m.CollName = &id, t.Collection.Name
	}
	var anyCert string
	for _, r := range t.ReleaseDates.Results {
		for _, rd := range r.Dates {
			if rd.Certification != "" {
				if r.ISO == "US" && m.Certification == "" {
					m.Certification = rd.Certification
				}
				if anyCert == "" {
					anyCert = rd.Certification
				}
			}
			switch rd.Type {
			case 4:
				m.Digital = earlier(m.Digital, parseDay(rd.Date))
			case 5:
				m.Physical = earlier(m.Physical, parseDay(rd.Date))
			}
		}
	}
	if m.Certification == "" {
		m.Certification = anyCert
	}
	return m, nil
}

// movieDetails reads a movie from TMDB. fresh skips the cache (used by refresh).
func (d *discoverAPI) movieDetails(ctx context.Context, tmdbID int64, fresh bool) (movieMeta, error) {
	return d.movieDetailsIn(ctx, tmdbID, "en", fresh)
}

// movieDetailsIn is movieDetails with the titles and overviews in the given language.
func (d *discoverAPI) movieDetailsIn(ctx context.Context, tmdbID int64, lang string, fresh bool) (movieMeta, error) {
	path := "/movie/" + strconv.FormatInt(tmdbID, 10)
	q := url.Values{"language": {lang}, "append_to_response": {"release_dates"}}
	var b []byte
	var err error
	if fresh {
		b, err = d.tm.Get(ctx, path, q)
	} else {
		b, err = d.fetch(ctx, path, q, tmdbStaticTTL)
	}
	if err != nil {
		return movieMeta{}, err
	}
	return metaFromTMDB(b)
}

func isPathTaken(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505" && strings.Contains(pe.ConstraintName, "path")
}

// insertMovie adds a movie to the library. created is false when its TMDB id is already there.
func (d *discoverAPI) insertMovie(ctx context.Context, m movieMeta, source string, rootID *int64, path *string, monitored bool) (id int64, created bool, err error) {
	err = d.db.QueryRow(ctx, `INSERT INTO library_movies(tmdb_id, imdb_id, title, sort_title, year, overview, runtime, release_date, digital_release,
		physical_release, certification, genres, studio, original_language, collection_tmdb_id, collection_name, poster_path, backdrop_path,
		monitored, root_folder_id, path, source, metadata_at, rating, popularity, original_title, profile_id)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22, CASE WHEN $23 THEN now() END, $24, $25, $26,
		(SELECT id FROM quality_profiles WHERE media_type='movie' AND is_default))
		ON CONFLICT (tmdb_id) DO NOTHING RETURNING id`,
		m.TmdbID, m.ImdbID, m.Title, sortTitle(m.Title), m.Year, m.Overview, m.Runtime, m.Release, m.Digital, m.Physical, m.Certification,
		nzStrings(m.Genres), m.Studio, m.Language, m.CollID, m.CollName, m.Poster, m.Backdrop, monitored, rootID, path, source, m.Year > 0 || m.Overview != "" || m.Poster != "", m.Rating, m.Popularity, m.OrigTitle).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if isPathTaken(err) {
		return 0, false, errPathTaken
	}
	return id, err == nil, err
}

func nzStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// updateMovieMeta writes fresh TMDB metadata over a library movie.
func (d *discoverAPI) updateMovieMeta(ctx context.Context, id int64, m movieMeta) error {
	_, err := d.db.Exec(ctx, `UPDATE library_movies SET imdb_id=$2, title=$3, sort_title=$4, year=$5, overview=$6, runtime=$7, release_date=$8,
		digital_release=$9, physical_release=$10, certification=$11, genres=$12, studio=$13, original_language=$14, collection_tmdb_id=$15,
		collection_name=$16, poster_path=$17, backdrop_path=$18, rating=$19, popularity=$20, original_title=$21, metadata_at=now() WHERE id=$1`,
		id, m.ImdbID, m.Title, sortTitle(m.Title), m.Year, m.Overview, m.Runtime, m.Release, m.Digital, m.Physical, m.Certification,
		nzStrings(m.Genres), m.Studio, m.Language, m.CollID, m.CollName, m.Poster, m.Backdrop, m.Rating, m.Popularity, m.OrigTitle)
	return err
}

// ---- scanning a movie's folder ----

type foundFile struct {
	Rel  string
	Size int64
	Q    fileQuality
}

// folderName is the folder Castrarium would give a movie in a root folder: "Title (Year)".
func folderName(title string, year int) string {
	s := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			return -1
		}
		return r
	}, title)
	s = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(s), "."))
	if year > 0 {
		s += " (" + strconv.Itoa(year) + ")"
	}
	return s
}

// findVideoFiles walks dir (a real path inside a root folder) for the movie's files, leaving out extras,
// trailers and samples. Links are not followed and not listed.
func findVideoFiles(dir string) ([]foundFile, error) {
	var out []foundFile
	folderQ := parseQuality(filepath.Base(dir))
	err := filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			if p == dir {
				return err
			}
			return nil
		}
		if e.Type()&fs.ModeSymlink != 0 || e.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil || !isMovieFile(rel) {
			return nil
		}
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		q := parseQuality(e.Name())
		if q.Quality == "Unknown" && folderQ.Quality != "Unknown" {
			q.Quality, q.Resolution, q.Source = folderQ.Quality, folderQ.Resolution, folderQ.Source
		}
		out = append(out, foundFile{Rel: filepath.ToSlash(rel), Size: info.Size(), Q: q})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Rel < out[j].Rel })
	return out, err
}

// scanMovie reads the movie's folder and makes library_movie_files match it. A movie without a path looks for
// "<root>/Title (Year)" and uses it when it is there; nothing is ever created on disk.
func (d *discoverAPI) scanMovie(ctx context.Context, id int64) error {
	var path *string
	var rootID *int64
	var title string
	var year int
	if err := d.db.QueryRow(ctx, `SELECT path, root_folder_id, title, year FROM library_movies WHERE id=$1`, id).Scan(&path, &rootID, &title, &year); err != nil {
		return err
	}
	roots, err := d.movieRoots(ctx)
	if err != nil {
		return err
	}
	if path == nil && rootID != nil {
		for _, r := range roots {
			if r.ID != *rootID {
				continue
			}
			cand := filepath.Join(r.Path, folderName(title, year))
			if real, _, err := safeDirIn(roots, cand); err == nil && real != "" {
				var used bool
				if err := d.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM library_movies WHERE path=$1 AND id<>$2)`, cand, id).Scan(&used); err == nil && !used {
					if _, err := d.db.Exec(ctx, `UPDATE library_movies SET path=$2 WHERE id=$1`, id, cand); err == nil {
						path = &cand
					}
				}
			}
		}
	}
	var files []foundFile
	if path != nil {
		real, _, err := safeDirIn(roots, *path)
		switch {
		case err == nil:
			if files, err = findVideoFiles(real); err != nil {
				return err
			}
		case errors.Is(err, os.ErrNotExist) || errors.Is(err, fs.ErrNotExist):
			// the folder is gone: the movie has no files
		default:
			return err
		}
	}
	tx, err := d.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	rels := []string{}
	for _, f := range files {
		rels = append(rels, f.Rel)
		if _, err := tx.Exec(ctx, `INSERT INTO library_movie_files(movie_id, relative_path, size, quality, resolution, source_tag, video_codec, audio_codec, languages, release_group)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
			ON CONFLICT (movie_id, relative_path) DO UPDATE SET size=EXCLUDED.size,
			  -- a renamed file keeps what its old name said: a tag the new name lacks does not erase it
			  quality=CASE WHEN EXCLUDED.quality='Unknown' THEN library_movie_files.quality ELSE EXCLUDED.quality END,
			  resolution=COALESCE(NULLIF(EXCLUDED.resolution,''), library_movie_files.resolution),
			  source_tag=COALESCE(NULLIF(EXCLUDED.source_tag,''), library_movie_files.source_tag),
			  video_codec=COALESCE(NULLIF(EXCLUDED.video_codec,''), library_movie_files.video_codec),
			  audio_codec=COALESCE(NULLIF(EXCLUDED.audio_codec,''), library_movie_files.audio_codec),
			  languages=CASE WHEN cardinality(EXCLUDED.languages)=0 THEN library_movie_files.languages ELSE EXCLUDED.languages END,
			  release_group=COALESCE(NULLIF(EXCLUDED.release_group,''), library_movie_files.release_group)`,
			id, f.Rel, f.Size, f.Q.Quality, f.Q.Resolution, f.Q.Source, f.Q.VideoCodec, f.Q.AudioCodec, nzStrings(f.Q.Languages), f.Q.Group); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM library_movie_files WHERE movie_id=$1 AND NOT (relative_path = ANY($2))`, id, rels); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE library_movies SET last_scan_at=now() WHERE id=$1`, id); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	d.syncRequests(ctx) // a movie that got its file completes its request; one that lost it is Deleted
	return nil
}
