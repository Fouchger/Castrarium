package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/indexers"
	"castrarium/internal/secrets"
	"castrarium/internal/store"
)

func hashOf(n int) string { return fmt.Sprintf("%040x", n) }

// TestAutoSearchRSS: the RSS sync matches the newest releases of an indexer to monitored items that are missing and grabs the
// best of each, with a season pack preferred when the whole season is missing, and logs why releases were turned down.
func TestAutoSearchRSS(t *testing.T) {
	box := secrets.NewRandom()
	q := &fakeQBT{cats: map[string]string{}, tags: map[string]string{}, state: "downloading", progress: 0.1}
	qsrv := httptest.NewServer(q)
	defer qsrv.Close()

	type rel struct {
		title string
		n     int
		seed  int
		cat   int
	}
	rels := []rel{
		{"The.Matrix.1999.1080p.BluRay.x264-GRP", 1, 20, 2000},
		{"The.Matrix.1999.720p.WEB-DL.x264-LOW", 2, 1, 2000},            // too few seeders
		{"The.Matrix.Reloaded.2003.1080p.BluRay.x264-GRP", 3, 50, 2000}, // another title
		{"The.Matrix.1998.1080p.BluRay.x264-GRP", 4, 50, 2000},          // another year
		{"Breaking.Bad.S01E01.720p.HDTV.x264-GRP", 5, 10, 5000},
		{"Breaking.Bad.S01E01.1080p.WEB-DL.x264-GRP", 6, 12, 5000}, // better quality, taken
		{"Breaking.Bad.S01E02.720p.HDTV.x264-GRP", 7, 10, 5000},
		{"Breaking.Bad.S01E03.720p.HDTV.x264-GRP", 8, 10, 5000},  // has a file already
		{"Breaking.Bad.S01.720p.BluRay.x264-GRP", 9, 30, 5000},   // some of season 1 has a file: no pack
		{"Breaking.Bad.S02.1080p.BluRay.x264-GRP", 10, 30, 5000}, // all of season 2 is missing: the pack
		{"Breaking.Bad.S02E01.720p.HDTV.x264-GRP", 11, 40, 5000}, // covered by the pack
	}
	isrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("apikey") != "THEKEY" {
			_, _ = w.Write([]byte(`<error code="100" description="Incorrect user credentials"/>`))
			return
		}
		if r.URL.Query().Get("t") == "caps" {
			_, _ = w.Write([]byte(`<caps><server title="Stub"/><searching><search available="yes" supportedParams="q"/></searching><categories><category id="2000" name="Movies"/><category id="5000" name="TV"/></categories></caps>`))
			return
		}
		var b strings.Builder
		b.WriteString(`<rss xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel>`)
		for _, x := range rels {
			if r.URL.Query().Get("cat") != fmt.Sprint(x.cat) {
				continue
			}
			mg := "magnet:?xt=urn:btih:" + hashOf(x.n) + "&amp;dn=" + x.title
			fmt.Fprintf(&b, `<item><title>%s</title><guid>g%d</guid><link>%s</link><enclosure url="%s" length="1000"/><torznab:attr name="seeders" value="%d"/><torznab:attr name="infohash" value="%s"/></item>`,
				x.title, x.n, mg, mg, x.seed, hashOf(x.n))
		}
		b.WriteString(`</channel></rss>`)
		_, _ = w.Write([]byte(b.String()))
	}))
	defer isrv.Close()

	e := setupWith(t, func(o *Options) { o.Secrets = box })
	o := e.admin(t)
	dl, _ := e.member(t, o, "dl@example.com", auth.Request|auth.ManageDownloads|auth.ManageSettings)
	ctx := context.Background()
	addIndexer(t, dl, "Stub", isrv.URL, "THEKEY")
	set := store.NewSettings(e.pool)
	d := store.DefaultDownloaders()
	d.QBT.URL, d.QBT.User = qsrv.URL, "castrarium"
	d.QBT.PassEnc, _ = box.Seal("pw")
	if err := set.SaveDownloaders(ctx, d); err != nil {
		t.Fatal(err)
	}

	mustExec := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	mustExec(`INSERT INTO library_movies(tmdb_id, title, sort_title, year, monitored) VALUES(603,'The Matrix','matrix',1999,true)`)
	mustExec(`INSERT INTO library_series(tmdb_id, title, sort_title, year, monitored) VALUES(1396,'Breaking Bad','breaking bad',2008,true)`)
	for s := 1; s <= 2; s++ {
		for ep := 1; ep <= 3; ep++ {
			if s == 2 && ep == 3 {
				continue
			}
			mustExec(`INSERT INTO library_episodes(series_id, season_number, episode_number, title, air_date) VALUES(1,$1,$2,'x','2008-01-20')`, s, ep)
		}
	}
	mustExec(`INSERT INTO library_episode_files(series_id, season_number, episode_numbers, relative_path) VALUES(1,1,'{3}','S01E03.mkv')`)

	client := indexers.New("test", 5*time.Second)
	dlapi := newDownloadsAPI(e.pool, set, box, client, quiet)
	ix := newIndexersAPI(nil, e.pool, box, client, nil, nil, quiet)
	ix.releases = dlapi
	as := newAutoSearch(e.pool, set, ix, dlapi, quiet)

	as.run(ctx, "rss")

	got := map[string]bool{}
	rows, err := e.pool.Query(ctx, `SELECT title FROM downloads`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var s string
		rows.Scan(&s)
		got[s] = true
	}
	rows.Close()
	for _, want := range []string{"The.Matrix.1999.1080p.BluRay.x264-GRP", "Breaking.Bad.S01E01.1080p.WEB-DL.x264-GRP", "Breaking.Bad.S01E02.720p.HDTV.x264-GRP", "Breaking.Bad.S02.1080p.BluRay.x264-GRP"} {
		if !got[want] {
			t.Errorf("not grabbed: %s (grabbed: %v)", want, got)
		}
	}
	if len(got) != 4 {
		t.Errorf("grabbed too much: %v", got)
	}
	// the log says why
	var n int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM autosearch_log WHERE outcome='grabbed'`).Scan(&n); err != nil || n != 4 {
		t.Fatalf("grabbed log rows: %d %v", n, err)
	}
	var reason string
	if err := e.pool.QueryRow(ctx, `SELECT rejected::text FROM autosearch_log WHERE item LIKE 'The Matrix%'`).Scan(&reason); err != nil || !strings.Contains(reason, "seeders") {
		t.Fatalf("the low-seeder release should be in the rejects: %q %v", reason, err)
	}
	if err := e.pool.QueryRow(ctx, `SELECT reason FROM autosearch_log WHERE item LIKE '%Season 1 (pack)'`).Scan(&reason); err != nil || !strings.Contains(reason, "every episode") {
		t.Fatalf("season 1 pack reason: %q %v", reason, err)
	}

	// a second run grabs nothing more: everything wanted is being downloaded
	as.run(ctx, "rss")
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM downloads`).Scan(&n); err != nil || n != 4 {
		t.Fatalf("a second run made more downloads: %d %v", n, err)
	}

	// off: nothing happens
	off := false
	s, _ := set.AutoSearch(ctx)
	s.Enabled = &off
	_ = set.SaveAutoSearch(ctx, s)
	mustExec(`DELETE FROM downloads`)
	as.run(ctx, "rss")
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM downloads`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("switched off, yet %d downloads: %v", n, err)
	}
}

func TestMovieAvailable(t *testing.T) {
	now := time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)
	d := func(s string) *time.Time { x, _ := time.Parse("2006-01-02", s); return &x }
	for _, c := range []struct {
		level                     string
		cinema, digital, physical *time.Time
		want                      bool
	}{
		{"announced", nil, nil, nil, true},
		{"inCinemas", nil, nil, nil, false},
		{"inCinemas", d("2026-12-01"), nil, nil, true},
		{"inCinemas", d("2027-03-01"), nil, nil, false},
		{"released", d("2026-12-01"), nil, nil, false},
		{"released", d("2026-09-01"), nil, nil, true}, // 90 days after the cinema date
		{"released", d("2026-12-01"), d("2026-12-20"), nil, true},
		{"released", nil, d("2027-02-01"), nil, false},
	} {
		if got := movieAvailable(c.level, now, c.cinema, c.digital, c.physical); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}

func TestAutoSearchSettingsAPI(t *testing.T) {
	e := setup(t)
	o := e.admin(t)
	dl, _ := e.member(t, o, "dl@example.com", auth.Request|auth.ManageDownloads)
	plain, _ := e.member(t, o, "plain@example.com", auth.Request|auth.ManageSettings)
	code, _ := plain.do("GET", "/api/v1/settings/autosearch", nil)
	want(t, "Manage Settings alone", code, 403)
	code, s := dl.do("GET", "/api/v1/settings/autosearch", nil)
	want(t, "read", code, 200)
	if s["intervalMinutes"].(float64) != 15 || s["minSeeders"].(float64) != 5 || s["enabled"] != nil || s["active"] != false {
		t.Fatalf("defaults (on only once a downloader is set up): %v", s)
	}
	code, _ = dl.do("PUT", "/api/v1/settings/autosearch", map[string]any{"intervalMinutes": 1, "minSeeders": 5, "grabsPerRun": 10})
	want(t, "interval too short", code, 400)
	code, s = dl.do("PUT", "/api/v1/settings/autosearch", map[string]any{"enabled": true, "intervalMinutes": 30, "minSeeders": 2, "searchOnAdd": false, "grabsPerRun": 5})
	want(t, "save", code, 200)
	if s["intervalMinutes"].(float64) != 30 || s["minSeeders"].(float64) != 2 || s["enabled"] != true {
		t.Fatalf("saved: %v", s)
	}
	code, l := dl.do("GET", "/api/v1/autosearch/log", nil)
	want(t, "log", code, 200)
	if len(l["items"].([]any)) != 0 {
		t.Fatalf("log: %v", l)
	}
}

// TestAutoSearchNow: Search Selected looks for the chosen items only, and a search after a title is added grabs too (when
// the setting allows it).
func TestAutoSearchNow(t *testing.T) {
	box := secrets.NewRandom()
	q := &fakeQBT{cats: map[string]string{}, tags: map[string]string{}, state: "downloading", progress: 0.1}
	qsrv := httptest.NewServer(q)
	defer qsrv.Close()
	var asked []string
	isrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("t") == "caps" {
			_, _ = w.Write([]byte(`<caps><server title="Stub"/><searching><search available="yes" supportedParams="q"/><movie-search available="yes" supportedParams="q,year"/><tv-search available="yes" supportedParams="q,season,ep"/></searching><categories><category id="2000" name="Movies"/><category id="5000" name="TV"/></categories></caps>`))
			return
		}
		asked = append(asked, r.URL.Query().Get("t")+":"+r.URL.Query().Get("q"))
		rels := map[string]string{"The Matrix": "The.Matrix.1999.1080p.BluRay.x264-GRP", "Alien": "Alien.1979.1080p.BluRay.x264-GRP", "Breaking Bad": "Breaking.Bad.S01E01.720p.HDTV.x264-GRP"}
		n := 0
		var b strings.Builder
		b.WriteString(`<rss xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel>`)
		for name, title := range rels {
			n++
			if strings.HasPrefix(r.URL.Query().Get("q"), name) {
				mg := "magnet:?xt=urn:btih:" + hashOf(100+len(title)) + "&amp;dn=" + title
				fmt.Fprintf(&b, `<item><title>%s</title><guid>g%s</guid><link>%s</link><enclosure url="%s" length="1000"/><torznab:attr name="seeders" value="20"/><torznab:attr name="infohash" value="%s"/></item>`, title, name, mg, mg, hashOf(100+len(title)))
			}
		}
		b.WriteString(`</channel></rss>`)
		_, _ = w.Write([]byte(b.String()))
	}))
	defer isrv.Close()
	e := setupWith(t, func(o *Options) { o.Secrets = box })
	o := e.admin(t)
	dl, _ := e.member(t, o, "dl@example.com", auth.Request|auth.ManageDownloads|auth.ManageSettings)
	ctx := context.Background()
	addIndexer(t, dl, "Stub", isrv.URL, "THEKEY")
	set := store.NewSettings(e.pool)
	d := store.DefaultDownloaders()
	d.QBT.URL, d.QBT.User = qsrv.URL, "castrarium"
	d.QBT.PassEnc, _ = box.Seal("pw")
	if err := set.SaveDownloaders(ctx, d); err != nil {
		t.Fatal(err)
	}
	mustExec := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	mustExec(`INSERT INTO library_movies(tmdb_id, title, sort_title, year, monitored) VALUES(603,'The Matrix','matrix',1999,true),(348,'Alien','alien',1979,true)`)
	client := indexers.New("test", 5*time.Second)
	dlapi := newDownloadsAPI(e.pool, set, box, client, quiet)
	ix := newIndexersAPI(nil, e.pool, box, client, nil, nil, quiet)
	ix.releases = dlapi
	as := newAutoSearch(e.pool, set, ix, dlapi, quiet)

	var matrix int64
	_ = e.pool.QueryRow(ctx, `SELECT id FROM library_movies WHERE tmdb_id=603`).Scan(&matrix)
	if n := as.searchNow(ctx, "manual", searchRequest{MovieIDs: []int64{matrix}}); n != 1 {
		t.Fatalf("searched %d", n)
	}
	var titles []string
	rows, _ := e.pool.Query(ctx, `SELECT title FROM downloads`)
	for rows.Next() {
		var s string
		rows.Scan(&s)
		titles = append(titles, s)
	}
	rows.Close()
	if len(titles) != 1 || !strings.HasPrefix(titles[0], "The.Matrix") {
		t.Fatalf("only the chosen movie: %v (asked %v)", titles, asked)
	}

	// after adding: Alien is searched, unless the setting says no
	s, _ := set.AutoSearch(ctx)
	s.SearchOnAdd = false
	_ = set.SaveAutoSearch(ctx, s)
	var alien int64
	_ = e.pool.QueryRow(ctx, `SELECT id FROM library_movies WHERE tmdb_id=348`).Scan(&alien)
	as.searchAfterAdd("movie", alien)
	var n int
	_ = e.pool.QueryRow(ctx, `SELECT count(*) FROM downloads`).Scan(&n)
	if n != 1 {
		t.Fatalf("search on add is off, yet %d downloads", n)
	}
	s.SearchOnAdd = true
	_ = set.SaveAutoSearch(ctx, s)
	as.searchAfterAdd("movie", alien)
	_ = e.pool.QueryRow(ctx, `SELECT count(*) FROM downloads`).Scan(&n)
	if n != 2 {
		t.Fatalf("search on add should grab Alien: %d", n)
	}

	// the endpoint
	code, _ := dl.do("POST", "/api/v1/autosearch", map[string]any{})
	want(t, "nothing chosen", code, 400)
	code, _ = dl.do("POST", "/api/v1/autosearch", map[string]any{"movieIds": []int64{matrix}})
	want(t, "accepted", code, 202)
	plain, _ := e.member(t, o, "plain@example.com", auth.Request|auth.ManageSettings)
	code, _ = plain.do("POST", "/api/v1/autosearch", map[string]any{"allMovies": true})
	want(t, "Manage Settings alone", code, 403)
}
