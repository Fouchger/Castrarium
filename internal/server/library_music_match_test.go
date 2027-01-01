package server

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMatchBackoff(t *testing.T) {
	if matchBackoff(1, "") != 30*time.Second || matchBackoff(3, "") != 2*time.Minute || matchBackoff(50, "") != 30*time.Minute {
		t.Fatal("the wait doubles from 30 seconds to at most 30 minutes")
	}
	if matchBackoff(1, "blocked") != time.Hour {
		t.Fatal("a block waits an hour")
	}
}

func TestMusicImportNowMatchLater(t *testing.T) {
	musicBackfillAsync = false
	defer func() { musicBackfillAsync = true }()
	e, stub := setupMusicLibrary(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	root := t.TempDir()
	e.addMusicRoot(t, root)
	ctx := context.Background()
	const ghost = "dddddddd-0001-4000-8000-0000000000aa" // an id MusicBrainz does not know

	tagged := filepath.Join(root, "whatever name")
	writeBytes(t, filepath.Join(tagged, "First Record [2000-06-12]", "01 a.mp3"), taggedMP3(mbBand1, "Band One"))
	tagged2 := filepath.Join(root, "Second Tagged")
	writeBytes(t, filepath.Join(tagged2, "Only Record", "01 a.mp3"), taggedMP3(ghost, "Ghost"))
	plain := filepath.Join(root, "Band Two")
	writeFile(t, filepath.Join(plain, "Album", "01 a.flac"), 10)
	nobody := filepath.Join(root, "Nobody At All")
	writeFile(t, filepath.Join(nobody, "Album", "01 a.flac"), 10)

	results := func(body []map[string]any) []any {
		t.Helper()
		code, v := o.do("POST", "/api/v1/libraryimport/music", body)
		want(t, "import", code, 200)
		return v["results"].([]any)
	}
	artist := func(id float64) map[string]any {
		t.Helper()
		code, v := o.do("GET", fmt.Sprintf("/api/v1/library/artists/%d", int64(id)), nil)
		want(t, "artist", code, 200)
		return v
	}

	// MusicBrainz is busy: the tagged folder is imported anyway, from its tags, and says why it is waiting
	stub.down.Store(503)
	res := results([]map[string]any{{"path": tagged, "mbid": mbBand1}})[0].(map[string]any)
	if res["status"].(float64) != 201 {
		t.Fatalf("import while busy: %v", res)
	}
	a := artist(res["id"].(float64))
	if a["name"] != "Band One" || a["matchState"] != "busy" || !strings.Contains(a["matchNote"].(string), "busy") || a["path"] != tagged {
		t.Fatalf("tag-made artist: %v", a)
	}
	if a["albumCount"].(float64) != 0 {
		t.Fatalf("no albums yet: %v", a["albumCount"])
	}
	// and the next tagged folder does not even try MusicBrainz while it is failing
	before := stub.requests.Load()
	res2 := results([]map[string]any{{"path": tagged2, "mbid": ghost}})[0].(map[string]any)
	if res2["status"].(float64) != 201 || artist(res2["id"].(float64))["matchState"] != "matching" || stub.requests.Load() != before {
		t.Fatalf("second tagged import: %v (%d more requests)", res2, stub.requests.Load()-before)
	}
	// a mbid the files do not carry is not taken from the tags
	code, _ := o.do("POST", "/api/v1/libraryimport/music", []map[string]any{{"path": plain, "mbid": mbOnly}})
	want(t, "import", code, 200)
	if got := results([]map[string]any{{"path": plain, "mbid": mbOnly}})[0].(map[string]any)["status"].(float64); got != 502 {
		t.Fatalf("untagged folder while busy must fail with the reason, got %v", got)
	}

	// untagged folders wait in the queue; the worker does nothing while MusicBrainz is failing
	code, q := o.do("POST", "/api/v1/libraryimport/music/queue", []map[string]any{{"path": plain}, {"path": nobody}, {"path": filepath.Join(t.TempDir(), "x")}, {"path": tagged}})
	want(t, "queue", code, 200)
	if q["queued"].(float64) != 3 || len(q["skipped"].([]any)) != 1 {
		// tagged is mapped now (skipped) and the outside folder is skipped: only two queue
		if q["queued"].(float64) != 2 || len(q["skipped"].([]any)) != 2 {
			t.Fatalf("queue: %v", q)
		}
	}
	if e.music.matchOnce(ctx) {
		t.Fatal("the worker must leave MusicBrainz alone while it is failing")
	}
	code, list := o.do("GET", "/api/v1/libraryimport/music/queue", nil)
	want(t, "queue list", code, 200)
	kinds := map[string]int{}
	for _, r := range list["results"].([]any) {
		kinds[r.(map[string]any)["kind"].(string)]++
	}
	if kinds["folder"] != 2 || kinds["artist"] != 2 {
		t.Fatalf("waiting: %v", list)
	}

	// MusicBrainz is back: the worker reads the tag-made artists' details and finds the queued folder's artist
	stub.down.Store(0)
	if _, err := e.pool.Exec(ctx, `UPDATE library_artists SET match_next_at=now()`); err != nil {
		t.Fatal(err)
	}
	e.music.down.clear()
	for i := 0; i < 20 && e.music.matchOnce(ctx); i++ {
	}
	a = artist(res["id"].(float64))
	if a["matchState"] != "ready" || a["matchNote"] != "" || a["albumCount"].(float64) == 0 || a["overview"] == nil {
		t.Fatalf("after matching: %v", a)
	}
	var n int
	e.pool.QueryRow(ctx, `SELECT count(*) FROM library_artists WHERE match_state NOT IN ('ready', 'notfound')`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d artists still waiting", n)
	}
	var path string
	if err := e.pool.QueryRow(ctx, `SELECT path FROM library_artists WHERE path=$1`, plain).Scan(&path); err != nil {
		t.Fatalf("the queued folder was not imported: %v", err)
	}
	// "Nobody At All" has no match: it stays, with its reason, and is not retried by itself
	var state, reason string
	if err := e.pool.QueryRow(ctx, `SELECT state, last_reason FROM library_match_queue WHERE path=$1`, nobody).Scan(&state, &reason); err != nil || state != "nomatch" || !strings.Contains(reason, "Nobody At All") {
		t.Fatalf("nomatch: %q %q %v", state, reason, err)
	}

	// a busy answer keeps the queued folder with a reason and a later try; Retry makes it due at once
	// (MusicBrainz answers are cached for a while, so this folder has a name nobody asked for before)
	nobody2 := filepath.Join(root, "Nobody Else")
	writeFile(t, filepath.Join(nobody2, "Album", "01 a.flac"), 10)
	code, _ = o.do("POST", "/api/v1/libraryimport/music/queue", []map[string]any{{"path": nobody2}})
	want(t, "queue", code, 200)
	stub.down.Store(429)
	var qid int64
	e.pool.QueryRow(ctx, `SELECT id FROM library_match_queue WHERE path=$1`, nobody2).Scan(&qid)
	code, _ = o.do("POST", fmt.Sprintf("/api/v1/libraryimport/music/queue/%d/retry", qid), nil)
	want(t, "retry", code, 200)
	e.music.matchOnce(ctx)
	var attempts int
	var next time.Time
	e.pool.QueryRow(ctx, `SELECT state, last_reason, attempts, next_try_at FROM library_match_queue WHERE id=$1`, qid).Scan(&state, &reason, &attempts, &next)
	if state != "busy" || !strings.Contains(reason, "too many requests") || attempts != 1 || !next.After(time.Now().Add(10*time.Second)) {
		t.Fatalf("after 429: %q %q %d %v", state, reason, attempts, next)
	}
	code, _ = o.do("DELETE", fmt.Sprintf("/api/v1/libraryimport/music/queue/%d", qid), nil)
	want(t, "remove from the queue", code, 200)
	code, _ = o.do("POST", fmt.Sprintf("/api/v1/library/artists/%d/match/retry", int64(res["id"].(float64))), nil)
	want(t, "a ready artist is not waiting", code, 404)

	// the id MusicBrainz does not know is reported, not retried for ever
	var st, note string
	e.pool.QueryRow(ctx, `SELECT match_state, match_note FROM library_artists WHERE path=$1`, tagged2).Scan(&st, &note)
	if st != "notfound" || !strings.Contains(note, "does not know") {
		t.Fatalf("unknown id: %q %q", st, note)
	}
}
