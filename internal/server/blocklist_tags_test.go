package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"castrarium/internal/store"
	"castrarium/internal/tmdb"
)

func TestCleanTagList(t *testing.T) {
	got := strings.Join(cleanTagList(" 12, x,12,0,-3,7 ,,"), "|")
	if got != "12|7" {
		t.Fatalf("got %q", got)
	}
}

// The job blocklists what TMDB files under a tag, leaves titles blocklisted by hand alone, and drops a keyword TMDB does not know.
func TestTagBlocklistJob(t *testing.T) {
	e := setup(t)
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/keyword/999":
			http.NotFound(w, r)
		case strings.HasPrefix(r.URL.Path, "/keyword/"):
			_, _ = w.Write([]byte(`{"id":5,"name":"x"}`))
		case r.URL.Path == "/discover/movie":
			_, _ = w.Write([]byte(`{"total_pages":1,"results":[{"id":10,"title":"Tagged Film"},{"id":11,"title":"Manual Film"}]}`))
		default:
			_, _ = w.Write([]byte(`{"total_pages":1,"results":[{"id":20,"name":"Tagged Show"}]}`))
		}
	}))
	defer stub.Close()
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `INSERT INTO media_blocklist(tmdb_id, media_type, title) VALUES(11,'movie','Manual Film')`); err != nil {
		t.Fatal(err)
	}
	st := store.NewSettings(e.pool)
	m, _ := st.Main(ctx)
	m.BlocklistedTags, m.BlocklistedTagsLimit = "5,999", 1
	if err := st.SaveMain(ctx, m); err != nil {
		t.Fatal(err)
	}
	d := &discoverAPI{db: e.pool, tm: tmdb.New("k", stub.URL), settings: st, log: quiet}
	d.runTagBlocklist(ctx)
	var n int
	_ = e.pool.QueryRow(ctx, `SELECT count(*) FROM media_blocklist WHERE tags IS NOT NULL`).Scan(&n)
	if n != 2 {
		t.Fatalf("tag entries: %d", n)
	}
	var tags *string
	_ = e.pool.QueryRow(ctx, `SELECT tags FROM media_blocklist WHERE tmdb_id=11`).Scan(&tags)
	if tags != nil {
		t.Fatalf("manual entry changed: %v", *tags)
	}
	m, _ = st.Main(ctx)
	if m.BlocklistedTags != "5" {
		t.Fatalf("unknown keyword kept: %q", m.BlocklistedTags)
	}
	// with no tags left the job removes its own entries and keeps the manual one
	m.BlocklistedTags = ""
	_ = st.SaveMain(ctx, m)
	d.runTagBlocklist(ctx)
	_ = e.pool.QueryRow(ctx, `SELECT count(*) FROM media_blocklist`).Scan(&n)
	if n != 1 {
		t.Fatalf("after clearing: %d", n)
	}
}
