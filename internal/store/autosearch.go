package store

import "context"

// AutoSearch is the setup of the automatic search (Settings > Automatic Search, issue #136): the RSS sync that matches the
// newest releases of every indexer to monitored items that are missing, and the searches made when a title is added.
type AutoSearch struct {
	// Enabled is nil until somebody chooses: then it is on once a downloader is set up (Fouchger's decision).
	Enabled     *bool `json:"enabled"`
	IntervalMin int   `json:"intervalMinutes"` // between two RSS syncs
	MinSeeders  int   `json:"minSeeders"`      // a release with fewer seeders is not taken
	SearchOnAdd bool  `json:"searchOnAdd"`     // search at once when a monitored title is added
	GrabsPerRun int   `json:"grabsPerRun"`     // the most releases one run grabs
}

// DefaultAutoSearch is what the page starts with.
func DefaultAutoSearch() AutoSearch {
	return AutoSearch{IntervalMin: 15, MinSeeders: 5, SearchOnAdd: true, GrabsPerRun: 10}
}

func (s *Settings) AutoSearch(ctx context.Context) (AutoSearch, error) {
	a := DefaultAutoSearch()
	err := s.get(ctx, "autosearch", &a)
	return a, err
}

func (s *Settings) SaveAutoSearch(ctx context.Context, a AutoSearch) error {
	return s.set(ctx, "autosearch", a)
}
