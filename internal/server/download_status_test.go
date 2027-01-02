package server

import (
	"context"
	"strings"
	"testing"

	"castrarium/internal/auth"
)

// A request card shows what is downloading for its title (#431): media.downloadStatus on the request and on the title.
func TestRequestDownloadStatus(t *testing.T) {
	e := setupTitles(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	auto, _ := e.member(t, o, "autodl@example.com", auth.Request|auth.AutoApproveMovie)
	ctx := context.Background()
	code, _ := auto.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 8})
	want(t, "approved movie", code, 201)

	status := func() []any {
		_, list := o.do("GET", "/api/v1/request?sort=added", nil)
		return list["results"].([]any)[0].(map[string]any)["media"].(map[string]any)["downloadStatus"].([]any)
	}
	if n := len(status()); n != 0 {
		t.Fatalf("nothing downloads yet: %d", n)
	}
	ins := func(mt string, tmdb int, title, hash, state string, progress float32, size int64) {
		if _, err := e.pool.Exec(ctx, `INSERT INTO downloads(media_type, tmdb_id, title, info_hash, state, progress, size) VALUES($1,$2,$3,$4,$5,$6,$7)`,
			mt, tmdb, title, hash, state, progress, size); err != nil {
			t.Fatal(err)
		}
	}
	ins("movie", 8, "Movie.8.2020.1080p", strings.Repeat("1", 40), "downloading", 0.25, 1000)
	ins("movie", 8, "Movie.8.2020.old", strings.Repeat("2", 40), "failed", 0.1, 1000)
	ins("movie", 9, "Other.Movie", strings.Repeat("3", 40), "downloading", 0.5, 1000)
	got := status()
	if len(got) != 1 {
		t.Fatalf("one running download: %v", got)
	}
	d := got[0].(map[string]any)
	if d["status"] != "downloading" || d["size"].(float64) != 1000 || d["sizeLeft"].(float64) != 750 || d["title"] != "Movie.8.2020.1080p" {
		t.Fatalf("download: %v", d)
	}
	if _, ok := d["episode"]; ok {
		t.Fatalf("a movie has no episode: %v", d)
	}

	if _, err := e.pool.Exec(ctx, `UPDATE downloads SET eta=90, speed=500 WHERE info_hash=$1`, strings.Repeat("1", 40)); err != nil {
		t.Fatal(err)
	}
	if d := status()[0].(map[string]any); d["timeLeft"] != "0:01:30" || d["estimatedCompletionTime"] == nil {
		t.Fatalf("time left: %v", d)
	}
	_, qd := o.do("GET", "/api/v1/download", nil)
	if it := qd["items"].([]any)[0].(map[string]any); it["eta"] == nil || it["languages"] == nil {
		t.Fatalf("queue item: %v", it)
	}

	// the title page carries the same list
	code, title := o.do("GET", "/api/v1/movie/8", nil)
	want(t, "title", code, 200)
	if mi, _ := title["mediaInfo"].(map[string]any); mi == nil || len(mi["downloadStatus"].([]any)) != 1 {
		t.Fatalf("mediaInfo: %v", title["mediaInfo"])
	}

	// release names give the episode chip
	for _, c := range []struct {
		name            string
		season, episode int
		ok              bool
	}{{"Show.S02E05.720p.HDTV", 2, 5, true}, {"Show.S03.COMPLETE.1080p", 3, 0, true}, {"Movie.2020.1080p", 0, 0, false}} {
		s, ep, ok := episodeOfRelease(c.name)
		if s != c.season || ep != c.episode || ok != c.ok {
			t.Errorf("%s: %d %d %v", c.name, s, ep, ok)
		}
	}
}
