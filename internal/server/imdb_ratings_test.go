package server

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"castrarium/internal/cache"
	"castrarium/internal/store"
	"castrarium/internal/tmdb"
)

func gz(t *testing.T, s string) []byte {
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	w.Write([]byte(s))
	w.Close()
	return b.Bytes()
}

const imdbFixture = "tconst\taverageRating\tnumVotes\ntt0000007\t7.7\t1234\ntt0000008\t5.0\t12\nnot-an-id\t1.0\t1\ntt0000009\tx\t3\ntt0000010\t8.3\t99999\n"

// The IMDb rating comes from the local table: the import, the conditional daily request, a failed download, the off switch and the
// rating on the movie ratings answer. #341
func TestIMDbRatings(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	var requests int
	etag, body := `"v1"`, gz(t, imdbFixture)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", etag)
		w.Write(body)
	}))
	defer srv.Close()
	st := store.NewSettings(e.pool)
	im := newIMDbRatings(e.pool, st, false, quiet)
	im.url, im.hc = srv.URL, srv.Client()

	if _, _, ok := im.lookup(ctx, "tt0000007"); ok {
		t.Fatal("no data yet, so no rating")
	}
	if err := im.refresh(ctx, false); err != nil {
		t.Fatal(err)
	}
	if rt, v, ok := im.lookup(ctx, "tt0000007"); !ok || rt != 7.7 || v != 1234 {
		t.Fatalf("lookup: %v %v %v", rt, v, ok)
	}
	if _, _, ok := im.lookup(ctx, "tt0000009"); ok {
		t.Fatal("a damaged line is skipped")
	}
	if _, _, ok := im.lookup(ctx, "tt9999999"); ok {
		t.Fatal("a title the dataset lacks has no rating")
	}
	if _, _, ok := im.lookup(ctx, "7; DROP TABLE imdb_ratings"); ok {
		t.Fatal("only IMDb ids are looked up")
	}
	if s := im.state(ctx); s.Rows != 3 || s.ETag != etag || s.ImportedAt == nil {
		t.Fatalf("state: %+v", s)
	}
	// at most once a day
	n := requests
	if err := im.refresh(ctx, false); err != nil || requests != n {
		t.Fatalf("second check within a day asked again: %v, %d requests", err, requests-n)
	}
	// forced: a conditional request, answered 304, keeps the data
	if err := im.refresh(ctx, true); err != nil || requests != n+1 {
		t.Fatalf("forced check: %v, %d requests", err, requests-n)
	}
	if _, _, ok := im.lookup(ctx, "tt0000008"); !ok {
		t.Fatal("a 304 keeps the data")
	}
	// a new file replaces the old one; a damaged one changes nothing but the error
	etag, body = `"v2"`, gz(t, "tconst\taverageRating\tnumVotes\ntt0000007\t7.8\t2000\n")
	if err := im.refresh(ctx, true); err != nil {
		t.Fatal(err)
	}
	if rt, v, _ := im.lookup(ctx, "tt0000007"); rt != 7.8 || v != 2000 {
		t.Fatalf("replaced: %v %v", rt, v)
	}
	if _, _, ok := im.lookup(ctx, "tt0000008"); ok {
		t.Fatal("the new file is the whole table")
	}
	etag, body = `"v3"`, []byte("this is not gzip")
	if err := im.refresh(ctx, true); err == nil {
		t.Fatal("a damaged download is an error")
	}
	if rt, _, ok := im.lookup(ctx, "tt0000007"); !ok || rt != 7.8 {
		t.Fatal("a damaged download keeps the old data")
	}
	if s := im.state(ctx); s.LastError == "" || s.ETag != `"v2"` {
		t.Fatalf("state after a failure: %+v", s)
	}
	etag, body = `"v4"`, gz(t, "tconst\taverageRating\tnumVotes\n")
	if err := im.refresh(ctx, true); err == nil {
		t.Fatal("a file without ratings is an error")
	}

	// the rating on the movie answer, with the title from TMDB
	tm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/movie/7" {
			w.Write([]byte(`{"id":7,"title":"Seven","release_date":"2026-01-02","imdb_id":"tt0000007"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer tm.Close()
	var calls []string
	d := &discoverAPI{tm: tmdb.New("k", tm.URL), blobs: &cache.MemBlobs{}, log: quiet, rat: stubRatings(t, &calls), imdb: im}
	get := func() map[string]any {
		r := httptest.NewRequest("GET", "/x", nil)
		r.SetPathValue("id", "7")
		w := httptest.NewRecorder()
		d.movieRatings(w, r)
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return out
	}
	im2, _ := get()["imdb"].(map[string]any)
	if im2 == nil || im2["criticsScore"].(float64) != 7.8 || im2["criticsScoreCount"].(float64) != 2000 || im2["url"] != "https://www.imdb.com/title/tt0000007" || im2["title"] != "Seven" {
		t.Fatalf("imdb on the answer: %v", im2)
	}
	// off: the rating is missing, nothing else changes
	if err := st.SaveIMDb(ctx, store.IMDbSettings{Enabled: false}); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := im.lookup(ctx, "tt0000007"); ok {
		t.Fatal("the switch is off")
	}
	off := newIMDbRatings(e.pool, st, true, quiet)
	st.SaveIMDb(ctx, store.IMDbSettings{Enabled: true})
	if off.on(ctx) {
		t.Fatal("the environment switch wins")
	}
}
