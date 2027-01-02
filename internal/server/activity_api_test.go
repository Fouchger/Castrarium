package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"castrarium/internal/auth"
	"castrarium/internal/indexers"
	"castrarium/internal/secrets"
)

// a qBittorrent that only signs in and records which torrents were deleted, and whether their files went too.
type deleteQBT struct {
	mu      sync.Mutex
	deleted []string
	files   map[string]string
	forced  []string
}

func (f *deleteQBT) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch r.URL.Path {
	case "/api/v2/auth/login":
		http.SetCookie(w, &http.Cookie{Name: "SID", Value: "x", Path: "/"})
		w.WriteHeader(http.StatusNoContent)
	case "/api/v2/torrents/setForceStart":
		r.ParseForm()
		f.forced = append(f.forced, r.Form.Get("hashes")+"="+r.Form.Get("value"))
	case "/api/v2/torrents/delete":
		r.ParseForm()
		for _, h := range strings.Split(r.Form.Get("hashes"), "|") {
			f.deleted = append(f.deleted, h)
			f.files[h] = r.Form.Get("deleteFiles")
		}
	}
}

func TestActivityPages(t *testing.T) {
	q := &deleteQBT{files: map[string]string{}}
	qsrv := httptest.NewServer(q)
	defer qsrv.Close()
	e := setupWith(t, func(o *Options) { o.Secrets = secrets.NewRandom() })
	o := e.admin(t)
	dl, _ := e.member(t, o, "act@example.com", auth.Request|auth.ManageDownloads)
	plain, _ := e.member(t, o, "actplain@example.com", auth.Request)
	ctx := context.Background()

	for _, p := range []string{"/api/v1/activity/history", "/api/v1/activity/blocklist"} {
		code, _ := plain.do("GET", p, nil)
		want(t, "needs Manage Downloads: "+p, code, 403)
	}
	code, _ := dl.do("GET", "/api/v1/activity/history?type=music2", nil)
	want(t, "an unknown type", code, 400)

	// a movie in the library and two downloads: a movie and a series
	if _, err := e.pool.Exec(ctx, `INSERT INTO library_movies(tmdb_id, title, sort_title) VALUES(603, 'The Matrix', 'matrix')`); err != nil {
		t.Fatal(err)
	}
	ins := func(mt string, tmdb int, title, hash, state string, progress float32) int64 {
		var id int64
		err := e.pool.QueryRow(ctx, `INSERT INTO downloads(media_type, tmdb_id, title, indexer, info_hash, category, state, progress) VALUES($1,$2,$3,'Stub',$4,'x',$5,$6) RETURNING id`,
			mt, tmdb, title, hash, state, progress).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.pool.Exec(ctx, `INSERT INTO download_history(download_id, event, title, media_type, tmdb_id, indexer) VALUES($1,'grabbed',$2,$3,$4,'Stub')`, id, title, mt, tmdb); err != nil {
			t.Fatal(err)
		}
		return id
	}
	h1, h2, h3 := strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 40)
	m := ins("movie", 603, "The.Matrix.1999.1080p.BluRay.x264-GRP", h1, "downloading", 0.4)
	s := ins("tv", 1399, "Some.Show.S02E05.720p.HDTV.x264-GRP", h2, "failed", 0.3)
	c := ins("movie", 603, "The.Matrix.1999.2160p.WEB-DL", h3, "completed", 1)

	_, all := dl.do("GET", "/api/v1/activity/history", nil)
	if all["total"].(float64) != 3 {
		t.Fatalf("history all: %v", all)
	}
	_, tv := dl.do("GET", "/api/v1/activity/history?type=series", nil)
	items := tv["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["episodes"] != "S02E05" || items[0].(map[string]any)["quality"] == "" {
		t.Fatalf("history series: %v", tv)
	}
	_, mv := dl.do("GET", "/api/v1/activity/history?type=movie&pageSize=1&page=2", nil)
	if mv["total"].(float64) != 2 || len(mv["items"].([]any)) != 1 || mv["items"].([]any)[0].(map[string]any)["title"] != "The Matrix" {
		t.Fatalf("history movies page 2: %v", mv)
	}
	// one title's history (the movie page's History)
	_, one := dl.do("GET", "/api/v1/activity/history?type=movie&tmdbId=603", nil)
	if one["total"].(float64) != 2 {
		t.Fatalf("history of one title: %v", one)
	}
	_, other := dl.do("GET", "/api/v1/activity/history?tmdbId=1399", nil)
	if other["total"].(float64) != 1 {
		t.Fatalf("history of another title: %v", other)
	}
	_, none := dl.do("GET", "/api/v1/activity/history?event=imported", nil)
	if none["total"].(float64) != 0 {
		t.Fatalf("history event filter: %v", none)
	}

	// blocklist a failed release by hand; twice is refused
	code, _ = dl.do("POST", "/api/v1/activity/blocklist", map[string]any{"downloadId": s, "reason": "No seeders."})
	want(t, "block", code, 201)
	code, _ = dl.do("POST", "/api/v1/activity/blocklist", map[string]any{"downloadId": s})
	want(t, "block twice", code, 409)
	code, _ = dl.do("POST", "/api/v1/activity/blocklist", map[string]any{"downloadId": 99999})
	want(t, "block an unknown download", code, 404)
	if !blockedHash(ctx, e.pool, strings.ToUpper(h2)) || blockedHash(ctx, e.pool, h1) {
		t.Fatal("blockedHash")
	}
	_, bl := dl.do("GET", "/api/v1/activity/blocklist?type=tv", nil)
	bi := bl["items"].([]any)
	if len(bi) != 1 || bi[0].(map[string]any)["reason"] != "No seeders." {
		t.Fatalf("blocklist: %v", bl)
	}
	_, blm := dl.do("GET", "/api/v1/activity/blocklist?type=movie", nil)
	if blm["total"].(float64) != 0 {
		t.Fatalf("blocklist movies: %v", blm)
	}

	// remove from the queue with the downloader set up: the torrent is deleted, unfinished ones with their files
	d := map[string]any{
		"vpn":         map[string]any{"provider": "custom", "type": "wireguard", "wgAddresses": "", "firewall": true, "timezone": "UTC", "logLevel": "info"},
		"qbittorrent": map[string]any{"url": qsrv.URL, "user": "castrarium", "password": "webui-pass-1", "savePath": "/data/downloads/torrents/others/", "tempPath": "/data/downloads/torrents/incomplete/", "port": 6881},
		"categories":  []map[string]string{{"name": "radarr-download", "savePath": "/data/downloads/radarr/download"}},
	}
	code, _ = dl.do("PUT", "/api/v1/settings/downloaders", d)
	want(t, "set up", code, 200)
	code, _ = dl.do("POST", "/api/v1/activity/queue/remove", map[string]any{"ids": []int64{}})
	want(t, "remove nothing", code, 400)
	code, res := dl.do("POST", "/api/v1/activity/queue/remove", map[string]any{"ids": []int64{m, c}, "blocklist": true})
	want(t, "remove", code, 200)
	if res["removed"].(float64) != 2 || res["blocklisted"].(float64) != 2 {
		t.Fatalf("remove: %v", res)
	}
	q.mu.Lock()
	if q.files[h1] != "true" || q.files[h3] != "false" {
		t.Fatalf("deleted torrents: %v", q.files)
	}
	q.mu.Unlock()
	var state string
	_ = e.pool.QueryRow(ctx, `SELECT state FROM downloads WHERE id=$1`, m).Scan(&state)
	if state != "removed" {
		t.Fatalf("state after remove: %s", state)
	}
	code, _ = dl.do("POST", "/api/v1/activity/queue/remove", map[string]any{"ids": []int64{m}})
	want(t, "remove again", code, 404)

	// Grab Selected force-starts what is still waiting or running
	g := ins("movie", 603, "Wait.2002", strings.Repeat("e", 40), "queued", 0)
	code, _ = dl.do("POST", "/api/v1/activity/queue/grab", map[string]any{"ids": []int64{g}})
	want(t, "grab selected", code, 200)
	q.mu.Lock()
	if len(q.forced) != 1 || q.forced[0] != strings.Repeat("e", 40)+"=true" {
		t.Fatalf("force start: %v", q.forced)
	}
	q.mu.Unlock()
	code, _ = dl.do("POST", "/api/v1/activity/queue/grab", map[string]any{"ids": []int64{c}})
	want(t, "grab a removed download", code, 409)

	// Import Selected only takes finished downloads
	f := ins("movie", 603, "Done.2001", strings.Repeat("d", 40), "failed", 1)
	code, _ = dl.do("POST", "/api/v1/activity/queue/import", map[string]any{"ids": []int64{s}})
	want(t, "import an unfinished download", code, 409)
	code, _ = dl.do("POST", "/api/v1/activity/queue/import", map[string]any{"ids": []int64{f}})
	want(t, "import a finished one", code, 200)
	_ = e.pool.QueryRow(ctx, `SELECT state FROM downloads WHERE id=$1`, f).Scan(&state)
	if state != "completed" {
		t.Fatalf("state after import: %s", state)
	}

	// a blocklisted release is not grabbed
	res0, _ := json.Marshal(indexers.Result{Title: "Some.Show.S02E05.720p.HDTV.x264-GRP", GUID: "blk", IndexerID: 1, Indexer: "Stub", Protocol: "torrent", Size: 1000, MagnetURL: "magnet:?xt=urn:btih:" + h2})
	if _, err := e.pool.Exec(ctx, `INSERT INTO recent_releases(indexer_id, guid, result) VALUES(1, 'blk', $1)`, res0); err != nil {
		t.Fatal(err)
	}
	code, _ = dl.do("POST", "/api/v1/download/grab", map[string]any{"indexerId": 1, "guid": "blk", "mediaType": "tv", "tmdbId": 1399})
	want(t, "grab a blocklisted release", code, 409)

	// remove one entry, then clear the type
	id := int64(bi[0].(map[string]any)["id"].(float64))
	code, _ = dl.do("DELETE", "/api/v1/activity/blocklist/"+strconv.FormatInt(id, 10), nil)
	want(t, "unblock", code, 200)
	code, _ = dl.do("DELETE", "/api/v1/activity/blocklist/"+strconv.FormatInt(id, 10), nil)
	want(t, "unblock twice", code, 404)
	code, res = dl.do("POST", "/api/v1/activity/blocklist/clear?type=movie", nil)
	want(t, "clear", code, 200)
	if res["removed"].(float64) != 2 {
		t.Fatalf("clear: %v", res)
	}
	_, bl = dl.do("GET", "/api/v1/activity/blocklist", nil)
	if bl["total"].(float64) != 0 {
		t.Fatalf("blocklist after clear: %v", bl)
	}
}
