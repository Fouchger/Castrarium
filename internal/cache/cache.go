// Package cache is a small, named, in-memory TTL cache with hit/miss
// stats — the Go equivalent of upstream Seerr's node-cache-backed API
// caches, instrumenting Settings > Jobs & Cache.
package cache

import (
	"sync"
	"time"
)

type entry struct {
	value   any
	expires time.Time
}

// Cache is one named cache: a TTL map plus running hit/miss counters.
type Cache struct {
	id   string
	name string
	ttl  time.Duration

	mu        sync.Mutex
	entries   map[string]entry
	nextSweep time.Time
	hits      int64
	misses    int64
}

// maxEntries caps one cache, whose keys include free-text searches.
const maxEntries = 2000

// store adds an entry, first dropping expired ones once per TTL and, if the
// cache is still full, an arbitrary one. The caller must hold c.mu.
func (c *Cache) store(key string, value any) {
	now := time.Now()
	if now.After(c.nextSweep) || len(c.entries) >= maxEntries {
		for k, e := range c.entries {
			if !now.Before(e.expires) {
				delete(c.entries, k)
			}
		}
		c.nextSweep = now.Add(c.ttl)
	}
	if _, exists := c.entries[key]; !exists && len(c.entries) >= maxEntries {
		for k := range c.entries {
			delete(c.entries, k)
			break
		}
	}
	c.entries[key] = entry{value: value, expires: now.Add(c.ttl)}
}

// Stats is one cache's current snapshot, shown as a row on
// Settings > Jobs & Cache. ID is a URL-safe slug (used by the flush
// endpoint's route param); Name is the display label, which may contain
// spaces or slashes that ID can't.
type Stats struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Hits   int64  `json:"hits"`
	Misses int64  `json:"misses"`
	Keys   int    `json:"keys"`
}

var (
	registryMu sync.Mutex
	registry   []*Cache
)

// New creates a named cache with the given TTL and registers it so it shows
// up in List/ByID. id must be URL-safe (it becomes a route param); name is
// the display label and can be more descriptive.
func New(id, name string, ttl time.Duration) *Cache {
	c := &Cache{id: id, name: name, ttl: ttl, entries: make(map[string]entry)}
	registryMu.Lock()
	registry = append(registry, c)
	registryMu.Unlock()
	return c
}

// Fetch returns the cached value for key, calling fetch and caching its
// result on a miss. fetch's own error is never cached, so a failed lookup
// is retried on the next call rather than remembered.
func Fetch[T any](c *Cache, key string, fetch func() (T, error)) (T, error) {
	c.mu.Lock()
	if e, ok := c.entries[key]; ok && time.Now().Before(e.expires) {
		c.hits++
		c.mu.Unlock()
		return e.value.(T), nil
	}
	c.misses++
	c.mu.Unlock()

	v, err := fetch()
	if err != nil {
		var zero T
		return zero, err
	}

	c.mu.Lock()
	c.store(key, v)
	c.mu.Unlock()
	return v, nil
}

// Flush clears every cached entry without resetting the hit/miss counters,
// matching upstream's own "Flush Cache" button (stats carry on, only the
// cached values are dropped).
func (c *Cache) Flush() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = make(map[string]entry)
}

// Stats returns this cache's current hit/miss/key-count snapshot.
func (c *Cache) Stats() Stats {
	c.mu.Lock()
	defer c.mu.Unlock()
	return Stats{ID: c.id, Name: c.name, Hits: c.hits, Misses: c.misses, Keys: len(c.entries)}
}

// List returns every registered cache's current stats, in registration
// order.
func List() []Stats {
	registryMu.Lock()
	defer registryMu.Unlock()
	out := make([]Stats, len(registry))
	for i, c := range registry {
		out[i] = c.Stats()
	}
	return out
}

// ByID finds a registered cache by its Stats().ID, or nil.
func ByID(id string) *Cache {
	registryMu.Lock()
	defer registryMu.Unlock()
	for _, c := range registry {
		if c.id == id {
			return c
		}
	}
	return nil
}
