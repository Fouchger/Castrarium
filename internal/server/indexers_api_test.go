package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"castrarium/internal/auth"
)

const testCaps = `<caps><server title="Stub"/><searching><search available="yes" supportedParams="q"/>
<movie-search available="yes" supportedParams="q,imdbid,tmdbid"/></searching>
<categories><category id="2000" name="Movies"><subcat id="2040" name="Movies/HD"/></category></categories></caps>`

const testFeed = `<rss xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel>
<item><title>Film.2020.1080p</title><guid>g1</guid><link>http://ix.example/dl/1?apikey=THEKEY</link><comments>http://ix.example/d/1</comments>
<enclosure url="http://ix.example/dl/1?apikey=THEKEY" length="1000"/><torznab:attr name="seeders" value="9"/><torznab:attr name="infohash" value="aaaa"/></item>
</channel></rss>`

// stubIndexer is a Torznab endpoint that wants the key "THEKEY" and counts the searches it answers.
func stubIndexer(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var searches atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("apikey") != "THEKEY" {
			_, _ = w.Write([]byte(`<error code="100" description="Incorrect user credentials"/>`))
			return
		}
		if r.URL.Query().Get("t") == "caps" {
			_, _ = w.Write([]byte(testCaps))
			return
		}
		searches.Add(1)
		_, _ = w.Write([]byte(testFeed))
	}))
	t.Cleanup(srv.Close)
	return srv, &searches
}

func addIndexer(t *testing.T, o *client, name, url, key string) float64 {
	t.Helper()
	code, ix := o.do("POST", "/api/v1/indexers", map[string]any{"name": name, "protocol": "torznab", "baseUrl": url, "apiKey": key})
	want(t, "add "+name, code, 201)
	return ix["id"].(float64)
}

func listIndexers(t *testing.T, o *client) []any {
	t.Helper()
	req, _ := http.NewRequest("GET", o.e.srv.URL+"/api/v1/indexers", nil)
	resp, err := o.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out []any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestIndexerCRUDAndKeyHandling(t *testing.T) {
	e := setup(t)
	o := e.admin(t)
	stub, _ := stubIndexer(t)

	// only someone who manages settings may use it
	anon := e.client()
	code, _ := anon.do("GET", "/api/v1/indexers", nil)
	if code != 401 && code != 403 {
		t.Fatalf("anonymous list = %d", code)
	}
	plain, _ := e.member(t, o, "plain@example.com", auth.Request)
	code, _ = plain.do("GET", "/api/v1/indexers", nil)
	want(t, "plain user list", code, 403)
	code, _ = plain.do("POST", "/api/v1/indexers", map[string]any{"name": "X", "protocol": "torznab", "baseUrl": stub.URL})
	want(t, "plain user add", code, 403)

	id := addIndexer(t, o, "Main", stub.URL+"/api", "THEKEY")

	// the key is never sent back, and it is sealed in the table
	list := listIndexers(t, o)
	if len(list) != 1 {
		t.Fatalf("list: %v", list)
	}
	row := list[0].(map[string]any)
	if row["hasApiKey"] != true || row["status"] != "untested" || row["priority"] != float64(25) || row["enabled"] != true {
		t.Fatalf("row: %v", row)
	}
	if strings.Contains(fmt.Sprint(row), "THEKEY") {
		t.Fatalf("the key is in the answer: %v", row)
	}
	var enc string
	if err := e.pool.QueryRow(t.Context(), `SELECT api_key_enc FROM indexers WHERE id=$1`, int64(id)).Scan(&enc); err != nil || enc == "" || strings.Contains(enc, "THEKEY") {
		t.Fatalf("stored key %q (%v)", enc, err)
	}

	// validation and duplicates (names compare without regard to case)
	bad := []map[string]any{
		{"name": "", "protocol": "torznab", "baseUrl": stub.URL},
		{"name": "A", "protocol": "rss", "baseUrl": stub.URL},
		{"name": "A", "protocol": "torznab", "baseUrl": "ftp://x"},
		{"name": "A", "protocol": "torznab", "baseUrl": stub.URL, "priority": 99},
	}
	for i, b := range bad {
		code, _ = o.do("POST", "/api/v1/indexers", b)
		want(t, fmt.Sprintf("bad body %d", i), code, 400)
	}
	code, _ = o.do("POST", "/api/v1/indexers", map[string]any{"name": "main", "protocol": "newznab", "baseUrl": stub.URL})
	want(t, "duplicate name", code, 409)

	// an update without apiKey keeps the key; one with "" removes it
	code, up := o.do("PUT", fmt.Sprintf("/api/v1/indexers/%d", int64(id)), map[string]any{"name": "Main 2", "protocol": "torznab", "baseUrl": stub.URL + "/api", "priority": 5})
	want(t, "update", code, 200)
	if up["name"] != "Main 2" || up["priority"] != float64(5) || up["hasApiKey"] != true {
		t.Fatalf("updated: %v", up)
	}
	code, up = o.do("PUT", fmt.Sprintf("/api/v1/indexers/%d", int64(id)), map[string]any{"name": "Main 2", "protocol": "torznab", "baseUrl": stub.URL + "/api", "apiKey": ""})
	want(t, "clear key", code, 200)
	if up["hasApiKey"] != false {
		t.Fatalf("key not cleared: %v", up)
	}
	code, _ = o.do("PUT", "/api/v1/indexers/424242", map[string]any{"name": "Z", "protocol": "torznab", "baseUrl": stub.URL})
	want(t, "update unknown", code, 404)

	code, _ = o.do("DELETE", fmt.Sprintf("/api/v1/indexers/%d", int64(id)), nil)
	want(t, "delete", code, 204)
	code, _ = o.do("DELETE", fmt.Sprintf("/api/v1/indexers/%d", int64(id)), nil)
	want(t, "delete again", code, 404)
}

func TestIndexerTestRecordsHealthAndBackoff(t *testing.T) {
	e := setup(t)
	o := e.admin(t)
	stub, _ := stubIndexer(t)
	good := addIndexer(t, o, "Good", stub.URL, "THEKEY")
	bad := addIndexer(t, o, "Bad", stub.URL, "WRONGKEY")

	code, out := o.do("POST", fmt.Sprintf("/api/v1/indexers/%d/test", int64(good)), nil)
	want(t, "test good", code, 200)
	ix := out["indexer"].(map[string]any)
	caps := ix["caps"].(map[string]any)
	if out["ok"] != true || ix["status"] != "ok" || caps["title"] != "Stub" || caps["categories"] != float64(2) || fmt.Sprint(caps["modes"]) != "[search movie]" {
		t.Fatalf("good: %v", out)
	}

	code, out = o.do("POST", fmt.Sprintf("/api/v1/indexers/%d/test", int64(bad)), nil)
	want(t, "test bad", code, 200)
	if out["ok"] != false || !strings.Contains(fmt.Sprint(out["error"]), "Incorrect user credentials") || strings.Contains(fmt.Sprint(out), "WRONGKEY") {
		t.Fatalf("bad: %v", out)
	}
	var failures int
	var until *string
	if err := e.pool.QueryRow(t.Context(), `SELECT failures, disabled_until::text FROM indexers WHERE id=$1`, int64(bad)).Scan(&failures, &until); err != nil || failures != 1 || until == nil {
		t.Fatalf("health: %d %v %v", failures, until, err)
	}
	for _, r := range listIndexers(t, o) {
		row := r.(map[string]any)
		if row["name"] == "Bad" && (row["status"] != "paused" || row["failures"] != float64(1) || row["lastError"] == "") {
			t.Fatalf("bad row: %v", row)
		}
	}

	// a key that is right again clears the failure
	code, _ = o.do("PUT", fmt.Sprintf("/api/v1/indexers/%d", int64(bad)), map[string]any{"name": "Bad", "protocol": "torznab", "baseUrl": stub.URL, "apiKey": "THEKEY"})
	want(t, "fix key", code, 200)
	code, out = o.do("POST", fmt.Sprintf("/api/v1/indexers/%d/test", int64(bad)), nil)
	want(t, "test fixed", code, 200)
	if out["ok"] != true || out["indexer"].(map[string]any)["failures"] != float64(0) {
		t.Fatalf("fixed: %v", out)
	}
	code, _ = o.do("POST", "/api/v1/indexers/999/test", nil)
	want(t, "test unknown", code, 404)
}

func TestIndexerSearch(t *testing.T) {
	e := setup(t)
	o := e.admin(t)
	stub, searches := stubIndexer(t)
	addIndexer(t, o, "Good", stub.URL, "THEKEY") // never tested: the search asks for its caps itself
	bad := addIndexer(t, o, "Bad", stub.URL, "WRONGKEY")
	off := addIndexer(t, o, "Off", stub.URL, "THEKEY")
	code, _ := o.do("PUT", fmt.Sprintf("/api/v1/indexers/%d", int64(off)), map[string]any{"name": "Off", "protocol": "torznab", "baseUrl": stub.URL, "enabled": false})
	want(t, "switch off", code, 200)

	code, out := o.do("GET", "/api/v1/indexers/search?q=film&type=movie&imdbId=tt0133093", nil)
	want(t, "search", code, 200)
	res := out["results"].([]any)
	if len(res) != 1 {
		t.Fatalf("results: %v", out)
	}
	r := res[0].(map[string]any)
	if r["title"] != "Film.2020.1080p" || r["indexer"] != "Good" || r["seeders"] != float64(9) || r["infoUrl"] != "http://ix.example/d/1" {
		t.Fatalf("result: %v", r)
	}
	if strings.Contains(fmt.Sprint(out), "THEKEY") || r["downloadUrl"] != nil {
		t.Fatalf("a download address or key reached the browser: %v", out)
	}
	// "Off" is not asked and not listed; "Bad" failed and says why
	outs := out["indexers"].([]any)
	if len(outs) != 2 {
		t.Fatalf("outcomes: %v", outs)
	}
	names := map[string]map[string]any{}
	for _, x := range outs {
		m := x.(map[string]any)
		names[m["name"].(string)] = m
	}
	if names["Good"]["count"] != float64(1) || names["Good"]["error"] != nil || names["Bad"]["error"] == nil {
		t.Fatalf("outcomes: %v", names)
	}
	if searches.Load() != 1 {
		t.Fatalf("the stub answered %d searches, want 1 (the wrong key never gets as far as a search)", searches.Load())
	}

	// what the search learned is kept: caps of the good one, the failure of the bad one
	var caps *string
	if err := e.pool.QueryRow(t.Context(), `SELECT caps::text FROM indexers WHERE name='Good'`).Scan(&caps); err != nil || caps == nil {
		t.Fatalf("caps not saved: %v %v", caps, err)
	}
	var failures int
	if err := e.pool.QueryRow(t.Context(), `SELECT failures FROM indexers WHERE id=$1`, int64(bad)).Scan(&failures); err != nil || failures != 1 {
		t.Fatalf("bad indexer failures = %d (%v)", failures, err)
	}

	// a second search leaves the paused indexer alone and says so
	code, out = o.do("GET", "/api/v1/indexers/search?q=film", nil)
	want(t, "search 2", code, 200)
	for _, x := range out["indexers"].([]any) {
		m := x.(map[string]any)
		if m["name"] == "Bad" && (m["skipped"] != true || !strings.Contains(fmt.Sprint(m["error"]), "Paused")) {
			t.Fatalf("paused indexer: %v", m)
		}
	}
	if searches.Load() != 2 {
		t.Fatalf("searches = %d, want 2", searches.Load())
	}

	// bad parameters
	for _, q := range []string{"type=nope", "cat=abc", "indexer=x"} {
		code, _ = o.do("GET", "/api/v1/indexers/search?"+q, nil)
		want(t, q, code, 400)
	}
}

// A search asked twice is answered from the cache (refresh=1 asks again), and an indexer's hourly query limit leaves it out.
func TestIndexerSearchCacheAndLimit(t *testing.T) {
	e := setup(t)
	o := e.admin(t)
	stub, searches := stubIndexer(t)
	id := addIndexer(t, o, "Good", stub.URL, "THEKEY")

	code, out := o.do("GET", "/api/v1/indexers/search?q=film&type=movie", nil)
	want(t, "first", code, 200)
	if out["cached"] != false || searches.Load() != 1 {
		t.Fatalf("first: cached=%v searches=%d", out["cached"], searches.Load())
	}
	code, out = o.do("GET", "/api/v1/indexers/search?q=film&type=movie", nil)
	want(t, "second", code, 200)
	if out["cached"] != true || out["cachedAt"] == nil || searches.Load() != 1 || len(out["results"].([]any)) != 1 {
		t.Fatalf("second: cached=%v searches=%d", out["cached"], searches.Load())
	}
	code, out = o.do("GET", "/api/v1/indexers/search?q=film&type=movie&refresh=1", nil)
	want(t, "refresh", code, 200)
	if out["cached"] != false || searches.Load() != 2 {
		t.Fatalf("refresh: cached=%v searches=%d", out["cached"], searches.Load())
	}

	// a limit of 2 searches an hour: two real searches (the refresh above was one), the next different search is refused
	code, _ = o.do("PUT", fmt.Sprintf("/api/v1/indexers/%d", int64(id)), map[string]any{"name": "Good", "protocol": "torznab", "baseUrl": stub.URL, "queryLimit": 2})
	want(t, "set limit", code, 200)
	code, out = o.do("GET", "/api/v1/indexers/search?q=one&type=movie", nil)
	want(t, "limit 1", code, 200)
	code, out = o.do("GET", "/api/v1/indexers/search?q=two&type=movie", nil)
	want(t, "limit 2", code, 200)
	before := searches.Load()
	code, out = o.do("GET", "/api/v1/indexers/search?q=three&type=movie", nil)
	want(t, "limit 3", code, 200)
	outs := out["indexers"].([]any)
	if searches.Load() != before || len(outs) != 1 || !strings.Contains(fmt.Sprint(outs[0].(map[string]any)["error"]), "Query limit") {
		t.Fatalf("limit not applied: searches +%d, outcomes %v", searches.Load()-before, outs)
	}
	code, _ = o.do("PUT", fmt.Sprintf("/api/v1/indexers/%d", int64(id)), map[string]any{"name": "Good", "protocol": "torznab", "baseUrl": stub.URL, "queryLimit": -1})
	want(t, "bad limit", code, 400)
}
