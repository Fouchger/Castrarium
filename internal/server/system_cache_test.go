package server

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/cache"
)

func TestSystemCache(t *testing.T) {
	ctx := context.Background()
	counted := cache.NewCounted(&cache.MemBlobs{}, []cache.Group{{ID: "tmdb", Name: "TMDB API", Prefix: "tmdb:"}, {ID: "ratings", Name: "Ratings", Prefix: "ratings:"}})
	counted.Set(ctx, "tmdb:get:v1:/movie/1", []byte("12345"), time.Hour)
	counted.Get(ctx, "tmdb:get:v1:/movie/1")
	counted.Get(ctx, "tmdb:get:v1:/movie/2")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "abc"), []byte("imagebytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	e := setupWith(t, func(o *Options) { o.Caches = counted; o.ImageCacheDir = dir })
	o := e.admin(t)
	plain, _ := e.member(t, o, "cacheplain@example.com", auth.Request|auth.ManageSettings)

	code, _ := plain.do("GET", "/api/v1/system/cache", nil)
	want(t, "only admins see the caches", code, 403)
	code, res := o.do("GET", "/api/v1/system/cache", nil)
	want(t, "caches", code, 200)
	cs := res["caches"].([]any)
	first := cs[0].(map[string]any)
	if len(cs) != 2 || first["id"] != "tmdb" || first["hits"].(float64) != 1 || first["misses"].(float64) != 1 || first["keys"].(float64) != 1 || first["valueSize"].(float64) != 5 {
		t.Fatalf("caches: %v", cs)
	}
	ic := res["imageCache"].(map[string]any)
	if ic["files"].(float64) != 1 || ic["bytes"].(float64) != 10 || ic["enabled"] != false {
		t.Fatalf("image cache: %v", ic)
	}

	code, _ = o.do("POST", "/api/v1/system/cache/nope/flush", nil)
	want(t, "unknown cache", code, 404)
	code, r2 := o.do("POST", "/api/v1/system/cache/tmdb/flush", nil)
	want(t, "flush", code, 200)
	if r2["name"] != "TMDB API" || r2["removed"].(float64) != 1 {
		t.Fatalf("flush: %v", r2)
	}
	_, res = o.do("GET", "/api/v1/system/cache", nil)
	if res["caches"].([]any)[0].(map[string]any)["keys"].(float64) != 0 {
		t.Fatalf("not flushed: %v", res["caches"])
	}
	code, _ = o.do("POST", "/api/v1/system/cache/"+diskImagesID+"/flush", nil)
	want(t, "flush the disk images", code, 200)
	if files, _ := (&imageDisk{dir: dir}).usage(); files != 0 {
		t.Fatalf("disk images left: %d", files)
	}
}
