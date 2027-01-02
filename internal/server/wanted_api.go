package server

import (
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"castrarium/internal/auth"
)

// Wanted (issue #428, v0.0.6): one page for movies and series. Missing lists the monitored movies without a file and the
// monitored episodes that have aired and have none; Cutoff Unmet lists those whose file is below the cutoff of their quality
// profile. It reads the library only; searching and grabbing go through Interactive Search. Written for Castrarium after the
// Wanted pages of Radarr and Sonarr (columns and tabs).

func (ls *librarySeries) wantedRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/wanted", need(ls.wanted))
	mux.Handle("POST /api/v1/wanted/unmonitor", need(ls.wantedUnmonitor, auth.ManageSettings))
}

// wantedRow is one line of the page: a movie, or one episode of a series.
type wantedRow struct {
	Key       string `json:"key"` // movie:<id> or episode:<id>
	Kind      string `json:"kind"`
	ID        int64  `json:"id"`
	SeriesID  int64  `json:"seriesId,omitempty"`
	TMDB      int64  `json:"tmdbId"`
	Title     string `json:"title"`
	Year      int    `json:"year,omitempty"`
	Season    int    `json:"season"`
	Episode   int    `json:"episode"`
	EpTitle   string `json:"episodeTitle,omitempty"`
	AirDate   string `json:"airDate,omitempty"`
	Monitored bool   `json:"monitored"`
	Quality   string `json:"quality,omitempty"`
	Cutoff    string `json:"cutoff,omitempty"`
	TVDB      int64  `json:"tvdbId,omitempty"`
	IMDB      string `json:"imdbId,omitempty"`
}

// profileRank maps the quality names of a profile to their place in it (lowest first) and names the cutoff's place.
type profileRank struct {
	rank   map[string]int
	cutoff int
	name   string
}

func (d *discoverAPI) loadProfileRanks(r *http.Request) (map[int64]profileRank, error) {
	rows, err := d.db.Query(r.Context(), `SELECT id, cutoff, items FROM quality_profiles`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]profileRank{}
	for rows.Next() {
		var id int64
		var cutoff *int
		var raw []byte
		if rows.Scan(&id, &cutoff, &raw) != nil || cutoff == nil {
			continue
		}
		var items []qitem
		if json.Unmarshal(raw, &items) != nil {
			continue
		}
		pr := profileRank{rank: map[string]int{}, cutoff: -1}
		for i, it := range items {
			if it.itemID() == *cutoff {
				pr.cutoff, pr.name = i, it.Name
				if it.Quality != nil {
					pr.name = it.Quality.Name
				}
			}
			if it.Quality != nil {
				pr.rank[strings.ToLower(it.Quality.Name)] = i
			}
			for _, sub := range it.Items {
				if sub.Quality != nil {
					pr.rank[strings.ToLower(sub.Quality.Name)] = i
				}
			}
		}
		out[id] = pr
	}
	return out, rows.Err()
}

// unmet says whether the best of the file qualities is below the profile's cutoff. An unknown quality is the lowest.
func (p profileRank) unmet(qualities []string) bool {
	if p.cutoff < 0 || len(qualities) == 0 {
		return false
	}
	best := -1
	for _, q := range qualities {
		if r, ok := p.rank[strings.ToLower(q)]; ok && r > best {
			best = r
		}
	}
	return best < p.cutoff
}

func (ls *librarySeries) wanted(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	tab := q.Get("tab")
	if tab != "cutoff" {
		tab = "missing"
	}
	kind := q.Get("type")
	if kind != "movie" && kind != "tv" {
		kind = ""
	}
	mon := q.Get("monitored")
	if mon == "" {
		mon = "monitored"
	}
	if mon != "all" && mon != "monitored" && mon != "unmonitored" {
		writeErr(w, http.StatusBadRequest, "monitored is all, monitored or unmonitored.")
		return
	}
	noSpecials := q.Get("excludeSpecials") == "1"
	ctx := r.Context()
	var ranks map[int64]profileRank
	if tab == "cutoff" {
		var err error
		if ranks, err = ls.d.loadProfileRanks(r); err != nil {
			ls.d.dbFail(w, err, "read the quality profiles")
			return
		}
	}
	monSQL := func(col string) string {
		switch mon {
		case "monitored":
			return " AND " + col
		case "unmonitored":
			return " AND NOT " + col
		}
		return ""
	}
	var rows []wantedRow
	if kind != "tv" {
		var sql string
		if tab == "missing" {
			sql = `SELECT m.id, m.tmdb_id, m.title, m.year, m.monitored, m.imdb_id, ARRAY[]::text[], 0::bigint FROM library_movies m
				WHERE NOT EXISTS (SELECT 1 FROM library_movie_files f WHERE f.movie_id=m.id)` + monSQL("m.monitored")
		} else {
			sql = `SELECT m.id, m.tmdb_id, m.title, m.year, m.monitored, m.imdb_id, array_agg(f.quality), COALESCE(m.profile_id,0) FROM library_movies m
				JOIN library_movie_files f ON f.movie_id=m.id WHERE true` + monSQL("m.monitored") + ` GROUP BY m.id`
		}
		rs, err := ls.d.db.Query(ctx, sql)
		if err != nil {
			ls.d.dbFail(w, err, "read the wanted movies")
			return
		}
		for rs.Next() {
			var x wantedRow
			var quals []string
			var prof int64
			if rs.Scan(&x.ID, &x.TMDB, &x.Title, &x.Year, &x.Monitored, &x.IMDB, &quals, &prof) != nil {
				continue
			}
			if tab == "cutoff" {
				p, ok := ranks[prof]
				if !ok || !p.unmet(quals) {
					continue
				}
				x.Cutoff, x.Quality = p.name, bestQuality(quals)
			}
			x.Kind, x.Key = "movie", "movie:"+i64s(x.ID)
			rows = append(rows, x)
		}
		rs.Close()
	}
	if kind != "movie" {
		spec := ""
		if noSpecials {
			spec = " AND e.season_number > 0"
		}
		var sql string
		if tab == "missing" {
			sql = `SELECT e.id, s.id, s.tmdb_id, COALESCE(s.tvdb_id,0), s.title, s.year, e.season_number, e.episode_number, e.title, COALESCE(to_char(e.air_date,'YYYY-MM-DD'),''),
				(e.monitored AND s.monitored), ARRAY[]::text[], 0::bigint FROM library_episodes e JOIN library_series s ON s.id=e.series_id
				WHERE e.air_date IS NOT NULL AND e.air_date <= current_date
				AND NOT EXISTS (SELECT 1 FROM library_episode_files f WHERE f.series_id=e.series_id AND f.season_number=e.season_number AND e.episode_number = ANY(f.episode_numbers))` +
				monSQL("(e.monitored AND s.monitored)") + spec
		} else {
			sql = `SELECT e.id, s.id, s.tmdb_id, COALESCE(s.tvdb_id,0), s.title, s.year, e.season_number, e.episode_number, e.title, COALESCE(to_char(e.air_date,'YYYY-MM-DD'),''),
				(e.monitored AND s.monitored), array_agg(f.quality), COALESCE(s.profile_id,0) FROM library_episodes e JOIN library_series s ON s.id=e.series_id
				JOIN library_episode_files f ON f.series_id=e.series_id AND f.season_number=e.season_number AND e.episode_number = ANY(f.episode_numbers)
				WHERE true` + monSQL("(e.monitored AND s.monitored)") + spec + ` GROUP BY e.id, s.id`
		}
		rs, err := ls.d.db.Query(ctx, sql)
		if err != nil {
			ls.d.dbFail(w, err, "read the wanted episodes")
			return
		}
		for rs.Next() {
			var x wantedRow
			var quals []string
			var prof int64
			if rs.Scan(&x.ID, &x.SeriesID, &x.TMDB, &x.TVDB, &x.Title, &x.Year, &x.Season, &x.Episode, &x.EpTitle, &x.AirDate, &x.Monitored, &quals, &prof) != nil {
				continue
			}
			if tab == "cutoff" {
				p, ok := ranks[prof]
				if !ok || !p.unmet(quals) {
					continue
				}
				x.Cutoff, x.Quality = p.name, bestQuality(quals)
			}
			x.Kind, x.Key = "episode", "episode:"+i64s(x.ID)
			rows = append(rows, x)
		}
		rs.Close()
	}

	dir := 1
	if q.Get("dir") == "desc" {
		dir = -1
	}
	less := func(a, b wantedRow) int {
		switch q.Get("sort") {
		case "date":
			return strings.Compare(a.AirDate, b.AirDate)
		case "year":
			return a.Year - b.Year
		}
		if c := strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)); c != 0 {
			return c
		}
		if a.Season != b.Season {
			return a.Season - b.Season
		}
		return a.Episode - b.Episode
	}
	sort.SliceStable(rows, func(i, j int) bool { return dir*less(rows[i], rows[j]) < 0 })
	limit, offset := pageArgs(r)
	total := len(rows)
	if offset > total {
		offset = total
	}
	end := min(offset+limit, total)
	page := rows[offset:end]
	if page == nil {
		page = []wantedRow{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": page, "total": total, "page": offset/limit + 1, "pageSize": limit, "today": time.Now().Format("2006-01-02")})
}

func bestQuality(qs []string) string {
	if len(qs) == 0 {
		return ""
	}
	return qs[0]
}

func i64s(n int64) string { return strconv.FormatInt(n, 10) }

// wantedUnmonitor is POST /api/v1/wanted/unmonitor: Unmonitor Selected. Movies and episodes named by id stop being monitored.
func (ls *librarySeries) wantedUnmonitor(w http.ResponseWriter, r *http.Request) {
	var in struct {
		MovieIDs   []int64 `json:"movieIds"`
		EpisodeIDs []int64 `json:"episodeIds"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.MovieIDs)+len(in.EpisodeIDs) == 0 || len(in.MovieIDs) > 2000 || len(in.EpisodeIDs) > 2000 {
		writeErr(w, http.StatusBadRequest, "Choose the movies or episodes to unmonitor.")
		return
	}
	ctx := r.Context()
	if len(in.MovieIDs) > 0 {
		if _, err := ls.d.db.Exec(ctx, `UPDATE library_movies SET monitored=false WHERE id = ANY($1)`, in.MovieIDs); err != nil {
			ls.d.dbFail(w, err, "unmonitor the movies")
			return
		}
	}
	if len(in.EpisodeIDs) > 0 {
		rows, err := ls.d.db.Query(ctx, `UPDATE library_episodes SET monitored=false WHERE id = ANY($1) RETURNING series_id`, in.EpisodeIDs)
		if err != nil {
			ls.d.dbFail(w, err, "unmonitor the episodes")
			return
		}
		seen := map[int64]bool{}
		var series []int64
		for rows.Next() {
			var id int64
			if rows.Scan(&id) == nil && !seen[id] {
				seen[id] = true
				series = append(series, id)
			}
		}
		rows.Close()
		for _, id := range series {
			if err := ls.syncSeasonFlags(ctx, id); err != nil {
				ls.d.dbFail(w, err, "unmonitor the episodes")
				return
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"movies": len(in.MovieIDs), "episodes": len(in.EpisodeIDs)})
}
