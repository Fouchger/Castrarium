package cache

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

// Counted wraps a Blobs and counts hits and misses per named group of keys (a group is the keys that start with one of its
// prefixes). System > Cache reads the counts, asks the store how many keys and bytes each group holds, and flushes a group
// (issue #362). Counts start at zero when the server starts, as Seerr's do.

// Group is one named cache: the keys that start with Prefix.
type Group struct {
	ID, Name, Prefix string
}

// Stat is what System > Cache shows for a group.
type Stat struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Hits       int64  `json:"hits"`
	Misses     int64  `json:"misses"`
	Keys       int64  `json:"keys"`
	KeyBytes   int64  `json:"keySize"`
	ValueBytes int64  `json:"valueSize"`
}

// Inspector is what a Blobs store offers so its keys can be counted and flushed.
type Inspector interface {
	Inspect(ctx context.Context, prefix string) (keys, keyBytes, valueBytes int64, err error)
	Flush(ctx context.Context, prefix string) (int64, error)
}

var ErrNoGroup = errors.New("unknown cache")

type Counted struct {
	inner  Blobs
	groups []Group // most specific prefix first
	hits   []atomic.Int64
	misses []atomic.Int64
}

// NewCounted wraps inner. List the groups with the most specific prefix first.
func NewCounted(inner Blobs, groups []Group) *Counted {
	return &Counted{inner: inner, groups: groups, hits: make([]atomic.Int64, len(groups)), misses: make([]atomic.Int64, len(groups))}
}

func (c *Counted) group(key string) int {
	for i, g := range c.groups {
		if strings.HasPrefix(key, g.Prefix) {
			return i
		}
	}
	return -1
}

func (c *Counted) Get(ctx context.Context, key string) ([]byte, bool) {
	b, ok := c.inner.Get(ctx, key)
	if i := c.group(key); i >= 0 {
		if ok {
			c.hits[i].Add(1)
		} else {
			c.misses[i].Add(1)
		}
	}
	return b, ok
}

func (c *Counted) Set(ctx context.Context, key string, val []byte, ttl time.Duration) {
	c.inner.Set(ctx, key, val, ttl)
}

// Stats returns every group's counts and what the store holds for it.
func (c *Counted) Stats(ctx context.Context) ([]Stat, error) {
	in, _ := c.inner.(Inspector)
	out := make([]Stat, 0, len(c.groups))
	for i, g := range c.groups {
		s := Stat{ID: g.ID, Name: g.Name, Hits: c.hits[i].Load(), Misses: c.misses[i].Load()}
		if in != nil {
			k, kb, vb, err := in.Inspect(ctx, g.Prefix)
			if err != nil {
				return nil, err
			}
			s.Keys, s.KeyBytes, s.ValueBytes = k, kb, vb
		}
		out = append(out, s)
	}
	return out, nil
}

// Flush removes every key of a group and returns the group.
func (c *Counted) Flush(ctx context.Context, id string) (Group, int64, error) {
	in, _ := c.inner.(Inspector)
	for _, g := range c.groups {
		if g.ID == id {
			if in == nil {
				return g, 0, nil
			}
			n, err := in.Flush(ctx, g.Prefix)
			return g, n, err
		}
	}
	return Group{}, 0, ErrNoGroup
}

// ---- the stores ----

func (r *redisBlobs) Inspect(ctx context.Context, prefix string) (keys, keyBytes, valueBytes int64, err error) {
	var cursor uint64
	for {
		ks, next, e := r.c.Scan(ctx, cursor, prefix+"*", 500).Result()
		if e != nil {
			return 0, 0, 0, e
		}
		if len(ks) > 0 {
			pipe := r.c.Pipeline()
			cmds := make([]*redis.IntCmd, len(ks))
			for i, k := range ks {
				cmds[i] = pipe.StrLen(ctx, k)
			}
			_, _ = pipe.Exec(ctx)
			for i, k := range ks {
				keys++
				keyBytes += int64(len(k))
				valueBytes += cmds[i].Val()
			}
		}
		cursor = next
		if cursor == 0 {
			return keys, keyBytes, valueBytes, nil
		}
	}
}

func (r *redisBlobs) Flush(ctx context.Context, prefix string) (int64, error) {
	var cursor uint64
	var n int64
	for {
		ks, next, err := r.c.Scan(ctx, cursor, prefix+"*", 500).Result()
		if err != nil {
			return n, err
		}
		if len(ks) > 0 {
			d, err := r.c.Unlink(ctx, ks...).Result()
			if err != nil {
				return n, err
			}
			n += d
		}
		cursor = next
		if cursor == 0 {
			return n, nil
		}
	}
}

func (m *MemBlobs) Inspect(_ context.Context, prefix string) (keys, keyBytes, valueBytes int64, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, v := range m.m {
		if strings.HasPrefix(k, prefix) {
			keys++
			keyBytes += int64(len(k))
			valueBytes += int64(len(v))
		}
	}
	return keys, keyBytes, valueBytes, nil
}

func (m *MemBlobs) Flush(_ context.Context, prefix string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var n int64
	for k := range m.m {
		if strings.HasPrefix(k, prefix) {
			delete(m.m, k)
			n++
		}
	}
	return n, nil
}
