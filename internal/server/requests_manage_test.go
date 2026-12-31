package server

import (
	"context"
	"fmt"
	"testing"

	"castrarium/internal/auth"
)

func total(t *testing.T, c *client, path string) int {
	t.Helper()
	code, out := c.do("GET", path, nil)
	want(t, path, code, 200)
	return int(out["pageInfo"].(map[string]any)["results"].(float64))
}

func TestRequestListFiltersAndShape(t *testing.T) {
	e := setupTitles(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	ann, annID := e.member(t, o, "ann@example.com", auth.Request)
	auto, _ := e.member(t, o, "auto@example.com", auth.Request|auth.AutoApproveMovie)
	ctx := context.Background()

	code, pend := ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 7})
	want(t, "pending movie", code, 201)
	code, appr := auto.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 8})
	want(t, "approved movie", code, 201)
	_ = pend

	// shape
	code, list := o.do("GET", "/api/v1/request?sort=added&sortDirection=asc", nil)
	want(t, "list", code, 200)
	se := list["serviceErrors"].(map[string]any)
	if len(se["radarr"].([]any)) != 0 || len(se["sonarr"].([]any)) != 0 {
		t.Fatalf("serviceErrors: %v", se)
	}
	item := list["results"].([]any)[0].(map[string]any)
	for _, k := range []string{"id", "status", "type", "is4k", "createdAt", "updatedAt", "isAutoRequest", "media", "requestedBy", "modifiedBy", "seasons"} {
		if _, ok := item[k]; !ok {
			t.Fatalf("item lacks %s: %v", k, item)
		}
	}
	if _, ok := item["canRemove"]; ok {
		t.Fatalf("canRemove must be omitted")
	}
	if item["id"].(float64) != pend["id"].(float64) {
		t.Fatalf("asc by added must start with the oldest: %v", item["id"])
	}
	if m := item["media"].(map[string]any); m["status4k"].(float64) != 1 || m["mediaType"] != "movie" || m["tmdbId"].(float64) != 7 {
		t.Fatalf("media: %v", m)
	}

	// requestedBy rules
	code, msg := ann.do("GET", fmt.Sprintf("/api/v1/request?requestedBy=%d", annID+1), nil)
	want(t, "other user's requests", code, 403)
	if msg["error"] != "You do not have permission to view this user's requests." {
		t.Fatalf("message: %v", msg)
	}
	if n := total(t, ann, fmt.Sprintf("/api/v1/request?requestedBy=%d", annID)); n != 1 {
		t.Fatalf("own requestedBy: %d", n)
	}

	// filters: 1 pending (movie 7), 1 approved (movie 8)
	for f, n := range map[string]int{"all": 2, "pending": 1, "approved": 1, "processing": 1, "unavailable": 2, "available": 0, "completed": 0, "deleted": 0, "failed": 0, "": 2} {
		if got := total(t, o, "/api/v1/request?filter="+f); got != n {
			t.Errorf("filter %q: got %d want %d", f, got, n)
		}
	}
	// declined only shows under all
	code, _ = o.do("POST", fmt.Sprintf("/api/v1/request/%d/decline", int64(pend["id"].(float64))), nil)
	want(t, "decline", code, 200)
	if total(t, o, "/api/v1/request?filter=all") != 2 || total(t, o, "/api/v1/request?filter=unavailable") != 1 || total(t, o, "/api/v1/request?filter=pending") != 0 {
		t.Fatalf("declined request filters")
	}
	// completed and in the library: available and completed
	if _, err := e.pool.Exec(ctx, `INSERT INTO media_items(source, external_id, library_id, media_type, title, tmdb_id) VALUES('plex','1','1','movie','Movie 8',8)`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE media_requests SET status=5 WHERE id=$1`, int64(appr["id"].(float64))); err != nil {
		t.Fatal(err)
	}
	if total(t, o, "/api/v1/request?filter=available") != 1 || total(t, o, "/api/v1/request?filter=completed") != 1 || total(t, o, "/api/v1/request?filter=processing") != 0 {
		t.Fatalf("available filters")
	}
	_, cnt := o.do("GET", "/api/v1/request/count", nil)
	if cnt["total"].(float64) != 2 || cnt["completed"].(float64) != 1 || cnt["declined"].(float64) != 1 || cnt["approved"].(float64) != 0 {
		t.Fatalf("count: %v", cnt)
	}
	// blocklisted titles are in no filter
	if _, err := e.pool.Exec(ctx, `INSERT INTO media_blocklist(tmdb_id, media_type, title) VALUES(7,'movie','Movie 7')`); err != nil {
		t.Fatal(err)
	}
	if total(t, o, "/api/v1/request?filter=all") != 1 {
		t.Fatalf("blocklisted must be excluded")
	}
}

func TestRequestUpdateAndRetry(t *testing.T) {
	e := setupTitles(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	ann, _ := e.member(t, o, "ann@example.com", auth.Request)
	bob, bobID := e.member(t, o, "bob@example.com", auth.Request)
	adv, _ := e.member(t, o, "adv@example.com", auth.Request|auth.RequestAdvanced)
	ctx := context.Background()

	code, tv := ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "tv", "mediaId": 20, "seasons": []int{1}})
	want(t, "tv request", code, 201)
	tvID := fmt.Sprint(int64(tv["id"].(float64)))
	code, mv := ann.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 7})
	want(t, "movie request", code, 201)
	mvID := fmt.Sprint(int64(mv["id"].(float64)))
	// bob holds season 2
	code, _ = bob.do("POST", "/api/v1/request", map[string]any{"mediaType": "tv", "mediaId": 20, "seasons": []int{2}})
	want(t, "bob season 2", code, 201)

	// permissions
	code, _ = bob.do("PUT", "/api/v1/request/"+tvID, map[string]any{"mediaType": "tv", "seasons": []int{1}})
	want(t, "stranger cannot edit", code, 403)
	code, msg := ann.do("PUT", "/api/v1/request/"+mvID, map[string]any{"mediaType": "movie"})
	want(t, "owner needs RequestAdvanced for a movie", code, 403)
	if msg["error"] != "You do not have permission to modify this request." {
		t.Fatalf("message: %v", msg)
	}
	code, _ = ann.do("PUT", "/api/v1/request/9999", map[string]any{"mediaType": "tv", "seasons": []int{1}})
	want(t, "missing", code, 404)
	code, got := o.do("PUT", "/api/v1/request/"+mvID, map[string]any{"mediaType": "movie"})
	want(t, "manager edits a movie", code, 200)
	if got["type"] != "movie" || got["media"] == nil {
		t.Fatalf("movie edit: %v", got)
	}

	// tv seasons
	code, msg = ann.do("PUT", "/api/v1/request/"+tvID, map[string]any{"mediaType": "tv", "seasons": []int{}})
	want(t, "empty seasons", code, 400)
	if msg["error"] != "Missing seasons. If you want to cancel a series request, use the DELETE method." {
		t.Fatalf("message: %v", msg)
	}
	code, _ = ann.do("PUT", "/api/v1/request/"+tvID, map[string]any{"mediaType": "tv", "seasons": []int{9}})
	want(t, "unknown season", code, 400)
	code, got = ann.do("PUT", "/api/v1/request/"+tvID, map[string]any{"mediaType": "tv", "seasons": []int{1, 3}})
	want(t, "add season 3", code, 200)
	if s := got["seasons"].([]any); len(s) != 2 || s[1].(map[string]any)["seasonNumber"].(float64) != 3 {
		t.Fatalf("seasons: %v", got["seasons"])
	}
	code, got = ann.do("PUT", "/api/v1/request/"+tvID, map[string]any{"mediaType": "tv", "seasons": []int{3}})
	want(t, "drop season 1", code, 200)
	if s := got["seasons"].([]any); len(s) != 1 || s[0].(map[string]any)["seasonNumber"].(float64) != 3 {
		t.Fatalf("seasons: %v", got["seasons"])
	}
	code, msg = ann.do("PUT", "/api/v1/request/"+tvID, map[string]any{"mediaType": "tv", "seasons": []int{2}})
	want(t, "only taken seasons", code, 202)
	if msg["error"] != "No seasons available to request" {
		t.Fatalf("message: %v", msg)
	}

	// Request As
	code, msg = ann.do("PUT", "/api/v1/request/"+tvID, map[string]any{"mediaType": "tv", "seasons": []int{3}, "userId": bobID})
	want(t, "request as without permission", code, 403)
	if msg["error"] != "You do not have permission to modify the request user." {
		t.Fatalf("message: %v", msg)
	}
	code, got = o.do("PUT", "/api/v1/request/"+tvID, map[string]any{"mediaType": "tv", "seasons": []int{3}, "userId": bobID})
	want(t, "request as", code, 200)
	if got["requestedBy"].(map[string]any)["id"].(float64) != float64(bobID) {
		t.Fatalf("requestedBy: %v", got["requestedBy"])
	}
	code, _ = o.do("PUT", "/api/v1/request/"+tvID, map[string]any{"mediaType": "tv", "seasons": []int{3}, "userId": 99999})
	want(t, "request as unknown user", code, 404)

	// only pending requests
	code, _ = o.do("POST", "/api/v1/request/"+mvID+"/approve", nil)
	want(t, "approve", code, 200)
	code, msg = adv.do("PUT", "/api/v1/request/"+mvID, map[string]any{"mediaType": "movie"})
	want(t, "advanced user, not the owner", code, 403)
	code, msg = o.do("PUT", "/api/v1/request/"+mvID, map[string]any{"mediaType": "movie"})
	want(t, "approved is not editable", code, 409)
	if msg["error"] != "Only pending requests can be modified." {
		t.Fatalf("message: %v", msg)
	}

	// RequestAdvanced owner may edit a pending movie
	code, am := adv.do("POST", "/api/v1/request", map[string]any{"mediaType": "movie", "mediaId": 9})
	want(t, "adv movie", code, 201)
	code, _ = adv.do("PUT", fmt.Sprintf("/api/v1/request/%d", int64(am["id"].(float64))), map[string]any{"mediaType": "movie"})
	want(t, "advanced owner edits a movie", code, 200)

	// retry
	code, msg = o.do("POST", "/api/v1/request/"+mvID+"/retry", nil)
	want(t, "retry a non-failed request", code, 409)
	if msg["error"] != "Only failed requests can be retried." {
		t.Fatalf("message: %v", msg)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE media_requests SET status=4 WHERE id=$1`, int64(mv["id"].(float64))); err != nil {
		t.Fatal(err)
	}
	if total(t, o, "/api/v1/request?filter=failed") != 1 {
		t.Fatalf("failed filter")
	}
	code, _ = ann.do("POST", "/api/v1/request/"+mvID+"/retry", nil)
	want(t, "retry needs ManageRequests", code, 403)
	code, got = o.do("POST", "/api/v1/request/"+mvID+"/retry", nil)
	want(t, "retry", code, 200)
	if got["status"].(float64) != 2 || got["modifiedBy"] == nil {
		t.Fatalf("retried: %v", got)
	}
	code, _ = o.do("POST", "/api/v1/request/99999/retry", nil)
	want(t, "retry missing", code, 404)
	code, msg = ann.do("DELETE", "/api/v1/request/"+mvID, nil)
	want(t, "owner cannot delete a handled request", code, 401)
	if msg["error"] != "You do not have permission to delete this request." {
		t.Fatalf("message: %v", msg)
	}
}
