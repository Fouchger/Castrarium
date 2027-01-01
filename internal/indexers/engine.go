package indexers

import (
	"context"
	"errors"
	"sort"
	"sync"
	"time"
)

// Source is one indexer to search.
type Source struct {
	ID       int64
	Name     string
	Priority int // lower is preferred when two indexers offer the same release
	Endpoint Endpoint
	// Search, when set, answers the query instead of the Torznab client (used by definition-based indexers).
	Search func(ctx context.Context, q Query) ([]Result, error)
	Caps   Caps
}

// Outcome says how one indexer fared in a search, so the page can show which ones answered and which failed.
type Outcome struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Count  int    `json:"count"`
	Millis int64  `json:"millis"`
	Error  string `json:"error,omitempty"`
	// Skipped is true when the indexer was not asked: it cannot answer this query, or it is paused after failures.
	Skipped bool `json:"skipped,omitempty"`
}

// SearchAll runs the query against every source at the same time, each with its own time limit, and returns the merged
// results (best first) and one outcome per source in the order given. One indexer failing never fails the search.
func (c *Client) SearchAll(ctx context.Context, sources []Source, q Query, each time.Duration) ([]Result, []Outcome) {
	if each <= 0 {
		each = 30 * time.Second
	}
	type answer struct {
		res []Result
		out Outcome
	}
	answers := make([]answer, len(sources))
	var wg sync.WaitGroup
	for i, s := range sources {
		wg.Add(1)
		go func(i int, s Source) {
			defer wg.Done()
			sctx, cancel := context.WithTimeout(ctx, each)
			defer cancel()
			start := time.Now()
			var res []Result
			var err error
			if s.Search != nil {
				res, err = s.Search(sctx, q)
			} else {
				res, err = c.Search(sctx, s.Endpoint, s.Caps, q)
			}
			out := Outcome{ID: s.ID, Name: s.Name, Count: len(res), Millis: time.Since(start).Milliseconds()}
			if err != nil {
				out.Error = err.Error()
				out.Skipped = errors.Is(err, ErrNotSearchable)
			}
			for j := range res {
				res[j].IndexerID, res[j].Indexer = s.ID, s.Name
			}
			answers[i] = answer{res: res, out: out}
		}(i, s)
	}
	wg.Wait()
	prio := map[int64]int{}
	for _, s := range sources {
		prio[s.ID] = s.Priority
	}
	var all []Result
	outs := make([]Outcome, len(sources))
	for i, a := range answers {
		all = append(all, a.res...)
		outs[i] = a.out
	}
	return merge(all, prio), outs
}

// merge removes duplicates and orders the results. The same torrent offered by two indexers (same info hash) is kept
// once, from the indexer with more seeders (then the preferred one). Results are ordered by seeders, then newest first.
func merge(all []Result, prio map[int64]int) []Result {
	better := func(a, b Result) bool { // is a a better copy than b?
		if a.Seeders != b.Seeders {
			return a.Seeders > b.Seeders
		}
		return prio[a.IndexerID] < prio[b.IndexerID]
	}
	byKey := map[string]int{}
	out := make([]Result, 0, len(all))
	for _, r := range all {
		key := "g:" + r.Indexer + "|" + r.GUID
		if r.InfoHash != "" {
			key = "h:" + r.InfoHash
		}
		if i, dup := byKey[key]; dup {
			if better(r, out[i]) {
				out[i] = r
			}
			continue
		}
		byKey[key] = len(out)
		out = append(out, r)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Seeders != out[j].Seeders {
			return out[i].Seeders > out[j].Seeders
		}
		return out[i].PublishDate.After(out[j].PublishDate)
	})
	return out
}
