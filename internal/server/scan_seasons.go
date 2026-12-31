package server

import (
	"context"
	"sync"

	"castrarium/internal/scan"
)

// seasonWorkers is how many series are asked for their seasons at once: one call per series, so a
// library of a thousand series costs a thousand small calls, spread over a few connections.
const seasonWorkers = 4

// fillSeasons sets Seasons on every series in items using get. A series whose call fails keeps Seasons nil,
// which leaves what an earlier scan stored in place.
func fillSeasons(ctx context.Context, items []scan.Item, get func(ctx context.Context, id string) ([]scan.Season, error)) {
	var wg sync.WaitGroup
	sem := make(chan struct{}, seasonWorkers)
	for i := range items {
		if items[i].ExternalID == "" {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(it *scan.Item) {
			defer wg.Done()
			defer func() { <-sem }()
			if s, err := get(ctx, it.ExternalID); err == nil {
				it.Seasons = s
			}
		}(&items[i])
	}
	wg.Wait()
}
