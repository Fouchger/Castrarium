package server

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/indexers"
	"castrarium/internal/store"
)

// The searches made on request (Wanted: Search Selected and Search All) and when a title is added (issue #136). They ask
// the indexers for each item by name and ids, as Radarr and Sonarr do, and pass what comes back through the rules of the
// RSS sync (autosearch.go): the same matching, profile, seeders, blocklist and log.

func (a *autoSearch) manualRoutes(mux *http.ServeMux) {
	mux.Handle("POST /api/v1/autosearch", need(a.searchHandler, auth.ManageDownloads))
}

type searchRequest struct {
	MovieIDs   []int64 `json:"movieIds"`
	EpisodeIDs []int64 `json:"episodeIds"`
	SeriesIDs  []int64 `json:"seriesIds"` // every missing episode of these series
	AllMovies  bool    `json:"allMovies"`
	AllSeries  bool    `json:"allSeries"`
}

func (a *autoSearch) searchHandler(w http.ResponseWriter, r *http.Request) {
	var in searchRequest
	if !decode(w, r, &in) {
		return
	}
	if len(in.MovieIDs)+len(in.EpisodeIDs)+len(in.SeriesIDs) == 0 && !in.AllMovies && !in.AllSeries {
		writeErr(w, http.StatusBadRequest, "Choose what to search for.")
		return
	}
	if len(in.MovieIDs)+len(in.EpisodeIDs)+len(in.SeriesIDs) > 1000 {
		writeErr(w, http.StatusBadRequest, "At most 1000 items at a time.")
		return
	}
	_, ready := a.enabled(r.Context(), store.AutoSearch{})
	if !ready {
		writeErr(w, http.StatusConflict, "The downloader is not set up (Settings > Downloaders), so nothing can be grabbed.")
		return
	}
	if !a.mu.TryLock() {
		writeErr(w, http.StatusConflict, "A search is already running. Try again when it has finished.")
		return
	}
	a.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		a.searchNow(ctx, "manual", in)
	}()
	writeJSON(w, http.StatusAccepted, map[string]any{"state": "running", "message": "Searching. The result of each item is in the log of Settings > Automatic Search."})
}

// searchNow looks for the chosen wanted items, one query each, and grabs what the rules accept. It returns the items searched.
func (a *autoSearch) searchNow(ctx context.Context, trigger string, in searchRequest) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	s, err := a.set.AutoSearch(ctx)
	if err != nil {
		return 0
	}
	w, err := a.loadWanted(ctx)
	if err != nil {
		a.log.Warn("autosearch: could not read what is wanted", "err", err)
		return 0
	}
	// only the chosen
	chosenMovies := map[int64]bool{}
	for _, id := range in.MovieIDs {
		chosenMovies[id] = true
	}
	var movies []wantMovie
	for _, m := range w.movies {
		if in.AllMovies || chosenMovies[m.ID] {
			movies = append(movies, m)
		}
	}
	type epKey struct{ season, ep int }
	chosen := map[int64]map[epKey]bool{}
	if len(in.EpisodeIDs) > 0 {
		rows, err := a.db.Query(ctx, `SELECT series_id, season_number, episode_number FROM library_episodes WHERE id = ANY($1)`, in.EpisodeIDs)
		if err == nil {
			for rows.Next() {
				var sid int64
				var k epKey
				if rows.Scan(&sid, &k.season, &k.ep) == nil {
					if chosen[sid] == nil {
						chosen[sid] = map[epKey]bool{}
					}
					chosen[sid][k] = true
				}
			}
			rows.Close()
		}
	}
	wholeSeries := map[int64]bool{}
	for _, id := range in.SeriesIDs {
		wholeSeries[id] = true
	}
	for id, sr := range w.series {
		if in.AllSeries || wholeSeries[id] {
			continue
		}
		keep := chosen[id]
		if keep == nil {
			delete(w.series, id)
			continue
		}
		for season, eps := range sr.Missing {
			for ep := range eps {
				if !keep[epKey{season, ep}] {
					delete(eps, ep)
				}
			}
			if len(eps) == 0 {
				delete(sr.Missing, season)
			}
		}
		if len(sr.Missing) == 0 {
			delete(w.series, id)
		}
	}
	max := 100
	searched, grabs := 0, 0
	for _, m := range movies {
		if ctx.Err() != nil || grabs >= max {
			break
		}
		one := &wanted{movies: []wantMovie{m}, series: map[int64]*wantSeries{}, profiles: w.profiles, lv: w.lv}
		res, _, err := a.ix.searchRun(ctx, indexers.Query{Mode: indexers.ModeMovie, Text: m.Title, Year: m.Year, TMDbID: int(m.TMDB), Categories: []int{2000}, Limit: 100})
		searched++
		if err != nil {
			a.log.Warn("autosearch: the search failed", "item", m.Title, "err", err)
			continue
		}
		if len(res) == 0 {
			a.write(ctx, logRow{Trigger: trigger, Media: "movie", Item: fmt.Sprintf("%s (%d)", m.Title, m.Year), TmdbID: &m.TMDB, Outcome: "rejected", Reason: "The indexers returned nothing."})
			continue
		}
		grabs += a.process(ctx, trigger, s, res, one, max-grabs)
	}
	for id, sr := range w.series {
		if ctx.Err() != nil || grabs >= max {
			break
		}
		one := &wanted{series: map[int64]*wantSeries{id: sr}, profiles: w.profiles, lv: w.lv}
		q := indexers.Query{Mode: indexers.ModeTV, Text: strings.TrimSpace(sr.Title), TMDbID: int(sr.TMDB), Categories: []int{5000}, Limit: 100}
		res, _, err := a.ix.searchRun(ctx, q)
		searched++
		if err != nil {
			a.log.Warn("autosearch: the search failed", "item", sr.Title, "err", err)
			continue
		}
		if len(res) == 0 {
			a.write(ctx, logRow{Trigger: trigger, Media: "tv", Item: sr.Title, TmdbID: &sr.TMDB, Outcome: "rejected", Reason: "The indexers returned nothing."})
			continue
		}
		grabs += a.process(ctx, trigger, s, res, one, max-grabs)
	}
	return searched
}

// searchAfterAdd is called when a title was added from a request: one search for it, when the setting says so.
func (a *autoSearch) searchAfterAdd(kind string, id int64) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	s, err := a.set.AutoSearch(ctx)
	if err != nil || !s.SearchOnAdd {
		return
	}
	if on, _ := a.enabled(ctx, s); !on {
		return
	}
	if _, ready := a.enabled(ctx, s); !ready {
		return
	}
	if kind == "movie" {
		a.searchNow(ctx, "add", searchRequest{MovieIDs: []int64{id}})
		return
	}
	a.searchNow(ctx, "add", searchRequest{SeriesIDs: []int64{id}})
}
