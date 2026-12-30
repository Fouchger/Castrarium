package cache

import (
	"context"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// Blobs is a small byte cache with expiry, used for TMDB lists and proxied images.
// A failed Get is a miss; a failed Set is ignored (the cache is an optimisation only).
type Blobs interface {
	Get(ctx context.Context, key string) ([]byte, bool)
	Set(ctx context.Context, key string, val []byte, ttl time.Duration)
}

type redisBlobs struct{ c *redis.Client }

// NewBlobs returns a Blobs backed by Redis.
func NewBlobs(c *redis.Client) Blobs { return &redisBlobs{c: c} }

func (r *redisBlobs) Get(ctx context.Context, key string) ([]byte, bool) {
	b, err := r.c.Get(ctx, key).Bytes()
	if err != nil {
		return nil, false
	}
	return b, true
}

func (r *redisBlobs) Set(ctx context.Context, key string, val []byte, ttl time.Duration) {
	_ = r.c.Set(ctx, key, val, ttl).Err()
}

// MemBlobs is an in-memory Blobs that ignores TTLs. For tests.
type MemBlobs struct {
	mu sync.Mutex
	m  map[string][]byte
}

func (m *MemBlobs) Get(_ context.Context, key string) ([]byte, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.m[key]
	return b, ok
}

func (m *MemBlobs) Set(_ context.Context, key string, val []byte, _ time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.m == nil {
		m.m = map[string][]byte{}
	}
	m.m[key] = val
}
