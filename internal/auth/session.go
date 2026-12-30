package auth

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	SessionTTL    = 30 * 24 * time.Hour
	CookieName    = "castrarium.sid"
	sessionPrefix = "sess:"
	userSetPrefix = "user-sessions:"
)

// Session is what is stored in Redis for a signed-in browser.
type Session struct {
	UserID  int64  `json:"uid"`
	CSRF    string `json:"csrf"`
	Created int64  `json:"created"`
}

// Sessions keeps sessions in Redis with a sliding 30-day expiry. The cookie holds a random id;
// Redis keys use only its hash, so a Redis dump does not reveal usable cookies.
type Sessions struct{ rdb *redis.Client }

func NewSessions(rdb *redis.Client) *Sessions { return &Sessions{rdb: rdb} }

func key(id string) string { return sessionPrefix + HashToken(id) }

// Create starts a new session (always a fresh id) and returns the cookie value.
func (s *Sessions) Create(ctx context.Context, userID int64) (id string, sess Session, err error) {
	if id, err = RandomToken(32); err != nil {
		return
	}
	csrf, err := RandomToken(24)
	if err != nil {
		return
	}
	sess = Session{UserID: userID, CSRF: csrf, Created: time.Now().Unix()}
	b, _ := json.Marshal(sess)
	pipe := s.rdb.TxPipeline()
	pipe.Set(ctx, key(id), b, SessionTTL)
	us := userSetPrefix + strconv.FormatInt(userID, 10)
	pipe.SAdd(ctx, us, HashToken(id))
	pipe.Expire(ctx, us, SessionTTL)
	_, err = pipe.Exec(ctx)
	return
}

// Get returns the session for a cookie value and slides its expiry.
func (s *Sessions) Get(ctx context.Context, id string) (Session, bool) {
	var sess Session
	if len(id) < 20 || len(id) > 100 {
		return sess, false
	}
	b, err := s.rdb.GetEx(ctx, key(id), SessionTTL).Bytes()
	if err != nil || json.Unmarshal(b, &sess) != nil {
		return Session{}, false
	}
	return sess, true
}

// Destroy ends one session.
func (s *Sessions) Destroy(ctx context.Context, id string, userID int64) error {
	pipe := s.rdb.TxPipeline()
	pipe.Del(ctx, key(id))
	pipe.SRem(ctx, userSetPrefix+strconv.FormatInt(userID, 10), HashToken(id))
	_, err := pipe.Exec(ctx)
	return err
}

// DestroyAll ends every session of a user, except the one whose cookie value is keep (if any).
func (s *Sessions) DestroyAll(ctx context.Context, userID int64, keep string) error {
	us := userSetPrefix + strconv.FormatInt(userID, 10)
	hashes, err := s.rdb.SMembers(ctx, us).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		return err
	}
	keepHash := ""
	if keep != "" {
		keepHash = HashToken(keep)
	}
	pipe := s.rdb.TxPipeline()
	for _, h := range hashes {
		if h == keepHash {
			continue
		}
		pipe.Del(ctx, sessionPrefix+h)
		pipe.SRem(ctx, us, h)
	}
	_, err = pipe.Exec(ctx)
	return err
}
