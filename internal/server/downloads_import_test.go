package server

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The importer picks up completed downloads: a movie and a series are copied in and marked imported; a download whose
// torrent is gone, whose title is not in the library, or that holds nothing usable is marked failed with a reason; and
// qBittorrent being unreachable leaves the download completed for a later try.
func TestDownloadImporter(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	lib, tvlib, dl := t.TempDir(), t.TempDir(), t.TempDir()
	var mroot, troot, movie, series int64
	q := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.pool.QueryRow(ctx, `INSERT INTO root_folders(path, media_type) VALUES($1,'movie') RETURNING id`, lib).Scan(&mroot); err != nil {
		t.Fatal(err)
	}
	if err := e.pool.QueryRow(ctx, `INSERT INTO root_folders(path, media_type) VALUES($1,'tv') RETURNING id`, tvlib).Scan(&troot); err != nil {
		t.Fatal(err)
	}
	if err := e.pool.QueryRow(ctx, `INSERT INTO library_movies(tmdb_id, imdb_id, title, year, root_folder_id) VALUES(27205,'tt1375666','Inception',2010,$1) RETURNING id`, mroot).Scan(&movie); err != nil {
		t.Fatal(err)
	}
	if err := e.pool.QueryRow(ctx, `INSERT INTO library_series(tmdb_id, title, year, root_folder_id) VALUES(1399,'Game Show',2011,$1) RETURNING id`, troot).Scan(&series); err != nil {
		t.Fatal(err)
	}
	q(`INSERT INTO library_episodes(series_id, season_number, episode_number, title) VALUES($1,1,1,'Pilot')`, series)
	importWrite(t, filepath.Join(dl, "radarr", "download", "Inception.2010.1080p.BluRay-GRP", "Inception.2010.1080p.BluRay-GRP.mkv"), 2000)
	importWrite(t, filepath.Join(dl, "sonarr", "download", "Game.Show.S01E01.720p.WEB-DL.mkv"), 500)
	importWrite(t, filepath.Join(dl, "radarr", "download", "Junk", "readme.txt"), 5)

	add := func(kind string, tmdb any, hash, cat, state string) int64 {
		var id int64
		if err := e.pool.QueryRow(ctx, `INSERT INTO downloads(media_type, tmdb_id, title, info_hash, category, state, save_path, completed_at)
			VALUES($1,$2,'release',$3,$4,$5,$6, now()) RETURNING id`, kind, tmdb, hash, cat, state, filepath.Join(dl, strings.TrimSuffix(cat, "-download"), "download")).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	names := map[string]string{"h-movie": "Inception.2010.1080p.BluRay-GRP", "h-tv": "Game.Show.S01E01.720p.WEB-DL.mkv", "h-junk": "Junk", "h-notinlib": "Whatever"}
	dMovie := add("movie", 27205, "h-movie", "radarr-download", "completed")
	dTV := add("tv", 1399, "h-tv", "sonarr-download", "completed")
	dJunk := add("movie", 27205, "h-junk", "radarr-download", "completed")
	dNot := add("movie", 999999, "h-notinlib", "radarr-download", "completed")
	dGone := add("movie", 27205, "h-gone", "radarr-download", "completed")
	dMusic := add("music", 5, "h-music", "lidarr-download", "completed")
	dBusy := add("movie", 27205, "h-busy", "radarr-download", "downloading")

	app := newDownloadImporter(&downloadsAPI{db: e.pool, log: quiet}, &discoverAPI{db: e.pool, log: quiet})
	app.base = dl
	down := false
	app.nameOf = func(_ context.Context, _ int64, hash string) (string, error) {
		if down {
			return "", os.ErrDeadlineExceeded
		}
		if n, ok := names[hash]; ok {
			return n, nil
		}
		return "", errTorrentGone
	}
	state := func(id int64) (string, string) {
		var s, er string
		if err := e.pool.QueryRow(ctx, `SELECT state, error FROM downloads WHERE id=$1`, id).Scan(&s, &er); err != nil {
			t.Fatal(err)
		}
		return s, er
	}

	down = true
	if app.importOne(ctx) {
		t.Fatal("qBittorrent unreachable: nothing is done")
	}
	if s, _ := state(dMovie); s != "completed" {
		t.Fatalf("an unreachable qBittorrent leaves the download completed, got %s", s)
	}
	down = false
	n := 0
	for app.importOne(ctx) {
		n++
	}
	if n != 5 {
		t.Fatalf("five downloads are picked up, got %d", n)
	}
	for id, want := range map[int64]string{dMovie: "imported", dTV: "imported", dJunk: "failed", dNot: "failed", dGone: "failed", dMusic: "completed", dBusy: "downloading"} {
		if s, er := state(id); s != want {
			t.Errorf("download %d is %s (%s), want %s", id, s, er, want)
		}
	}
	for _, f := range []string{
		filepath.Join(lib, "Inception (2010) (tt1375666)", "Inception (2010) Bluray-1080p.mkv"),
		filepath.Join(tvlib, "Game Show", "Season 1", "Game Show - S01E01 - Pilot WEBDL-720p.mkv"),
		filepath.Join(dl, "radarr", "download", "Inception.2010.1080p.BluRay-GRP", "Inception.2010.1080p.BluRay-GRP.mkv"), // the source stays
	} {
		if !importExists(f) {
			t.Errorf("missing %s", f)
		}
	}
	var events int
	_ = e.pool.QueryRow(ctx, `SELECT count(*) FROM download_history WHERE event='imported'`).Scan(&events)
	if events != 2 {
		t.Errorf("two imported events, got %d", events)
	}
	if _, er := state(dNot); er != "The title is not in the library." {
		t.Errorf("error = %q", er)
	}
}
