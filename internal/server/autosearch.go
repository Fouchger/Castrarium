package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/indexers"
	"castrarium/internal/store"

	"github.com/jackc/pgx/v5/pgxpool"
)

// The automatic search (issue #136), after the way Radarr and Sonarr find releases: an RSS sync reads the newest releases of
// every indexer on an interval and matches them to monitored items that are missing; the same rules serve the searches made
// when a title is added and the searches of the Wanted page. Every decision, and every release turned down with the reason,
// is written to autosearch_log. Upgrades of files that exist are not part of it (#140).

type autoSearch struct {
	db  *pgxpool.Pool
	set *store.Settings
	ix  *indexersAPI
	dl  *downloadsAPI
	log *slog.Logger

	mu       sync.Mutex // one run at a time
	lastSkip time.Time  // when "no downloader" was last logged
}

func newAutoSearch(db *pgxpool.Pool, set *store.Settings, ix *indexersAPI, dl *downloadsAPI, log *slog.Logger) *autoSearch {
	return &autoSearch{db: db, set: set, ix: ix, dl: dl, log: log}
}

func (a *autoSearch) routes(mux *http.ServeMux) {
	const p = auth.ManageDownloads
	mux.Handle("GET /api/v1/settings/autosearch", need(a.getSettings, p))
	mux.Handle("PUT /api/v1/settings/autosearch", need(a.putSettings, p))
	mux.Handle("GET /api/v1/autosearch/log", need(a.logList, p))
	a.manualRoutes(mux)
}

// ---- settings ----

func (a *autoSearch) getSettings(w http.ResponseWriter, r *http.Request) {
	s, err := a.set.AutoSearch(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read settings")
		return
	}
	on, _ := a.enabled(r.Context(), s)
	writeJSON(w, http.StatusOK, map[string]any{"enabled": s.Enabled, "active": on, "intervalMinutes": s.IntervalMin, "minSeeders": s.MinSeeders,
		"searchOnAdd": s.SearchOnAdd, "grabsPerRun": s.GrabsPerRun})
}

func (a *autoSearch) putSettings(w http.ResponseWriter, r *http.Request) {
	var in store.AutoSearch
	if !decode(w, r, &in) {
		return
	}
	if in.IntervalMin < 5 || in.IntervalMin > 1440 || in.MinSeeders < 0 || in.MinSeeders > 1000 || in.GrabsPerRun < 1 || in.GrabsPerRun > 100 {
		writeErr(w, http.StatusBadRequest, "The interval is 5 to 1440 minutes, the minimum seeders 0 to 1000 and the grabs per run 1 to 100.")
		return
	}
	if err := a.set.SaveAutoSearch(r.Context(), in); err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to save settings")
		return
	}
	a.getSettings(w, r)
}

// enabled says whether automatic search is on: as chosen, and until somebody chooses, on once a downloader is set up.
func (a *autoSearch) enabled(ctx context.Context, s store.AutoSearch) (bool, bool) {
	d, err := a.set.Downloaders(ctx)
	ready := err == nil && d.QBT.PassEnc != ""
	if s.Enabled != nil {
		return *s.Enabled, ready
	}
	return ready, ready
}

// ---- log ----

type logRow struct {
	Trigger, Media, Item, Outcome, Chosen, Reason string
	TmdbID                                        *int64
	Candidates                                    int
	Rejected                                      []rejection
}

type rejection struct {
	Title  string `json:"title"`
	Reason string `json:"reason"`
}

func (a *autoSearch) write(ctx context.Context, l logRow) {
	if len(l.Rejected) > 20 {
		l.Rejected = l.Rejected[:20]
	}
	raw, _ := json.Marshal(l.Rejected)
	if l.Rejected == nil {
		raw = []byte("[]")
	}
	if _, err := a.db.Exec(context.WithoutCancel(ctx), `INSERT INTO autosearch_log(trigger, media_type, item, tmdb_id, candidates, outcome, chosen, reason, rejected)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, l.Trigger, l.Media, l.Item, l.TmdbID, l.Candidates, l.Outcome, l.Chosen, l.Reason, raw); err != nil {
		a.log.Warn("autosearch: could not write the log", "err", err)
	}
	a.db.Exec(context.WithoutCancel(ctx), `DELETE FROM autosearch_log WHERE created_at < now() - interval '30 days'`) //nolint:errcheck
}

func (a *autoSearch) logList(w http.ResponseWriter, r *http.Request) {
	limit := 100
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 && n <= 500 {
		limit = n
	}
	rows, err := a.db.Query(r.Context(), `SELECT id, created_at, trigger, media_type, item, tmdb_id, candidates, outcome, chosen, reason, rejected
		FROM autosearch_log ORDER BY created_at DESC, id DESC LIMIT $1`, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to read the log")
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id int64
		var at time.Time
		var trig, media, item, outcome, chosen, reason string
		var tmdb *int64
		var cands int
		var rej []byte
		if rows.Scan(&id, &at, &trig, &media, &item, &tmdb, &cands, &outcome, &chosen, &reason, &rej) != nil {
			continue
		}
		out = append(out, map[string]any{"id": id, "time": at, "trigger": trig, "mediaType": media, "item": item, "tmdbId": tmdb, "candidates": cands,
			"outcome": outcome, "chosen": chosen, "reason": reason, "rejected": json.RawMessage(rej)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

// ---- what is wanted ----

type wantMovie struct {
	ID, TMDB int64
	Title    string
	Year     int
	Profile  int64
}

type wantSeries struct {
	ID, TMDB int64
	Title    string
	Profile  int64
	Missing  map[int]map[int]bool // season -> episode -> wanted (aired, monitored, no file)
	Total    map[int]int          // season -> episodes the library knows
}

func (a *autoSearch) wantedMovies(ctx context.Context) ([]wantMovie, error) {
	rows, err := a.db.Query(ctx, `SELECT m.id, m.tmdb_id, m.title, m.year, COALESCE(m.profile_id,0), m.minimum_availability, m.release_date, m.digital_release, m.physical_release
		FROM library_movies m WHERE m.monitored AND NOT EXISTS (SELECT 1 FROM library_movie_files f WHERE f.movie_id=m.id)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := time.Now()
	var out []wantMovie
	for rows.Next() {
		var m wantMovie
		var avail string
		var cinema, digital, physical *time.Time
		if rows.Scan(&m.ID, &m.TMDB, &m.Title, &m.Year, &m.Profile, &avail, &cinema, &digital, &physical) != nil {
			continue
		}
		if movieAvailable(avail, now, cinema, digital, physical) {
			out = append(out, m)
		}
	}
	return out, rows.Err()
}

// movieAvailable follows Radarr's "minimum availability": announced (always), in cinemas (from the theatrical date), released
// (from the digital or physical date, or 90 days after the theatrical one when neither is known).
func movieAvailable(level string, now time.Time, cinema, digital, physical *time.Time) bool {
	past := func(t *time.Time) bool { return t != nil && !t.After(now) }
	switch level {
	case "inCinemas":
		return past(cinema) || past(digital) || past(physical)
	case "released":
		if digital == nil && physical == nil && cinema != nil {
			return !cinema.AddDate(0, 0, 90).After(now)
		}
		return past(digital) || past(physical)
	}
	return true
}

func (a *autoSearch) wantedSeries(ctx context.Context) (map[int64]*wantSeries, error) {
	rows, err := a.db.Query(ctx, `SELECT s.id, s.tmdb_id, s.title, COALESCE(s.profile_id,0), e.season_number, e.episode_number
		FROM library_series s JOIN library_episodes e ON e.series_id=s.id
		LEFT JOIN library_seasons se ON se.series_id=s.id AND se.season_number=e.season_number
		WHERE s.monitored AND e.monitored AND COALESCE(se.monitored, true) AND e.air_date IS NOT NULL AND e.air_date <= current_date
		  AND NOT EXISTS (SELECT 1 FROM library_episode_files f WHERE f.series_id=s.id AND f.season_number=e.season_number AND e.episode_number = ANY(f.episode_numbers))`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]*wantSeries{}
	for rows.Next() {
		var id, tmdb, prof int64
		var title string
		var season, ep int
		if rows.Scan(&id, &tmdb, &title, &prof, &season, &ep) != nil {
			continue
		}
		s := out[id]
		if s == nil {
			s = &wantSeries{ID: id, TMDB: tmdb, Title: title, Profile: prof, Missing: map[int]map[int]bool{}, Total: map[int]int{}}
			out[id] = s
		}
		if s.Missing[season] == nil {
			s.Missing[season] = map[int]bool{}
		}
		s.Missing[season][ep] = true
	}
	if err := rows.Err(); err != nil || len(out) == 0 {
		return out, err
	}
	tr, err := a.db.Query(ctx, `SELECT series_id, season_number, count(*) FROM library_episodes WHERE season_number > 0 GROUP BY series_id, season_number`)
	if err != nil {
		return nil, err
	}
	defer tr.Close()
	for tr.Next() {
		var id int64
		var season, n int
		if tr.Scan(&id, &season, &n) == nil && out[id] != nil {
			out[id].Total[season] = n
		}
	}
	return out, tr.Err()
}

// ---- quality profiles ----

type profileRule struct {
	allowed map[string]bool
	rank    map[string]int
}

func (p *profileRule) ok(quality string) (rank int, allowed bool) {
	if p == nil {
		return 0, true
	}
	k := strings.ToLower(quality)
	r, known := p.rank[k]
	return r, known && p.allowed[k]
}

type profileSet struct {
	byID    map[int64]*profileRule
	defKind map[string]*profileRule
}

func (a *autoSearch) loadProfiles(ctx context.Context) (profileSet, error) {
	ps := profileSet{byID: map[int64]*profileRule{}, defKind: map[string]*profileRule{}}
	rows, err := a.db.Query(ctx, `SELECT id, media_type, is_default, items FROM quality_profiles`)
	if err != nil {
		return ps, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var kind string
		var def bool
		var raw []byte
		if rows.Scan(&id, &kind, &def, &raw) != nil {
			continue
		}
		var items []qitem
		_ = json.Unmarshal(raw, &items)
		if len(items) == 0 {
			items, _ = anyItems(kind)
		}
		pr := &profileRule{allowed: map[string]bool{}, rank: map[string]int{}}
		for i, it := range items {
			if it.Quality != nil {
				pr.rank[strings.ToLower(it.Quality.Name)] = i
				pr.allowed[strings.ToLower(it.Quality.Name)] = it.Allowed
			}
			for _, sub := range it.Items {
				if sub.Quality != nil {
					pr.rank[strings.ToLower(sub.Quality.Name)] = i
					pr.allowed[strings.ToLower(sub.Quality.Name)] = sub.Allowed
				}
			}
		}
		ps.byID[id] = pr
		if def {
			ps.defKind[kind] = pr
		}
	}
	return ps, rows.Err()
}

func (ps profileSet) forItem(kind string, id int64) *profileRule {
	if r := ps.byID[id]; r != nil {
		return r
	}
	return ps.defKind[kind]
}

// releaseQuality names the quality of a release the way profiles do ("Bluray-1080p Remux", "WEBDL-720p").
func releaseQuality(title string) string {
	fq := parseQuality(title)
	if fq.Source == "Remux" {
		if fq.Resolution == "2160p" {
			return "Bluray-2160p Remux"
		}
		return "Bluray-1080p Remux"
	}
	return fq.Quality
}

// ---- candidates ----

type candidate struct {
	res     indexers.Result
	quality string
	rank    int
	tv      tvRelease
}

func (c candidate) hash() string {
	if h := strings.ToLower(c.res.InfoHash); len(h) == 40 {
		return h
	}
	return indexers.MagnetHash(c.res.MagnetURL)
}

// rankCandidates puts the best first: profile order, then seeders, then size.
func rankCandidates(cs []candidate) {
	sort.SliceStable(cs, func(i, j int) bool {
		if cs[i].rank != cs[j].rank {
			return cs[i].rank > cs[j].rank
		}
		if cs[i].res.Seeders != cs[j].res.Seeders {
			return cs[i].res.Seeders > cs[j].res.Seeders
		}
		return cs[i].res.Size > cs[j].res.Size
	})
}

// torrentProtocol is the grab's own rule: only torrents can be downloaded.
func torrentProtocol(p string) bool { return p == "" || p == "torrent" || p == indexers.Torznab }

// live is what is already being downloaded, so the same thing is not grabbed twice.
type live struct {
	movies  map[int64]bool
	seasons map[[2]int64]bool // tmdb id, season (a pack)
	eps     map[[3]int64]bool // tmdb id, season, episode
}

func (a *autoSearch) liveDownloads(ctx context.Context) (live, error) {
	l := live{movies: map[int64]bool{}, seasons: map[[2]int64]bool{}, eps: map[[3]int64]bool{}}
	rows, err := a.db.Query(ctx, `SELECT media_type, tmdb_id, title FROM downloads WHERE tmdb_id IS NOT NULL AND state IN ('queued','downloading','stalled','paused','completed','importing')`)
	if err != nil {
		return l, err
	}
	defer rows.Close()
	for rows.Next() {
		var kind, title string
		var tmdb int64
		if rows.Scan(&kind, &tmdb, &title) != nil {
			continue
		}
		if kind == "movie" {
			l.movies[tmdb] = true
			continue
		}
		if tv, ok := episodeRelease(title); ok {
			if tv.Pack {
				l.seasons[[2]int64{tmdb, int64(tv.Season)}] = true
			}
			for _, e := range tv.Episodes {
				l.eps[[3]int64{tmdb, int64(tv.Season), int64(e)}] = true
			}
		}
	}
	return l, rows.Err()
}

// ---- deciding ----

// run is one RSS sync: the newest releases of every indexer, matched to what is wanted.
func (a *autoSearch) run(ctx context.Context, trigger string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	s, err := a.set.AutoSearch(ctx)
	if err != nil {
		return
	}
	on, ready := a.enabled(ctx, s)
	if !on {
		return
	}
	if !ready {
		if time.Since(a.lastSkip) > time.Hour {
			a.lastSkip = time.Now()
			a.write(ctx, logRow{Trigger: trigger, Media: "movie", Item: "RSS sync", Outcome: "skipped", Reason: "The downloader is not set up (Settings > Downloaders), so nothing can be grabbed."})
		}
		return
	}
	var all []indexers.Result
	for _, cat := range []int{2000, 5000} { // movies, then tv: the newest of each
		res, _, err := a.ix.searchRun(ctx, indexers.Query{Mode: indexers.ModeSearch, Categories: []int{cat}, Limit: 100})
		if err != nil {
			a.log.Warn("autosearch: the RSS read failed", "err", err)
			continue
		}
		all = append(all, res...)
	}
	w, err := a.loadWanted(ctx)
	if err != nil {
		a.log.Warn("autosearch: could not read what is wanted", "err", err)
		return
	}
	a.process(ctx, trigger, s, all, w, s.GrabsPerRun)
}

// wanted is what a run looks for, read once.
type wanted struct {
	movies   []wantMovie
	series   map[int64]*wantSeries
	profiles profileSet
	lv       live
}

func (a *autoSearch) loadWanted(ctx context.Context) (*wanted, error) {
	var w wanted
	var err error
	if w.movies, err = a.wantedMovies(ctx); err != nil {
		return nil, err
	}
	if w.series, err = a.wantedSeries(ctx); err != nil {
		return nil, err
	}
	if w.profiles, err = a.loadProfiles(ctx); err != nil {
		return nil, err
	}
	if w.lv, err = a.liveDownloads(ctx); err != nil {
		return nil, err
	}
	return &w, nil
}

// process matches releases to wanted items and grabs the best one of each, up to max grabs. It returns how many it made.
func (a *autoSearch) process(ctx context.Context, trigger string, s store.AutoSearch, results []indexers.Result, w *wanted, max int) int {
	if len(results) == 0 {
		return 0
	}
	movies, series, profiles, lv := w.movies, w.series, w.profiles, w.lv
	grabs := 0
	if max <= 0 {
		max = 10
	}
	// movies
	byKey := map[string][]wantMovie{}
	for _, m := range movies {
		byKey[releaseTitleKey(m.Title)] = append(byKey[releaseTitleKey(m.Title)], m)
	}
	movieCands := map[int64][]candidate{}
	for _, r := range results {
		title, year, ok := movieRelease(r.Title)
		if !ok {
			continue
		}
		for _, m := range byKey[releaseTitleKey(title)] {
			if m.Year != 0 && m.Year != year {
				continue
			}
			movieCands[m.ID] = append(movieCands[m.ID], candidate{res: r})
		}
	}
	for _, m := range movies {
		cs := movieCands[m.ID]
		if len(cs) == 0 {
			continue
		}
		if grabs >= max {
			break
		}
		if a.decideMovie(ctx, trigger, s, m, cs, profiles.forItem("movie", m.Profile), lv) {
			grabs++
			lv.movies[m.TMDB] = true
		}
	}
	// series
	sk := map[string][]*wantSeries{}
	for _, sr := range series {
		sk[releaseTitleKey(sr.Title)] = append(sk[releaseTitleKey(sr.Title)], sr)
	}
	seriesCands := map[int64][]candidate{}
	for _, r := range results {
		tv, ok := episodeRelease(r.Title)
		if !ok {
			continue
		}
		for _, sr := range sk[releaseTitleKey(tv.Title)] {
			seriesCands[sr.ID] = append(seriesCands[sr.ID], candidate{res: r, tv: tv})
		}
		// a title with its year ("Show 2008") is the library's "Show"
		if m := reRelYear.FindAllStringIndex(tv.Title, -1); len(m) > 0 {
			last := m[len(m)-1]
			if strings.TrimSpace(tv.Title[last[1]:]) == "" {
				for _, sr := range sk[releaseTitleKey(tv.Title[:last[0]])] {
					seriesCands[sr.ID] = append(seriesCands[sr.ID], candidate{res: r, tv: tv})
				}
			}
		}
	}
	ids := make([]int64, 0, len(seriesCands))
	for id := range seriesCands {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		if grabs >= max {
			break
		}
		grabs += a.decideSeries(ctx, trigger, s, series[id], seriesCands[id], profiles.forItem("tv", series[id].Profile), lv, max-grabs)
	}
	return grabs
}

// reasons collects why releases were turned down.
type reasons struct{ list []rejection }

func (r *reasons) add(title, why string) {
	r.list = append(r.list, rejection{Title: title, Reason: why})
}

// usable applies the rules every release must meet; it returns the candidates left, ranked.
func (a *autoSearch) usable(ctx context.Context, s store.AutoSearch, cs []candidate, prof *profileRule, rej *reasons) []candidate {
	var out []candidate
	for _, c := range cs {
		q := releaseQuality(c.res.Title)
		rank, allowed := prof.ok(q)
		switch {
		case !torrentProtocol(c.res.Protocol):
			rej.add(c.res.Title, "Not a torrent.")
		case c.res.Seeders < s.MinSeeders:
			rej.add(c.res.Title, fmt.Sprintf("%d seeders, the minimum is %d.", c.res.Seeders, s.MinSeeders))
		case !allowed:
			rej.add(c.res.Title, "Quality "+q+" is not allowed by the quality profile.")
		case c.hash() != "" && blockedHash(ctx, a.db, c.hash()):
			rej.add(c.res.Title, "On the blocklist.")
		default:
			c.quality, c.rank = q, rank
			out = append(out, c)
		}
	}
	rankCandidates(out)
	return out
}

// grabFirst tries the ranked candidates in turn (a refusal such as "blocked" or "already downloading" moves to the next).
func (a *autoSearch) grabFirst(ctx context.Context, kind string, tmdb int64, cs []candidate, rej *reasons) (candidate, string, bool) {
	tries := 0
	for _, c := range cs {
		if tries >= 3 {
			break
		}
		tries++
		out, status, msg := a.dl.grabRelease(ctx, grabRequest{IndexerID: c.res.IndexerID, GUID: c.res.GUID, MediaType: kind, TmdbID: tmdb}, nil)
		if out != nil {
			return c, "", true
		}
		rej.add(c.res.Title, msg)
		if status == http.StatusBadGateway || status == http.StatusServiceUnavailable {
			return c, msg, false // the downloader or the indexer is out: the next candidate would meet the same
		}
	}
	return candidate{}, "", false
}

func (a *autoSearch) decideMovie(ctx context.Context, trigger string, s store.AutoSearch, m wantMovie, cs []candidate, prof *profileRule, lv live) bool {
	tmdb := m.TMDB
	row := logRow{Trigger: trigger, Media: "movie", Item: fmt.Sprintf("%s (%d)", m.Title, m.Year), TmdbID: &tmdb, Candidates: len(cs)}
	if lv.movies[m.TMDB] {
		row.Outcome, row.Reason = "skipped", "It is already being downloaded."
		a.write(ctx, row)
		return false
	}
	var rej reasons
	ok := a.usable(ctx, s, cs, prof, &rej)
	if len(ok) == 0 {
		row.Outcome, row.Reason, row.Rejected = "rejected", "No release met the rules.", rej.list
		a.write(ctx, row)
		return false
	}
	c, fail, done := a.grabFirst(ctx, "movie", m.TMDB, ok, &rej)
	row.Rejected = rej.list
	if !done {
		row.Outcome, row.Reason = "failed", "Nothing could be grabbed."
		if fail != "" {
			row.Reason = fail
		}
		a.write(ctx, row)
		return false
	}
	row.Outcome, row.Chosen = "grabbed", c.res.Title
	row.Reason = fmt.Sprintf("%s, %d seeders, best of %d that met the rules.", c.quality, c.res.Seeders, len(ok))
	a.write(ctx, row)
	return true
}

// decideSeries grabs for one series: a whole-season pack when the whole season is missing, else single episodes.
func (a *autoSearch) decideSeries(ctx context.Context, trigger string, s store.AutoSearch, sr *wantSeries, cs []candidate, prof *profileRule, lv live, budget int) int {
	grabbed := 0
	tmdb := sr.TMDB
	covered := map[[2]int]bool{} // season, episode: taken care of in this run
	// packs first
	bySeason := map[int][]candidate{}
	for _, c := range cs {
		if c.tv.Pack {
			bySeason[c.tv.Season] = append(bySeason[c.tv.Season], c)
		}
	}
	seasons := make([]int, 0, len(bySeason))
	for n := range bySeason {
		seasons = append(seasons, n)
	}
	sort.Ints(seasons)
	for _, n := range seasons {
		if grabbed >= budget {
			return grabbed
		}
		pcs := bySeason[n]
		row := logRow{Trigger: trigger, Media: "tv", Item: fmt.Sprintf("%s Season %d (pack)", sr.Title, n), TmdbID: &tmdb, Candidates: len(pcs)}
		var rej reasons
		want := len(sr.Missing[n])
		switch {
		case n <= 0 || want == 0 || want != sr.Total[n]:
			row.Outcome, row.Reason = "rejected", "A season pack is taken only when every episode of the season has aired and is missing."
			a.write(ctx, row)
			continue
		case lv.seasons[[2]int64{sr.TMDB, int64(n)}]:
			row.Outcome, row.Reason = "skipped", "This season is already being downloaded."
			a.write(ctx, row)
			continue
		}
		ok := a.usable(ctx, s, pcs, prof, &rej)
		if len(ok) == 0 {
			row.Outcome, row.Reason, row.Rejected = "rejected", "No release met the rules.", rej.list
			a.write(ctx, row)
			continue
		}
		c, fail, done := a.grabFirst(ctx, "tv", sr.TMDB, ok, &rej)
		row.Rejected = rej.list
		if !done {
			row.Outcome, row.Reason = "failed", "Nothing could be grabbed."
			if fail != "" {
				row.Reason = fail
			}
			a.write(ctx, row)
			continue
		}
		row.Outcome, row.Chosen = "grabbed", c.res.Title
		row.Reason = fmt.Sprintf("%s, %d seeders, a whole season that is missing.", c.quality, c.res.Seeders)
		a.write(ctx, row)
		grabbed++
		lv.seasons[[2]int64{sr.TMDB, int64(n)}] = true
		for e := range sr.Missing[n] {
			covered[[2]int{n, e}] = true
		}
	}
	// then single episodes (or several in one file), each wanted episode once
	type key = [2]int
	byEp := map[key][]candidate{}
	for _, c := range cs {
		if c.tv.Pack {
			continue
		}
		byEp[key{c.tv.Season, c.tv.Episodes[0]}] = append(byEp[key{c.tv.Season, c.tv.Episodes[0]}], c)
	}
	keys := make([]key, 0, len(byEp))
	for k := range byEp {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i][0] != keys[j][0] {
			return keys[i][0] < keys[j][0]
		}
		return keys[i][1] < keys[j][1]
	})
	for _, k := range keys {
		if grabbed >= budget {
			return grabbed
		}
		season, ep := k[0], k[1]
		row := logRow{Trigger: trigger, Media: "tv", Item: fmt.Sprintf("%s S%02dE%02d", sr.Title, season, ep), TmdbID: &tmdb}
		var rej reasons
		var fit []candidate
		for _, c := range byEp[k] {
			all := true
			for _, e := range c.tv.Episodes {
				if !sr.Missing[season][e] || covered[[2]int{season, e}] || lv.eps[[3]int64{sr.TMDB, int64(season), int64(e)}] || lv.seasons[[2]int64{sr.TMDB, int64(season)}] {
					all = false
				}
			}
			if all {
				fit = append(fit, c)
			} else {
				rej.add(c.res.Title, "Some of its episodes are not wanted or are already being downloaded.")
			}
		}
		row.Candidates = len(byEp[k])
		if !sr.Missing[season][ep] {
			continue // not wanted at all (has a file, or has not aired): not worth a line
		}
		ok := a.usable(ctx, s, fit, prof, &rej)
		if len(ok) == 0 {
			row.Outcome, row.Reason, row.Rejected = "rejected", "No release met the rules.", rej.list
			a.write(ctx, row)
			continue
		}
		c, fail, done := a.grabFirst(ctx, "tv", sr.TMDB, ok, &rej)
		row.Rejected = rej.list
		if !done {
			row.Outcome, row.Reason = "failed", "Nothing could be grabbed."
			if fail != "" {
				row.Reason = fail
			}
			a.write(ctx, row)
			continue
		}
		row.Outcome, row.Chosen = "grabbed", c.res.Title
		row.Reason = fmt.Sprintf("%s, %d seeders, best of %d that met the rules.", c.quality, c.res.Seeders, len(ok))
		a.write(ctx, row)
		grabbed++
		for _, e := range c.tv.Episodes {
			covered[[2]int{season, e}] = true
			lv.eps[[3]int64{sr.TMDB, int64(season), int64(e)}] = true
		}
	}
	return grabbed
}

// start runs the RSS sync on its interval until ctx ends; the interval is read again before each wait.
func (a *autoSearch) start(ctx context.Context) {
	wait := 2 * time.Minute
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		c, cancel := context.WithTimeout(ctx, 10*time.Minute)
		a.run(c, "rss")
		cancel()
		wait = 15 * time.Minute
		if s, err := a.set.AutoSearch(ctx); err == nil && s.IntervalMin >= 5 {
			wait = time.Duration(s.IntervalMin) * time.Minute
		}
	}
}
