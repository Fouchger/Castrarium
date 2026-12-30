package auth

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// Limiter counts failures per key in Redis. Once a key reaches Max within Window it is blocked
// until its counter expires.
type Limiter struct {
	rdb    *redis.Client
	Prefix string
	Max    int64
	Window time.Duration
}

func NewLimiter(rdb *redis.Client, prefix string, max int64, window time.Duration) *Limiter {
	return &Limiter{rdb: rdb, Prefix: prefix, Max: max, Window: window}
}

// Blocked returns how long the caller must wait if any key is over the limit.
// A Redis failure does not block sign-in (the limiter fails open).
func (l *Limiter) Blocked(ctx context.Context, keys ...string) (time.Duration, bool) {
	var worst time.Duration
	blocked := false
	for _, k := range keys {
		n, err := l.rdb.Get(ctx, l.Prefix+k).Int64()
		if err != nil || n < l.Max {
			continue
		}
		ttl, err := l.rdb.TTL(ctx, l.Prefix+k).Result()
		if err != nil || ttl <= 0 {
			ttl = l.Window
		}
		blocked = true
		if ttl > worst {
			worst = ttl
		}
	}
	return worst, blocked
}

// Fail records one failure on every key. The window starts at the first failure.
func (l *Limiter) Fail(ctx context.Context, keys ...string) {
	for _, k := range keys {
		n, err := l.rdb.Incr(ctx, l.Prefix+k).Result()
		if err == nil && n == 1 {
			l.rdb.Expire(ctx, l.Prefix+k, l.Window)
		}
	}
}

// Reset clears the counters, for example after a successful sign-in.
func (l *Limiter) Reset(ctx context.Context, keys ...string) {
	for _, k := range keys {
		l.rdb.Del(ctx, l.Prefix+k)
	}
}
