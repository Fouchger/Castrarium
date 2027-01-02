package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"


	"castrarium/internal/indexers"
	"castrarium/internal/store"
)

// A search asked twice within searchCacheTTL is answered from Redis (Settings are not needed: repeat clicks on Interactive Search
// and page reloads must not cost the indexers another query). "refresh=1" asks again. Each indexer may also be given a limit of
// searches per hour (its Query Limit); only searches that really go to the indexer count.
const searchCacheTTL = 10 * time.Minute

type cachedSearch struct {
	At   time.Time      `json:"at"`
	Body map[string]any `json:"body"`
}

// searchKey names a search: its parameters (without "refresh") and the indexers it would ask.
func searchKey(q url.Values, ids []int64) string {
	c := url.Values{}
	for k, v := range q {
		if k != "refresh" {
			c[k] = v
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatInt(id, 10)
	}
	sum := sha256.Sum256([]byte(c.Encode() + "|" + strings.Join(parts, ",")))
	return "ix:search:v1:" + hex.EncodeToString(sum[:16])
}

func (a *indexersAPI) cacheGet(ctx context.Context, key string) (cachedSearch, bool) {
	var c cachedSearch
	if a.rdb == nil {
		return c, false
	}
	b, err := a.rdb.Get(ctx, key).Bytes()
	if err != nil || json.Unmarshal(b, &c) != nil || c.Body == nil {
		return c, false
	}
	return c, true
}

func (a *indexersAPI) cachePut(ctx context.Context, key string, body map[string]any) {
	if a.rdb == nil {
		return
	}
	if b, err := json.Marshal(cachedSearch{At: time.Now().UTC(), Body: body}); err == nil {
		_ = a.rdb.Set(ctx, key, b, searchCacheTTL).Err()
	}
}

// underLimit counts one search against an indexer's hourly limit and says whether it may go ahead.
func (a *indexersAPI) underLimit(ctx context.Context, x store.Indexer, now time.Time) bool {
	if x.QueryLimit <= 0 || a.rdb == nil {
		return true
	}
	key := fmt.Sprintf("ix:qlimit:%d:%d", x.ID, now.Unix()/3600)
	n, err := a.rdb.Incr(ctx, key).Result()
	if err != nil {
		return true // a broken Redis must not stop searching
	}
	if n == 1 {
		a.rdb.Expire(ctx, key, 2*time.Hour)
	}
	return n <= int64(x.QueryLimit)
}


// categories lists the standard Newznab/Torznab categories for the category filter of a search.
func (a *indexersAPI) categories(w http.ResponseWriter, _ *http.Request) {
	out := make([]map[string]any, 0, len(indexers.StandardCategories))
	for _, c := range indexers.StandardCategories {
		out = append(out, map[string]any{"id": c.ID, "name": c.Name, "parent": c.Parent})
	}
	writeJSON(w, http.StatusOK, out)
}
