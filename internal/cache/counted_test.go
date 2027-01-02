package cache

import (
	"context"
	"testing"
	"time"
)

func TestCountedCountsAndFlushesByGroup(t *testing.T) {
	ctx := context.Background()
	c := NewCounted(&MemBlobs{}, []Group{{ID: "tmdb", Name: "TMDB API", Prefix: "tmdb:"}, {ID: "flags", Name: "Flags", Prefix: "img:flag:"}})
	c.Set(ctx, "tmdb:get:1", []byte("aaaa"), time.Hour)
	c.Set(ctx, "tmdb:get:2", []byte("bb"), time.Hour)
	c.Set(ctx, "img:flag:w20:fr.png", []byte("c"), time.Hour)
	c.Set(ctx, "other:key", []byte("zzz"), time.Hour) // in no group
	c.Get(ctx, "tmdb:get:1")
	c.Get(ctx, "tmdb:get:1")
	c.Get(ctx, "tmdb:get:9")
	c.Get(ctx, "other:key")

	st, err := c.Stats(ctx)
	if err != nil || len(st) != 2 {
		t.Fatalf("stats: %v %v", st, err)
	}
	a := st[0]
	if a.Hits != 2 || a.Misses != 1 || a.Keys != 2 || a.ValueBytes != 6 || a.KeyBytes != int64(len("tmdb:get:1")*2) {
		t.Fatalf("tmdb: %+v", a)
	}
	if st[1].Keys != 1 || st[1].Hits != 0 {
		t.Fatalf("flags: %+v", st[1])
	}
	g, n, err := c.Flush(ctx, "tmdb")
	if err != nil || n != 2 || g.Name != "TMDB API" {
		t.Fatalf("flush: %v %d %v", g, n, err)
	}
	if _, ok := c.Get(ctx, "tmdb:get:1"); ok {
		t.Fatal("flushed key still there")
	}
	if _, ok := c.Get(ctx, "other:key"); !ok {
		t.Fatal("a key outside the group must stay")
	}
	if _, _, err := c.Flush(ctx, "nope"); err != ErrNoGroup {
		t.Fatalf("unknown: %v", err)
	}
}
