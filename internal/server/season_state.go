package server

import (
	"context"
	"encoding/json"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

// Partial availability of a series. The library scan records which seasons the media server holds
// (media_item_seasons); tv_season_totals keeps the seasons TMDB lists for the series, specials left out.
// A series in the library is available (5) when it holds every TMDB season and partially available (4)
// when it holds some of them. Unknown numbers (no seasons recorded, or TMDB not asked yet) count as complete,
// which is what a library without season information always did.

// seasonTotalsTTL is how long a stored list of TMDB seasons is trusted before it is read again.
const seasonTotalsTTL = 7 * 24 * time.Hour

// tmdbSeasonNumbers reads the season numbers (specials left out) from a TMDB series answer.
func tmdbSeasonNumbers(b []byte) []int32 {
	var tv struct {
		Seasons []struct {
			N int `json:"season_number"`
		} `json:"seasons"`
	}
	_ = json.Unmarshal(b, &tv)
	out := []int32{}
	for _, s := range tv.Seasons {
		if s.N > 0 {
			out = append(out, int32(s.N))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func (d *discoverAPI) saveSeasonTotals(ctx context.Context, id int64, seasons []int32) {
	if d.db == nil {
		return
	}
	if seasons == nil {
		seasons = []int32{}
	}
	if _, err := d.db.Exec(ctx, `INSERT INTO tv_season_totals(tmdb_id, seasons, updated_at) VALUES($1,$2,now())
		ON CONFLICT (tmdb_id) DO UPDATE SET seasons=EXCLUDED.seasons, updated_at=now()`, id, seasons); err != nil {
		d.log.Warn("saving a series' season list failed", "id", id, "err", err)
	}
}

// ensureSeasonTotals reads the TMDB season list of every library series (among ids, or all when ids is nil)
// that has recorded seasons but no fresh list. At most 50 are read per call.
func (d *discoverAPI) ensureSeasonTotals(ctx context.Context, ids []int64) {
	if d.db == nil || d.tm == nil {
		return
	}
	rows, err := d.db.Query(ctx, `SELECT DISTINCT mi.tmdb_id FROM media_item_seasons s JOIN media_items mi ON mi.id = s.media_item_id
		LEFT JOIN tv_season_totals t ON t.tmdb_id = mi.tmdb_id
		WHERE mi.media_type='tv' AND mi.tmdb_id IS NOT NULL AND ($1::bigint[] IS NULL OR mi.tmdb_id = ANY($1))
		  AND (t.tmdb_id IS NULL OR t.updated_at < $2) LIMIT 50`, ids, time.Now().Add(-seasonTotalsTTL))
	if err != nil {
		d.log.Warn("season lookup failed", "err", err)
		return
	}
	var todo []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			todo = append(todo, id)
		}
	}
	rows.Close()
	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)
	for _, id := range todo {
		wg.Add(1)
		go func(id int64) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			b, err := d.fetch(ctx, "/tv/"+strconv.FormatInt(id, 10), url.Values{"language": {"en"}}, tmdbStaticTTL)
			if err == nil {
				d.saveSeasonTotals(ctx, id, tmdbSeasonNumbers(b))
			}
		}(id)
	}
	wg.Wait()
}

// partial reports whether the library holds some but not all of the series' TMDB seasons.
func (s *titleState) partial() bool {
	if s == nil || s.lib == nil || len(s.libSeasons) == 0 || len(s.totalSeasons) == 0 {
		return false
	}
	have := map[int32]bool{}
	for _, n := range s.libSeasons {
		have[n] = true
	}
	some, missing := false, false
	for _, n := range s.totalSeasons {
		if have[n] {
			some = true
		} else {
			missing = true
		}
	}
	return some && missing
}

// partialR is the same rule in SQL for the request alias r: some, but not all, of the TMDB seasons are in the library.
const partialR = `EXISTS (SELECT 1 FROM tv_season_totals t WHERE t.tmdb_id=r.tmdb_id
	AND EXISTS (SELECT 1 FROM unnest(t.seasons) n WHERE n > 0 AND n NOT IN (SELECT s.season_number FROM media_item_seasons s
		JOIN media_items mi ON mi.id = s.media_item_id WHERE mi.media_type='tv' AND mi.tmdb_id=r.tmdb_id AND s.season_number > 0))
	AND EXISTS (SELECT 1 FROM unnest(t.seasons) n WHERE n > 0 AND n IN (SELECT s.season_number FROM media_item_seasons s
		JOIN media_items mi ON mi.id = s.media_item_id WHERE mi.media_type='tv' AND mi.tmdb_id=r.tmdb_id AND s.season_number > 0)))`

// seasonPartialSQL is partialR for another series id expression (for example "$1").
func seasonPartialSQL(tmdb string) string { return strings.ReplaceAll(partialR, "r.tmdb_id", tmdb) }

// libSeasonsOf lists the seasons (specials left out) of a series that the media server holds.
func libSeasonsOf(ctx context.Context, q interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}, id int64) []int32 {
	rows, err := q.Query(ctx, `SELECT DISTINCT s.season_number FROM media_item_seasons s JOIN media_items mi ON mi.id = s.media_item_id
		WHERE mi.media_type='tv' AND mi.tmdb_id=$1 AND s.season_number > 0`, id)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []int32
	for rows.Next() {
		var n int32
		if rows.Scan(&n) == nil {
			out = append(out, n)
		}
	}
	return out
}
