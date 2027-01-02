package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/cache"
	"castrarium/internal/modules"
	"castrarium/internal/secrets"
	"castrarium/internal/tmdb"

	"github.com/redis/go-redis/v9"
)

// ---- unit tests (no database) ----

func TestParseMovieTerm(t *testing.T) {
	cases := []struct {
		in   string
		want movieTerm
	}{
		{"The Matrix (1999)", movieTerm{Title: "The Matrix", Year: 1999}},
		{"Heat.1995.1080p.BluRay.x264-GRP", movieTerm{Title: "Heat", Year: 1995}},
		{"Some Film (2000) (tt0147800)", movieTerm{Title: "Some Film", Year: 2000, ImdbID: "tt0147800"}},
		{"The Matrix (1999) {tmdb-603}", movieTerm{Title: "The Matrix", Year: 1999, TmdbID: 603}},
		{"Movie [tmdbid=42]", movieTerm{Title: "Movie", TmdbID: 42}},
		{"1923", movieTerm{Title: "1923"}},
		{"Blade Runner 2049", movieTerm{Title: "Blade Runner 2049"}},
		{"Plain Name", movieTerm{Title: "Plain Name"}},
	}
	for _, c := range cases {
		if got := parseMovieTerm(c.in); got != c.want {
			t.Errorf("%q: got %+v, want %+v", c.in, got, c.want)
		}
	}
}

func TestParseQuality(t *testing.T) {
	cases := []struct {
		in, quality, codec, group string
	}{
		{"The.Matrix.1999.1080p.BluRay.x264-GRP.mkv", "Bluray-1080p", "x264", "GRP"},
		{"Movie.2020.2160p.WEB-DL.DDP5.1.HEVC-NTb.mkv", "WEBDL-2160p", "x265", "NTb"},
		{"Movie 2020 1080p Remux AVC DTS-HD MA.mkv", "Remux-1080p", "x264", ""},
		{"Movie.720p.HDTV.x264-ABC.mkv", "HDTV-720p", "x264", "ABC"},
		{"Movie.2001.WEBRip.480p.mkv", "WEBRip-480p", "", ""},
		{"Movie (2001).DVDRip.avi", "DVD", "", ""},
		{"Movie (2001).mkv", "Unknown", "", ""},
		{"Movie.1080p.WEB-DL.mkv", "WEBDL-1080p", "", ""},
	}
	for _, c := range cases {
		q := parseQuality(c.in)
		if q.Quality != c.quality || q.VideoCodec != c.codec || q.Group != c.group {
			t.Errorf("%q: got %+v, want %s/%s/%s", c.in, q, c.quality, c.codec, c.group)
		}
	}
	if qualityRank(parseQuality("a.2160p.WEB-DL.mkv")) <= qualityRank(parseQuality("a.1080p.BluRay.mkv")) {
		t.Error("2160p must outrank 1080p")
	}
}

func TestIsMovieFile(t *testing.T) {
	for rel, want := range map[string]bool{
		"Movie.mkv": true, "sub/Movie.mp4": true, "Movie-trailer.mkv": false, "sample.mkv": false, "Movie.sample.mkv": false,
		"Extras/Making.mkv": false, "Featurettes/x.mkv": false, "Movie.srt": false, "Movie.nfo": false, "Samples/a.mkv": false, "._Movie.mkv": false,
	} {
		if got := isMovieFile(rel); got != want {
			t.Errorf("%s: %v, want %v", rel, got, want)
		}
	}
}

func TestContainingRoot(t *testing.T) {
	roots := []rootRow{{ID: 1, Path: "/data/movies"}, {ID: 2, Path: "/data/movies2/"}}
	for p, want := range map[string]int64{
		"/data/movies/Heat (1995)": 1, "/data/movies2/X": 2, "/data/movies": 0, "/data/movies2": 0, "/data/moviesX/a": 0,
		"/etc/passwd": 0, "/data/movies/../../etc": 0, "/data/movies/a/../b": 0, "relative/path": 0, "": 0,
	} {
		r, ok := containingRoot(roots, p)
		if (want != 0) != ok || r.ID != want {
			t.Errorf("%q: got %v %v, want root %d", p, r.ID, ok, want)
		}
	}
}

func TestTitleStatusLibraryFile(t *testing.T) {
	if got := (&titleState{libFile: true}).status(); got != 5 {
		t.Errorf("a library file must make a title available, got %d", got)
	}
	if got := (&titleState{libFile: true, blocked: true}).status(); got != 5 {
		t.Errorf("the library wins over the blocklist, got %d", got)
	}
	if got := (&titleState{reqs: []reqRow{{Status: reqApproved}}}).status(); got != 3 {
		t.Errorf("an approved request without a file stays processing, got %d", got)
	}
}

// ---- integration tests (PostgreSQL and Redis) ----

// setupLibrary is setup plus a TMDB stub that knows a few movies.
func setupLibrary(t *testing.T) *env {
	e := setup(t)
	tm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		movie := func(id int, title, date, imdb string) {
			fmt.Fprintf(w, `{"id":%d,"title":%q,"overview":"About %s","release_date":%q,"runtime":100,"imdb_id":%q,"poster_path":"/p%d.jpg","backdrop_path":null,
				"original_language":"en","original_title":"Orig %s","vote_average":7.5,"vote_count":12,"popularity":42.5,"genres":[{"name":"Action"}],"production_companies":[{"name":"Studio %d"}],
				"belongs_to_collection":{"id":9,"name":"The Collection"},
				"release_dates":{"results":[{"iso_3166_1":"US","release_dates":[{"certification":"R","type":3,"release_date":%q},{"certification":"","type":4,"release_date":"2000-05-05T00:00:00.000Z"}]}]}}`,
				id, title, title, date, imdb, id, title, id, date+"T00:00:00.000Z")
		}
		switch r.URL.Path {
		case "/movie/603":
			title := "The Matrix"
			if l := r.URL.Query().Get("language"); l != "en" {
				title += " [" + l + "]" // a folder lookup in another language gets the titles in that language
			}
			movie(603, title, "1999-03-31", "tt0133093")
		case "/movie/949":
			movie(949, "Heat", "1995-12-15", "tt0113277")
		case "/movie/1000":
			movie(1000, "Some Film", "2000-01-01", "tt0147800")
		case "/movie/7", "/movie/8":
			id := int(r.URL.Path[len("/movie/")] - '0')
			movie(id, fmt.Sprintf("Movie %d", id), "2026-01-02", "")
		case "/search/movie":
			switch r.URL.Query().Get("query") {
			case "Heat":
				w.Write([]byte(`{"results":[{"id":949,"title":"Heat","release_date":"1995-12-15","poster_path":"/h.jpg","overview":"o"},{"id":950,"title":"Heat 2","release_date":"2030-01-01"}]}`))
			default:
				w.Write([]byte(`{"results":[]}`))
			}
		case "/find/tt0147800":
			w.Write([]byte(`{"movie_results":[{"id":1000,"title":"Some Film","release_date":"2000-01-01"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(tm.Close)
	ro, err := redis.ParseURL(os.Getenv("CASTRARIUM_TEST_REDIS_URL"))
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(ro)
	t.Cleanup(func() { rdb.Close() })
	s := New(modules.Deps{DB: e.pool, Redis: rdb, TMDB: tmdb.New("k", tm.URL), Blobs: &cache.MemBlobs{}}, nil,
		fstest.MapFS{"index.html": {Data: []byte("x")}}, quiet, Options{Mailer: e.mailer, Secrets: secrets.NewRandom()})
	e.srv.Close()
	e.srv = httptest.NewServer(s.Handler())
	t.Cleanup(e.srv.Close)
	return e
}

func writeFile(t *testing.T, p string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (e *env) addRoot(t *testing.T, path string) int64 {
	t.Helper()
	var id int64
	if err := e.pool.QueryRow(context.Background(), `INSERT INTO root_folders(path, media_type) VALUES($1,'movie') RETURNING id`, path).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestMovieLibraryImportScanDelete(t *testing.T) {
	e := setupLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	viewer, _ := e.member(t, o, "viewer@example.com", auth.Vote)
	anon := &client{e: e, http: &http.Client{}}

	root := t.TempDir()
	outside := t.TempDir()
	rootID := e.addRoot(t, root)
	matrix := filepath.Join(root, "The Matrix (1999) {tmdb-603}")
	heat := filepath.Join(root, "Heat (1995)")
	writeFile(t, filepath.Join(matrix, "The.Matrix.1999.1080p.BluRay.x264-GRP.mkv"), 2000)
	writeFile(t, filepath.Join(matrix, "sample.mkv"), 10)
	writeFile(t, filepath.Join(matrix, "Extras", "making.mkv"), 10)
	writeFile(t, filepath.Join(heat, "Heat.1995.2160p.WEB-DL.mkv"), 3000)
	writeFile(t, filepath.Join(root, "Some Film (2000) (tt0147800)", "film.mp4"), 100)
	writeFile(t, filepath.Join(root, "Unknown Thing", "a.mkv"), 100)
	writeFile(t, filepath.Join(root, ".hidden", "a.mkv"), 100)
	writeFile(t, filepath.Join(outside, "keep.mkv"), 100)

	// permissions
	code, _ := anon.do("GET", "/api/v1/library/movies", nil)
	want(t, "signed out", code, 401)
	code, _ = viewer.do("GET", "/api/v1/library/movies", nil)
	want(t, "any signed-in user reads", code, 200)
	code, _ = viewer.do("POST", "/api/v1/library/movies/refresh", nil)
	want(t, "refresh needs ManageSettings", code, 403)
	code, _ = viewer.do("POST", "/api/v1/libraryimport/movies", []map[string]any{{"path": heat, "tmdbId": 949}})
	want(t, "import needs ManageSettings", code, 403)
	code, _ = viewer.do("GET", fmt.Sprintf("/api/v1/libraryimport/folders/%d/movies", rootID), nil)
	want(t, "import list needs ManageSettings", code, 403)

	// root folders
	code, folders := o.doList("GET", "/api/v1/libraryimport/folders?mediaType=movie")
	want(t, "folders", code, 200)
	if len(folders) != 1 || folders[0]["unmappedFolders"].(float64) != 4 || folders[0]["path"] != root {
		t.Fatalf("folders: %v", folders)
	}

	// the list of unmapped folders, with TMDB candidates
	code, page := o.do("GET", fmt.Sprintf("/api/v1/libraryimport/folders/%d/movies?page=1&pageSize=10", rootID), nil)
	want(t, "import list", code, 200)
	res := page["results"].([]any)
	if len(res) != 4 || page["pageInfo"].(map[string]any)["results"].(float64) != 4 {
		t.Fatalf("import list: %v", page)
	}
	byName := map[string]map[string]any{}
	for _, x := range res {
		m := x.(map[string]any)
		byName[m["folderName"].(string)] = m
	}
	mx := byName["The Matrix (1999) {tmdb-603}"]
	if mx["quality"] != "Bluray-1080p" || mx["fileCount"].(float64) != 1 || mx["size"].(float64) != 2000 ||
		mx["selected"].(map[string]any)["tmdbId"].(float64) != 603 || mx["parsed"].(map[string]any)["tmdbId"].(float64) != 603 {
		t.Fatalf("matrix folder: %v", mx)
	}
	if h := byName["Heat (1995)"]; h["selected"].(map[string]any)["tmdbId"].(float64) != 949 || len(h["candidates"].([]any)) != 2 || h["quality"] != "WEBDL-2160p" {
		t.Fatalf("heat folder: %v", h)
	}
	if f := byName["Some Film (2000) (tt0147800)"]; f["selected"].(map[string]any)["tmdbId"].(float64) != 1000 {
		t.Fatalf("imdb folder: %v", f)
	}
	if u := byName["Unknown Thing"]; u["selected"] != nil || len(u["candidates"].([]any)) != 0 {
		t.Fatalf("unmatched folder: %v", u)
	}

	// import: per-item results
	code, out := o.do("POST", "/api/v1/libraryimport/movies", []map[string]any{
		{"path": matrix, "tmdbId": 603},
		{"path": heat, "tmdbId": 949, "monitored": false},
		{"path": matrix, "tmdbId": 603},
		{"path": filepath.Join(root, "Unknown Thing"), "tmdbId": 603},
		{"path": outside, "tmdbId": 949},
		{"path": root + "/../" + filepath.Base(outside), "tmdbId": 949},
		{"path": root, "tmdbId": 949},
		{"path": filepath.Join(root, "Nope"), "tmdbId": 949},
		{"path": filepath.Join(root, "Unknown Thing"), "tmdbId": 0},
		{"path": filepath.Join(root, "Unknown Thing"), "tmdbId": 123456},
	})
	want(t, "import", code, 200)
	got := []int{}
	for _, x := range out["results"].([]any) {
		got = append(got, int(x.(map[string]any)["status"].(float64)))
	}
	if fmt.Sprint(got) != "[201 201 409 409 400 400 400 404 400 404]" {
		t.Fatalf("import statuses: %v (%v)", got, out)
	}
	for _, p := range []string{"The Matrix (1999) {tmdb-603}", "Heat (1995)"} { // nothing was moved or renamed
		if _, err := os.Stat(filepath.Join(root, p)); err != nil {
			t.Fatal(err)
		}
	}
	code, folders = o.doList("GET", "/api/v1/libraryimport/folders")
	if folders[0]["unmappedFolders"].(float64) != 2 {
		t.Fatalf("unmapped after import: %v", folders)
	}

	// the library
	code, lib := o.do("GET", "/api/v1/library/movies?sort=title&dir=asc", nil)
	want(t, "list", code, 200)
	list := lib["results"].([]any)
	if len(list) != 2 || list[0].(map[string]any)["title"] != "Heat" {
		t.Fatalf("list: %v", lib)
	}
	hm := list[0].(map[string]any)
	if hm["status"] != "downloaded" || hm["hasFile"] != true || hm["quality"] != "WEBDL-2160p" || hm["sizeOnDisk"].(float64) != 3000 ||
		hm["monitored"] != false || hm["source"] != "import" || hm["certification"] != "R" || hm["year"].(float64) != 1995 ||
		hm["collection"].(map[string]any)["name"] != "The Collection" || hm["rootFolderId"].(float64) != float64(rootID) || hm["path"] != heat {
		t.Fatalf("heat: %v", hm)
	}
	mm := list[1].(map[string]any)
	if mm["sizeOnDisk"].(float64) != 2000 { // the sample and the extra do not count
		t.Fatalf("matrix size: %v", mm)
	}
	for filter, n := range map[string]int{"all": 2, "monitored": 1, "unmonitored": 1, "downloaded": 2, "missing": 0, "requested": 0} {
		_, r := o.do("GET", "/api/v1/library/movies?filter="+filter, nil)
		if len(r["results"].([]any)) != n {
			t.Errorf("filter %s: %v", filter, r["results"])
		}
	}
	_, r := o.do("GET", "/api/v1/library/movies?q=mat", nil)
	if len(r["results"].([]any)) != 1 {
		t.Errorf("search: %v", r)
	}
	_, r = o.do("GET", "/api/v1/library/movies?sort=size&dir=desc&pageSize=1&page=2", nil)
	if r["pageInfo"].(map[string]any)["pages"].(float64) != 2 || r["results"].([]any)[0].(map[string]any)["title"] != "The Matrix" {
		t.Errorf("paging and size sort: %v", r)
	}

	// one movie, with its files
	id := int64(mm["id"].(float64))
	code, one := o.do("GET", fmt.Sprintf("/api/v1/library/movies/%d", id), nil)
	want(t, "get", code, 200)
	files := one["files"].([]any)
	if len(files) != 1 || files[0].(map[string]any)["relativePath"] != "The.Matrix.1999.1080p.BluRay.x264-GRP.mkv" || files[0].(map[string]any)["releaseGroup"] != "GRP" {
		t.Fatalf("files: %v", one)
	}
	code, _ = o.do("GET", "/api/v1/library/movies/99999", nil)
	want(t, "get missing", code, 404)
	code, lk := o.do("GET", "/api/v1/library/movies/lookup?tmdbId=603", nil)
	if code != 200 || lk["id"].(float64) != float64(id) {
		t.Fatalf("lookup: %d %v", code, lk)
	}
	code, _ = o.do("GET", "/api/v1/library/movies/lookup?tmdbId=5", nil)
	want(t, "lookup missing", code, 404)

	// rescan: a file removed from disk goes, a new one comes
	if err := os.Remove(filepath.Join(matrix, "The.Matrix.1999.1080p.BluRay.x264-GRP.mkv")); err != nil {
		t.Fatal(err)
	}
	code, one = o.do("POST", fmt.Sprintf("/api/v1/library/movies/%d/refresh", id), nil)
	want(t, "refresh one", code, 200)
	if one["hasFile"] != false || one["status"] != "missing" || one["sizeOnDisk"].(float64) != 0 {
		t.Fatalf("after removing the file: %v", one)
	}
	writeFile(t, filepath.Join(matrix, "The.Matrix.1999.720p.HDTV.x264-ABC.mkv"), 500)
	code, one = o.do("POST", "/api/v1/library/movies/refresh", nil)
	want(t, "refresh all", code, 202)
	deadline := time.Now().Add(20 * time.Second)
	for {
		_, st := o.do("GET", "/api/v1/library/movies/refresh/status", nil)
		if st["running"] == false && st["finishedAt"] != nil {
			if st["total"].(float64) != 2 || st["done"].(float64) != 2 {
				t.Fatalf("refresh status: %v", st)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("refresh did not finish: %v", st)
		}
		time.Sleep(50 * time.Millisecond)
	}
	_, one = o.do("GET", fmt.Sprintf("/api/v1/library/movies/%d", id), nil)
	if one["quality"] != "HDTV-720p" || one["status"] != "downloaded" {
		t.Fatalf("after the new file: %v", one)
	}

	// edit
	code, _ = viewer.do("PUT", fmt.Sprintf("/api/v1/library/movies/%d", id), map[string]any{"monitored": false})
	want(t, "edit needs ManageSettings", code, 403)
	code, one = o.do("PUT", fmt.Sprintf("/api/v1/library/movies/%d", id), map[string]any{"monitored": false})
	if code != 200 || one["monitored"] != false {
		t.Fatalf("monitored: %d %v", code, one)
	}
	code, _ = o.do("PUT", fmt.Sprintf("/api/v1/library/movies/%d", id), map[string]any{"path": outside})
	want(t, "path outside the roots", code, 400)
	code, _ = o.do("PUT", fmt.Sprintf("/api/v1/library/movies/%d", id), map[string]any{"path": root + "/../x"})
	want(t, "path with ..", code, 400)
	code, _ = o.do("PUT", fmt.Sprintf("/api/v1/library/movies/%d", id), map[string]any{"rootFolderId": 9999})
	want(t, "unknown root", code, 400)
	code, _ = o.do("PUT", fmt.Sprintf("/api/v1/library/movies/%d", id), map[string]any{"path": heat})
	want(t, "path of another movie", code, 409)

	// delete: a path that leaves the roots is never removed
	if _, err := e.pool.Exec(context.Background(), `UPDATE library_movies SET path=$1 WHERE id=$2`, outside, id); err != nil {
		t.Fatal(err)
	}
	code, _ = o.do("DELETE", fmt.Sprintf("/api/v1/library/movies/%d?deleteFiles=true", id), nil)
	want(t, "delete outside", code, 400)
	if _, err := os.Stat(filepath.Join(outside, "keep.mkv")); err != nil {
		t.Fatalf("a file outside the roots was touched: %v", err)
	}
	if _, err := os.Stat(root); err != nil {
		t.Fatal(err)
	}
	code, _ = viewer.do("DELETE", fmt.Sprintf("/api/v1/library/movies/%d", id), nil)
	want(t, "delete needs ManageSettings", code, 403)
	// without deleteFiles the folder stays
	code, _ = o.do("DELETE", fmt.Sprintf("/api/v1/library/movies/%d", id), nil)
	want(t, "delete row", code, 204)
	if _, err := os.Stat(filepath.Join(outside, "keep.mkv")); err != nil {
		t.Fatal(err)
	}
	// with deleteFiles the movie's folder goes, the root does not
	hid := int64(hm["id"].(float64))
	code, _ = o.do("DELETE", fmt.Sprintf("/api/v1/library/movies/%d?deleteFiles=true", hid), nil)
	want(t, "delete with files", code, 204)
	if _, err := os.Stat(heat); !os.IsNotExist(err) {
		t.Fatalf("heat folder still there: %v", err)
	}
	if _, err := os.Stat(matrix); err != nil {
		t.Fatalf("another movie's folder was removed: %v", err)
	}
	code, _ = o.do("DELETE", fmt.Sprintf("/api/v1/library/movies/%d", hid), nil)
	want(t, "delete twice", code, 404)
}

func TestMovieLibraryRequestPickup(t *testing.T) {
	e := setupLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	ann, _ := e.member(t, o, "ann@example.com", auth.Request)
	auto, _ := e.member(t, o, "auto@example.com", auth.Request|auth.AutoApproveMovie)
	mgr, _ := e.member(t, o, "mgr@example.com", auth.ManageRequests)

	count := func() int {
		var n int
		if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM library_movies`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	// a pending request is not in the library; an auto-approved one is, at once
	code, _ := ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 7})
	want(t, "pending request", code, 201)
	if count() != 0 {
		t.Fatal("a pending request must not reach the library")
	}
	code, _ = auto.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 8})
	want(t, "auto request", code, 201)
	if count() != 1 {
		t.Fatalf("auto-approved request: %d library rows", count())
	}
	// approving the pending one adds it
	var reqID int64
	if err := e.pool.QueryRow(context.Background(), `SELECT id FROM media_requests WHERE tmdb_id=7`).Scan(&reqID); err != nil {
		t.Fatal(err)
	}
	code, _ = mgr.do("POST", fmt.Sprintf("/api/v1/request/%d/approve", reqID), nil)
	want(t, "approve", code, 200)
	if count() != 2 {
		t.Fatalf("approved request: %d library rows", count())
	}
	// once per title, however often the pickup runs
	d := &discoverAPI{db: e.pool, tm: tmdb.New("", ""), blobs: &cache.MemBlobs{}, log: quiet}
	d.ensureRequestedMovies(context.Background())
	d.ensureRequestedMovies(context.Background())
	if count() != 2 {
		t.Fatalf("pickup is not idempotent: %d", count())
	}

	// no root folder: no root, no path. Status requested, no file.
	_, lib := o.do("GET", "/api/v1/library/movies?filter=requested", nil)
	res := lib["results"].([]any)
	if len(res) != 2 {
		t.Fatalf("requested filter: %v", lib)
	}
	m7 := res[0].(map[string]any)
	if res[0].(map[string]any)["tmdbId"].(float64) != 7 {
		m7 = res[1].(map[string]any)
	}
	if m7["status"] != "requested" || m7["source"] != "request" || m7["hasFile"] != false || m7["monitored"] != true || m7["rootFolderId"] != nil || m7["path"] != nil ||
		m7["requested"].(map[string]any)["count"].(float64) != 1 || m7["requested"].(map[string]any)["by"].([]any)[0] != "ann" {
		t.Fatalf("requested movie: %v", m7)
	}
	// somebody without the right to see all requests gets the count, not the names
	_, lib = ann.do("GET", "/api/v1/library/movies?filter=requested", nil)
	if by := lib["results"].([]any)[0].(map[string]any)["requested"].(map[string]any)["by"].([]any); len(by) != 0 {
		t.Fatalf("requesters leaked: %v", by)
	}
	// it is processing in the request views while there is no file
	_, mv := ann.do("GET", "/api/v1/movie/7", nil)
	if mv["mediaInfo"].(map[string]any)["status"].(float64) != 3 {
		t.Fatalf("processing: %v", mv["mediaInfo"])
	}

	// a root folder appears and the movie's folder is on disk: the next scan adopts it and the title becomes available
	root := t.TempDir()
	rootID := e.addRoot(t, root)
	if _, err := e.pool.Exec(context.Background(), `UPDATE library_movies SET root_folder_id=$1`, rootID); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(root, "Movie 7 (2026)")
	writeFile(t, filepath.Join(folder, "Movie.7.2026.1080p.WEB-DL.mkv"), 1000)
	id := int64(m7["id"].(float64))
	code, one := o.do("POST", fmt.Sprintf("/api/v1/library/movies/%d/refresh", id), nil)
	want(t, "refresh adopts the folder", code, 200)
	if one["path"] != folder || one["status"] != "downloaded" || one["quality"] != "WEBDL-1080p" {
		t.Fatalf("adopted: %v", one)
	}
	_, mv = ann.do("GET", "/api/v1/movie/7", nil)
	if mv["mediaInfo"].(map[string]any)["status"].(float64) != 5 {
		t.Fatalf("title page after a library file: %v", mv["mediaInfo"])
	}
	// the SQL the request filters use agrees with titleState
	var st int
	if err := e.pool.QueryRow(context.Background(), `SELECT `+mediaStatusSQL+` FROM media_requests r WHERE r.id=$1`, reqID).Scan(&st); err != nil || st != 5 {
		t.Fatalf("mediaStatusSQL: %d %v", st, err)
	}
	var other int
	if err := e.pool.QueryRow(context.Background(), `SELECT `+mediaStatusSQL+` FROM media_requests r WHERE r.tmdb_id=8`).Scan(&other); err != nil || other != 3 {
		t.Fatalf("mediaStatusSQL without a file: %d %v", other, err)
	}
	_, reqs := mgr.do("GET", "/api/v1/request?filter=available", nil)
	if len(reqs["results"].([]any)) != 1 { // the approved request of a movie that now has a file is completed by the sweep (#94)
		t.Fatalf("available filter: %v", reqs["results"])
	}
	_, cnt := mgr.do("GET", "/api/v1/request/count", nil)
	if cnt["available"].(float64) != 1 || cnt["processing"].(float64) != 1 {
		t.Fatalf("request counts: %v", cnt)
	}
	// and a new request for a title the library holds a file for is refused
	code, _ = auto.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 7})
	want(t, "already available", code, 409)

	// root folders that hold movies cannot be removed
	used, err := d.movieLibraryUsesRootPath(context.Background(), root)
	if err != nil || !used {
		t.Fatalf("root folder in use: %v %v", used, err)
	}
	if used, _ := d.movieLibraryUsesRootPath(context.Background(), "/nowhere"); used {
		t.Fatal("an unknown root folder is not in use")
	}
	_ = strings.TrimSpace
}

// A requested movie is already in the library without a folder. Importing the folder that holds it must give it
// that folder (it used to answer "already in the library"), and a second import must say where the movie is.
func TestMovieLibraryImportAdoptsRequested(t *testing.T) {
	e := setupLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	auto, _ := e.member(t, o, "auto@example.com", auth.Request|auth.AutoApproveMovie)
	code, _ := auto.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 8})
	want(t, "auto request", code, 201)

	root := t.TempDir()
	e.addRoot(t, root)
	dir := filepath.Join(root, "Movie 8 (2026)")
	writeFile(t, filepath.Join(dir, "Movie.8.2026.1080p.WEB-DL.mkv"), 500)

	code, out := o.do("POST", "/api/v1/libraryimport/movies", []map[string]any{{"path": dir, "tmdbId": 8}})
	want(t, "import", code, 200)
	res := out["results"].([]any)[0].(map[string]any)
	if res["status"].(float64) != 201 || res["id"] == nil {
		t.Fatalf("import of a requested movie: %v", res)
	}
	var n int
	var path string
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*), max(path) FROM library_movies WHERE tmdb_id=8`).Scan(&n, &path); err != nil {
		t.Fatal(err)
	}
	if n != 1 || path != dir {
		t.Fatalf("library rows for the movie: %d, path %q", n, path)
	}
	var files int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM library_movie_files WHERE movie_id=$1`, int64(res["id"].(float64))).Scan(&files); err != nil || files != 1 {
		t.Fatalf("files after import: %d %v", files, err)
	}
	code, out = o.do("POST", "/api/v1/libraryimport/movies", []map[string]any{{"path": dir, "tmdbId": 8}})
	want(t, "import again", code, 200)
	again := out["results"].([]any)[0].(map[string]any)
	if again["status"].(float64) != 409 || !strings.Contains(again["error"].(string), dir) {
		t.Fatalf("second import: %v", again)
	}

	// the search box
	code, list := o.doList("GET", "/api/v1/libraryimport/lookup?term=Heat%201995")
	want(t, "lookup by title", code, 200)
	if len(list) == 0 {
		t.Fatalf("lookup returned nothing: %v", list)
	}
	code, list = o.doList("GET", "/api/v1/libraryimport/lookup?term=tt0147800")
	want(t, "lookup by imdb id", code, 200)
	if len(list) != 1 || list[0]["tmdbId"].(float64) != 1000 {
		t.Fatalf("lookup by imdb id: %v", list)
	}
	code, _ = o.do("GET", "/api/v1/libraryimport/lookup?term=", nil)
	want(t, "empty term", code, 400)
	code, _ = auto.do("GET", "/api/v1/libraryimport/lookup?term=Heat", nil)
	want(t, "lookup needs ManageSettings", code, 403)
}

// Library Import lists every folder at once (no scan, no TMDB) and looks them up one by one, as Sonarr's page does.
func TestMovieLibraryImportListAllAndFolderLookup(t *testing.T) {
	e := setupLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	viewer, _ := e.member(t, o, "viewer@example.com", auth.Vote)

	root := t.TempDir()
	rootID := e.addRoot(t, root)
	for i := 0; i < 40; i++ { // more than one page of the old endpoint
		writeFile(t, filepath.Join(root, fmt.Sprintf("Filler %02d (2001)", i), "a.mkv"), 10)
	}
	writeFile(t, filepath.Join(root, "Heat (1995)", "Heat.1995.2160p.WEB-DL.mkv"), 3000)
	writeFile(t, filepath.Join(root, ".hidden", "a.mkv"), 10)

	code, all := o.do("GET", fmt.Sprintf("/api/v1/libraryimport/folders/%d/movies?lookup=false", rootID), nil)
	want(t, "list all", code, 200)
	res := all["results"].([]any)
	if len(res) != 41 || all["total"].(float64) != 41 {
		t.Fatalf("list all: %d folders, total %v", len(res), all["total"])
	}
	first := res[0].(map[string]any)
	if _, has := first["candidates"]; has || first["folderName"] == nil || first["path"] == nil || first["parsed"] == nil {
		t.Fatalf("list entry should carry the name, path and parsed term only: %v", first)
	}

	writeFile(t, filepath.Join(root, "The Matrix (1999) {tmdb-603}", "m.mkv"), 10)
	for lang, title := range map[string]string{"": "The Matrix", "fr": "The Matrix [fr]", "xx-bad": "The Matrix"} {
		code, byID := o.do("GET", fmt.Sprintf("/api/v1/libraryimport/folders/%d/lookup?name=%s&language=%s", rootID, "The%20Matrix%20(1999)%20%7Btmdb-603%7D", lang), nil)
		want(t, "lookup by id "+lang, code, 200)
		cs := byID["candidates"].([]any)
		if len(cs) != 1 || cs[0].(map[string]any)["title"] != title {
			t.Errorf("language %q: candidates %v, want title %q", lang, cs, title)
		}
	}

	code, one := o.do("GET", fmt.Sprintf("/api/v1/libraryimport/folders/%d/lookup?name=%s", rootID, "Heat%20(1995)"), nil)
	want(t, "folder lookup", code, 200)
	if one["quality"] != "WEBDL-2160p" || one["size"].(float64) != 3000 || one["selected"].(map[string]any)["tmdbId"].(float64) != 949 || len(one["candidates"].([]any)) != 2 {
		t.Fatalf("folder lookup: %v", one)
	}
	for _, bad := range []string{"", "..", ".", "a%2Fb", "..%2F..%2Fetc"} {
		code, _ = o.do("GET", fmt.Sprintf("/api/v1/libraryimport/folders/%d/lookup?name=%s", rootID, bad), nil)
		want(t, "bad name "+bad, code, 400)
	}
	code, _ = o.do("GET", fmt.Sprintf("/api/v1/libraryimport/folders/%d/lookup?name=Nope", rootID), nil)
	want(t, "missing folder", code, 404)
	code, _ = o.do("GET", "/api/v1/libraryimport/folders/99999/lookup?name=Heat", nil)
	want(t, "missing root", code, 404)
	code, _ = viewer.do("GET", fmt.Sprintf("/api/v1/libraryimport/folders/%d/lookup?name=Heat%%20(1995)", rootID), nil)
	want(t, "lookup needs ManageSettings", code, 403)
}

// A movie TMDB no longer has cannot be put in the library: its approved request becomes Failed, and Retry
// puts it back to Approved. A TMDB outage (not a 404) leaves the request alone.
func TestMovieRequestPickupMarksFailed(t *testing.T) {
	e := setupLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	mgr, _ := e.member(t, o, "mgr@example.com", auth.ManageRequests)

	for _, id := range []int{91, 92} {
		if _, err := e.pool.Exec(context.Background(), `INSERT INTO media_requests(media_type, tmdb_id, requested_by, status) VALUES('movie',$1,(SELECT id FROM users ORDER BY id LIMIT 1),2)`, id); err != nil {
			t.Fatal(err)
		}
	}

	tm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/movie/91") {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "down", http.StatusBadGateway)
	}))
	defer tm.Close()
	d := &discoverAPI{db: e.pool, tm: tmdb.New("k", tm.URL), blobs: &cache.MemBlobs{}, log: quiet}
	d.ensureRequestedMovies(context.Background())

	status := func(id int) int {
		var s int
		if err := e.pool.QueryRow(context.Background(), `SELECT status FROM media_requests WHERE tmdb_id=$1`, id).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	if status(91) != reqFailed {
		t.Fatalf("a movie TMDB does not have: status %d, want failed", status(91))
	}
	if status(92) != reqApproved {
		t.Fatalf("a TMDB outage must leave the request approved: status %d", status(92))
	}
	var id int64
	if err := e.pool.QueryRow(context.Background(), `SELECT id FROM media_requests WHERE tmdb_id=91`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	code, _ := mgr.do("POST", fmt.Sprintf("/api/v1/request/%d/retry", id), nil)
	want(t, "retry", code, 200)
	// The server's own TMDB stub does not have the movie either, so the retry fails again at once: Failed is not sticky-wrong.
	if st := status(91); st != reqApproved && st != reqFailed {
		t.Fatalf("after retry: status %d", st)
	}

	code, pf := o.do("GET", "/api/v1/discover/preferences", nil)
	want(t, "preferences", code, 200)
	if pf["locale"] == "" || pf["discoverRegion"] == "" || pf["streamingRegion"] == "" {
		t.Fatalf("preferences: %v", pf)
	}
}

// Rename movie files: preview shows the new names and the folder, apply renames the ticked files, the folder
// only when asked; nothing is overwritten and a refresh keeps the quality and codec.
func TestMovieRenameFiles(t *testing.T) {
	e := setupLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	viewer, _ := e.member(t, o, "viewer@example.com", auth.Vote)
	root := t.TempDir()
	e.addRoot(t, root)
	dir := filepath.Join(root, "Movie.8.messy")
	writeFile(t, filepath.Join(dir, "Movie.8.2026.1080p.WEB-DL.x264-GRP.mkv"), 100)
	writeFile(t, filepath.Join(dir, "Movie.8.2026.1080p.WEB-DL.x264-GRP.srt"), 10)
	code, out := o.do("POST", "/api/v1/libraryimport/movies", []map[string]any{{"path": dir, "tmdbId": 8}})
	want(t, "import", code, 200)
	id := int64(out["results"].([]any)[0].(map[string]any)["id"].(float64))
	base := fmt.Sprintf("/api/v1/library/movies/%d/rename", id)

	code, _ = viewer.do("POST", base, map[string]any{"fileIds": []int64{1}})
	want(t, "apply needs ManageSettings", code, 403)
	code, d := o.do("GET", base, nil)
	want(t, "preview", code, 200)
	items := d["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("preview: %v", d)
	}
	it := items[0].(map[string]any)
	title := it["to"].(string)
	if !strings.HasPrefix(title, "Movie 8 (2026) ") || !strings.HasSuffix(title, ".mkv") || it["status"] != "rename" {
		t.Fatalf("new name: %v", it)
	}
	folder := d["folder"].(map[string]any)
	if folder["to"] != "Movie 8 (2026)" || folder["status"] != "rename" {
		t.Fatalf("folder: %v", folder)
	}
	fid := int64(it["fileId"].(float64))
	// the preview lists the subtitle file with the video
	if ex, _ := it["extras"].([]any); len(ex) != 1 || ex[0].(map[string]any)["from"] != "Movie.8.2026.1080p.WEB-DL.x264-GRP.srt" ||
		ex[0].(map[string]any)["to"] != strings.TrimSuffix(title, ".mkv")+".srt" || ex[0].(map[string]any)["status"] != "rename" {
		t.Fatalf("preview extras: %v", it["extras"])
	}

	code, res := o.do("POST", base, map[string]any{"fileIds": []int64{fid}, "renameFolder": true})
	want(t, "apply", code, 200)
	if res["renamed"].(float64) != 1 || res["folder"] != "renamed" {
		t.Fatalf("apply: %v", res)
	}
	newDir := filepath.Join(root, "Movie 8 (2026)")
	if _, err := os.Stat(filepath.Join(newDir, title)); err != nil {
		t.Fatalf("renamed file: %v", err)
	}
	// the subtitle file beside the video is renamed with it (Radarr renames the extra files too)
	if _, err := os.Stat(filepath.Join(newDir, strings.TrimSuffix(title, ".mkv")+".srt")); err != nil {
		t.Fatalf("the subtitle file is renamed with the video: %v", err)
	}
	if _, err := os.Stat(filepath.Join(newDir, "Movie.8.2026.1080p.WEB-DL.x264-GRP.srt")); !os.IsNotExist(err) {
		t.Fatal("the subtitle file must not keep its old name")
	}
	if res["extrasRenamed"].(float64) != 1 || res["extrasNotRenamed"].(float64) != 0 {
		t.Fatalf("extras: %v", res)
	}
	var path, codec string
	if err := e.pool.QueryRow(context.Background(), `SELECT m.path, f.video_codec FROM library_movies m JOIN library_movie_files f ON f.movie_id=m.id WHERE m.id=$1`, id).Scan(&path, &codec); err != nil || path != newDir {
		t.Fatalf("path after rename: %q %v", path, err)
	}
	code, _ = o.do("POST", fmt.Sprintf("/api/v1/library/movies/%d/refresh", id), nil)
	want(t, "refresh", code, 200)
	if err := e.pool.QueryRow(context.Background(), `SELECT video_codec FROM library_movie_files WHERE movie_id=$1`, id).Scan(&codec); err != nil || codec != "x264" {
		t.Fatalf("codec after rename and refresh: %q %v", codec, err)
	}
	code, d = o.do("GET", base, nil)
	want(t, "preview after", code, 200)
	if len(d["items"].([]any)) != 0 || d["folder"] != nil {
		t.Fatalf("nothing left to rename: %v", d)
	}
}

// Library Import offers Radarr's Monitor choices for a movie: Movie Only, Movie and Collection and None. The choice sets
// monitored, and Movie and Collection is kept for a movie that belongs to a collection. Older callers send monitored.
func TestMovieLibraryImportMonitorChoices(t *testing.T) {
	e := setupLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	auto, _ := e.member(t, o, "auto@example.com", auth.Request|auth.AutoApproveMovie)
	code, _ := auto.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 8})
	want(t, "auto request", code, 201)

	root := t.TempDir()
	e.addRoot(t, root)
	dirs := map[int]string{}
	for _, id := range []int{603, 949, 1000, 7, 8} {
		dirs[id] = filepath.Join(root, fmt.Sprintf("Movie %d (2026)", id))
		writeFile(t, filepath.Join(dirs[id], "Movie.2026.1080p.WEB-DL.mkv"), 100)
	}
	code, out := o.do("POST", "/api/v1/libraryimport/movies", []map[string]any{
		{"path": dirs[603], "tmdbId": 603, "monitor": "movieAndCollection"},
		{"path": dirs[949], "tmdbId": 949, "monitor": "none"},
		{"path": dirs[1000], "tmdbId": 1000, "monitored": false},
		{"path": dirs[7], "tmdbId": 7, "monitor": "everything"},
		{"path": dirs[8], "tmdbId": 8, "monitor": "movieAndCollection"}, // requested first: it is given its folder
	})
	want(t, "import", code, 200)
	got := []int{}
	for _, x := range out["results"].([]any) {
		got = append(got, int(x.(map[string]any)["status"].(float64)))
	}
	if fmt.Sprint(got) != "[201 201 201 400 201]" {
		t.Fatalf("import statuses: %v (%v)", got, out)
	}
	for tmdb, w := range map[int][2]bool{603: {true, true}, 949: {false, false}, 1000: {false, false}, 8: {true, true}} {
		var mon, coll bool
		if err := e.pool.QueryRow(context.Background(), `SELECT monitored, collection_monitored FROM library_movies WHERE tmdb_id=$1`, tmdb).Scan(&mon, &coll); err != nil {
			t.Fatal(err)
		}
		if mon != w[0] || coll != w[1] {
			t.Errorf("movie %d: monitored %v, collection %v; want %v", tmdb, mon, coll, w)
		}
	}
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM library_movies WHERE tmdb_id=7`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("a refused choice must add nothing: %d %v", n, err)
	}
}

// The list carries the facts the Movies page sorts and filters on: the other release dates, TMDB's rating and popularity
// and the original title.
func TestMovieListCarriesReleaseDatesAndRating(t *testing.T) {
	e := setupLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	root := t.TempDir()
	e.addRoot(t, root)
	dir := filepath.Join(root, "The Matrix (1999)")
	writeFile(t, filepath.Join(dir, "The.Matrix.1999.1080p.BluRay.mkv"), 1000)
	code, _ := o.do("POST", "/api/v1/libraryimport/movies", []map[string]any{{"path": dir, "tmdbId": 603}})
	want(t, "import", code, 200)
	code, body := o.do("GET", "/api/v1/library/movies", nil)
	want(t, "list", code, 200)
	res, _ := body["results"].([]any)
	if len(res) != 1 {
		t.Fatalf("list: %v", body)
	}
	m := res[0].(map[string]any)
	if m["digitalRelease"] != "2000-05-05" || m["rating"] != 7.5 || m["popularity"] != 42.5 || m["originalTitle"] != "Orig The Matrix" {
		t.Fatalf("movie = %v", m)
	}
}

// A movie added before migration 0023 has no original title; the backfill after start refreshes it once.
func TestMovieBackfillFillsNewerDetails(t *testing.T) {
	old := movieBackfillDelay
	movieBackfillDelay = 3 * time.Second
	t.Cleanup(func() { movieBackfillDelay = old })
	e := setupLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	root := t.TempDir()
	e.addRoot(t, root)
	dir := filepath.Join(root, "The Matrix (1999)")
	writeFile(t, filepath.Join(dir, "The.Matrix.1999.1080p.BluRay.mkv"), 1000)
	code, _ := o.do("POST", "/api/v1/libraryimport/movies", []map[string]any{{"path": dir, "tmdbId": 603}})
	want(t, "import", code, 200)
	if _, err := e.pool.Exec(context.Background(), `UPDATE library_movies SET original_title='', rating=NULL, popularity=NULL`); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		_, body := o.do("GET", "/api/v1/library/movies", nil)
		if res, _ := body["results"].([]any); len(res) == 1 {
			if m := res[0].(map[string]any); m["originalTitle"] == "Orig The Matrix" && m["rating"] == 7.5 {
				return
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatal("the backfill did not fill in the movie's details")
}

// Minimum Availability and tags: a movie starts Announced without tags, Library Import can set the availability, the edit
// (one movie, as Select Movies sends it) sets both, and a value Radarr does not have is refused. #433
func TestMovieMinimumAvailabilityAndTags(t *testing.T) {
	e := setupLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	root := t.TempDir()
	e.addRoot(t, root)
	a, b := filepath.Join(root, "Movie 603 (2026)"), filepath.Join(root, "Movie 949 (2026)")
	writeFile(t, filepath.Join(a, "Movie.2026.1080p.WEB-DL.mkv"), 100)
	writeFile(t, filepath.Join(b, "Movie.2026.1080p.WEB-DL.mkv"), 100)
	code, out := o.do("POST", "/api/v1/libraryimport/movies", []map[string]any{
		{"path": a, "tmdbId": 603, "monitor": "movieOnly", "minimumAvailability": "released"},
		{"path": b, "tmdbId": 949, "monitor": "movieOnly"},
		{"path": filepath.Join(root, "x"), "tmdbId": 7, "minimumAvailability": "soon"},
	})
	want(t, "import", code, 200)
	got := []int{}
	for _, x := range out["results"].([]any) {
		got = append(got, int(x.(map[string]any)["status"].(float64)))
	}
	if fmt.Sprint(got) != "[201 201 400]" {
		t.Fatalf("import statuses: %v", got)
	}
	var idA, idB int64
	e.pool.QueryRow(context.Background(), `SELECT id FROM library_movies WHERE tmdb_id=603`).Scan(&idA)
	e.pool.QueryRow(context.Background(), `SELECT id FROM library_movies WHERE tmdb_id=949`).Scan(&idB)
	_, ma := o.do("GET", fmt.Sprintf("/api/v1/library/movies/%d", idA), nil)
	_, mb := o.do("GET", fmt.Sprintf("/api/v1/library/movies/%d", idB), nil)
	if ma["minimumAvailability"] != "released" || mb["minimumAvailability"] != "announced" || len(mb["tags"].([]any)) != 0 {
		t.Fatalf("after import: %v / %v", ma["minimumAvailability"], mb["minimumAvailability"])
	}
	code, mb = o.do("PUT", fmt.Sprintf("/api/v1/library/movies/%d", idB), map[string]any{"minimumAvailability": "inCinemas", "tags": []string{" Kids ", "4k", "kids", ""}})
	want(t, "edit", code, 200)
	if mb["minimumAvailability"] != "inCinemas" || fmt.Sprint(mb["tags"]) != "[4k kids]" {
		t.Fatalf("after edit: %v %v", mb["minimumAvailability"], mb["tags"])
	}
	code, _ = o.do("PUT", fmt.Sprintf("/api/v1/library/movies/%d", idB), map[string]any{"minimumAvailability": "tba"})
	want(t, "unknown availability", code, 400)
	code, mb = o.do("PUT", fmt.Sprintf("/api/v1/library/movies/%d", idB), map[string]any{"monitored": false})
	want(t, "other edit keeps them", code, 200)
	if mb["minimumAvailability"] != "inCinemas" || fmt.Sprint(mb["tags"]) != "[4k kids]" {
		t.Fatalf("kept: %v %v", mb["minimumAvailability"], mb["tags"])
	}
}

// Manage Files' Delete removes the chosen files of the movie from its folder and from the library, refuses files of
// another movie, and leaves the rest alone. #433
func TestMovieFilesDelete(t *testing.T) {
	e := setupLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	viewer, _ := e.member(t, o, "viewer@example.com", auth.Vote)
	root := t.TempDir()
	e.addRoot(t, root)
	a, b := filepath.Join(root, "Movie 603 (2026)"), filepath.Join(root, "Movie 949 (2026)")
	writeFile(t, filepath.Join(a, "Movie.2026.1080p.WEB-DL.mkv"), 100)
	writeFile(t, filepath.Join(a, "Movie.2026.2160p.WEB-DL.mkv"), 200)
	writeFile(t, filepath.Join(b, "Other.2026.1080p.WEB-DL.mkv"), 100)
	code, _ := o.do("POST", "/api/v1/libraryimport/movies", []map[string]any{{"path": a, "tmdbId": 603}, {"path": b, "tmdbId": 949}})
	want(t, "import", code, 200)
	ids := func(tmdb int) (int64, []int64) {
		var mid int64
		e.pool.QueryRow(context.Background(), `SELECT id FROM library_movies WHERE tmdb_id=$1`, tmdb).Scan(&mid)
		rows, _ := e.pool.Query(context.Background(), `SELECT id FROM library_movie_files WHERE movie_id=$1 ORDER BY relative_path`, mid)
		defer rows.Close()
		var out []int64
		for rows.Next() {
			var f int64
			rows.Scan(&f)
			out = append(out, f)
		}
		return mid, out
	}
	idA, filesA := ids(603)
	_, filesB := ids(949)
	if len(filesA) != 2 || len(filesB) != 1 {
		t.Fatalf("files: %v %v", filesA, filesB)
	}
	path := fmt.Sprintf("/api/v1/library/movies/%d/files/delete", idA)
	code, _ = viewer.do("POST", path, map[string]any{"fileIds": filesA[:1]})
	want(t, "viewer", code, 403)
	code, _ = o.do("POST", path, map[string]any{"fileIds": []int64{}})
	want(t, "nothing chosen", code, 400)
	code, _ = o.do("POST", path, map[string]any{"fileIds": filesB})
	want(t, "another movie's file", code, 404)
	if _, err := os.Stat(filepath.Join(b, "Other.2026.1080p.WEB-DL.mkv")); err != nil {
		t.Fatal("another movie's file must stay")
	}
	code, out := o.do("POST", path, map[string]any{"fileIds": filesA[:1]})
	want(t, "delete one", code, 200)
	if out["removed"].(float64) != 1 {
		t.Fatalf("out = %v", out)
	}
	if _, err := os.Stat(filepath.Join(a, "Movie.2026.1080p.WEB-DL.mkv")); !os.IsNotExist(err) {
		t.Fatal("the chosen file must be gone")
	}
	if _, err := os.Stat(filepath.Join(a, "Movie.2026.2160p.WEB-DL.mkv")); err != nil {
		t.Fatal("the other file must stay")
	}
	_, left := ids(603)
	if len(left) != 1 || left[0] != filesA[1] {
		t.Fatalf("rows left: %v", left)
	}
}
