package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"castrarium/internal/cache"
	"castrarium/internal/scan"
	"castrarium/internal/tmdb"
)

// A title whose provider ids hold no TMDB id is looked up on TMDB by its IMDb id, else (series) its TVDB id, as Seerr's
// scanners do; an id the server did hold is kept and costs no call. #116
func TestScanFallsBackToTMDBLookup(t *testing.T) {
	e := setup(t)
	var asked []string
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path+"?"+r.URL.Query().Get("external_source"))
		switch r.URL.Path {
		case "/find/tt0000111":
			w.Write([]byte(`{"movie_results":[{"id":111}],"tv_results":[{"id":222}]}`))
		case "/find/9001":
			w.Write([]byte(`{"movie_results":[],"tv_results":[{"id":333}]}`))
		default:
			w.Write([]byte(`{"movie_results":[],"tv_results":[]}`))
		}
	}))
	defer stub.Close()
	d := &discoverAPI{tm: tmdb.New("k", stub.URL), blobs: &cache.MemBlobs{}, log: quiet}

	run := func(lib scan.Library, items []scan.Item) {
		sc := scan.New(e.pool)
		sc.SetResolver(d.resolveScanTMDB)
		sc.Run("jellyfin", fakeSource{items}, []scan.Library{lib})
		for i := 0; sc.Status().Running; i++ {
			if i > 200 {
				t.Fatal("scan did not finish")
			}
			time.Sleep(25 * time.Millisecond)
		}
		if err := sc.Err(); err != nil {
			t.Fatal(err)
		}
	}
	run(scan.Library{ID: "m", Name: "Movies", Type: "movie", Enabled: true}, []scan.Item{
		{ExternalID: "m1", Title: "By IMDb", IMDB: "tt0000111"},
		{ExternalID: "m2", Title: "Held", TMDB: 55, IMDB: "tt0000111"},
		{ExternalID: "m3", Title: "No ids"},
	})
	run(scan.Library{ID: "s", Name: "TV", Type: "show", Enabled: true}, []scan.Item{
		{ExternalID: "s1", Title: "By IMDb", IMDB: "tt0000111"},
		{ExternalID: "s2", Title: "By TVDB", TVDB: 9001},
	})
	got := map[string]int64{}
	rows, err := e.pool.Query(context.Background(), `SELECT external_id, COALESCE(tmdb_id,0) FROM media_items WHERE source='jellyfin'`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id string
		var n int64
		rows.Scan(&id, &n)
		got[id] = n
	}
	rows.Close()
	for id, want := range map[string]int64{"m1": 111, "m2": 55, "m3": 0, "s1": 222, "s2": 333} {
		if got[id] != want {
			t.Errorf("%s: tmdb_id %d, want %d (asked %v)", id, got[id], want, asked)
		}
	}
}
