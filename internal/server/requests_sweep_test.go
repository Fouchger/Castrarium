package server

import (
	"context"
	"fmt"
	"testing"

	"castrarium/internal/auth"
	"castrarium/internal/scan"
)

// Requests follow the library and the downloads (#94): an approved request whose title reaches the library is completed;
// when the title leaves the library the request is Deleted (the deleted filter, media status 7) and the title can be
// requested again; an approved request whose download failed is Failed, a movie or a series alike, and Retry is not undone
// until a newer download fails.
func TestRequestStatesFollowLibraryAndDownloads(t *testing.T) {
	e := setupTitles(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	auto, _ := e.member(t, o, "auto@example.com", auth.Request|auth.AutoApproveMovie|auth.AutoApproveTV)
	ctx := context.Background()
	code, _ := auto.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 8})
	want(t, "movie request", code, 201)

	if total(t, o, "/api/v1/request?filter=approved") != 1 || total(t, o, "/api/v1/request?filter=deleted") != 0 {
		t.Fatal("the request starts approved")
	}
	// the title reaches the library: completed and available
	if _, err := e.pool.Exec(ctx, `INSERT INTO media_items(source, external_id, library_id, media_type, title, tmdb_id) VALUES('plex','m8','1','movie','Movie 8',8)`); err != nil {
		t.Fatal(err)
	}
	if total(t, o, "/api/v1/request?filter=completed") != 1 || total(t, o, "/api/v1/request?filter=approved") != 0 || total(t, o, "/api/v1/request?filter=available") != 1 {
		t.Fatal("a title in the library completes its request")
	}
	// ... and leaves it: Deleted
	if _, err := e.pool.Exec(ctx, `DELETE FROM media_items WHERE tmdb_id=8`); err != nil {
		t.Fatal(err)
	}
	if total(t, o, "/api/v1/request?filter=deleted") != 1 || total(t, o, "/api/v1/request?filter=available") != 0 {
		t.Fatal("a title that left the library is deleted")
	}
	_, mv := o.do("GET", "/api/v1/movie/8", nil)
	if mi, _ := mv["mediaInfo"].(map[string]any); mi == nil || mi["status"].(float64) != 7 {
		t.Fatalf("mediaInfo of a deleted title: %v", mv["mediaInfo"])
	}
	// it can be requested again, and the new request wins over Deleted
	code, _ = auto.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 8})
	want(t, "request a deleted title again", code, 201)
	if total(t, o, "/api/v1/request?filter=deleted") != 0 || total(t, o, "/api/v1/request?filter=approved") != 1 {
		t.Fatal("a new request takes the title out of Deleted")
	}

	// a failed download fails the approved request, series as well as movies
	code, _ = auto.do("POST", "/api/v1/request", map[string]any{"mediaType": "tv", "mediaId": 20, "seasons": []int{1}})
	want(t, "series request", code, 201)
	for _, d := range []struct {
		mt  string
		tmd int
		h   string
	}{{"movie", 8, "a"}, {"tv", 20, "b"}} {
		if _, err := e.pool.Exec(ctx, `INSERT INTO downloads(media_type, tmdb_id, title, info_hash, state) VALUES($1,$2,'Release',$3,'failed')`, d.mt, d.tmd, fmt.Sprintf("%040s", d.h)); err != nil {
			t.Fatal(err)
		}
	}
	if n := total(t, o, "/api/v1/request?filter=failed"); n != 2 {
		t.Fatalf("failed requests: %d, want 2", n)
	}
	// Retry puts one back, and the old failure does not fail it again
	var id int64
	if err := e.pool.QueryRow(ctx, `SELECT id FROM media_requests WHERE media_type='tv'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	code, _ = o.do("POST", fmt.Sprintf("/api/v1/request/%d/retry", id), nil)
	want(t, "retry", code, 200)
	if n := total(t, o, "/api/v1/request?filter=failed"); n != 1 {
		t.Fatalf("after retry: %d failed, want 1", n)
	}
	// a download that is running keeps an approved request from failing
	if _, err := e.pool.Exec(ctx, `INSERT INTO downloads(media_type, tmdb_id, title, info_hash, state) VALUES('tv',20,'Release 2',$1,'downloading')`, fmt.Sprintf("%040s", "c")); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE downloads SET updated_at=now() + interval '1 minute' WHERE tmdb_id=20 AND state='failed'`); err != nil {
		t.Fatal(err)
	}
	if n := total(t, o, "/api/v1/request?filter=failed"); n != 1 {
		t.Fatalf("a running download: %d failed, want 1", n)
	}
}

// A title the media server no longer lists leaves the library with the next full scan of its library; a library that
// comes back empty is not trusted, and another library is not touched. #94
func TestScanDropsTitlesTheServerNoLongerLists(t *testing.T) {
	e := setup(t)
	count := func() int {
		var n int
		e.pool.QueryRow(context.Background(), `SELECT count(*) FROM media_items WHERE source='jellyfin'`).Scan(&n)
		return n
	}
	runScan(t, e, []scan.Item{{ExternalID: "a", Title: "A", TMDB: 1}, {ExternalID: "b", Title: "B", TMDB: 2}})
	if count() != 2 {
		t.Fatalf("after the first scan: %d", count())
	}
	runScan(t, e, []scan.Item{{ExternalID: "a", Title: "A", TMDB: 1}})
	if count() != 1 {
		t.Fatalf("a title that is gone from the server must go: %d", count())
	}
	runScan(t, e, nil)
	if count() != 1 {
		t.Fatalf("an empty library must not wipe the titles: %d", count())
	}
}
