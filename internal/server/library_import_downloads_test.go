package server

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func importWrite(t *testing.T, p string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(strings.Repeat("x", size)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// enableExtras turns Import Extra Files on (it is off by default, as in Sonarr and Radarr) for both apps.
func enableExtras(t *testing.T, e *env, ctx context.Context) {
	t.Helper()
	for _, m := range []string{"series", "movie"} {
		if _, err := e.pool.Exec(ctx, `INSERT INTO media_management(media_type, config) VALUES($1, '{"importExtraFiles":true,"extraFileExtensions":"srt"}')`, m); err != nil {
			t.Fatal(err)
		}
	}
}

func importExists(p string) bool { _, err := os.Lstat(p); return err == nil }

// A finished movie download is copied into the movie's new folder ("Title (Year) (imdbid)") under the Naming settings,
// the subtitle goes with it, the source stays for seeding, an extra and a sample stay behind, and a second import
// changes nothing.
func TestImportMovieDownload(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	lib, dl := t.TempDir(), t.TempDir()
	var rootID, movieID int64
	if err := e.pool.QueryRow(ctx, `INSERT INTO root_folders(path, media_type) VALUES($1,'movie') RETURNING id`, lib).Scan(&rootID); err != nil {
		t.Fatal(err)
	}
	if err := e.pool.QueryRow(ctx, `INSERT INTO library_movies(tmdb_id, imdb_id, title, year, root_folder_id) VALUES(27205,'tt1375666','Inception',2010,$1) RETURNING id`, rootID).Scan(&movieID); err != nil {
		t.Fatal(err)
	}
	d := &discoverAPI{db: e.pool, log: quiet}
	enableExtras(t, e, ctx)
	rel := filepath.Join(dl, "Inception.2010.1080p.BluRay.x264-GRP")
	importWrite(t, filepath.Join(rel, "Inception.2010.1080p.BluRay.x264-GRP.mkv"), 5000)
	importWrite(t, filepath.Join(rel, "Inception.2010.1080p.BluRay.x264-GRP.en.srt"), 20)
	importWrite(t, filepath.Join(rel, "Sample", "sample.mkv"), 100)
	importWrite(t, filepath.Join(rel, "Extras", "Making of.mkv"), 9000)

	if _, err := d.importMovieDownload(ctx, movieID, dl, t.TempDir()); err == nil {
		t.Fatal("a path outside the downloads folder must be refused")
	}
	res, err := d.importMovieDownload(ctx, movieID, dl, rel)
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(lib, "Inception (2010) (tt1375666)")
	video := filepath.Join(folder, "Inception (2010) Bluray-1080p.mkv")
	if len(res.Imported) != 1 || res.Imported[0].Dest != "Inception (2010) Bluray-1080p.mkv" || !importExists(video) {
		t.Fatalf("result %+v", res)
	}
	if !importExists(filepath.Join(folder, "Inception (2010) Bluray-1080p.en.srt")) {
		t.Fatal("the subtitle goes with the video")
	}
	if importExists(filepath.Join(folder, "Making of.mkv")) || importExists(filepath.Join(folder, "sample.mkv")) {
		t.Fatal("extras and samples are not imported")
	}
	if !importExists(filepath.Join(rel, "Inception.2010.1080p.BluRay.x264-GRP.mkv")) {
		t.Fatal("the source must stay for seeding")
	}
	var path *string
	var files int
	_ = e.pool.QueryRow(ctx, `SELECT path FROM library_movies WHERE id=$1`, movieID).Scan(&path)
	_ = e.pool.QueryRow(ctx, `SELECT count(*) FROM library_movie_files WHERE movie_id=$1 AND quality='Bluray-1080p'`, movieID).Scan(&files)
	if path == nil || *path != folder || files != 1 {
		t.Fatalf("path %v, registered files %d", path, files)
	}
	res, err = d.importMovieDownload(ctx, movieID, dl, rel)
	if err != nil || len(res.Imported) != 0 || len(res.Skipped) != 1 || res.Skipped[0].Reason != "exists" {
		t.Fatalf("second import: %+v %v", res, err)
	}
	// Rename Movies off keeps the downloaded name
	if _, err := e.pool.Exec(ctx, `INSERT INTO naming_config(media_type, config) VALUES('movie', '{"rename": false, "standardMovieFormat": "{Movie Title}", "movieFolderFormat": "{Movie Title} ({Release Year})"}')`); err != nil {
		t.Fatal(err)
	}
	var movie2 int64
	if err := e.pool.QueryRow(ctx, `INSERT INTO library_movies(tmdb_id, title, year, root_folder_id) VALUES(603,'The Matrix',1999,$1) RETURNING id`, rootID).Scan(&movie2); err != nil {
		t.Fatal(err)
	}
	single := filepath.Join(dl, "The.Matrix.1999.720p.WEB-DL.mkv")
	importWrite(t, single, 300)
	if _, err := d.importMovieDownload(ctx, movie2, dl, single); err != nil {
		t.Fatal(err)
	}
	if !importExists(filepath.Join(lib, "The Matrix (1999)", "The.Matrix.1999.720p.WEB-DL.mkv")) {
		t.Fatal("with renaming off the file keeps its name")
	}
	// nothing to import
	empty := filepath.Join(dl, "Empty")
	importWrite(t, filepath.Join(empty, "readme.txt"), 5)
	if _, err := d.importMovieDownload(ctx, movie2, dl, empty); !errors.Is(err, errNothingToImport) {
		t.Fatalf("err = %v", err)
	}
}

// A finished series download: each episode goes to its season folder under the naming, a two-episode file keeps both
// numbers, an episode the series does not have is left alone, and the source stays.
func TestImportSeriesDownload(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	lib, dl := t.TempDir(), t.TempDir()
	var rootID, seriesID int64
	if err := e.pool.QueryRow(ctx, `INSERT INTO root_folders(path, media_type) VALUES($1,'tv') RETURNING id`, lib).Scan(&rootID); err != nil {
		t.Fatal(err)
	}
	if err := e.pool.QueryRow(ctx, `INSERT INTO library_series(tmdb_id, title, year, root_folder_id) VALUES(1399,'Game Show',2011,$1) RETURNING id`, rootID).Scan(&seriesID); err != nil {
		t.Fatal(err)
	}
	for _, ep := range [][3]any{{1, 1, "Pilot"}, {1, 2, "Second"}, {1, 3, "Third"}, {2, 1, "Back"}} {
		if _, err := e.pool.Exec(ctx, `INSERT INTO library_episodes(series_id, season_number, episode_number, title) VALUES($1,$2,$3,$4)`, seriesID, ep[0], ep[1], ep[2]); err != nil {
			t.Fatal(err)
		}
	}
	d := &discoverAPI{db: e.pool, log: quiet}
	enableExtras(t, e, ctx)
	rel := filepath.Join(dl, "Game.Show.S01.720p.WEB-DL")
	importWrite(t, filepath.Join(rel, "Game.Show.S01E01.720p.WEB-DL.mkv"), 400)
	importWrite(t, filepath.Join(rel, "Game.Show.S01E02E03.720p.WEB-DL.mkv"), 800)
	importWrite(t, filepath.Join(rel, "Game.Show.S01E01.720p.WEB-DL.en.srt"), 10)
	importWrite(t, filepath.Join(rel, "Game.Show.S05E09.720p.WEB-DL.mkv"), 400)
	res, err := d.importSeriesDownload(ctx, seriesID, dl, rel)
	if err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(lib, "Game Show")
	for _, f := range []string{
		"Season 1/Game Show - S01E01 - Pilot WEBDL-720p.mkv",
		"Season 1/Game Show - S01E01 - Pilot WEBDL-720p.en.srt",
		"Season 1/Game Show - S01E02-E03 - Second + Third WEBDL-720p.mkv",
	} {
		if !importExists(filepath.Join(base, filepath.FromSlash(f))) {
			t.Errorf("missing %s; result %+v", f, res)
		}
	}
	if len(res.Imported) != 2 || len(res.Skipped) != 1 || res.Skipped[0].Reason != "unknownEpisode" {
		t.Fatalf("result %+v", res)
	}
	if !importExists(filepath.Join(rel, "Game.Show.S01E01.720p.WEB-DL.mkv")) {
		t.Fatal("the source must stay for seeding")
	}
	var files int
	var have []int32
	_ = e.pool.QueryRow(ctx, `SELECT count(*) FROM library_episode_files WHERE series_id=$1`, seriesID).Scan(&files)
	_ = e.pool.QueryRow(ctx, `SELECT episode_numbers FROM library_episode_files WHERE series_id=$1 AND relative_path LIKE '%E02-E03%'`, seriesID).Scan(&have)
	if files != 2 || len(have) != 2 {
		t.Fatalf("registered %d files, two-episode file holds %v", files, have)
	}
	res, err = d.importSeriesDownload(ctx, seriesID, dl, rel)
	if err != nil || len(res.Imported) != 0 {
		t.Fatalf("second import: %+v %v", res, err)
	}
}

// A movie whose recorded folder has gone (deleted since it was added) gets the folder back on import, inside its root;
// a recorded folder outside every root is still refused (issue #530).
func TestImportRecreatesMissingFolder(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	lib, dl := t.TempDir(), t.TempDir()
	var rootID, movieID, outsideID int64
	if err := e.pool.QueryRow(ctx, `INSERT INTO root_folders(path, media_type) VALUES($1,'movie') RETURNING id`, lib).Scan(&rootID); err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(lib, "Inception (2010) (tt1375666)") // recorded, but not on disk
	if err := e.pool.QueryRow(ctx, `INSERT INTO library_movies(tmdb_id, imdb_id, title, year, root_folder_id, path) VALUES(27205,'tt1375666','Inception',2010,$1,$2) RETURNING id`, rootID, gone).Scan(&movieID); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "Elsewhere (2010)")
	if err := e.pool.QueryRow(ctx, `INSERT INTO library_movies(tmdb_id, imdb_id, title, year, root_folder_id, path) VALUES(1,'tt1','Elsewhere',2010,$1,$2) RETURNING id`, rootID, outside).Scan(&outsideID); err != nil {
		t.Fatal(err)
	}
	d := &discoverAPI{db: e.pool, log: quiet}
	rel := filepath.Join(dl, "Inception.2010.1080p.BluRay.x264-GRP")
	importWrite(t, filepath.Join(rel, "Inception.2010.1080p.BluRay.x264-GRP.mkv"), 5000)
	res, err := d.importMovieDownload(ctx, movieID, dl, rel)
	if err != nil || len(res.Imported) != 1 {
		t.Fatalf("import into a missing folder: %v %+v", err, res)
	}
	if !importExists(filepath.Join(gone, "Inception (2010) Bluray-1080p.mkv")) {
		t.Fatal("the folder was not made again")
	}
	if _, err := d.importMovieDownload(ctx, outsideID, dl, rel); err == nil {
		t.Fatal("a folder outside every root must still be refused")
	}
	if importExists(outside) {
		t.Fatal("nothing may be created outside a root folder")
	}
}
