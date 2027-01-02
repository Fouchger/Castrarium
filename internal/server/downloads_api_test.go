package server

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/cardigann"
	"castrarium/internal/indexers"
	"castrarium/internal/secrets"
)

// fakeQBT stands in for qBittorrent: sign-in, categories, add and the list of torrents tagged castrarium.
type fakeQBT struct {
	mu       sync.Mutex
	cats     map[string]string
	added    []string // hashes
	tags     map[string]string
	state    string
	progress float64
	down     bool
}

func (f *fakeQBT) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down {
		http.Error(w, "gone", http.StatusBadGateway)
		return
	}
	switch r.URL.Path {
	case "/api/v2/auth/login":
		http.SetCookie(w, &http.Cookie{Name: "SID", Value: "x", Path: "/"})
		w.WriteHeader(http.StatusNoContent)
	case "/api/v2/torrents/categories":
		out := map[string]any{}
		for n, p := range f.cats {
			out[n] = map[string]string{"name": n, "savePath": p}
		}
		json.NewEncoder(w).Encode(out)
	case "/api/v2/torrents/createCategory", "/api/v2/torrents/editCategory":
		r.ParseForm()
		f.cats[r.Form.Get("category")] = r.Form.Get("savePath")
	case "/api/v2/torrents/add":
		r.ParseMultipartForm(1 << 20)
		if u := r.FormValue("urls"); u != "" {
			f.added = append(f.added, indexers.MagnetHash(u))
		} else if fh, _, err := r.FormFile("torrents"); err == nil {
			buf := make([]byte, 1<<16)
			n, _ := fh.Read(buf)
			h, _ := indexers.TorrentInfoHash(buf[:n])
			f.added = append(f.added, h)
		}
		f.tags[f.added[len(f.added)-1]] = r.FormValue("tags") + "|" + r.FormValue("category")
		w.Write([]byte("Ok."))
	case "/api/v2/torrents/info":
		var out []map[string]any
		for _, h := range f.added {
			out = append(out, map[string]any{"hash": h, "name": "x", "state": f.state, "progress": f.progress, "size": 1000, "save_path": "/data/downloads/radarr/download", "tags": "castrarium", "eta": 120, "dlspeed": 2048})
		}
		json.NewEncoder(w).Encode(out)
	}
}

func TestGrabAndQueue(t *testing.T) {
	box := secrets.NewRandom()
	q := &fakeQBT{cats: map[string]string{}, tags: map[string]string{}, state: "downloading", progress: 0.25}
	qsrv := httptest.NewServer(q)
	defer qsrv.Close()
	info := "d6:lengthi5e4:name1:x12:piece lengthi16384e6:pieces20:aaaaaaaaaaaaaaaaaaaae"
	torrent := "d8:announce10:http://t/a4:info" + info + "e"
	sum := sha1.Sum([]byte(info))
	torrentHash := hex.EncodeToString(sum[:])
	isrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/dl/1.torrent" {
			w.Write([]byte(torrent))
			return
		}
		http.NotFound(w, r)
	}))
	defer isrv.Close()
	oldBusy, oldIdle := pollBusy, pollIdle
	pollBusy, pollIdle = 50*time.Millisecond, 50*time.Millisecond
	t.Cleanup(func() { pollBusy, pollIdle = oldBusy, oldIdle })
	e := setupWith(t, func(o *Options) { o.Secrets = box })
	o := e.admin(t)
	dl, _ := e.member(t, o, "dl@example.com", auth.Request|auth.ManageDownloads)
	plain, _ := e.member(t, o, "plain@example.com", auth.Request|auth.ManageSettings)
	ctx := context.Background()

	seed := func(guid, magnet, link string) {
		enc := ""
		if link != "" {
			enc, _ = box.Seal(link)
		}
		res, _ := json.Marshal(indexers.Result{Title: "Some.Movie.2020.1080p", GUID: guid, IndexerID: 1, Indexer: "Stub", Protocol: "torrent", Size: 1000, MagnetURL: magnet})
		if _, err := e.pool.Exec(ctx, `INSERT INTO recent_releases(indexer_id, guid, result, download_enc) VALUES(1,$1,$2,$3)`, guid, res, enc); err != nil {
			t.Fatal(err)
		}
	}
	magnetHash := "c12fe1c06bba254a9dc9f519b335aa7c1367a88a"
	seed("m1", "magnet:?xt=urn:btih:"+magnetHash+"&dn=x", "")
	seed("t1", "", isrv.URL+"/dl/1.torrent")
	seed("bad", "", isrv.URL+"/nope")
	grab := func(c *client, guid, kind string) (int, map[string]any) {
		return c.do("POST", "/api/v1/download/grab", map[string]any{"indexerId": 1, "guid": guid, "mediaType": kind, "tmdbId": 603})
	}
	code, _ := plain.do("POST", "/api/v1/download/grab", map[string]any{"indexerId": 1, "guid": "m1", "mediaType": "movie"})
	want(t, "Manage Settings alone cannot grab", code, 403)
	code, qd0 := dl.do("GET", "/api/v1/download", nil)
	want(t, "queue", code, 200)
	if h, _ := qd0["downloader"].(map[string]any); h == nil || h["reachable"] != nil {
		t.Fatalf("before the downloader is set up, reachable is unknown: %v", qd0["downloader"])
	}
	code, _ = grab(dl, "m1", "movie")
	want(t, "grab before the downloader is set up", code, 409)

	// set the downloader up against the fake
	d := map[string]any{
		"vpn":         map[string]any{"provider": "custom", "type": "wireguard", "wgAddresses": "", "firewall": true, "timezone": "UTC", "logLevel": "info"},
		"qbittorrent": map[string]any{"url": qsrv.URL, "user": "castrarium", "password": "webui-pass-1", "savePath": "/data/downloads/torrents/others/", "tempPath": "/data/downloads/torrents/incomplete/", "port": 6881},
		"categories":  []map[string]string{{"name": "radarr-download", "savePath": "/data/downloads/radarr/download"}, {"name": "sonarr-download", "savePath": "/data/downloads/sonarr/download"}},
	}
	code, _ = dl.do("PUT", "/api/v1/settings/downloaders", d)
	want(t, "set up", code, 200)
	// idle, nothing grabbed yet: the poller still looks, so reachable is true (issue #535), and false again when it goes away
	reach := func(want bool) {
		for i := 0; i < 100; i++ {
			_, qd := dl.do("GET", "/api/v1/download", nil)
			if h, _ := qd["downloader"].(map[string]any); h != nil && h["reachable"] == want {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("reachable never became %v while idle", want)
	}
	reach(true)
	q.mu.Lock()
	q.down = true
	q.mu.Unlock()
	reach(false)
	q.mu.Lock()
	q.down = false
	q.mu.Unlock()
	reach(true)

	code, _ = grab(dl, "gone", "movie")
	want(t, "an unknown release", code, 404)
	code, _ = grab(dl, "bad", "movie")
	want(t, "a torrent the indexer will not give", code, 502)
	code, res := grab(dl, "m1", "movie")
	want(t, "grab a magnet", code, 201)
	if res["infoHash"] != magnetHash || res["category"] != "radarr-download" {
		t.Fatalf("grab: %v", res)
	}
	code, _ = grab(dl, "m1", "movie")
	want(t, "the same torrent twice", code, 409)
	code, res = grab(dl, "t1", "tv")
	want(t, "grab a torrent file", code, 201)
	if res["infoHash"] != torrentHash || res["category"] != "sonarr-download" {
		t.Fatalf("grab file: %v", res)
	}
	q.mu.Lock()
	if q.cats["radarr-download"] != "/data/downloads/radarr/download" || !strings.HasPrefix(q.tags[magnetHash], "castrarium,castrarium:") || !strings.HasSuffix(q.tags[magnetHash], "|radarr-download") {
		t.Fatalf("what qBittorrent got: %v %v", q.cats, q.tags)
	}
	q.mu.Unlock()

	// the poller follows them
	find := func(hash string) map[string]any {
		_, qd := dl.do("GET", "/api/v1/download", nil)
		for _, it := range qd["items"].([]any) {
			if m := it.(map[string]any); m["infoHash"] == hash {
				return m
			}
		}
		return nil
	}
	wait := func(hash string, ok func(map[string]any) bool) map[string]any {
		for i := 0; i < 100; i++ {
			if m := find(hash); m != nil && ok(m) {
				return m
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("the download %s never reached the wanted state: %v", hash, find(hash))
		return nil
	}
	m := wait(magnetHash, func(m map[string]any) bool { return m["progress"].(float64) > 0.2 && m["state"] == "downloading" })
	if m["eta"].(float64) != 120 || m["speed"].(float64) != 2048 {
		t.Fatalf("eta and speed: %v", m)
	}
	if m["title"] != "Some.Movie.2020.1080p" || m["mediaType"] != "movie" {
		t.Fatalf("queue item: %v", m)
	}
	q.mu.Lock()
	q.state, q.progress = "stalledUP", 1
	q.mu.Unlock()
	m = wait(magnetHash, func(m map[string]any) bool { return m["state"] == "completed" })
	if m["completed"] == nil {
		t.Fatalf("completed time: %v", m)
	}
	// a finished download does not stop the same release being grabbed again (issue #541): a new row, a new history event
	code, _ = grab(dl, "m1", "movie")
	want(t, "grab again after it finished", code, 201)
	var rows int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM downloads WHERE info_hash=$1`, magnetHash).Scan(&rows); err != nil || rows != 2 {
		t.Fatalf("rows for the torrent: %d %v", rows, err)
	}
	for _, st := range []string{"imported", "failed", "removed"} {
		if _, err := e.pool.Exec(ctx, `UPDATE downloads SET state=$1 WHERE info_hash=$2`, st, magnetHash); err != nil {
			t.Fatal(err)
		}
		code, _ = grab(dl, "m1", "movie")
		want(t, "grab again after "+st, code, 201)
	}
	var events int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM download_history WHERE event IN ('grabbed','completed')`).Scan(&events); err != nil || events < 3 {
		t.Fatalf("history events: %d %v", events, err)
	}
	_, onlyTV := dl.do("GET", "/api/v1/download?type=tv", nil)
	if len(onlyTV["items"].([]any)) != 1 {
		t.Fatalf("type filter: %v", onlyTV)
	}

	// the downloader down: a grab fails with a plain message and is recorded as failed, a later grab of the same hash is allowed
	seed("m2", "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567", "")
	q.mu.Lock()
	q.down = true
	q.mu.Unlock()
	code, res = grab(dl, "m2", "movie")
	want(t, "downloader down", code, 502)
	if !strings.Contains(res["error"].(string), "not reachable") {
		t.Fatalf("message: %v", res)
	}
	q.mu.Lock()
	q.down = false
	q.mu.Unlock()
	code, _ = grab(dl, "m2", "movie")
	want(t, "grab again once it is back", code, 201)
	// A release from a TorrentLeech indexer goes to that tracker's category when the page lists it, and to the plain one when not.
	var tlID int64
	if err := e.pool.QueryRow(ctx, `INSERT INTO indexers(name, protocol, base_url, definition_id) VALUES('TorrentLeech','cardigann','https://tl.example','torrentleech') RETURNING id`).Scan(&tlID); err != nil {
		t.Fatal(err)
	}
	seedTL := func(guid, hash string) {
		res, _ := json.Marshal(indexers.Result{Title: "Tracker.Movie.2020", GUID: guid, IndexerID: tlID, Indexer: "TorrentLeech", Protocol: "torrent", Size: 1000, MagnetURL: "magnet:?xt=urn:btih:" + hash})
		if _, err := e.pool.Exec(ctx, `INSERT INTO recent_releases(indexer_id, guid, result, download_enc) VALUES($1,$2,$3,'')`, tlID, guid, res); err != nil {
			t.Fatal(err)
		}
	}
	tlGrab := func(guid string) map[string]any {
		code, r := dl.do("POST", "/api/v1/download/grab", map[string]any{"indexerId": tlID, "guid": guid, "mediaType": "movie", "tmdbId": 604})
		want(t, "grab from TorrentLeech "+guid, code, 201)
		return r
	}
	seedTL("tl1", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa1")
	if r := tlGrab("tl1"); r["category"] != "radarr-download" {
		t.Fatalf("the tracker's categories are not on the page yet, so the plain one is used: %v", r)
	}
	d["categories"] = []map[string]string{{"name": "radarr-download", "savePath": "/data/downloads/radarr/download"}, {"name": "sonarr-download", "savePath": "/data/downloads/sonarr/download"},
		{"name": "torrentleech_radarr-download", "savePath": "/data/downloads/torrentleech/download"}}
	code, _ = dl.do("PUT", "/api/v1/settings/downloaders", d)
	want(t, "add the tracker's category", code, 200)
	seedTL("tl2", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa2")
	if r := tlGrab("tl2"); r["category"] != "torrentleech_radarr-download" {
		t.Fatalf("a TorrentLeech release must use the tracker's category: %v", r)
	}
}

// A release of a definition-based indexer is fetched through the indexer's session, and a detail page is followed to the
// real link (a magnet, or a torrent file).
func TestGrabThroughDefinition(t *testing.T) {
	box := secrets.NewRandom()
	q := &fakeQBT{cats: map[string]string{}, tags: map[string]string{}, state: "downloading", progress: 0.1}
	qsrv := httptest.NewServer(q)
	defer qsrv.Close()
	info := "d6:lengthi5e4:name1:y12:piece lengthi16384e6:pieces20:bbbbbbbbbbbbbbbbbbbbe"
	torrent := "d8:announce10:http://t/a4:info" + info + "e"
	sum := sha1.Sum([]byte(info))
	torrentHash := hex.EncodeToString(sum[:])
	magnetHash := "3a3a0679b8dfea662662ebd7fbdeda3ebcf6ff21"
	var fetched []string
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fetched = append(fetched, r.URL.Path)
		switch r.URL.Path {
		case "/details/magnet":
			_, _ = w.Write([]byte(`<html><a class="t" href="magnet:?xt=urn:btih:` + magnetHash + `&amp;dn=x">m</a></html>`))
		case "/details/file":
			_, _ = w.Write([]byte(`<html><a class="t" href="/get/1.torrent">t</a></html>`))
		case "/get/1.torrent":
			_, _ = w.Write([]byte(torrent))
		default:
			_, _ = w.Write([]byte("ok"))
		}
	}))
	defer site.Close()
	cat := cardigann.NewCatalog()
	if err := cat.Add("dlx.yml", []byte(strings.ReplaceAll(`
id: dlx
name: Download Fixture
type: public
links: [SITE]
caps: {categorymappings: [{id: 1, cat: Other}], modes: {search: [q]}}
download:
  selectors:
    - {selector: a.t, attribute: href}
search: {paths: [{path: s}], rows: {selector: tr}, fields: {title: {selector: td}, download: {selector: a, attribute: href}}}
`, "SITE", site.URL))); err != nil {
		t.Fatal(err)
	}
	e := setupWith(t, func(o *Options) {
		o.Secrets = box
		o.Definitions = cat
		o.Indexers = indexers.New("test", 5*time.Second)
	})
	o := e.admin(t)
	dl, _ := e.member(t, o, "dl3@example.com", auth.Request|auth.ManageDownloads)
	ctx := context.Background()
	code, ix := o.do("POST", "/api/v1/indexers", map[string]any{"name": "DLX", "protocol": "cardigann", "definitionId": "dlx"})
	want(t, "add the indexer", code, 201)
	id := int64(ix["id"].(float64))
	seed := func(guid, path string) {
		enc, _ := box.Seal(site.URL + path)
		res, _ := json.Marshal(indexers.Result{Title: "Fixture.Release", GUID: guid, IndexerID: id, Indexer: "DLX", Protocol: "torrent", Size: 1000})
		if _, err := e.pool.Exec(ctx, `INSERT INTO recent_releases(indexer_id, guid, result, download_enc) VALUES($1,$2,$3,$4)`, id, guid, res, enc); err != nil {
			t.Fatal(err)
		}
	}
	seed("a", "/details/magnet")
	seed("b", "/details/file")
	code, _ = dl.do("PUT", "/api/v1/settings/downloaders", map[string]any{
		"vpn":         map[string]any{"provider": "custom", "type": "wireguard", "wgAddresses": "", "firewall": true, "timezone": "UTC", "logLevel": "info"},
		"qbittorrent": map[string]any{"url": qsrv.URL, "user": "castrarium", "password": "webui-pass-1", "savePath": "/data/downloads/torrents/others/", "tempPath": "/data/downloads/torrents/incomplete/", "port": 6881},
		"categories":  []map[string]string{{"name": "radarr-download", "savePath": "/data/downloads/radarr/download"}},
	})
	want(t, "set up", code, 200)
	grab := func(guid string) (int, map[string]any) {
		return dl.do("POST", "/api/v1/download/grab", map[string]any{"indexerId": id, "guid": guid, "mediaType": "movie", "tmdbId": 5})
	}
	code, res := grab("a")
	want(t, "grab a magnet found on the detail page", code, 201)
	if res["infoHash"] != magnetHash {
		t.Fatalf("magnet: %v", res)
	}
	code, res = grab("b")
	want(t, "grab a torrent file found on the detail page", code, 201)
	if res["infoHash"] != torrentHash {
		t.Fatalf("file: %v", res)
	}
	if !strings.Contains(strings.Join(fetched, ","), "/details/file,/get/1.torrent") {
		t.Fatalf("the detail page and then the torrent must be fetched: %v", fetched)
	}
}
