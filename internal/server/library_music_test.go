package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/cache"
	"castrarium/internal/modules"
	"castrarium/internal/musicbrainz"
	"castrarium/internal/secrets"

	"github.com/redis/go-redis/v9"
)

func TestParseTrackNumber(t *testing.T) {
	cases := []struct {
		name    string
		dirDisc int
		disc    int
		number  int
		ok      bool
	}{
		{"01 - Intro.flac", -1, 1, 1, true},
		{"01. Intro.mp3", -1, 1, 1, true},
		{"09 O.flac", -1, 1, 9, true},
		{"1-02 - Song Two.flac", -1, 1, 2, true},
		{"2.05 Title.mp3", -1, 2, 5, true},
		{"CD2-03 Title.mp3", -1, 2, 3, true},
		{"D1-07 Title.mp3", -1, 1, 7, true},
		{"101 Foo.m4a", -1, 1, 1, true},
		{"214 Foo.m4a", -1, 2, 14, true},
		{"03 Foo.mp3", 2, 2, 3, true},
		{"105 Foo.mp3", 2, 2, 105, true}, // inside a "CD 2" folder a three digit number is a track
		{"Band One - First Record - 01 - Intro.flac", -1, 1, 1, true},
		{"Band One - First Record - 07 - Song.flac", 2, 2, 7, true},
		{"Intro.flac", -1, 0, 0, false},
		{"cover.jpg", -1, 0, 0, false},
	}
	for _, c := range cases {
		d, n, ok := parseTrackNumber(c.name, c.dirDisc)
		if ok != c.ok || (ok && (d != c.disc || n != c.number)) {
			t.Errorf("%q (dir %d): got %d %d %v, want %d %d %v", c.name, c.dirDisc, d, n, ok, c.disc, c.number, c.ok)
		}
	}
	for name, want := range map[string]int{"CD1": 1, "Disc 2": 2, "disc02": 2, "CD 3 - Bonus": 3, "Discography": -1, "Album": -1} {
		if got := discOfDir(name); got != want {
			t.Errorf("discOfDir(%q) = %d, want %d", name, got, want)
		}
	}
}

func TestAlbumFolderMatching(t *testing.T) {
	albums := []albumRef{{1, "Ghost Stories", 2014}, {2, "Ghost Stories Live", 2014}, {3, "Music of the Spheres", 2021}, {4, "1999", 1999}, {5, "X&Y", 2005}}
	for folder, want := range map[string]int64{
		"Ghost Stories [2014-05-19]":               1,
		"2014 - Ghost Stories (FLAC)":              1,
		"Coldplay - Music of the Spheres":          3,
		"Music of the Spheres (Deluxe Edition)":    3,
		"music.of.the.spheres":                     3,
		"1999":                                     4,
		"X&Y":                                      5,
		"Something Else":                           0,
		"[2021] Music of the Spheres [WEB] [FLAC]": 3,
	} {
		if got := matchAlbum(folder, "Coldplay", albums); got != want {
			t.Errorf("matchAlbum(%q) = %d, want %d", folder, got, want)
		}
	}
	clean, mbid := stripMBID("Band Two (22222222-2222-4222-8222-222222222222)")
	if clean != "Band Two" || mbid != "22222222-2222-4222-8222-222222222222" {
		t.Errorf("stripMBID: %q %q", clean, mbid)
	}
	if c, m := stripMBID("Band Two"); c != "Band Two" || m != "" {
		t.Errorf("stripMBID plain: %q %q", c, m)
	}
}

const (
	mbBand1   = "11111111-1111-4111-8111-111111111111"
	mbBand2   = "22222222-2222-4222-8222-222222222222"
	mbGhost   = "33333333-3333-4333-8333-333333333333"
	mbFirst   = "aaaaaaaa-0001-4000-8000-000000000001"
	mbSecond  = "aaaaaaaa-0001-4000-8000-000000000002"
	mbThird   = "aaaaaaaa-0001-4000-8000-000000000003"
	mbEP      = "aaaaaaaa-0001-4000-8000-000000000004"
	mbSingle  = "aaaaaaaa-0001-4000-8000-000000000005"
	mbLive    = "aaaaaaaa-0001-4000-8000-000000000006"
	mbCompil  = "aaaaaaaa-0001-4000-8000-000000000007"
	mbFourth  = "aaaaaaaa-0001-4000-8000-000000000008"
	mbOnly    = "bbbbbbbb-0001-4000-8000-000000000001"
	mbRelLate = "cccccccc-0001-4000-8000-000000000001"
	mbRelEarl = "cccccccc-0001-4000-8000-000000000002"
	mbRelSec  = "cccccccc-0002-4000-8000-000000000001"
)

// musicStub is a MusicBrainz stub that knows two artists.
type musicStub struct {
	releaseLookups atomic.Int64
	extraAlbum     atomic.Bool
	dropRecords    atomic.Bool // First and Second Record are no longer listed
	empty          atomic.Bool // no albums at all are listed
	onlyLive       atomic.Bool // Band Two has a live record and nothing else
	requests       atomic.Int64
	covers         atomic.Int64 // image downloads
	down           atomic.Int64 // the next N metadata requests answer this status (0: none)
}

func (m *musicStub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if st := int(m.down.Load()); st != 0 && !strings.HasPrefix(r.URL.Path, "/release-group/") && !strings.HasPrefix(r.URL.Path, "/files/") {
		http.Error(w, "down", st)
		return
	}
	// The Cover Art Archive: a cover, a redirect to a file, a release group without a cover, and a failure.
	if strings.HasPrefix(r.URL.Path, "/release-group/") || strings.HasPrefix(r.URL.Path, "/files/") {
		if !strings.HasPrefix(r.Header.Get("User-Agent"), "Castrarium/") {
			http.Error(w, "bad client", http.StatusBadRequest)
			return
		}
		m.covers.Add(1)
		png := []byte("\x89PNG\r\n\x1a\nfake")
		switch r.URL.Path {
		case "/release-group/" + mbFirst + "/front-250", "/files/second.png":
			w.Header().Set("Content-Type", "image/png")
			w.Write(png)
		case "/release-group/" + mbSecond + "/front-250":
			http.Redirect(w, r, "/files/second.png", http.StatusTemporaryRedirect)
		case "/release-group/" + mbThird + "/front-250":
			http.Redirect(w, r, "https://evil.example.com/x.png", http.StatusTemporaryRedirect)
		case "/release-group/" + mbLive + "/front-250":
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte("<html>"))
		case "/release-group/" + mbEP + "/front-250":
			http.NotFound(w, r)
		default:
			http.Error(w, "boom", http.StatusServiceUnavailable)
		}
		return
	}
	m.requests.Add(1)
	if !strings.HasPrefix(r.Header.Get("User-Agent"), "Castrarium/") || r.URL.Query().Get("fmt") != "json" {
		http.Error(w, "bad client", http.StatusBadRequest)
		return
	}
	// MusicBrainz joins the "inc" list with a literal plus sign, which must not arrive as %2B.
	if (strings.HasPrefix(r.URL.Path, "/artist/") && !strings.Contains(r.URL.RawQuery, "inc=genres+ratings+annotation")) ||
		(r.URL.Path == "/release-group" && r.URL.Query().Get("artist") != "" && !strings.Contains(r.URL.RawQuery, "inc=genres+ratings")) {
		http.Error(w, "bad inc: "+r.URL.RawQuery, http.StatusBadRequest)
		return
	}
	out := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	type o = map[string]any
	rg := func(id, title, primary string, secondary []string, date string) o {
		return o{"id": id, "title": title, "primary-type": primary, "secondary-types": secondary, "first-release-date": date,
			"genres": []o{{"name": "rock", "count": 3}}, "rating": o{"value": 3.5, "votes-count": 4}}
	}
	artist := func(id, name string, ended bool, end string) o {
		return o{"id": id, "name": name, "sort-name": name, "disambiguation": "", "type": "Group", "country": "GB",
			"life-span": o{"begin": "1996-01-01", "end": end, "ended": ended}, "annotation": "About " + name,
			"genres": []o{{"name": "alternative rock", "count": 5}, {"name": "pop", "count": 2}}, "rating": o{"value": 4.1, "votes-count": 20}}
	}
	q := r.URL.Query()
	switch p := r.URL.Path; {
	case p == "/artist":
		switch strings.ToLower(q.Get("query")) {
		case "band one":
			a, b := artist(mbBand1, "Band One", false, ""), artist("55555555-5555-4555-8555-555555555555", "Band One Tribute", false, "")
			a["score"], b["score"] = 100, 80
			out(o{"artists": []o{a, b}})
		case "band two":
			a := artist(mbBand2, "Band Two", true, "2010-05-05")
			a["score"] = 100
			out(o{"artists": []o{a}})
		default:
			out(o{"artists": []o{}})
		}
	case p == "/artist/"+mbBand1:
		out(artist(mbBand1, "Band One", false, ""))
	case p == "/artist/"+mbBand2:
		out(artist(mbBand2, "Band Two", true, "2010-05-05"))
	case p == "/release-group":
		var all []o
		switch q.Get("artist") {
		case mbBand1:
			all = []o{rg(mbFirst, "First Record", "Album", nil, "2000-06-12"), rg(mbSecond, "Second Record", "Album", []string{}, "2005-03"),
				rg(mbThird, "Third Record", "Album", nil, "2099-01-01"), rg(mbEP, "Little EP", "EP", nil, "2003-01-01"),
				rg(mbSingle, "Hit Single", "Single", nil, "2001-02-03"), rg(mbLive, "Live Record", "Album", []string{"Live"}, "2002-01-01"),
				rg(mbCompil, "Greatest Hits", "Album", []string{"Compilation"}, "2004-01-01")}
			if m.extraAlbum.Load() {
				all = append(all, rg(mbFourth, "Fourth Record", "Album", nil, "2010-01-01"))
			}
			if m.dropRecords.Load() {
				var keep []o
				for _, g := range all {
					if g["id"] != mbFirst && g["id"] != mbSecond {
						keep = append(keep, g)
					}
				}
				all = keep
			}
			if m.empty.Load() {
				all = nil
			}
		case mbBand2:
			all = []o{rg(mbOnly, "Only Record", "Album", nil, "2008-01-01")}
			if m.onlyLive.Load() {
				all = []o{rg(mbOnly, "Live At Home", "Album", []string{"Live"}, "2008-01-01")}
			}
		default:
			http.NotFound(w, r)
			return
		}
		off, _ := strconv.Atoi(q.Get("offset"))
		lim, _ := strconv.Atoi(q.Get("limit"))
		end := off + lim
		if off > len(all) {
			off = len(all)
		}
		if end > len(all) {
			end = len(all)
		}
		out(o{"release-group-count": len(all), "release-groups": all[off:end]})
	case p == "/release":
		rel := func(id, date string, counts ...int) o {
			var media []o
			for _, c := range counts {
				media = append(media, o{"track-count": c})
			}
			return o{"id": id, "date": date, "status": "Official", "media": media}
		}
		switch q.Get("release-group") {
		case mbFirst:
			out(o{"releases": []o{rel(mbRelLate, "2001-01-01", 3), rel(mbRelEarl, "2000-06-12", 2, 2)}})
		case mbSecond:
			out(o{"releases": []o{rel(mbRelSec, "2005-03-01", 3)}})
		default:
			out(o{"releases": []o{}})
		}
	case p == "/release/"+mbRelEarl:
		m.releaseLookups.Add(1)
		tr := func(n int, title string, ms int) o {
			return o{"position": n, "title": title, "length": ms, "recording": o{"id": fmt.Sprintf("dddddddd-0000-4000-8000-%012d", n), "length": ms}}
		}
		out(o{"media": []o{{"position": 1, "tracks": []o{tr(1, "Intro", 60000), tr(2, "Song Two", 180000)}},
			{"position": 2, "tracks": []o{tr(1, "Disc Two Open", 200000), tr(2, "Closer", 240000)}}}})
	case p == "/release/"+mbRelSec:
		m.releaseLookups.Add(1)
		out(o{"media": []o{{"position": 1, "tracks": []o{
			{"position": 1, "title": "Alpha", "length": 1000}, {"position": 2, "title": "Beta", "recording": o{"id": "", "length": 2000}}, {"position": 3, "title": "Gamma"}}}}})
	default:
		http.NotFound(w, r)
	}
}

func setupMusicLibrary(t *testing.T) (*env, *musicStub) {
	e := setup(t)
	stub := &musicStub{}
	e.coverDir = t.TempDir()
	ts := httptest.NewServer(stub)
	t.Cleanup(ts.Close)
	mb := musicbrainz.New(ts.URL, "test")
	mb.Interval, mb.PageSize = 0, 3 // no waiting between requests, and the release groups come in pages
	mb.RetryWait = time.Millisecond
	mb.CoverBase = ts.URL
	ro, err := redis.ParseURL(os.Getenv("CASTRARIUM_TEST_REDIS_URL"))
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(ro)
	t.Cleanup(func() { rdb.Close() })
	s := New(modules.Deps{DB: e.pool, Redis: rdb, Blobs: &cache.MemBlobs{}}, nil,
		fstest.MapFS{"index.html": {Data: []byte("x")}}, quiet, Options{Mailer: e.mailer, Secrets: secrets.NewRandom(), MusicBrainz: mb, CoverDir: e.coverDir})
	e.music = s.music
	e.srv.Close()
	e.srv = httptest.NewServer(s.Handler())
	t.Cleanup(e.srv.Close)
	return e, stub
}

func (e *env) addMusicRoot(t *testing.T, path string) int64 {
	t.Helper()
	var id int64
	if err := e.pool.QueryRow(context.Background(), `INSERT INTO root_folders(path, media_type) VALUES($1,'music') RETURNING id`, path).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestMusicLibraryImportEditDelete(t *testing.T) {
	musicBackfillAsync = false
	defer func() { musicBackfillAsync = true }()
	e, stub := setupMusicLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	viewer, _ := e.member(t, o, "viewer@example.com", auth.Vote)

	root := t.TempDir()
	rootID := e.addMusicRoot(t, root)
	band := filepath.Join(root, "Band One")
	writeFile(t, filepath.Join(band, "First Record [2000-06-12]", "CD1", "01 - Intro.flac"), 1000)
	writeFile(t, filepath.Join(band, "First Record [2000-06-12]", "CD1", "1-02 - Song Two.flac"), 2000)
	writeFile(t, filepath.Join(band, "First Record [2000-06-12]", "CD2", "01 Disc Two Open.mp3"), 300)
	writeFile(t, filepath.Join(band, "First Record [2000-06-12]", "CD2", "02 Closer.mp3"), 400)
	writeFile(t, filepath.Join(band, "Second Record (2005)", "01 Alpha.flac"), 100)
	writeFile(t, filepath.Join(band, "Second Record (2005)", "02 Beta.flac"), 200)
	writeFile(t, filepath.Join(band, "Second Record (2005)", "04 Extra.flac"), 50)
	writeFile(t, filepath.Join(band, "Second Record (2005)", "cover.jpg"), 5)
	writeFile(t, filepath.Join(band, "Second Record (2005)", "album.cue"), 5)
	writeFile(t, filepath.Join(band, "Little EP", "101 Foo.m4a"), 70)
	writeFile(t, filepath.Join(band, "Unknown Album", "01 x.flac"), 10)
	writeFile(t, filepath.Join(band, "loose.flac"), 10)
	two := filepath.Join(root, "Band Two ("+mbBand2+")")
	writeFile(t, filepath.Join(two, "Only Record", "01 One.flac"), 500)
	mystery := filepath.Join(root, "Mystery Act")
	writeFile(t, filepath.Join(mystery, "Some Album", "01 a.flac"), 10)
	writeFile(t, filepath.Join(root, ".hidden", "a.flac"), 10)

	// permissions
	code, _ := viewer.do("GET", "/api/v1/library/artists", nil)
	want(t, "any signed-in user reads", code, 200)
	code, _ = viewer.do("POST", "/api/v1/library/artists/refresh", nil)
	want(t, "refresh needs ManageSettings", code, 403)
	code, _ = viewer.do("POST", "/api/v1/libraryimport/music", []map[string]any{{"path": band, "mbid": mbBand1}})
	want(t, "import needs ManageSettings", code, 403)
	code, _ = viewer.do("GET", fmt.Sprintf("/api/v1/libraryimport/music/folders/%d/artists", rootID), nil)
	want(t, "import list needs ManageSettings", code, 403)
	code, _ = viewer.do("PUT", "/api/v1/library/artists/editor", map[string]any{"artistIds": []int64{1}, "monitored": false})
	want(t, "editor needs ManageSettings", code, 403)
	code, _ = viewer.do("PUT", "/api/v1/library/albums/1/monitor", map[string]any{"monitored": false})
	want(t, "album monitoring needs ManageSettings", code, 403)
	code, _ = viewer.do("GET", "/api/v1/library/albums/1", nil)
	want(t, "an album that is not there", code, 404)

	// root folders and the list of folders
	code, folders := o.doList("GET", "/api/v1/libraryimport/music/folders")
	want(t, "folders", code, 200)
	if len(folders) != 1 || folders[0]["unmappedFolders"].(float64) != 3 || folders[0]["mediaType"] != "music" {
		t.Fatalf("folders: %v", folders)
	}
	code, all := o.do("GET", fmt.Sprintf("/api/v1/libraryimport/music/folders/%d/artists", rootID), nil)
	want(t, "list all", code, 200)
	if res := all["results"].([]any); len(res) != 3 || all["total"].(float64) != 3 ||
		res[1].(map[string]any)["parsed"].(map[string]any)["mbid"] != mbBand2 || res[1].(map[string]any)["parsed"].(map[string]any)["title"] != "Band Two" {
		t.Fatalf("list all: %v", all)
	}
	code, one := o.do("GET", fmt.Sprintf("/api/v1/libraryimport/music/folders/%d/lookup?name=Band%%20One", rootID), nil)
	want(t, "folder lookup", code, 200)
	if one["fileCount"].(float64) != 9 || one["albumCount"].(float64) != 4 || one["quality"] != "FLAC" || one["size"].(float64) != 4130 ||
		one["selected"].(map[string]any)["mbid"] != mbBand1 || len(one["candidates"].([]any)) != 2 {
		t.Fatalf("folder lookup: %v", one)
	}
	code, one = o.do("GET", fmt.Sprintf("/api/v1/libraryimport/music/folders/%d/lookup?name=%s", rootID, strings.ReplaceAll("Band Two ("+mbBand2+")", " ", "%20")), nil)
	want(t, "folder lookup by id", code, 200)
	if one["selected"].(map[string]any)["name"] != "Band Two" || len(one["candidates"].([]any)) != 1 || one["fileCount"].(float64) != 1 {
		t.Fatalf("folder lookup by id: %v", one)
	}
	code, one = o.do("GET", fmt.Sprintf("/api/v1/libraryimport/music/folders/%d/lookup?name=Mystery%%20Act", rootID), nil)
	want(t, "folder lookup no match", code, 200)
	if one["selected"] != nil || len(one["candidates"].([]any)) != 0 {
		t.Fatalf("no match: %v", one)
	}
	for _, bad := range []string{"", "..", "a%2Fb"} {
		code, _ = o.do("GET", fmt.Sprintf("/api/v1/libraryimport/music/folders/%d/lookup?name=%s", rootID, bad), nil)
		want(t, "bad name "+bad, code, 400)
	}
	code, _ = o.do("GET", fmt.Sprintf("/api/v1/libraryimport/music/folders/%d/lookup?name=Nope", rootID), nil)
	want(t, "missing folder", code, 404)
	code, found := o.doList("GET", "/api/v1/libraryimport/music/lookup?term=Band%20One")
	want(t, "search", code, 200)
	if len(found) != 2 || found[0]["mbid"] != mbBand1 || found[0]["inLibrary"] != false {
		t.Fatalf("search: %v", found)
	}
	code, found = o.doList("GET", "/api/v1/libraryimport/music/lookup?term=mbid:"+mbBand2)
	want(t, "search by id", code, 200)
	if len(found) != 1 || found[0]["name"] != "Band Two" || found[0]["artistType"] != "Group" || found[0]["beginYear"].(float64) != 1996 {
		t.Fatalf("search by id: %v", found)
	}
	code, _ = o.do("GET", "/api/v1/libraryimport/music/lookup?term=", nil)
	want(t, "empty search", code, 400)

	// import: only the albums that have files are monitored
	code, res := o.do("POST", "/api/v1/libraryimport/music", []map[string]any{
		{"path": band, "mbid": mbBand1, "monitor": "existing"},
		{"path": mystery, "mbid": mbBand1},
		{"path": "/etc", "mbid": mbBand1},
		{"path": mystery, "mbid": mbBand1, "monitor": "bogus"},
		{"path": mystery, "mbid": mbGhost},
		{"path": mystery, "mbid": "nope"},
	})
	want(t, "import", code, 200)
	rs := res["results"].([]any)
	for i, wantCode := range []float64{201, 409, 400, 400, 404, 400} {
		if rs[i].(map[string]any)["status"].(float64) != wantCode {
			t.Fatalf("import result %d: %v", i, rs[i])
		}
	}
	id := int64(rs[0].(map[string]any)["id"].(float64))
	code, _ = o.do("POST", "/api/v1/libraryimport/music", []map[string]any{})
	want(t, "import nothing", code, 400)
	if n := stub.releaseLookups.Load(); n != 2 {
		t.Fatalf("only the albums with files read their tracklist during import: %d lookups", n)
	}

	code, list := o.do("GET", "/api/v1/library/artists", nil)
	want(t, "list", code, 200)
	items := list["results"].([]any)
	if len(items) != 1 {
		t.Fatalf("list: %v", list)
	}
	a := items[0].(map[string]any)
	if a["name"] != "Band One" || a["status"] != "continuing" || a["country"] != "GB" || a["beginYear"].(float64) != 1996 || a["monitored"] != true ||
		a["overview"] != "About Band One" || a["rating"].(float64) != 8.2 || a["ratingVotes"].(float64) != 20 ||
		!reflect.DeepEqual(a["genres"], []any{"Alternative Rock", "Pop"}) || a["coverMbid"] != mbSecond || a["monitorNewAlbums"] != "all" ||
		a["albumCount"].(float64) != 3 || a["albumFileCount"].(float64) != 3 || a["sizeOnDisk"].(float64) != 4120 || a["quality"] != "FLAC" ||
		a["nextAlbum"] != "2099-01-01" || a["lastAlbum"] != "2005-03-01" || a["source"] != "import" || a["requested"] != false {
		t.Fatalf("artist: %v", a)
	}
	// First Record 4 of 4 tracks, Second Record 2 of 3 (one file has no track), Little EP has no tracklist so its file counts as its track
	if a["trackCount"].(float64) != 8 || a["trackFileCount"].(float64) != 7 || a["totalTrackCount"].(float64) != 8 {
		t.Fatalf("track counts: %v", a)
	}

	code, d := o.do("GET", fmt.Sprintf("/api/v1/library/artists/%d", id), nil)
	want(t, "detail", code, 200)
	albums := d["albums"].([]any)
	if len(albums) != 5 {
		t.Fatalf("detail: %d albums (live and compilation are left out)", len(albums))
	}
	byTitle := func(d map[string]any, title string) map[string]any {
		for _, x := range d["albums"].([]any) {
			if m := x.(map[string]any); m["title"] == title {
				return m
			}
		}
		t.Fatalf("no album %q", title)
		return nil
	}
	first, second, third, ep, single := byTitle(d, "First Record"), byTitle(d, "Second Record"), byTitle(d, "Third Record"), byTitle(d, "Little EP"), byTitle(d, "Hit Single")
	if first["monitored"] != true || second["monitored"] != true || ep["monitored"] != true || third["monitored"] != false || single["monitored"] != false ||
		ep["albumType"] != "EP" || single["albumType"] != "Single" || first["albumType"] != "Album" || first["releaseDate"] != "2000-06-12" ||
		second["releaseDate"] != "2005-03-01" || first["coverMbid"] != mbFirst || first["rating"].(float64) != 7 ||
		first["trackCount"].(float64) != 4 || first["trackFileCount"].(float64) != 4 || first["sizeOnDisk"].(float64) != 3700 ||
		second["trackCount"].(float64) != 3 || second["trackFileCount"].(float64) != 2 || second["sizeOnDisk"].(float64) != 350 ||
		ep["trackCount"].(float64) != 1 || ep["trackFileCount"].(float64) != 1 || third["tracksFetched"] != false || first["tracksFetched"] != true {
		t.Fatalf("albums: %v", albums)
	}

	// an album's page: tracklist of the earliest release, files linked to tracks, albums on either side
	sid, fid, tid := int64(third["id"].(float64)), int64(first["id"].(float64)), int64(second["id"].(float64))
	code, al := o.do("GET", fmt.Sprintf("/api/v1/library/albums/%d", fid), nil)
	want(t, "album", code, 200)
	tracks := al["tracks"].([]any)
	if len(tracks) != 4 || al["artist"].(map[string]any)["name"] != "Band One" || al["prevAlbumId"].(float64) != single["id"].(float64) || al["nextAlbumId"] != nil ||
		al["durationMs"].(float64) != 680000 || len(al["files"].([]any)) != 4 {
		t.Fatalf("album: %v", al)
	}
	if t0 := tracks[0].(map[string]any); t0["title"] != "Intro" || t0["disc"].(float64) != 1 || t0["hasFile"] != true || t0["file"].(map[string]any)["quality"] != "FLAC" || t0["durationMs"].(float64) != 60000 {
		t.Fatalf("track 1: %v", tracks[0])
	}
	if t3 := tracks[2].(map[string]any); t3["title"] != "Disc Two Open" || t3["disc"].(float64) != 2 || t3["file"].(map[string]any)["quality"] != "MP3" {
		t.Fatalf("track 3: %v", tracks[2])
	}
	code, al = o.do("GET", fmt.Sprintf("/api/v1/library/albums/%d", tid), nil)
	want(t, "album 2", code, 200)
	if len(al["tracks"].([]any)) != 3 || al["tracks"].([]any)[2].(map[string]any)["hasFile"] != false || len(al["files"].([]any)) != 3 ||
		al["prevAlbumId"].(float64) != float64(sid) || al["nextAlbumId"].(float64) != ep["id"].(float64) {
		t.Fatalf("album 2: %v", al)
	}
	unlinked := 0
	for _, f := range al["files"].([]any) {
		if f.(map[string]any)["trackId"] == nil {
			unlinked++
		}
	}
	if unlinked != 1 {
		t.Fatalf("the file for a track MusicBrainz does not list stays unlinked: %v", al["files"])
	}
	n := stub.releaseLookups.Load()
	code, al = o.do("GET", fmt.Sprintf("/api/v1/library/albums/%d", sid), nil) // opening an album reads its tracklist; this one has none
	want(t, "album 3", code, 200)
	if len(al["tracks"].([]any)) != 0 || al["tracksFetched"] != true || al["monitored"] != false || stub.releaseLookups.Load() != n {
		t.Fatalf("album 3: %v", al)
	}
	code, _ = o.do("GET", fmt.Sprintf("/api/v1/library/albums/%d", fid), nil)
	want(t, "album again", code, 200)
	if stub.releaseLookups.Load() != n {
		t.Fatal("a tracklist is read once")
	}

	// Artist Monitoring
	mon := func(mode string) map[string]any {
		code, d := o.do("PUT", fmt.Sprintf("/api/v1/library/artists/%d/monitoring", id), map[string]any{"monitor": mode})
		want(t, "monitoring "+mode, code, 200)
		return d
	}
	count := func(d map[string]any) (n int) {
		for _, x := range d["albums"].([]any) {
			if x.(map[string]any)["monitored"] == true {
				n++
			}
		}
		return
	}
	for _, c := range []struct {
		mode string
		n    int
	}{{"all", 5}, {"future", 1}, {"missing", 2}, {"existing", 3}, {"latest", 1}, {"first", 1}} {
		d = mon(c.mode)
		if got := count(d); got != c.n || d["monitored"] != true {
			t.Errorf("monitor %s: %d monitored, want %d", c.mode, got, c.n)
		}
	}
	if m := byTitle(mon("latest"), "Second Record"); m["monitored"] != true {
		t.Error("latest is the latest released album")
	}
	if m := byTitle(mon("first"), "First Record"); m["monitored"] != true {
		t.Error("first is the earliest album")
	}
	d = mon("none")
	if count(d) != 0 || d["monitored"] != false {
		t.Fatalf("none: %v", d["monitored"])
	}
	d = mon("noChange")
	if d["monitored"] != false {
		t.Fatal("noChange changed something")
	}
	code, _ = o.do("PUT", fmt.Sprintf("/api/v1/library/artists/%d/monitoring", id), map[string]any{"monitor": "bogus"})
	want(t, "bad monitoring", code, 400)

	// one album, several albums
	code, al = o.do("PUT", fmt.Sprintf("/api/v1/library/albums/%d/monitor", sid), map[string]any{"monitored": true})
	want(t, "monitor an album", code, 200)
	if al["monitored"] != true {
		t.Fatal(al)
	}
	code, d = o.do("GET", fmt.Sprintf("/api/v1/library/artists/%d", id), nil)
	want(t, "detail after album monitoring", code, 200)
	if count(d) != 1 || d["monitored"] != true {
		t.Fatalf("an album monitored makes the artist monitored: %v", d["monitored"])
	}
	code, d = o.do("PUT", fmt.Sprintf("/api/v1/library/artists/%d/albums/monitor", id), map[string]any{"albumIds": []any{first["id"], single["id"]}, "monitored": true})
	want(t, "monitor albums", code, 200)
	if count(d) != 3 {
		t.Fatalf("monitor albums: %d", count(d))
	}
	code, d = o.do("PUT", fmt.Sprintf("/api/v1/library/artists/%d/albums/monitor", id), map[string]any{"albumIds": []any{single["id"]}, "monitored": false})
	want(t, "unmonitor an album", code, 200)
	if count(d) != 2 {
		t.Fatalf("unmonitor an album: %d", count(d))
	}
	code, _ = o.do("PUT", fmt.Sprintf("/api/v1/library/artists/%d/albums/monitor", id), map[string]any{"albumIds": []any{}, "monitored": true})
	want(t, "monitor no albums", code, 400)
	code, _ = o.do("PUT", "/api/v1/library/albums/99999/monitor", map[string]any{"monitored": true})
	want(t, "monitor a missing album", code, 404)

	// edit
	code, d = o.do("PUT", fmt.Sprintf("/api/v1/library/artists/%d", id), map[string]any{"tags": []string{"B", " a", "b"}, "monitorNewAlbums": "none"})
	want(t, "edit", code, 200)
	if !reflect.DeepEqual(d["tags"], []any{"a", "b"}) || d["monitorNewAlbums"] != "none" {
		t.Fatalf("edit: %v", d)
	}
	for _, bad := range []map[string]any{{"monitorNewAlbums": "x"}, {"rootFolderId": 9999}, {"path": "/etc"}, {"path": filepath.Join(root, "..", "x")}} {
		code, _ = o.do("PUT", fmt.Sprintf("/api/v1/library/artists/%d", id), bad)
		want(t, fmt.Sprintf("bad edit %v", bad), code, 400)
	}
	code, _ = o.do("PUT", fmt.Sprintf("/api/v1/library/artists/%d", id), map[string]any{"path": mystery})
	want(t, "path of another folder is fine until it is used", code, 200)
	code, d = o.do("PUT", fmt.Sprintf("/api/v1/library/artists/%d", id), map[string]any{"path": band})
	want(t, "path back", code, 200)
	if d["path"] != band || d["albumFileCount"].(float64) != 3 {
		t.Fatalf("path back: %v", d["path"])
	}
	code, upd := o.do("PUT", "/api/v1/library/artists/editor", map[string]any{"artistIds": []int64{id}, "monitored": true, "tags": []string{"c"}, "applyTags": "add"})
	want(t, "editor", code, 200)
	if upd["updated"].(float64) != 1 {
		t.Fatal(upd)
	}
	code, d = o.do("GET", fmt.Sprintf("/api/v1/library/artists/%d", id), nil)
	want(t, "detail after editor", code, 200)
	if !reflect.DeepEqual(d["tags"], []any{"a", "b", "c"}) || d["monitored"] != true {
		t.Fatalf("editor: %v", d["tags"])
	}
	code, _ = o.do("PUT", "/api/v1/library/artists/editor", map[string]any{"artistIds": []int64{id}, "tags": []string{"a"}, "applyTags": "remove"})
	want(t, "editor remove tags", code, 200)
	code, _ = o.do("PUT", "/api/v1/library/artists/editor", map[string]any{"artistIds": []int64{}, "monitored": true})
	want(t, "editor needs ids", code, 400)
	code, _ = o.do("PUT", "/api/v1/library/artists/editor", map[string]any{"artistIds": []int64{id}, "applyTags": "x"})
	want(t, "editor bad applyTags", code, 400)
	code, _ = o.do("PUT", fmt.Sprintf("/api/v1/library/artists/%d", id), map[string]any{"monitored": false})
	want(t, "unmonitor", code, 200)
	code, d = o.do("GET", fmt.Sprintf("/api/v1/library/artists/%d", id), nil)
	want(t, "detail again", code, 200)
	if count(d) != 0 || !reflect.DeepEqual(d["tags"], []any{"b", "c"}) {
		t.Fatal("an unmonitored artist keeps monitored albums")
	}
	code, _ = o.do("PUT", fmt.Sprintf("/api/v1/library/artists/%d", id), map[string]any{"monitored": true})
	want(t, "monitor again", code, 200)

	// refresh keeps the albums' monitoring and tracks, adds the new album unmonitored (monitorNewAlbums is none) and picks up a new file
	writeFile(t, filepath.Join(band, "Second Record (2005)", "03 Gamma.flac"), 700)
	stub.extraAlbum.Store(true)
	code, d = o.do("POST", fmt.Sprintf("/api/v1/library/artists/%d/refresh", id), nil)
	want(t, "refresh", code, 200)
	if len(d["albums"].([]any)) != 6 || byTitle(d, "Fourth Record")["monitored"] != false || byTitle(d, "Second Record")["trackFileCount"].(float64) != 3 ||
		byTitle(d, "Second Record")["tracksFetched"] != true || d["sizeOnDisk"].(float64) != 4820 {
		t.Fatalf("refresh: %v", d)
	}
	code, _ = o.do("POST", "/api/v1/library/artists/99999/refresh", nil)
	want(t, "refresh missing", code, 404)
	code, _ = o.do("POST", "/api/v1/library/artists/refresh", nil)
	want(t, "refresh all", code, 202)
	for i := 0; i < 100; i++ { // it runs in the background
		code, st := o.do("GET", "/api/v1/library/artists/refresh/status", nil)
		want(t, "refresh status", code, 200)
		if st["running"] == false && st["finishedAt"] != nil {
			if st["total"].(float64) != 1 || st["done"].(float64) != 1 || st["errors"].(float64) != 0 {
				t.Fatalf("refresh all: %v", st)
			}
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	// the same artist cannot be imported twice, and a lookup finds it
	code, res = o.do("POST", "/api/v1/libraryimport/music", []map[string]any{{"path": mystery, "mbid": mbBand1}})
	want(t, "import again", code, 200)
	if res["results"].([]any)[0].(map[string]any)["status"].(float64) != 409 {
		t.Fatalf("import again: %v", res)
	}
	code, lk := o.do("GET", "/api/v1/library/artists/lookup?mbid="+mbBand1, nil)
	want(t, "lookup", code, 200)
	if int64(lk["id"].(float64)) != id {
		t.Fatal(lk)
	}
	code, _ = o.do("GET", "/api/v1/library/artists/lookup?mbid="+mbGhost, nil)
	want(t, "lookup missing", code, 404)
	code, _ = o.do("GET", "/api/v1/library/artists/lookup?mbid=x", nil)
	want(t, "lookup bad id", code, 400)
	code, found = o.doList("GET", "/api/v1/libraryimport/music/lookup?term=Band%20One")
	want(t, "search marks the library", code, 200)
	if found[0]["inLibrary"] != true || found[1]["inLibrary"] != false {
		t.Fatalf("inLibrary: %v", found)
	}

	// a second artist, found by the id in its folder name; a new artist's albums are monitored by default
	code, res = o.do("POST", "/api/v1/libraryimport/music", []map[string]any{{"path": two, "mbid": mbBand2}})
	want(t, "import two", code, 200)
	rs = res["results"].([]any)
	if rs[0].(map[string]any)["status"].(float64) != 201 {
		t.Fatalf("import two: %v", rs)
	}
	id2 := int64(rs[0].(map[string]any)["id"].(float64))
	code, d = o.do("GET", fmt.Sprintf("/api/v1/library/artists/%d", id2), nil)
	want(t, "detail two", code, 200)
	if d["status"] != "ended" || d["endYear"].(float64) != 2010 || count(d) != 1 || d["trackFileCount"].(float64) != 1 || d["monitorNewAlbums"] != "all" {
		t.Fatalf("artist two: %v", d)
	}
	code, list = o.do("GET", "/api/v1/library/artists", nil)
	want(t, "list two", code, 200)
	if items = list["results"].([]any); len(items) != 2 {
		t.Fatalf("list two: %v", list)
	}

	// a root folder with an artist cannot be removed
	code, _ = o.do("DELETE", fmt.Sprintf("/api/v1/rootfolder/%d", rootID), nil)
	want(t, "root folder in use", code, 409)

	// delete: the folder goes only when asked
	code, _ = o.do("DELETE", fmt.Sprintf("/api/v1/library/artists/%d", id), nil)
	want(t, "delete", code, 204)
	if _, err := os.Stat(band); err != nil {
		t.Fatal("the folder must stay:", err)
	}
	code, _ = o.do("GET", fmt.Sprintf("/api/v1/library/albums/%d", fid), nil)
	want(t, "the albums go with the artist", code, 404)
	code, res = o.do("POST", "/api/v1/libraryimport/music", []map[string]any{{"path": band, "mbid": mbBand1}})
	want(t, "import after delete", code, 200)
	id = int64(res["results"].([]any)[0].(map[string]any)["id"].(float64))
	code, del := o.do("POST", "/api/v1/library/artists/editor/delete", map[string]any{"artistIds": []int64{id, 424242}, "deleteFiles": true})
	want(t, "editor delete", code, 200)
	if del["removed"].(float64) != 1 || len(del["errors"].([]any)) != 1 {
		t.Fatalf("editor delete: %v", del)
	}
	if _, err := os.Stat(band); !os.IsNotExist(err) {
		t.Fatal("the folder should be gone")
	}
	for _, p := range []string{two, mystery} {
		if _, err := os.Stat(p); err != nil {
			t.Fatal("another folder was touched:", err)
		}
	}
	code, _ = o.do("DELETE", fmt.Sprintf("/api/v1/library/artists/%d", id), nil)
	want(t, "delete gone", code, 404)
}

func TestMusicBrainzClient(t *testing.T) {
	stub := &musicStub{}
	ts := httptest.NewServer(stub)
	defer ts.Close()
	c := musicbrainz.New(ts.URL, "test")
	c.Interval, c.PageSize = 0, 2
	ctx := context.Background()
	if _, err := c.Get(ctx, "/artist/../../x", nil); err == nil {
		t.Error("a path outside the list must be refused")
	}
	if _, err := c.Get(ctx, "/url/"+mbBand1, nil); err == nil {
		t.Error("a path outside the list must be refused")
	}
	if _, err := c.Artist(ctx, mbGhost); err == nil || err != musicbrainz.ErrNotFound {
		t.Errorf("unknown artist: %v", err)
	}
	if _, err := c.Artist(ctx, "not-an-id"); err != musicbrainz.ErrNotFound {
		t.Errorf("bad id: %v", err)
	}
	rgs, err := c.ReleaseGroups(ctx, mbBand1)
	if err != nil || len(rgs) != 7 { // pages of two
		t.Fatalf("release groups: %d %v", len(rgs), err)
	}
	if got := standardAlbums(rgs); len(got) != 5 {
		t.Errorf("standard albums: %d", len(got))
	}
	tr, err := c.Tracklist(ctx, mbFirst)
	if err != nil || len(tr) != 4 || tr[2].Disc != 2 || tr[2].Number != 1 || tr[3].Title != "Closer" {
		t.Fatalf("tracklist: %v %v", tr, err)
	}
	before := stub.requests.Load()
	if _, err := c.Tracklist(ctx, mbFirst); err != nil || stub.requests.Load() != before {
		t.Error("answers are cached")
	}
	if tr, err := c.Tracklist(ctx, mbEP); err != nil || len(tr) != 0 {
		t.Errorf("a release group with no release has no tracks: %v %v", tr, err)
	}
	if d := musicbrainz.ParseDate("2005-03"); d == nil || d.Format("2006-01-02") != "2005-03-01" {
		t.Errorf("partial date: %v", d)
	}
}

// The gaps the docs review found in the Music library.
func TestMusicLibraryGaps(t *testing.T) {
	musicBackfillAsync = false
	defer func() { musicBackfillAsync = true }()
	e, stub := setupMusicLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	viewer, _ := e.member(t, o, "viewer@example.com", auth.Vote)

	root := t.TempDir()
	e.addMusicRoot(t, root)
	band := filepath.Join(root, "Band One")
	writeFile(t, filepath.Join(band, "First Record [2000-06-12]", "CD1", "01 - Intro.flac"), 100)
	code, res := o.do("POST", "/api/v1/libraryimport/music", []map[string]any{{"path": band, "mbid": mbBand1}})
	want(t, "import", code, 200)
	id := int64(res["results"].([]any)[0].(map[string]any)["id"].(float64))
	var firstID, secondID int64
	for _, q := range []struct {
		mbid string
		into *int64
	}{{mbFirst, &firstID}, {mbSecond, &secondID}} {
		if err := e.pool.QueryRow(context.Background(), `SELECT id FROM library_albums WHERE artist_id=$1 AND mbid=$2`, id, q.mbid).Scan(q.into); err != nil {
			t.Fatal(err)
		}
	}

	// 1. an album read by someone who may not change the library does not read from MusicBrainz or store anything
	if _, err := e.pool.Exec(context.Background(), `UPDATE library_albums SET tracks_fetched=false WHERE id=$1`, secondID); err != nil {
		t.Fatal(err)
	}
	before := stub.releaseLookups.Load()
	code, d := viewer.do("GET", fmt.Sprintf("/api/v1/library/albums/%d", secondID), nil)
	want(t, "viewer reads an album", code, 200)
	if stub.releaseLookups.Load() != before || d["tracks"] != nil && len(d["tracks"].([]any)) != 0 {
		t.Fatal("a read by a viewer fetched or stored a tracklist")
	}
	code, d = o.do("GET", fmt.Sprintf("/api/v1/library/albums/%d", secondID), nil)
	want(t, "owner reads an album", code, 200)
	if stub.releaseLookups.Load() == before || len(d["tracks"].([]any)) != 3 {
		t.Fatalf("the owner's read should read the tracklist: %v", d["tracks"])
	}

	// 4. a refresh keeps an album that has files even when MusicBrainz stops listing it, and an empty answer removes nothing
	stub.dropRecords.Store(true)
	code, _ = o.do("POST", fmt.Sprintf("/api/v1/library/artists/%d/refresh", id), nil)
	want(t, "refresh", code, 200)
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM library_albums WHERE id=$1`, firstID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("an album with files was deleted by a refresh (%d, %v)", n, err)
	}
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM library_albums WHERE id=$1`, secondID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("an album without files that MusicBrainz dropped should go (%d, %v)", n, err)
	}
	stub.dropRecords.Store(false)
	stub.empty.Store(true)
	var albums int
	_ = e.pool.QueryRow(context.Background(), `SELECT count(*) FROM library_albums WHERE artist_id=$1`, id).Scan(&albums)
	o.do("POST", fmt.Sprintf("/api/v1/library/artists/%d/refresh", id), nil)
	var after int
	_ = e.pool.QueryRow(context.Background(), `SELECT count(*) FROM library_albums WHERE artist_id=$1`, id).Scan(&after)
	if after != albums || albums == 0 {
		t.Fatalf("an empty answer changed the albums: %d -> %d", albums, after)
	}
	stub.empty.Store(false)

	// 5. more ids than fit the request are refused with a clear limit
	ids := make([]int64, maxArtistIDs+1)
	code, _ = o.do("PUT", "/api/v1/library/artists/editor", map[string]any{"artistIds": ids, "monitored": true})
	want(t, "too many ids", code, 400)
	code, _ = o.do("POST", "/api/v1/library/artists/editor/delete", map[string]any{"artistIds": ids})
	want(t, "too many ids to delete", code, 400)

	// 6. an artist folder inside another artist's folder is not deleted with deleteFiles
	inner := filepath.Join(band, "Band Two")
	writeFile(t, filepath.Join(inner, "Only Record", "01 One.flac"), 50)
	code, res = o.do("POST", "/api/v1/libraryimport/music", []map[string]any{{"path": inner, "mbid": mbBand2}})
	want(t, "import inner", code, 200)
	if st := res["results"].([]any)[0].(map[string]any)["status"].(float64); st != 201 {
		t.Fatalf("import inner: %v", res)
	}
	innerID := int64(res["results"].([]any)[0].(map[string]any)["id"].(float64))
	code, _ = o.do("DELETE", fmt.Sprintf("/api/v1/library/artists/%d?deleteFiles=true", innerID), nil)
	want(t, "inner folder is guarded", code, 409)
	if _, err := os.Stat(inner); err != nil {
		t.Fatal("the folder inside the other artist's was removed:", err)
	}
}

func init() { musicCoversAsync = false; musicMatcherAsync = false } // the tests read a cover the moment an artist is added

// coverFiles lists what is stored under the cover folder, as paths relative to it.
func coverFiles(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(out)
	return out
}

// Covers belong to library albums, like Lidarr's MediaCover folder: they are fetched when an artist is added or
// refreshed, served from disk only, and removed with the album or artist.
func TestMusicCovers(t *testing.T) {
	musicBackfillAsync = false
	defer func() { musicBackfillAsync = true }()
	e, stub := setupMusicLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	anon := e.client()
	root := t.TempDir()
	e.addMusicRoot(t, root)
	band := filepath.Join(root, "Band One")
	writeFile(t, filepath.Join(band, "First Record [2000-06-12]", "01 - Intro.flac"), 100)

	get := func(c *client, path string) (int, string, string) {
		resp, err := c.http.Get(e.srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, resp.Header.Get("Content-Type"), string(b)
	}

	// nothing is fetched before the artist is in the library, and nothing is fetched when a page asks
	if code, _, _ := get(o, "/api/v1/library/covers/albums/1/250"); code != 404 {
		t.Fatalf("an album that is not in the library: %d", code)
	}
	if code, _, _ := get(o, "/api/v1/library/covers/artists/1/250"); code != 404 {
		t.Fatalf("an artist that is not in the library: %d", code)
	}
	if stub.covers.Load() != 0 || len(coverFiles(t, e.coverDir)) != 0 {
		t.Fatalf("no download before an artist is added: %d, %v", stub.covers.Load(), coverFiles(t, e.coverDir))
	}

	// adding the artist fetches the covers of its albums
	code, res := o.do("POST", "/api/v1/libraryimport/music", []map[string]any{{"path": band, "mbid": mbBand1, "monitor": "existing"}})
	want(t, "import", code, 200)
	artistID := int64(res["results"].([]any)[0].(map[string]any)["id"].(float64))
	code, d := o.do("GET", fmt.Sprintf("/api/v1/library/artists/%d", artistID), nil)
	want(t, "detail", code, 200)
	ids := map[string]int64{}
	for _, x := range d["albums"].([]any) {
		m := x.(map[string]any)
		ids[m["coverMbid"].(string)] = int64(m["id"].(float64))
	}
	first := ids[mbFirst]
	if first == 0 {
		t.Fatalf("albums: %v", ids)
	}
	if code, _, _ := get(anon, fmt.Sprintf("/api/v1/library/covers/albums/%d/250", first)); code != 401 {
		t.Fatalf("a cover needs a signed-in user: %d", code)
	}
	code, ct, body := get(o, fmt.Sprintf("/api/v1/library/covers/albums/%d/250", first))
	if code != 200 || ct != "image/png" || !strings.HasPrefix(body, "\x89PNG") {
		t.Fatalf("album cover: %d %q %q", code, ct, body)
	}
	// the artist's cover is the cover of its latest album, which the stub redirects to a file on the same host
	if code, _, body = get(o, fmt.Sprintf("/api/v1/library/covers/artists/%d/250", artistID)); code != 200 || !strings.HasPrefix(body, "\x89PNG") {
		t.Fatalf("artist cover: %d", code)
	}
	if code, _, _ = get(o, fmt.Sprintf("/api/v1/library/covers/albums/%d/250", ids[mbThird])); code != 404 {
		t.Fatalf("a redirect to another host stores nothing: %d", code)
	}
	if code, _, _ = get(o, fmt.Sprintf("/api/v1/library/covers/albums/%d/300", first)); code != 404 {
		t.Fatalf("a size that is not offered: %d", code)
	}
	for _, bad := range []string{"/api/v1/library/covers/albums/abc/250", "/api/v1/library/covers/albums/0/250", "/api/v1/library/covers/albums/-1/250", "/api/v1/library/covers/" + mbFirst + "/250"} {
		if code, _, _ := get(o, bad); code != 404 {
			t.Errorf("%s: %d", bad, code)
		}
	}
	n := stub.covers.Load()
	if n == 0 {
		t.Fatal("the covers were not fetched when the artist was added")
	}
	for i := 0; i < 3; i++ {
		get(o, fmt.Sprintf("/api/v1/library/covers/albums/%d/250", first))
		get(o, fmt.Sprintf("/api/v1/library/covers/albums/%d/250", ids[mbEP]))
	}
	if stub.covers.Load() != n {
		t.Fatalf("serving a cover must not download anything: %d downloads", stub.covers.Load()-n)
	}
	files := coverFiles(t, e.coverDir)
	wantFile := fmt.Sprintf("albums/%d/cover-250.png", first)
	if !slices.Contains(files, wantFile) || !slices.Contains(files, fmt.Sprintf("albums/%d/cover-250.none", ids[mbEP])) {
		t.Fatalf("stored files: %v", files)
	}
	for _, f := range files {
		if !strings.HasPrefix(f, "albums/") {
			t.Fatalf("a cover stored outside an album folder: %v", files)
		}
	}

	// a refresh fetches what is missing and nothing else: covers kept, and a fresh "no cover", are not asked for again;
	// only the downloads that failed (the stub answers 503 for the 500 px size, and refuses two redirects) are tried again
	refresh := func() int64 {
		before := stub.covers.Load()
		code, _ := o.do("POST", fmt.Sprintf("/api/v1/library/artists/%d/refresh", artistID), nil)
		want(t, "refresh", code, 200)
		return stub.covers.Load() - before
	}
	retries := refresh()
	if again := refresh(); again != retries || !reflect.DeepEqual(coverFiles(t, e.coverDir), files) {
		t.Fatalf("a refresh asks only for what failed: %d then %d downloads, files %v", retries, again, coverFiles(t, e.coverDir))
	}
	if err := os.Remove(filepath.Join(e.coverDir, wantFile)); err != nil {
		t.Fatal(err)
	}
	if got := refresh(); got != retries+1 {
		t.Fatalf("a refresh fetches the cover that is missing: %d downloads, want %d", got, retries+1)
	}
	if code, _, _ = get(o, fmt.Sprintf("/api/v1/library/covers/albums/%d/250", first)); code != 200 {
		t.Fatalf("the cover is back: %d", code)
	}

	// files of the older layout and folders of albums that are gone are cleaned up
	legacy := filepath.Join(e.coverDir, mbFirst+"-250.png")
	orphan := filepath.Join(e.coverDir, "albums", "999999", "cover-250.png")
	for _, p := range []string{legacy, filepath.Join(e.coverDir, mbEP+"-250.none"), orphan} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	(&discoverAPI{db: e.pool, log: quiet, coverDir: e.coverDir}).cleanCovers(context.Background())
	for _, p := range []string{legacy, orphan, filepath.Dir(orphan)} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("%s should be gone: %v", p, err)
		}
	}
	if _, err := os.Stat(filepath.Join(e.coverDir, wantFile)); err != nil {
		t.Fatalf("a cover of a library album is kept: %v", err)
	}

	// deleting the artist deletes its covers
	code, _ = o.do("DELETE", fmt.Sprintf("/api/v1/library/artists/%d", artistID), nil)
	want(t, "delete artist", code, 204)
	if files := coverFiles(t, e.coverDir); len(files) != 0 {
		t.Fatalf("covers left after the artist was deleted: %v", files)
	}
	if code, _, _ = get(o, fmt.Sprintf("/api/v1/library/covers/albums/%d/250", first)); code != 404 {
		t.Fatalf("a deleted album's cover: %d", code)
	}
}

// More gaps from the docs review: the bulk editor, the root folder, artists with no standard album, "latest", bulk monitoring.
func TestMusicLibraryGapsTwo(t *testing.T) {
	musicBackfillAsync = false
	defer func() { musicBackfillAsync = true }()
	e, stub := setupMusicLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	viewer, _ := e.member(t, o, "viewer@example.com", auth.Vote)

	root := t.TempDir()
	e.addMusicRoot(t, root)
	other := t.TempDir()
	otherID := e.addMusicRoot(t, other)
	band := filepath.Join(root, "Band One")
	writeFile(t, filepath.Join(band, "First Record [2000-06-12]", "01 - Intro.flac"), 100)
	two := filepath.Join(root, "Band Two ("+mbBand2+")")
	writeFile(t, filepath.Join(two, "Live At Home", "01 One.flac"), 50)

	// 19. an artist with no standard album is imported and refreshed without an error
	stub.onlyLive.Store(true)
	code, res := o.do("POST", "/api/v1/libraryimport/music", []map[string]any{{"path": band, "mbid": mbBand1}, {"path": two, "mbid": mbBand2}})
	want(t, "import", code, 200)
	r := res["results"].([]any)
	id1, id2 := int64(r[0].(map[string]any)["id"].(float64)), int64(r[1].(map[string]any)["id"].(float64))
	if r[1].(map[string]any)["status"].(float64) != 201 {
		t.Fatalf("an artist with only live records must import: %v", r[1])
	}
	code, _ = o.do("POST", fmt.Sprintf("/api/v1/library/artists/%d/refresh", id2), nil)
	want(t, "refresh of an artist with no standard album", code, 200)
	var n int
	_ = e.pool.QueryRow(context.Background(), `SELECT count(*) FROM library_albums WHERE artist_id=$1`, id2).Scan(&n)
	if n != 0 {
		t.Fatalf("no standard album means no albums: %d", n)
	}

	// 17. the bulk editor checks everything first and counts what it changed
	monitored := func(id int64) bool {
		var m bool
		if err := e.pool.QueryRow(context.Background(), `SELECT monitored FROM library_artists WHERE id=$1`, id).Scan(&m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	code, d := o.do("PUT", "/api/v1/library/artists/editor", map[string]any{"artistIds": []int64{id1, 999999}, "monitored": false})
	want(t, "editor with an unknown id", code, 200)
	if d["updated"].(float64) != 1 || monitored(id1) {
		t.Fatalf("updated %v, monitored %v", d["updated"], monitored(id1))
	}
	code, _ = o.do("PUT", "/api/v1/library/artists/editor", map[string]any{"artistIds": []int64{id1, id2}, "monitored": true, "monitorNewAlbums": "sometimes"})
	want(t, "editor with a bad option", code, 400)
	if monitored(id1) {
		t.Fatal("a bad request changed an artist")
	}

	// 18. changing only the root folder must not leave the folder outside it
	code, _ = o.do("PUT", fmt.Sprintf("/api/v1/library/artists/%d", id1), map[string]any{"rootFolderId": otherID})
	want(t, "root without a path", code, 400)
	code, _ = o.do("PUT", "/api/v1/library/artists/editor", map[string]any{"artistIds": []int64{id1, id2}, "rootFolderId": otherID})
	want(t, "editor root without a path", code, 400)
	var rootID int64
	_ = e.pool.QueryRow(context.Background(), `SELECT root_folder_id FROM library_artists WHERE id=$1`, id1).Scan(&rootID)
	if rootID == otherID {
		t.Fatal("the root changed although it was refused")
	}

	// 20. "latest" with nothing released yet monitors the nearest upcoming album, not the farthest
	soon := func(label string, years int) {
		if _, err := e.pool.Exec(context.Background(), `UPDATE library_albums SET release_date = current_date + make_interval(years => $2) WHERE artist_id=$1 AND mbid=$3`,
			id1, years, label); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.pool.Exec(context.Background(), `UPDATE library_albums SET release_date = current_date + interval '5 years' WHERE artist_id=$1`, id1); err != nil {
		t.Fatal(err)
	}
	soon(mbSecond, 1)
	code, _ = o.do("PUT", fmt.Sprintf("/api/v1/library/artists/%d/monitoring", id1), map[string]any{"monitor": "latest"})
	want(t, "latest", code, 200)
	var title string
	if err := e.pool.QueryRow(context.Background(), `SELECT string_agg(title, ',') FROM library_albums WHERE artist_id=$1 AND monitored`, id1).Scan(&title); err != nil || title != "Second Record" {
		t.Fatalf("monitored after latest: %q %v", title, err)
	}

	// 21. Artist Monitoring for several artists in one request
	code, _ = viewer.do("PUT", "/api/v1/library/artists/editor/monitoring", map[string]any{"artistIds": []int64{id1}, "monitor": "all"})
	want(t, "bulk monitoring needs ManageSettings", code, 403)
	code, _ = o.do("PUT", "/api/v1/library/artists/editor/monitoring", map[string]any{"artistIds": []int64{id1}, "monitor": "bogus"})
	want(t, "bad option", code, 400)
	code, d = o.do("PUT", "/api/v1/library/artists/editor/monitoring", map[string]any{"artistIds": []int64{id1, id2, 999999}, "monitor": "all"})
	want(t, "bulk monitoring", code, 200)
	if d["updated"].(float64) != 2 {
		t.Fatalf("updated %v", d["updated"])
	}
	_ = e.pool.QueryRow(context.Background(), `SELECT count(*) FROM library_albums WHERE artist_id=$1 AND monitored`, id1).Scan(&n)
	if n == 0 {
		t.Fatal("all albums should be monitored")
	}
	code, d = o.do("PUT", "/api/v1/library/artists/editor/monitoring", map[string]any{"artistIds": []int64{id1}, "monitor": "noChange"})
	if code != 200 || d["updated"].(float64) != 0 {
		t.Fatalf("noChange: %d %v", code, d)
	}
}

// Candidates of Library Import carry a server-made cover address: the server finds the cover when it is asked for,
// streams it, stores nothing, and refuses a hash it did not make (Lidarr's MediaCoverProxy).
func TestMusicCoverProxy(t *testing.T) {
	e, stub := setupMusicLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	anon := e.client()
	get := func(c *client, path string) (int, string, string) {
		resp, err := c.http.Get(e.srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, resp.Header.Get("Content-Type"), string(b)
	}

	if code, _, _ := get(o, "/api/v1/library/cover-proxy/"+proxyHash(mbBand1)); code != 404 {
		t.Fatalf("a hash the server never issued: %d", code)
	}
	code, cands := o.doList("GET", "/api/v1/libraryimport/music/lookup?term=band+one")
	want(t, "lookup", code, 200)
	if len(cands) == 0 {
		t.Fatal("no candidates")
	}
	var url string
	for _, c := range cands {
		if c["mbid"] == mbBand1 {
			url, _ = c["cover"].(string)
		}
	}
	if url != "/api/v1/library/cover-proxy/"+proxyHash(mbBand1) {
		t.Fatalf("the candidate has no proxy address: %v", cands)
	}
	// finding the cover costs nothing until the image is asked for
	if stub.covers.Load() != 0 {
		t.Fatalf("a search downloaded a cover: %d", stub.covers.Load())
	}
	if code, _, _ := get(anon, url); code != 401 {
		t.Fatalf("the proxy needs a signed-in user: %d", code)
	}
	code, ct, body := get(o, url)
	if code != 200 || ct != "image/png" || !strings.HasPrefix(body, "\x89PNG") {
		t.Fatalf("proxied cover: %d %q %q", code, ct, body)
	}
	lookups := stub.requests.Load()
	if code, _, body = get(o, url); code != 200 || !strings.HasPrefix(body, "\x89PNG") || stub.requests.Load() != lookups {
		t.Fatalf("the second read must not look the artist up again: %d, %d lookups", code, stub.requests.Load()-lookups)
	}
	if files := coverFiles(t, e.coverDir); len(files) != 0 {
		t.Fatalf("the proxy must store nothing: %v", files)
	}
	// a hash the server did not make is refused, even for a real artist
	for _, bad := range []string{proxyHash(mbBand2), strings.Repeat("0", 64), "x", "../../etc/passwd"} {
		if code, _, _ := get(o, "/api/v1/library/cover-proxy/"+bad); code != 404 {
			t.Errorf("%q: %d", bad, code)
		}
	}
}

// Rename track files: preview shows Lidarr's names, apply renames the ticked files inside the artist folder (a disc
// folder for an album of several discs), a track whose title is not known yet is left alone, and a refresh finds
// the renamed files again.
func TestMusicRenameFiles(t *testing.T) {
	musicBackfillAsync = false
	defer func() { musicBackfillAsync = true }()
	e, _ := setupMusicLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	viewer, _ := e.member(t, o, "viewer@example.com", auth.Vote)
	root := t.TempDir()
	e.addMusicRoot(t, root)
	band := filepath.Join(root, "Band One")
	writeFile(t, filepath.Join(band, "First Record [2000-06-12]", "CD1", "01 - Intro.flac"), 10)
	writeFile(t, filepath.Join(band, "First Record [2000-06-12]", "CD2", "01 Open.flac"), 10)
	writeFile(t, filepath.Join(band, "Second Record (2005)", "01 Alpha.flac"), 10)
	writeFile(t, filepath.Join(band, "Second Record (2005)", "02 Beta.flac"), 10)
	code, out := o.do("POST", "/api/v1/libraryimport/music", []map[string]any{{"path": band, "mbid": mbBand1}})
	want(t, "import", code, 200)
	id := int64(out["results"].([]any)[0].(map[string]any)["id"].(float64))
	base := fmt.Sprintf("/api/v1/library/artists/%d/rename", id)
	ctx := context.Background()
	// the tracklists: the stub gives some; make sure the three tracks we rename have titles and the fourth has none
	mustExec := func(q string, a ...any) {
		if _, err := e.pool.Exec(ctx, q, a...); err != nil {
			t.Fatal(err)
		}
	}
	mustExec(`INSERT INTO library_tracks(album_id, artist_id, disc, number, title)
		SELECT f.album_id, f.artist_id, f.disc, f.number, CASE f.relative_path
		  WHEN 'First Record [2000-06-12]/CD1/01 - Intro.flac' THEN 'Intro'
		  WHEN 'First Record [2000-06-12]/CD2/01 Open.flac' THEN 'Open: Again'
		  WHEN 'Second Record (2005)/01 Alpha.flac' THEN 'Alpha' END
		FROM library_track_files f WHERE f.artist_id=$1 AND f.relative_path <> 'Second Record (2005)/02 Beta.flac'
		ON CONFLICT (album_id, disc, number) DO UPDATE SET title=EXCLUDED.title`, id)
	mustExec(`UPDATE library_track_files f SET track_id=t.id FROM library_tracks t WHERE t.album_id=f.album_id AND t.disc=f.disc AND t.number=f.number AND f.artist_id=$1`, id)
	mustExec(`UPDATE library_tracks SET title='' WHERE album_id IN (SELECT album_id FROM library_track_files WHERE relative_path LIKE '%02 Beta%' AND artist_id=$1) AND number=2`, id)

	code, _ = viewer.do("POST", base, map[string]any{"fileIds": []int64{1}})
	want(t, "apply needs ManageSettings", code, 403)
	code, d := o.do("GET", base, nil)
	want(t, "preview", code, 200)
	byFrom := map[string]map[string]any{}
	var ids []int64
	for _, it := range d["items"].([]any) {
		m := it.(map[string]any)
		byFrom[m["from"].(string)] = m
		if m["status"] == "rename" {
			ids = append(ids, int64(m["fileId"].(float64)))
		}
	}
	for from, to := range map[string]string{
		"First Record [2000-06-12]/CD1/01 - Intro.flac": "First Record (2000)/Disc 01/Band One - First Record - 01 - Intro.flac",
		"First Record [2000-06-12]/CD2/01 Open.flac":    "First Record (2000)/Disc 02/Band One - First Record - 01 - Open - Again.flac",
		"Second Record (2005)/01 Alpha.flac":            "Second Record (2005)/Band One - Second Record - 01 - Alpha.flac",
	} {
		if byFrom[from] == nil || byFrom[from]["to"] != to || byFrom[from]["status"] != "rename" {
			t.Fatalf("%s: %v (want %s)", from, byFrom[from], to)
		}
	}
	if u := byFrom["Second Record (2005)/02 Beta.flac"]; u == nil || u["status"] != "unknown" {
		t.Fatalf("a track without a title: %v", u)
	}
	code, res := o.do("POST", base, map[string]any{"fileIds": append(ids, int64(byFrom["Second Record (2005)/02 Beta.flac"]["fileId"].(float64)))})
	want(t, "apply", code, 200)
	if res["renamed"].(float64) != 3 {
		t.Fatalf("apply: %v", res)
	}
	for _, p := range []string{"First Record (2000)/Disc 01/Band One - First Record - 01 - Intro.flac", "First Record (2000)/Disc 02/Band One - First Record - 01 - Open - Again.flac", "Second Record (2005)/Band One - Second Record - 01 - Alpha.flac", "Second Record (2005)/02 Beta.flac"} {
		if _, err := os.Stat(filepath.Join(band, filepath.FromSlash(p))); err != nil {
			t.Fatalf("missing after rename: %s", p)
		}
	}
	if _, err := os.Stat(filepath.Join(band, "First Record [2000-06-12]")); !os.IsNotExist(err) {
		t.Fatal("the emptied album folder should be gone")
	}
	// a refresh finds the renamed files again, on the same discs and numbers
	code, _ = o.do("POST", fmt.Sprintf("/api/v1/library/artists/%d/refresh", id), nil)
	want(t, "refresh", code, 200)
	var n int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM library_track_files WHERE artist_id=$1 AND relative_path LIKE '%Band One - %' AND ((disc=1 AND number=1) OR (disc=2 AND number=1))`, id).Scan(&n); err != nil || n != 3 {
		t.Fatalf("after refresh: %d files with their disc and number (%v)", n, err)
	}
}
