package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"castrarium/internal/organize"
)

// Import of a finished download into the library (#138), as Sonarr and Radarr do after a download completes, with the
// decisions of Fouchger: the file is COPIED into the library folder (no move, no hardlink) and the source stays where it
// is, so the torrent keeps seeding; the copy gets the name the Naming settings give (Rename Movies / Rename Episodes
// off keeps the downloaded name). Nothing is ever overwritten. The downloader calls importMovieDownload or
// importSeriesDownload with the path of the finished download, and the library's own scan then registers the files.

// errNothingToImport means the download holds no video file that belongs to the movie or series.
var errNothingToImport = errors.New("the download holds no video file to import")

// importedFile is one file that was copied: Source is a path inside the download, Dest is relative to the movie or
// series folder, slash-separated.
type importedFile struct {
	Source string `json:"source"`
	Dest   string `json:"dest"`
	Size   int64  `json:"size"`
}

// importSkip is a file that was left alone and why: exists (a file is already at the new name), unknownEpisode (the
// series has no such episode), or failed.
type importSkip struct {
	Source string `json:"source"`
	Reason string `json:"reason"`
}

type importResult struct {
	Imported []importedFile `json:"imported"`
	Skipped  []importSkip   `json:"skipped"`
}

// copyNew copies src to dst through a temporary name, and leaves an existing dst alone (errExists). The copy keeps the
// modification time of the source, and a failed copy leaves nothing behind.
func copyNew(src, dst string) error {
	if _, err := os.Lstat(dst); err == nil {
		return organize.ErrExists
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", src)
	}
	tmp := dst + ".castrarium-part"
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chtimes(tmp, info.ModTime(), info.ModTime())
	}
	if err == nil {
		if _, serr := os.Lstat(dst); serr == nil { // someone made it meanwhile: still no overwrite
			err = organize.ErrExists
		} else {
			err = os.Rename(tmp, dst)
		}
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// downloadSource checks that src lies inside the downloads folder (after links are resolved) and returns its real path.
func downloadSource(downloads, src string) (string, error) {
	base, err := filepath.EvalSymlinks(filepath.Clean(downloads))
	if err != nil {
		return "", fmt.Errorf("the downloads folder is not there: %w", err)
	}
	real, err := filepath.EvalSymlinks(filepath.Clean(src))
	if err != nil {
		return "", fmt.Errorf("the download is not there: %w", err)
	}
	if real != base && !within(base, real) {
		return "", errors.New("the download is not inside the downloads folder")
	}
	return real, nil
}

// copyExtras copies the subtitle files that go with a video (same rules as renaming) next to its copy.
func copyExtras(srcBase, videoRel, toRel string, videos []string, libBase string) {
	for _, x := range organize.FindExtras(srcBase, videoRel, toRel, videos) {
		if x.Status == "rename" {
			_ = copyNew(filepath.Join(srcBase, filepath.FromSlash(x.From)), filepath.Join(libBase, filepath.FromSlash(x.To)))
		}
	}
}

// recreateFolder makes a title's recorded folder again when it has gone (deleted or moved since it was added), so an import
// does not fail for that. It only does so inside a root folder, and only when the nearest folder that exists really lies
// inside the root too (a link that leads out is not followed).
func recreateFolder(roots []rootRow, p string) error {
	root, ok := containingRoot(roots, p)
	if !ok {
		return nil // safeDirIn says why it is refused
	}
	if _, err := os.Lstat(p); err == nil || !errors.Is(err, os.ErrNotExist) {
		return nil
	}
	realRoot, err := filepath.EvalSymlinks(filepath.Clean(root.Path))
	if err != nil {
		return nil
	}
	near := filepath.Clean(p)
	for {
		if _, err := os.Lstat(near); err == nil {
			break
		}
		parent := filepath.Dir(near)
		if parent == near {
			return nil
		}
		near = parent
	}
	real, err := filepath.EvalSymlinks(near)
	if err != nil || !(real == realRoot || within(realRoot, real)) {
		return nil
	}
	return os.MkdirAll(p, 0o755)
}

// mediaFolder makes sure the movie or series has its folder: the one it has, or a new one named by the Naming settings in
// the root folder it was added to (else the first root of that kind). It returns the real path of the folder.
func (d *discoverAPI) mediaFolder(ctx context.Context, table string, id int64, existing *string, rootID *int64, roots []rootRow, folder string) (string, error) {
	if existing != nil {
		if err := recreateFolder(roots, *existing); err != nil {
			return "", err
		}
		real, _, err := safeDirIn(roots, *existing)
		return real, err
	}
	var root *rootRow
	for i := range roots {
		if rootID != nil && roots[i].ID == *rootID {
			root = &roots[i]
		}
	}
	if root == nil && len(roots) > 0 {
		root = &roots[0]
	}
	if root == nil {
		return "", errors.New("there is no root folder to import into")
	}
	if folder == "" || strings.ContainsAny(folder, `/\`) || folder == "." || folder == ".." {
		return "", errors.New("the naming settings give no usable folder name")
	}
	cand := filepath.Join(root.Path, folder)
	if !within(root.Path, cand) {
		return "", errors.New("the folder would be outside the root folder")
	}
	if err := os.MkdirAll(cand, 0o755); err != nil {
		return "", err
	}
	real, _, err := safeDirIn(roots, cand)
	if err != nil {
		return "", err
	}
	if _, err := d.db.Exec(ctx, `UPDATE `+table+` SET path=$2, root_folder_id=$3 WHERE id=$1 AND path IS NULL`, id, cand, root.ID); err != nil {
		return "", err
	}
	return real, nil
}

// importMovieDownload copies the movie's file from a finished download (src, a file or a folder inside downloads) into
// the movie's folder and registers it. Only the biggest video file counts as the movie: extras, samples and trailers
// are left out by the same rules as a scan.
func (d *discoverAPI) importMovieDownload(ctx context.Context, movieID int64, downloads, src string) (importResult, error) {
	res := importResult{Imported: []importedFile{}, Skipped: []importSkip{}}
	real, err := downloadSource(downloads, src)
	if err != nil {
		return res, err
	}
	var title, imdb string
	var year int
	var tmdb int64
	var mpath *string
	var rootID *int64
	if err := d.db.QueryRow(ctx, `SELECT title, year, imdb_id, tmdb_id, path, root_folder_id FROM library_movies WHERE id=$1`, movieID).Scan(&title, &year, &imdb, &tmdb, &mpath, &rootID); err != nil {
		return res, fmt.Errorf("the movie is not in the library: %w", err)
	}
	info, err := os.Stat(real)
	if err != nil {
		return res, err
	}
	srcBase := real
	var files []foundFile
	if info.IsDir() {
		if files, err = findVideoFiles(real); err != nil {
			return res, err
		}
	} else {
		srcBase = filepath.Dir(real)
		name := filepath.Base(real)
		if !isMovieFile(name) {
			return res, errNothingToImport
		}
		files = []foundFile{{Rel: name, Size: info.Size(), Q: parseQuality(name)}}
	}
	if len(files) == 0 {
		return res, errNothingToImport
	}
	sort.SliceStable(files, func(i, j int) bool { return files[i].Size > files[j].Size })
	best := files[0]
	rels := make([]string, len(files))
	for i, f := range files {
		rels[i] = f.Rel
	}

	roots, err := d.movieRoots(ctx)
	if err != nil {
		return res, err
	}
	m := organize.Movie{Title: title, Year: year, ImdbID: imdb, TmdbID: tmdb}
	naming := d.naming(ctx, "movie")
	folder := naming.MovieFolderName(m)
	if folder == "" {
		folder = folderName(title, year)
	}
	base, err := d.mediaFolder(ctx, "library_movies", movieID, mpath, rootID, roots, folder)
	if err != nil {
		return res, err
	}
	ext := path.Ext(best.Rel)
	to := path.Base(best.Rel)
	if naming.Rename {
		if n := naming.MovieFile(m, best.Q.Quality, ext); n != "" {
			to = n
		}
	}
	from := filepath.Join(srcBase, filepath.FromSlash(best.Rel))
	switch err := copyNew(from, filepath.Join(base, filepath.FromSlash(to))); {
	case errors.Is(err, organize.ErrExists):
		res.Skipped = append(res.Skipped, importSkip{Source: from, Reason: "exists"})
	case err != nil:
		res.Skipped = append(res.Skipped, importSkip{Source: from, Reason: "failed"})
		return res, err
	default:
		res.Imported = append(res.Imported, importedFile{Source: from, Dest: to, Size: best.Size})
		copyExtras(srcBase, best.Rel, to, rels, base)
	}
	if err := d.scanMovie(ctx, movieID); err != nil {
		return res, err
	}
	return res, nil
}

// importSeriesDownload copies the episode files of a finished download (src, a file or a folder inside downloads) into
// the series folder under the Naming settings (season folder, multi-episode style, daily and anime formats) and
// registers them. A file whose season and episode the series does not have is left alone.
func (d *discoverAPI) importSeriesDownload(ctx context.Context, seriesID int64, downloads, src string) (importResult, error) {
	res := importResult{Imported: []importedFile{}, Skipped: []importSkip{}}
	real, err := downloadSource(downloads, src)
	if err != nil {
		return res, err
	}
	var title, seriesType string
	var year int
	var seasonFolder bool
	var spath *string
	var rootID *int64
	if err := d.db.QueryRow(ctx, `SELECT title, year, series_type, season_folder, path, root_folder_id FROM library_series WHERE id=$1`, seriesID).Scan(&title, &year, &seriesType, &seasonFolder, &spath, &rootID); err != nil {
		return res, fmt.Errorf("the series is not in the library: %w", err)
	}
	numbering, err := d.numberingFor(ctx, seriesID, seriesType)
	if err != nil {
		return res, err
	}
	info, err := os.Stat(real)
	if err != nil {
		return res, err
	}
	srcBase := real
	var found []foundEpisodeFile
	if info.IsDir() {
		if found, err = findEpisodeFilesWith(real, numbering); err != nil {
			return res, err
		}
	} else {
		srcBase = filepath.Dir(real)
		name := filepath.Base(real)
		season, eps, ok := parseEpisodes(name, -1)
		if !ok && numbering != nil {
			season, eps, ok = numbering(strings.TrimSuffix(name, filepath.Ext(name)))
		}
		if isMovieFile(name) && ok {
			found = []foundEpisodeFile{{Rel: name, Season: season, Episodes: eps, Size: info.Size(), Q: parseQuality(name)}}
		}
	}
	if len(found) == 0 {
		return res, errNothingToImport
	}
	rels := make([]string, len(found))
	for i, f := range found {
		rels[i] = f.Rel
	}

	type key struct{ s, e int }
	titles, airs := map[key]string{}, map[key]string{}
	er, err := d.db.Query(ctx, `SELECT season_number, episode_number, title, COALESCE(to_char(air_date, 'YYYY-MM-DD'), '') FROM library_episodes WHERE series_id=$1`, seriesID)
	if err != nil {
		return res, err
	}
	for er.Next() {
		var s, e int
		var t, a string
		if er.Scan(&s, &e, &t, &a) == nil {
			titles[key{s, e}], airs[key{s, e}] = t, a
		}
	}
	er.Close()

	roots, err := d.tvRoots(ctx)
	if err != nil {
		return res, err
	}
	series := organize.Series{Title: title, Year: year}
	naming := d.naming(ctx, "series")
	folder := naming.Format(naming.SeriesFolder, series, organize.Episode{}, "")
	if folder == "" {
		folder = seriesFolderName(title, year)
	}
	base, err := d.mediaFolder(ctx, "library_series", seriesID, spath, rootID, roots, folder)
	if err != nil {
		return res, err
	}
	for _, f := range found {
		from := filepath.Join(srcBase, filepath.FromSlash(f.Rel))
		ep := organize.Episode{Season: f.Season, Anime: seriesType == "anime"}
		known := false
		for _, n := range f.Episodes {
			if _, ok := titles[key{f.Season, n}]; ok {
				known = true
			}
		}
		if !known {
			res.Skipped = append(res.Skipped, importSkip{Source: from, Reason: "unknownEpisode"})
			continue
		}
		ep.Numbers = append(ep.Numbers, f.Episodes...)
		sort.Ints(ep.Numbers)
		for _, n := range ep.Numbers {
			ep.Titles = append(ep.Titles, titles[key{f.Season, n}])
		}
		ep.AirDate = airs[key{f.Season, ep.Numbers[0]}]
		to := path.Base(f.Rel)
		if season := seasonDirName(naming, f.Season, seasonFolder); !naming.Rename && season != "" {
			to = season + "/" + to
		}
		if naming.Rename {
			if n := naming.EpisodeFile(series, ep, f.Q.Quality, path.Ext(f.Rel), seasonFolder, seriesType == "daily"); n != "" {
				to = n
			}
		}
		switch err := copyNew(from, filepath.Join(base, filepath.FromSlash(to))); {
		case errors.Is(err, organize.ErrExists):
			res.Skipped = append(res.Skipped, importSkip{Source: from, Reason: "exists"})
		case err != nil:
			res.Skipped = append(res.Skipped, importSkip{Source: from, Reason: "failed"})
		default:
			res.Imported = append(res.Imported, importedFile{Source: from, Dest: to, Size: f.Size})
			copyExtras(srcBase, f.Rel, to, rels, base)
		}
	}
	if len(res.Imported) == 0 && len(res.Skipped) == 0 {
		return res, errNothingToImport
	}
	if err := d.scanSeries(ctx, seriesID); err != nil {
		return res, err
	}
	return res, nil
}

// seasonDirName is the season folder a series file goes to when the naming does not rename it, or "" without season folders.
func seasonDirName(n organize.Naming, season int, useSeasonFolder bool) string {
	if !useSeasonFolder {
		return ""
	}
	return n.SeasonFolderName(season)
}

