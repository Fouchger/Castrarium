package server

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"castrarium/internal/auth"
)

func dirExists(p string) bool { i, err := os.Stat(p); return err == nil && i.IsDir() }

// Move Files: changing the root folder (or the path) of a series, movie or artist with moveFiles moves the folder
// inside one file system; without it the old rules stay; a taken place or a path outside a root is refused.
func TestSeriesMoveFiles(t *testing.T) {
	e := setupSeriesLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	viewer, _ := e.member(t, o, "viewer@example.com", auth.Vote)
	parent := t.TempDir()
	rootA, rootB := filepath.Join(parent, "a"), filepath.Join(parent, "b")
	for _, d := range []string{rootA, rootB} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	idA, idB := e.addTVRoot(t, rootA), e.addTVRoot(t, rootB)
	show := filepath.Join(rootA, "Game Show (2011)")
	writeFile(t, filepath.Join(show, "Season 1", "Game.Show.S01E01.720p.HDTV.mkv"), 100)
	code, res := o.do("POST", "/api/v1/libraryimport/series", []map[string]any{{"path": show, "tmdbId": 1399}})
	want(t, "import", code, 200)
	id := int64(res["results"].([]any)[0].(map[string]any)["id"].(float64))
	one := fmt.Sprintf("/api/v1/library/series/%d", id)

	code, _ = o.do("PUT", one, map[string]any{"rootFolderId": idB})
	want(t, "a new root without Move Files is still refused", code, 400)
	code, _ = viewer.do("PUT", one, map[string]any{"rootFolderId": idB, "moveFiles": true})
	want(t, "moving needs ManageSettings", code, 403)
	code, _ = o.do("PUT", one, map[string]any{"rootFolderId": idB, "path": "/etc/x", "moveFiles": true})
	want(t, "a path outside a root", code, 400)

	code, s := o.do("PUT", one, map[string]any{"rootFolderId": idB, "moveFiles": true})
	want(t, "move", code, 200)
	newShow := filepath.Join(rootB, "Game Show (2011)")
	if s["path"] != newShow || s["rootFolderId"].(float64) != float64(idB) {
		t.Fatalf("after the move: %v %v", s["path"], s["rootFolderId"])
	}
	if !dirExists(newShow) || dirExists(show) {
		t.Fatal("the folder should be in the new root and gone from the old")
	}
	if s["episodeFileCount"].(float64) != 1 {
		t.Fatalf("the file is found again: %v", s["episodeFileCount"])
	}

	// a path in the same root (a rename of the folder), with a folder made on the way
	want2 := filepath.Join(rootB, "Shows", "Game Show")
	code, s = o.do("PUT", one, map[string]any{"path": want2, "moveFiles": true})
	want(t, "move by path", code, 200)
	if s["path"] != want2 || !dirExists(want2) || dirExists(newShow) {
		t.Fatalf("by path: %v", s["path"])
	}
	// the place is taken: a folder already there
	if err := os.MkdirAll(filepath.Join(rootA, "Game Show"), 0o755); err != nil {
		t.Fatal(err)
	}
	code, _ = o.do("PUT", one, map[string]any{"rootFolderId": idA, "moveFiles": true})
	want(t, "something is already at the new path", code, 409)
	if !dirExists(want2) {
		t.Fatal("a refused move leaves the folder where it was")
	}
	// bulk: the editor moves too
	if err := os.Remove(filepath.Join(rootA, "Game Show")); err != nil {
		t.Fatal(err)
	}
	code, r := o.do("PUT", "/api/v1/library/series/editor", map[string]any{"seriesIds": []int64{id}, "rootFolderId": idA, "moveFiles": true})
	want(t, "bulk move", code, 200)
	if r["updated"].(float64) != 1 || !dirExists(filepath.Join(rootA, "Game Show")) || dirExists(want2) {
		t.Fatalf("bulk: %v", r)
	}
	var p string
	if err := e.pool.QueryRow(context.Background(), `SELECT path FROM library_series WHERE id=$1`, id).Scan(&p); err != nil || !strings.HasSuffix(p, "Game Show") {
		t.Fatalf("path: %q %v", p, err)
	}
}

func TestMovieMoveFiles(t *testing.T) {
	e := setupLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	parent := t.TempDir()
	rootA, rootB := filepath.Join(parent, "a"), filepath.Join(parent, "b")
	for _, d := range []string{rootA, rootB} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	e.addRoot(t, rootA)
	idB := e.addRoot(t, rootB)
	dir := filepath.Join(rootA, "Movie 8 (2026)")
	writeFile(t, filepath.Join(dir, "Movie.8.2026.1080p.WEB-DL.mkv"), 100)
	code, out := o.do("POST", "/api/v1/libraryimport/movies", []map[string]any{{"path": dir, "tmdbId": 8}})
	want(t, "import", code, 200)
	id := int64(out["results"].([]any)[0].(map[string]any)["id"].(float64))
	code, m := o.do("PUT", fmt.Sprintf("/api/v1/library/movies/%d", id), map[string]any{"rootFolderId": idB, "moveFiles": true})
	want(t, "move", code, 200)
	nd := filepath.Join(rootB, "Movie 8 (2026)")
	if m["path"] != nd || !dirExists(nd) || dirExists(dir) || m["hasFile"] != true {
		t.Fatalf("after the move: %v hasFile=%v", m["path"], m["hasFile"])
	}
}

func TestArtistMoveFiles(t *testing.T) {
	musicBackfillAsync = false
	defer func() { musicBackfillAsync = true }()
	e, _ := setupMusicLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	parent := t.TempDir()
	rootA, rootB := filepath.Join(parent, "a"), filepath.Join(parent, "b")
	for _, d := range []string{rootA, rootB} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	e.addMusicRoot(t, rootA)
	idB := e.addMusicRoot(t, rootB)
	band := filepath.Join(rootA, "Band One")
	writeFile(t, filepath.Join(band, "Second Record (2005)", "01 Alpha.flac"), 10)
	code, out := o.do("POST", "/api/v1/libraryimport/music", []map[string]any{{"path": band, "mbid": mbBand1}})
	want(t, "import", code, 200)
	id := int64(out["results"].([]any)[0].(map[string]any)["id"].(float64))
	code, a := o.do("PUT", fmt.Sprintf("/api/v1/library/artists/%d", id), map[string]any{"rootFolderId": idB, "moveFiles": true})
	want(t, "move", code, 200)
	nd := filepath.Join(rootB, "Band One")
	if a["path"] != nd || !dirExists(nd) || dirExists(band) {
		t.Fatalf("after the move: %v", a["path"])
	}
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM library_track_files WHERE artist_id=$1`, id).Scan(&n); err != nil || n != 1 {
		t.Fatalf("track files after the move: %d %v", n, err)
	}
}
