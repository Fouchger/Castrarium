package server

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"castrarium/internal/auth"
)

// The series library: Castrarium's own list of series, read from the tv root folders and from approved requests.
// Library only: nothing here downloads, searches indexers or talks to a Sonarr.

type librarySeries struct {
	d *discoverAPI

	mu      sync.Mutex
	refresh refreshState
}

func newLibrarySeries(d *discoverAPI) *librarySeries { return &librarySeries{d: d} }

func (ls *librarySeries) routes(mux *http.ServeMux) {
	read := func(f http.HandlerFunc) http.Handler { return need(f) }
	write := func(f http.HandlerFunc) http.Handler { return need(f, auth.ManageSettings) }
	ls.wantedRoutes(mux)
	mux.Handle("GET /api/v1/library/series", read(ls.list))
	mux.Handle("GET /api/v1/library/series/lookup", read(ls.lookup))
	mux.Handle("GET /api/v1/library/series/refresh/status", read(ls.refreshStatus))
	mux.Handle("POST /api/v1/library/series/refresh", write(ls.refreshAll))
	mux.Handle("PUT /api/v1/library/series/editor", write(ls.editor))
	mux.Handle("PUT /api/v1/library/series/editor/monitoring", write(ls.editorMonitoring))
	mux.Handle("POST /api/v1/library/series/editor/delete", write(ls.editorDelete))
	mux.Handle("GET /api/v1/library/series/{id}", read(ls.get))
	mux.Handle("GET /api/v1/library/series/{id}/neighbors", read(ls.neighbors))
	mux.Handle("PUT /api/v1/library/series/{id}", write(ls.update))
	mux.Handle("DELETE /api/v1/library/series/{id}", write(ls.remove))
	mux.Handle("POST /api/v1/library/series/{id}/refresh", write(ls.refreshOne))
	mux.Handle("GET /api/v1/library/series/{id}/episode-orders", read(ls.orders))
	mux.Handle("GET /api/v1/library/series/{id}/rename", read(ls.renamePreview))
	mux.Handle("POST /api/v1/library/series/{id}/rename", write(ls.renameApply))
	mux.Handle("POST /api/v1/library/series/{id}/files/delete", write(ls.deleteFiles))
	mux.Handle("PUT /api/v1/library/series/{id}/monitoring", write(ls.monitoring))
	mux.Handle("PUT /api/v1/library/series/{id}/episodes/monitor", write(ls.monitorEpisodes))
	mux.Handle("PUT /api/v1/library/series/{id}/seasons/{season}/monitor", write(ls.monitorSeason))

	mux.Handle("GET /api/v1/libraryimport/series/folders", read(ls.importFolders))
	mux.Handle("GET /api/v1/libraryimport/series/folders/{rootFolderId}/series", write(ls.importList))
	mux.Handle("GET /api/v1/libraryimport/series/folders/{rootFolderId}/lookup", write(ls.importFolderLookup))
	mux.Handle("GET /api/v1/libraryimport/series/lookup", write(ls.importLookup))
	mux.Handle("POST /api/v1/libraryimport/series", write(ls.importSeries))
}

// ---- SQL ----

const requestedSeriesSQL = `(s.source = 'request' OR EXISTS (SELECT 1 FROM media_requests r WHERE r.media_type='tv' AND r.tmdb_id = s.tmdb_id AND r.status IN (2,5)))`

// hasFileSQL is true for an episode row e that a file of its series holds.
const hasFileSQL = `EXISTS(SELECT 1 FROM library_episode_files f WHERE f.series_id=e.series_id AND f.season_number=e.season_number AND e.episode_number = ANY(f.episode_numbers))`

const seriesSelect = `SELECT s.id, s.tmdb_id, s.tvdb_id, s.imdb_id, s.title, s.year, s.overview, s.runtime, s.status, s.network, s.certification, s.genres, s.alt_titles,
	s.original_language, s.original_country, s.rating::float8, s.first_aired, s.last_aired, s.poster_path, s.backdrop_path, s.monitored,
	s.monitor_new_seasons, s.season_folder, s.series_type, s.language, s.episode_order, s.tags, s.root_folder_id, s.path, s.source, s.added_at,
	COALESCE(st.total,0), COALESCE(st.files,0), COALESCE(st.eps,0), COALESCE(st.seasons,0), COALESCE(st.latest,0), st.next, st.prev,
	COALESCE(fs.sz,0), ` + requestedSeriesSQL + `, COALESCE(s.profile_id,0), COALESCE(qp.name,'')
	FROM library_series s
	LEFT JOIN (SELECT e.series_id, count(*) total, count(*) FILTER (WHERE has) files,
	    count(*) FILTER (WHERE (e.monitored AND e.air_date IS NOT NULL AND e.air_date <= current_date) OR has) eps,
	    count(DISTINCT e.season_number) FILTER (WHERE e.season_number > 0) seasons, COALESCE(max(e.season_number),0) latest,
	    min(e.air_date) FILTER (WHERE e.air_date >= current_date) next, max(e.air_date) FILTER (WHERE e.air_date < current_date) prev
	  FROM (SELECT e.*, ` + hasFileSQL + ` AS has FROM library_episodes e) e GROUP BY e.series_id) st ON st.series_id = s.id
	LEFT JOIN (SELECT series_id, sum(size) sz FROM library_episode_files GROUP BY series_id) fs ON fs.series_id = s.id
	LEFT JOIN quality_profiles qp ON qp.id = s.profile_id`

type seriesRow struct {
	ID, TMDB          int64
	TVDB              *int64
	Imdb, Title       string
	Year, Runtime     int
	Overview, Status  string
	Network, Cert     string
	Genres            []string
	AltTitles         []string
	Lang, Country     string
	Rating            float64
	First, Last       *time.Time
	Poster, Backdrop  string
	Monitored         bool
	NewSeasons        string
	SeasonFolder      bool
	Type, Language    string
	Order             string
	Tags              []string
	RootID            *int64
	Path              *string
	Source            string
	Added             time.Time
	Total, Files, Eps int64
	Seasons, Latest   int64
	Next, Prev        *time.Time
	Size              int64
	Requested         bool
	ProfileID         int64
	ProfileName       string
	Quality           string
	FileList          []map[string]any
	SeasonList        []map[string]any
	EpisodeList       []map[string]any
}

func scanSeriesRow(r pgRows) (seriesRow, error) {
	var s seriesRow
	err := r.Scan(&s.ID, &s.TMDB, &s.TVDB, &s.Imdb, &s.Title, &s.Year, &s.Overview, &s.Runtime, &s.Status, &s.Network, &s.Cert, &s.Genres, &s.AltTitles,
		&s.Lang, &s.Country, &s.Rating, &s.First, &s.Last, &s.Poster, &s.Backdrop, &s.Monitored, &s.NewSeasons, &s.SeasonFolder, &s.Type,
		&s.Language, &s.Order, &s.Tags, &s.RootID, &s.Path, &s.Source, &s.Added, &s.Total, &s.Files, &s.Eps, &s.Seasons, &s.Latest,
		&s.Next, &s.Prev, &s.Size, &s.Requested, &s.ProfileID, &s.ProfileName)
	return s, err
}

func day(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Format("2006-01-02")
}

func (s seriesRow) json() map[string]any {
	var quality any
	if s.Quality != "" {
		quality = s.Quality
	}
	o := map[string]any{"id": s.ID, "tmdbId": s.TMDB, "tvdbId": s.TVDB, "imdbId": s.Imdb, "title": s.Title, "year": s.Year, "overview": s.Overview,
		"runtime": s.Runtime, "status": s.Status, "network": s.Network, "certification": s.Cert, "genres": nzStrings(s.Genres), "alternateTitles": nzStrings(s.AltTitles),
		"originalLanguage": s.Lang, "originalCountry": s.Country, "rating": s.Rating, "firstAired": day(s.First), "lastAired": day(s.Last),
		"posterPath": s.Poster, "backdropPath": s.Backdrop, "monitored": s.Monitored, "monitorNewSeasons": s.NewSeasons,
		"seasonFolder": s.SeasonFolder, "seriesType": s.Type, "language": s.Language, "episodeOrder": s.Order, "tags": nzStrings(s.Tags),
		"rootFolderId": s.RootID, "path": s.Path, "source": s.Source, "addedAt": s.Added, "episodeCount": s.Eps, "episodeFileCount": s.Files,
		"totalEpisodeCount": s.Total, "seasonCount": s.Seasons, "latestSeason": s.Latest, "nextAiring": day(s.Next), "previousAiring": day(s.Prev),
		"sizeOnDisk": s.Size, "quality": quality, "requested": s.Requested, "qualityProfileId": nilIfZero(s.ProfileID), "qualityProfileName": nilIfEmpty(s.ProfileName)}
	if s.FileList != nil {
		o["files"] = s.FileList
	}
	if s.SeasonList != nil {
		o["seasons"] = s.SeasonList
	}
	if s.EpisodeList != nil {
		o["episodes"] = s.EpisodeList
	}
	return o
}

// decorate adds the best file quality to the rows (one query, however many rows); with detail it adds the files,
// the seasons and the episodes of the one row too.
func (ls *librarySeries) decorate(ctx context.Context, rows []*seriesRow, detail bool) error {
	if len(rows) == 0 {
		return nil
	}
	ids := make([]int64, len(rows))
	byID := map[int64]*seriesRow{}
	for i, s := range rows {
		ids[i], byID[s.ID] = s.ID, s
	}
	fr, err := ls.d.db.Query(ctx, `SELECT id, series_id, season_number, episode_numbers, relative_path, size, quality, resolution, source_tag, video_codec, audio_codec, languages, release_group, date_added
		FROM library_episode_files WHERE series_id = ANY($1) ORDER BY series_id, season_number, relative_path`, ids)
	if err != nil {
		return err
	}
	bestRank := map[int64]int{}
	for fr.Next() {
		var id, sid, size int64
		var season int
		var eps []int32
		var rel, q, res, src, vc, ac, grp string
		var langs []string
		var added time.Time
		if err := fr.Scan(&id, &sid, &season, &eps, &rel, &size, &q, &res, &src, &vc, &ac, &langs, &grp, &added); err != nil {
			fr.Close()
			return err
		}
		s := byID[sid]
		rk := qualityRank(fileQuality{Resolution: res, Source: src})
		if r, seen := bestRank[sid]; !seen || rk > r {
			bestRank[sid], s.Quality = rk, q
		}
		if detail {
			if s.FileList == nil {
				s.FileList = []map[string]any{}
			}
			s.FileList = append(s.FileList, map[string]any{"id": id, "seasonNumber": season, "episodeNumbers": nzInt32(eps), "relativePath": rel, "size": size,
				"quality": q, "resolution": res, "source": src, "videoCodec": vc, "audioCodec": ac, "languages": nzStrings(langs), "releaseGroup": grp, "dateAdded": added})
		}
	}
	fr.Close()
	if err := fr.Err(); err != nil {
		return err
	}
	if !detail {
		return nil
	}
	s := rows[0]
	s.FileList = nonNilMaps(s.FileList)
	s.SeasonList, s.EpisodeList = []map[string]any{}, []map[string]any{}
	sr, err := ls.d.db.Query(ctx, `SELECT s.season_number, s.monitored, COALESCE(c.total,0), COALESCE(c.files,0), COALESCE(c.eps,0), COALESCE(z.sz,0), c.next, c.prev
		FROM library_seasons s
		LEFT JOIN (SELECT e.season_number, count(*) total, count(*) FILTER (WHERE has) files,
		    count(*) FILTER (WHERE (e.monitored AND e.air_date IS NOT NULL AND e.air_date <= current_date) OR has) eps,
		    min(e.air_date) FILTER (WHERE e.air_date >= current_date) next, max(e.air_date) FILTER (WHERE e.air_date < current_date) prev
		  FROM (SELECT e.*, `+hasFileSQL+` AS has FROM library_episodes e WHERE e.series_id=$1) e GROUP BY e.season_number) c ON c.season_number = s.season_number
		LEFT JOIN (SELECT season_number, sum(size) sz FROM library_episode_files WHERE series_id=$1 GROUP BY season_number) z ON z.season_number = s.season_number
		WHERE s.series_id=$1 ORDER BY s.season_number`, s.ID)
	if err != nil {
		return err
	}
	for sr.Next() {
		var n int
		var mon bool
		var total, files, eps, sz int64
		var next, prev *time.Time
		if err := sr.Scan(&n, &mon, &total, &files, &eps, &sz, &next, &prev); err != nil {
			sr.Close()
			return err
		}
		s.SeasonList = append(s.SeasonList, map[string]any{"seasonNumber": n, "monitored": mon, "totalEpisodeCount": total, "episodeFileCount": files,
			"episodeCount": eps, "sizeOnDisk": sz, "nextAiring": day(next), "previousAiring": day(prev)})
	}
	sr.Close()
	if err := sr.Err(); err != nil {
		return err
	}
	er, err := ls.d.db.Query(ctx, `SELECT e.id, e.season_number, e.episode_number, e.title, e.overview, e.air_date, e.runtime, e.finale, e.monitored,
		f.id, f.quality, f.size, f.relative_path
		FROM library_episodes e LEFT JOIN LATERAL (SELECT f.id, f.quality, f.size, f.relative_path FROM library_episode_files f
		  WHERE f.series_id=e.series_id AND f.season_number=e.season_number AND e.episode_number = ANY(f.episode_numbers) ORDER BY f.id LIMIT 1) f ON true
		WHERE e.series_id=$1 ORDER BY e.season_number, e.episode_number`, s.ID)
	if err != nil {
		return err
	}
	defer er.Close()
	for er.Next() {
		var id int64
		var sn, en, rt int
		var title, ov, fin string
		var air *time.Time
		var mon bool
		var fid, fsz *int64
		var fq, fp *string
		if err := er.Scan(&id, &sn, &en, &title, &ov, &air, &rt, &fin, &mon, &fid, &fq, &fsz, &fp); err != nil {
			return err
		}
		e := map[string]any{"id": id, "seasonNumber": sn, "episodeNumber": en, "title": title, "overview": ov, "airDate": day(air), "runtime": rt,
			"finale": fin, "monitored": mon, "hasFile": fid != nil}
		if fid != nil {
			e["file"] = map[string]any{"id": *fid, "quality": *fq, "size": *fsz, "relativePath": *fp}
		}
		s.EpisodeList = append(s.EpisodeList, e)
	}
	return er.Err()
}

func nzInt32(s []int32) []int32 {
	if s == nil {
		return []int32{}
	}
	return s
}

func nonNilMaps(m []map[string]any) []map[string]any {
	if m == nil {
		return []map[string]any{}
	}
	return m
}

// ---- list ----

// list returns every series: the page sorts, filters and groups them itself, like Sonarr's.
func (ls *librarySeries) list(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ls.d.ensureRequestedSeries(ctx)
	// Optional paging (limit 1-5000, offset): without limit the whole library is returned, as before.
	var limit *int
	offset := 0
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 5000 {
			writeErr(w, http.StatusBadRequest, "limit must be between 1 and 5000.")
			return
		}
		limit = &n
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			writeErr(w, http.StatusBadRequest, "offset must be 0 or more.")
			return
		}
		offset = n
	}
	var total int
	if err := ls.d.db.QueryRow(ctx, `SELECT count(*) FROM library_series`).Scan(&total); err != nil {
		ls.d.dbFail(w, err, "retrieve the series")
		return
	}
	rows, err := ls.d.db.Query(ctx, seriesSelect+` ORDER BY s.sort_title, s.id LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		ls.d.dbFail(w, err, "retrieve the series")
		return
	}
	var list []*seriesRow
	for rows.Next() {
		s, err := scanSeriesRow(rows)
		if err != nil {
			rows.Close()
			ls.d.dbFail(w, err, "retrieve the series")
			return
		}
		list = append(list, &s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		ls.d.dbFail(w, err, "retrieve the series")
		return
	}
	if err := ls.decorate(ctx, list, false); err != nil {
		ls.d.dbFail(w, err, "retrieve the series")
		return
	}
	out := make([]map[string]any, 0, len(list))
	for _, s := range list {
		out = append(out, s.json())
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": out, "total": total})
}

func (ls *librarySeries) loadSeries(ctx context.Context, id int64) (*seriesRow, error) {
	s, err := scanSeriesRow(ls.d.db.QueryRow(ctx, seriesSelect+` WHERE s.id=$1`, id))
	if err != nil {
		return nil, err
	}
	if err := ls.decorate(ctx, []*seriesRow{&s}, true); err != nil {
		return nil, err
	}
	return &s, nil
}

func (ls *librarySeries) writeSeries(w http.ResponseWriter, r *http.Request, id int64, code int) {
	s, err := ls.loadSeries(r.Context(), id)
	if err != nil {
		ls.d.dbFail(w, err, "retrieve the series")
		return
	}
	writeJSON(w, code, s.json())
}

func (ls *librarySeries) exists(w http.ResponseWriter, r *http.Request, id int64) bool {
	var one int
	if err := ls.d.db.QueryRow(r.Context(), `SELECT 1 FROM library_series WHERE id=$1`, id).Scan(&one); err != nil {
		writeErr(w, http.StatusNotFound, "Series not found.")
		return false
	}
	return true
}

func (ls *librarySeries) get(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok || !ls.exists(w, r, id) {
		return
	}
	ls.writeSeries(w, r, id, http.StatusOK)
}

func (ls *librarySeries) lookup(w http.ResponseWriter, r *http.Request) {
	tmdb, err := strconv.ParseInt(r.URL.Query().Get("tmdbId"), 10, 64)
	if err != nil || tmdb <= 0 {
		writeErr(w, http.StatusBadRequest, "tmdbId is required.")
		return
	}
	var id int64
	if err := ls.d.db.QueryRow(r.Context(), `SELECT id FROM library_series WHERE tmdb_id=$1`, tmdb).Scan(&id); err != nil {
		writeErr(w, http.StatusNotFound, "Series not found.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "tmdbId": tmdb})
}

// ---- edit ----

type seriesEdit struct {
	Monitored         *bool     `json:"monitored"`
	MonitorNewSeasons *string   `json:"monitorNewSeasons"`
	SeasonFolder      *bool     `json:"seasonFolder"`
	SeriesType        *string   `json:"seriesType"`
	Language          *string   `json:"language"`
	EpisodeOrder      *string   `json:"episodeOrder"`
	RootFolderID      *int64    `json:"rootFolderId"`
	Path              *string   `json:"path"`
	MoveFiles         bool      `json:"moveFiles"` // move the folder to the new root folder or path
	// QualityProfileID sets the quality profile; 0 clears it.
	QualityProfileID *int64 `json:"qualityProfileId"`
	Tags              *[]string `json:"tags"`
}

var reLangCode = regexp.MustCompile(`^[a-z]{2}(-[A-Z]{2})?$`)

func cleanTags(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, t := range in {
		t = strings.ToLower(strings.TrimSpace(t))
		if t == "" || len(t) > 50 || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// validateEdit checks the parts of an edit that do not depend on the series. It returns a message for a bad request.
func validateEdit(in seriesEdit, roots []rootRow) (bad string, status int) {
	if in.RootFolderID != nil {
		found := false
		for i := range roots {
			if roots[i].ID == *in.RootFolderID {
				found = true
			}
		}
		if !found {
			return "That is not a series root folder.", http.StatusBadRequest
		}
	}
	if in.MonitorNewSeasons != nil && *in.MonitorNewSeasons != "all" && *in.MonitorNewSeasons != "none" {
		return "monitorNewSeasons must be all or none.", http.StatusBadRequest
	}
	if in.SeriesType != nil && *in.SeriesType != "standard" && *in.SeriesType != "daily" && *in.SeriesType != "anime" {
		return "seriesType must be standard, daily or anime.", http.StatusBadRequest
	}
	if in.Language != nil && !reLangCode.MatchString(*in.Language) {
		return "That is not a language code.", http.StatusBadRequest
	}
	if in.EpisodeOrder != nil && *in.EpisodeOrder != "aired" {
		return "Only the aired order is available.", http.StatusBadRequest
	}
	return "", 0
}

// applyEdit validates and writes the changes of one series. It returns a message for a bad request and an error for a failure.
func (ls *librarySeries) applyEdit(ctx context.Context, id int64, in seriesEdit, roots []rootRow) (bad string, status int, err error) {
	if in.MonitorNewSeasons != nil && *in.MonitorNewSeasons != "all" && *in.MonitorNewSeasons != "none" {
		return "monitorNewSeasons must be all or none.", http.StatusBadRequest, nil
	}
	if in.SeriesType != nil && *in.SeriesType != "standard" && *in.SeriesType != "daily" && *in.SeriesType != "anime" {
		return "seriesType must be standard, daily or anime.", http.StatusBadRequest, nil
	}
	if in.Language != nil && !reLangCode.MatchString(*in.Language) {
		return "That is not a language code.", http.StatusBadRequest, nil
	}
	if in.EpisodeOrder != nil && !reOrderID.MatchString(*in.EpisodeOrder) {
		return "episodeOrder must be aired or group:<id> of one of the series' episode groups.", http.StatusBadRequest, nil
	}
	// A new order renumbers the episodes, so it is read from TMDB first: one that cannot be read is not saved.
	var newOrder *seriesMeta
	if in.EpisodeOrder != nil {
		var cur, lang string
		var tmdb int64
		if err := ls.d.db.QueryRow(ctx, `SELECT episode_order, language, tmdb_id FROM library_series WHERE id=$1`, id).Scan(&cur, &lang, &tmdb); err != nil {
			return "", 0, err
		}
		if *in.EpisodeOrder != cur {
			m, err := ls.d.seriesDetailsOrdered(ctx, tmdb, lang, true, true, *in.EpisodeOrder)
			if err != nil {
				ls.d.log.Warn("library: could not read an episode order", "series", id, "order", *in.EpisodeOrder, "err", err)
				return "That episode order could not be read from TMDB.", http.StatusBadGateway, nil
			}
			newOrder = &m
		}
	}
	var wantRoot *rootRow
	if in.RootFolderID != nil {
		for i := range roots {
			if roots[i].ID == *in.RootFolderID {
				wantRoot = &roots[i]
			}
		}
		if wantRoot == nil {
			return "That is not a series root folder.", http.StatusBadRequest, nil
		}
		if in.Path == nil && !in.MoveFiles {
			// Changing only the root must not leave the series' folder outside it.
			var cur *string
			if err := ls.d.db.QueryRow(ctx, `SELECT path FROM library_series WHERE id=$1`, id).Scan(&cur); err == nil && outsideRoot(cur, *wantRoot) {
				return "The series' folder is not inside that root folder. Give a path inside it too.", http.StatusBadRequest, nil
			}
		}
	}
	setPath, newPath := false, (*string)(nil)
	if in.Path != nil {
		setPath = true
		if p := strings.TrimSpace(*in.Path); p != "" {
			root, ok := containingRoot(roots, p)
			if !ok {
				return "The path must be inside a series root folder.", http.StatusBadRequest, nil
			}
			if wantRoot != nil && wantRoot.ID != root.ID {
				return "The path is not inside the chosen root folder.", http.StatusBadRequest, nil
			}
			wantRoot = &root
			c := filepath.Clean(p)
			newPath = &c
		}
	}
	// Move Files: the folder goes to the new root folder or path first; nothing else changes if it cannot
	movedFrom, movedTo := "", ""
	if in.MoveFiles && (wantRoot != nil || setPath) {
		var cur *string
		if err := ls.d.db.QueryRow(ctx, `SELECT path FROM library_series WHERE id=$1`, id).Scan(&cur); err != nil {
			return "", 0, err
		}
		if dest := moveTarget(cur, wantRoot, newPath); dest != "" {
			var taken bool
			if err := ls.d.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM library_series WHERE path=$1 AND id<>$2)`, dest, id).Scan(&taken); err != nil {
				return "", 0, err
			}
			if taken {
				return "Another series already uses this path.", http.StatusConflict, nil
			}
			if msg, code := moveFolder(roots, *cur, dest); msg != "" {
				return msg, code, nil
			}
			movedFrom, movedTo = *cur, dest
			setPath, newPath = true, &dest
			if root, ok := containingRoot(roots, dest); ok {
				wantRoot = &root
			}
		}
	}
	setProfile, profile := in.QualityProfileID != nil, any(nil)
	if setProfile && *in.QualityProfileID > 0 {
		if msg, err := ls.d.checkProfile(ctx, "tv", *in.QualityProfileID); err != nil {
			return "", 0, err
		} else if msg != "" {
			return msg, http.StatusBadRequest, nil
		}
		profile = *in.QualityProfileID
	}
	var tags []string
	if in.Tags != nil {
		tags = cleanTags(*in.Tags)
	}
	var wasMonitored bool
	if err := ls.d.db.QueryRow(ctx, `SELECT monitored FROM library_series WHERE id=$1`, id).Scan(&wasMonitored); err != nil {
		return "", 0, err
	}
	if _, err := ls.d.db.Exec(ctx, `UPDATE library_series SET monitored = COALESCE($2, monitored), monitor_new_seasons = COALESCE($3, monitor_new_seasons),
		season_folder = COALESCE($4, season_folder), series_type = COALESCE($5, series_type), language = COALESCE($6, language),
		episode_order = COALESCE($7, episode_order), tags = CASE WHEN $8::text[] IS NULL THEN tags ELSE $8 END,
		profile_id = CASE WHEN $9 THEN $10::bigint ELSE profile_id END WHERE id=$1`,
		id, in.Monitored, in.MonitorNewSeasons, in.SeasonFolder, in.SeriesType, in.Language, in.EpisodeOrder, nilIfNoTags(in.Tags, tags), setProfile, profile); err != nil {
		return "", 0, err
	}
	if newOrder != nil {
		if err := ls.d.storeEpisodes(ctx, id, *newOrder); err != nil {
			return "", 0, err
		}
		if err := ls.d.scanSeries(ctx, id); err != nil {
			ls.d.log.Warn("library: scan failed", "series", id, "err", err)
		}
	}
	// Only a change of the Monitored switch touches the episodes: saving the dialog with it unchanged leaves them alone.
	if in.Monitored != nil && *in.Monitored != wasMonitored {
		if !*in.Monitored {
			// an unmonitored series has no monitored seasons or episodes
			if _, err := ls.d.db.Exec(ctx, `UPDATE library_episodes SET monitored=false WHERE series_id=$1`, id); err != nil {
				return "", 0, err
			}
			if _, err := ls.d.db.Exec(ctx, `UPDATE library_seasons SET monitored=false WHERE series_id=$1`, id); err != nil {
				return "", 0, err
			}
		} else {
			// Monitoring it again brings back every season but the specials, which Sonarr also leaves out.
			if _, err := ls.d.db.Exec(ctx, `UPDATE library_episodes SET monitored=true WHERE series_id=$1 AND season_number>0`, id); err != nil {
				return "", 0, err
			}
			if _, err := ls.d.db.Exec(ctx, `UPDATE library_seasons SET monitored=true WHERE series_id=$1 AND season_number>0`, id); err != nil {
				return "", 0, err
			}
		}
	}
	if wantRoot != nil || setPath {
		var rid *int64
		if wantRoot != nil {
			rid = &wantRoot.ID
		}
		_, err := ls.d.db.Exec(ctx, `UPDATE library_series SET root_folder_id = COALESCE($2, root_folder_id), path = CASE WHEN $3 THEN $4 ELSE path END WHERE id=$1`,
			id, rid, setPath, newPath)
		if movedFrom != "" && err != nil {
			undoMove(roots, movedFrom, movedTo)
		}
		if isPathTaken(err) {
			return "Another series already uses this path.", http.StatusConflict, nil
		}
		if err != nil {
			return "", 0, err
		}
		if err := ls.d.scanSeries(ctx, id); err != nil {
			ls.d.log.Warn("library: scan failed", "series", id, "err", err)
		}
	}
	return "", 0, nil
}

func nilIfNoTags(in *[]string, tags []string) any {
	if in == nil {
		return nil
	}
	return tags
}

func (ls *librarySeries) update(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok || !ls.exists(w, r, id) {
		return
	}
	var in seriesEdit
	if !decode(w, r, &in) {
		return
	}
	ctx := r.Context()
	roots, err := ls.d.tvRoots(ctx)
	if err != nil {
		ls.d.dbFail(w, err, "update the series")
		return
	}
	bad, code, err := ls.applyEdit(ctx, id, in, roots)
	if err != nil {
		ls.d.dbFail(w, err, "update the series")
		return
	}
	if bad != "" {
		writeErr(w, code, bad)
		return
	}
	ls.writeSeries(w, r, id, http.StatusOK)
}

// editor is Sonarr's Select Series bar: the same edit for many series, and tags that are added, removed or replaced.
// maxSeriesIDs is how many series one bulk request may name: the ids have to fit the 16 KB JSON body. The page sends
// a bigger selection in several requests.
const maxSeriesIDs = 2000

func (ls *librarySeries) editor(w http.ResponseWriter, r *http.Request) {
	var in struct {
		SeriesIDs []int64 `json:"seriesIds"`
		seriesEdit
		ApplyTags string `json:"applyTags"` // add, remove or replace (the default)
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.SeriesIDs) == 0 || len(in.SeriesIDs) > maxSeriesIDs {
		writeErr(w, http.StatusBadRequest, "Choose between 1 and "+strconv.Itoa(maxSeriesIDs)+" series.")
		return
	}
	if in.ApplyTags != "" && in.ApplyTags != "add" && in.ApplyTags != "remove" && in.ApplyTags != "replace" {
		writeErr(w, http.StatusBadRequest, "applyTags must be add, remove or replace.")
		return
	}
	ctx := r.Context()
	roots, err := ls.d.tvRoots(ctx)
	if err != nil {
		ls.d.dbFail(w, err, "update the series")
		return
	}
	var given []string
	if in.Tags != nil {
		given = cleanTags(*in.Tags)
	}
	// Everything that can be wrong is checked before the first series changes, so a bad request changes none.
	probe := in.seriesEdit
	probe.Path = nil
	if bad, code := validateEdit(probe, roots); bad != "" {
		writeErr(w, code, bad)
		return
	}
	known := map[int64]bool{}
	outside := 0
	if rows, err := ls.d.db.Query(ctx, `SELECT id, path FROM library_series WHERE id = ANY($1)`, in.SeriesIDs); err == nil {
		for rows.Next() {
			var id int64
			var p *string
			if rows.Scan(&id, &p) == nil {
				known[id] = true
				if in.RootFolderID != nil {
					for _, rt := range roots {
						if rt.ID == *in.RootFolderID && outsideRoot(p, rt) {
							outside++
						}
					}
				}
			}
		}
		rows.Close()
	} else {
		ls.d.dbFail(w, err, "update the series")
		return
	}
	if outside > 0 && !in.MoveFiles {
		writeErr(w, http.StatusBadRequest, strconv.Itoa(outside)+" of the series have a folder outside that root folder. Nothing was changed.")
		return
	}
	updated := 0
	for _, id := range in.SeriesIDs {
		if !known[id] {
			continue
		}
		edit := in.seriesEdit
		edit.Path = nil // one path cannot belong to many series
		if in.Tags != nil && (in.ApplyTags == "add" || in.ApplyTags == "remove") {
			var cur []string
			if err := ls.d.db.QueryRow(ctx, `SELECT tags FROM library_series WHERE id=$1`, id).Scan(&cur); err != nil {
				continue
			}
			var merged []string
			if in.ApplyTags == "add" {
				merged = append(cur, given...)
			} else {
				drop := map[string]bool{}
				for _, t := range given {
					drop[t] = true
				}
				for _, t := range cur {
					if !drop[t] {
						merged = append(merged, t)
					}
				}
			}
			edit.Tags = &merged
		}
		bad, code, err := ls.applyEdit(ctx, id, edit, roots)
		if err != nil {
			ls.d.dbFail(w, err, "update the series")
			return
		}
		if bad != "" {
			writeErr(w, code, bad)
			return
		}
		updated++
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": updated})
}

// monitoring is Sonarr's "Episode Monitoring" dialog.
func (ls *librarySeries) monitoring(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok || !ls.exists(w, r, id) {
		return
	}
	var in struct {
		Monitor string `json:"monitor"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Monitor != "noChange" {
		if !monitorModes[in.Monitor] {
			writeErr(w, http.StatusBadRequest, "That is not a monitoring option.")
			return
		}
		if err := ls.d.applyMonitoring(r.Context(), id, in.Monitor); err != nil {
			ls.d.dbFail(w, err, "update the monitoring")
			return
		}
	}
	ls.writeSeries(w, r, id, http.StatusOK)
}

func (ls *librarySeries) monitorEpisodes(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok || !ls.exists(w, r, id) {
		return
	}
	var in struct {
		EpisodeIDs []int64 `json:"episodeIds"`
		Monitored  bool    `json:"monitored"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.EpisodeIDs) == 0 {
		writeErr(w, http.StatusBadRequest, "Choose at least one episode.")
		return
	}
	ctx := r.Context()
	if _, err := ls.d.db.Exec(ctx, `UPDATE library_episodes SET monitored=$3 WHERE series_id=$1 AND id = ANY($2)`, id, in.EpisodeIDs, in.Monitored); err != nil {
		ls.d.dbFail(w, err, "update the episodes")
		return
	}
	if err := ls.syncSeasonFlags(ctx, id); err != nil {
		ls.d.dbFail(w, err, "update the episodes")
		return
	}
	ls.writeSeries(w, r, id, http.StatusOK)
}

func (ls *librarySeries) monitorSeason(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	// Season 0 is Specials, so this is not pathInt (which wants a number above zero).
	season, serr := strconv.Atoi(r.PathValue("season"))
	if !ok || serr != nil || season < 0 || season > 999 || !ls.exists(w, r, id) {
		if ok && (serr != nil || season < 0 || season > 999) {
			writeErr(w, http.StatusNotFound, "not found")
		}
		return
	}
	var in struct {
		Monitored bool `json:"monitored"`
	}
	if !decode(w, r, &in) {
		return
	}
	ctx := r.Context()
	var have bool
	if err := ls.d.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM library_seasons WHERE series_id=$1 AND season_number=$2)`, id, season).Scan(&have); err != nil {
		ls.d.dbFail(w, err, "update the season")
		return
	}
	if !have {
		writeErr(w, http.StatusNotFound, "Season not found.")
		return
	}
	if _, err := ls.d.db.Exec(ctx, `UPDATE library_episodes SET monitored=$3 WHERE series_id=$1 AND season_number=$2`, id, season, in.Monitored); err != nil {
		ls.d.dbFail(w, err, "update the season")
		return
	}
	if _, err := ls.d.db.Exec(ctx, `UPDATE library_seasons SET monitored=$3 WHERE series_id=$1 AND season_number=$2`, id, season, in.Monitored); err != nil {
		ls.d.dbFail(w, err, "update the season")
		return
	}
	if in.Monitored {
		if _, err := ls.d.db.Exec(ctx, `UPDATE library_series SET monitored=true WHERE id=$1`, id); err != nil {
			ls.d.dbFail(w, err, "update the season")
			return
		}
	}
	ls.writeSeries(w, r, id, http.StatusOK)
}

// syncSeasonFlags makes a season monitored when any of its episodes is.
func (ls *librarySeries) syncSeasonFlags(ctx context.Context, id int64) error {
	_, err := ls.d.db.Exec(ctx, `UPDATE library_seasons s SET monitored = EXISTS(SELECT 1 FROM library_episodes e WHERE e.series_id=s.series_id AND e.season_number=s.season_number AND e.monitored) WHERE s.series_id=$1`, id)
	return err
}

// ---- delete ----

// deleteSeries removes a series from the library, and with deleteFiles its folder. Only the library row goes
// otherwise; requests are left as they are. msg is set for a refusal.
func (ls *librarySeries) deleteSeries(ctx context.Context, id int64, deleteFiles bool) (msg string, code int, err error) {
	var path *string
	if err := ls.d.db.QueryRow(ctx, `SELECT path FROM library_series WHERE id=$1`, id).Scan(&path); err != nil {
		return "Series not found.", http.StatusNotFound, nil
	}
	if deleteFiles && path != nil {
		roots, err := ls.d.tvRoots(ctx)
		if err != nil {
			return "", 0, err
		}
		real, _, err := safeDirIn(roots, *path)
		switch {
		case err == nil:
			// Never take another series' folder with this one's.
			var nested bool
			if err := ls.d.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM library_series WHERE id<>$1 AND path IS NOT NULL AND (path = $2 OR starts_with(path, $3)))`,
				id, *path, strings.TrimRight(*path, `/\`)+string(filepath.Separator)).Scan(&nested); err != nil {
				return "", 0, err
			}
			if nested {
				return "Another series lives inside this folder.", http.StatusConflict, nil
			}
			if err := os.RemoveAll(real); err != nil {
				ls.d.log.Warn("library: could not remove a series folder", "series", id, "err", err)
				return "Unable to remove the series' folder.", http.StatusInternalServerError, nil
			}
		case os.IsNotExist(err):
			// already gone
		default:
			return "The series' folder is not inside a series root folder, so its files were not removed.", http.StatusBadRequest, nil
		}
	}
	// A series that a request put here must not come back at the next list, refresh or start.
	if _, err := ls.d.db.Exec(ctx, `INSERT INTO library_series_dismissed(tmdb_id) SELECT tmdb_id FROM library_series WHERE id=$1
		ON CONFLICT (tmdb_id) DO UPDATE SET dismissed_at=now()`, id); err != nil {
		return "", 0, err
	}
	_, err = ls.d.db.Exec(ctx, `DELETE FROM library_series WHERE id=$1`, id)
	return "", 0, err
}

func (ls *librarySeries) remove(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	msg, code, err := ls.deleteSeries(r.Context(), id, r.URL.Query().Get("deleteFiles") == "true")
	if err != nil {
		ls.d.dbFail(w, err, "remove the series")
		return
	}
	if msg != "" {
		writeErr(w, code, msg)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (ls *librarySeries) editorDelete(w http.ResponseWriter, r *http.Request) {
	var in struct {
		SeriesIDs   []int64 `json:"seriesIds"`
		DeleteFiles bool    `json:"deleteFiles"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.SeriesIDs) == 0 || len(in.SeriesIDs) > maxSeriesIDs {
		writeErr(w, http.StatusBadRequest, "Choose between 1 and "+strconv.Itoa(maxSeriesIDs)+" series.")
		return
	}
	removed := 0
	var failed []string
	for _, id := range in.SeriesIDs {
		msg, _, err := ls.deleteSeries(r.Context(), id, in.DeleteFiles)
		if err != nil {
			ls.d.dbFail(w, err, "remove the series")
			return
		}
		if msg != "" {
			failed = append(failed, msg)
			continue
		}
		removed++
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": removed, "errors": failed})
}

// ---- refresh ----

// refreshSeries re-reads the series' metadata and episodes from TMDB (when it can) and rescans its folder.
func (ls *librarySeries) refreshSeries(ctx context.Context, id, tmdb int64, lang string) (metaErr, scanErr error) {
	var order string
	if err := ls.d.db.QueryRow(ctx, `SELECT episode_order FROM library_series WHERE id=$1`, id).Scan(&order); err != nil {
		order = "aired"
	}
	if m, err := ls.d.seriesDetailsOrdered(ctx, tmdb, lang, true, true, order); err != nil {
		metaErr = err
	} else if err := ls.d.updateSeriesMeta(ctx, id, m); err != nil {
		metaErr = err
	} else if err := ls.d.storeEpisodes(ctx, id, m); err != nil {
		metaErr = err
	}
	scanErr = ls.d.scanSeries(ctx, id)
	return
}

func (ls *librarySeries) refreshOne(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	var tmdb int64
	var lang string
	if err := ls.d.db.QueryRow(r.Context(), `SELECT tmdb_id, language FROM library_series WHERE id=$1`, id).Scan(&tmdb, &lang); err != nil {
		writeErr(w, http.StatusNotFound, "Series not found.")
		return
	}
	metaErr, scanErr := ls.refreshSeries(r.Context(), id, tmdb, lang)
	if scanErr != nil {
		ls.d.log.Warn("library: scan failed", "series", id, "err", scanErr)
		writeErr(w, http.StatusInternalServerError, "Unable to scan the series' folder.")
		return
	}
	if metaErr != nil {
		ls.d.fail(w, metaErr, "the title")
		return
	}
	ls.writeSeries(w, r, id, http.StatusOK)
}

func (ls *librarySeries) refreshStatus(w http.ResponseWriter, r *http.Request) {
	ls.mu.Lock()
	s := ls.refresh
	ls.mu.Unlock()
	writeJSON(w, http.StatusOK, s)
}

// refreshAll starts a refresh of every series in the background; asking again while one runs changes nothing.
func (ls *librarySeries) refreshAll(w http.ResponseWriter, r *http.Request) {
	ls.d.ensureRequestedSeries(r.Context())
	ls.mu.Lock()
	if ls.refresh.Running {
		s := ls.refresh
		ls.mu.Unlock()
		writeJSON(w, http.StatusAccepted, s)
		return
	}
	now := time.Now()
	ls.refresh = refreshState{Running: true, StartedAt: &now}
	s := ls.refresh
	ls.mu.Unlock()
	go ls.runRefresh()
	writeJSON(w, http.StatusAccepted, s)
}

func (ls *librarySeries) runRefresh() {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Hour)
	defer cancel()
	defer func() {
		now := time.Now()
		ls.mu.Lock()
		ls.refresh.Running, ls.refresh.FinishedAt = false, &now
		ls.mu.Unlock()
	}()
	rows, err := ls.d.db.Query(ctx, `SELECT id, tmdb_id, language FROM library_series ORDER BY id`)
	if err != nil {
		ls.d.log.Warn("library: series refresh failed", "err", err)
		ls.mu.Lock()
		ls.refresh.Errors++
		ls.mu.Unlock()
		return
	}
	type item struct {
		id, tmdb int64
		lang     string
	}
	var items []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.id, &it.tmdb, &it.lang) == nil {
			items = append(items, it)
		}
	}
	rows.Close()
	ls.mu.Lock()
	ls.refresh.Total = len(items)
	ls.mu.Unlock()
	sem := make(chan struct{}, 3)
	var wg sync.WaitGroup
	for _, it := range items {
		sem <- struct{}{}
		wg.Add(1)
		go func(it item) {
			defer func() { <-sem; wg.Done() }()
			metaErr, scanErr := ls.refreshSeries(ctx, it.id, it.tmdb, it.lang)
			ls.mu.Lock()
			ls.refresh.Done++
			if metaErr != nil || scanErr != nil {
				ls.refresh.Errors++
			}
			ls.mu.Unlock()
		}(it)
	}
	wg.Wait()
}

// ---- requests and root folders ----

// maxSeriesPickup bounds the TMDB reads one ensureRequestedSeries call makes (each series reads all its seasons).
const maxSeriesPickup = 8

// ensureRequestedSeries puts every approved or completed series request into the library as a monitored entry
// without files (source 'request'), once per TMDB id. It goes to the first tv root folder when there is one, with
// no path: nothing is created on disk, and scanSeries adopts "<root>/Title (Year)" if it appears. Requests stay in
// Castrarium's database only; nothing is sent to a Sonarr.
func (d *discoverAPI) ensureRequestedSeries(ctx context.Context) {
	if d == nil || d.db == nil || d.tm == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	rows, err := d.db.Query(ctx, `SELECT DISTINCT r.tmdb_id FROM media_requests r
		WHERE r.media_type='tv' AND r.status IN (2,5) AND NOT EXISTS (SELECT 1 FROM library_series s WHERE s.tmdb_id = r.tmdb_id)
		AND NOT EXISTS (SELECT 1 FROM library_series_dismissed x WHERE x.tmdb_id = r.tmdb_id
			AND NOT EXISTS (SELECT 1 FROM media_requests q WHERE q.media_type='tv' AND q.tmdb_id = r.tmdb_id AND q.status IN (2,5) AND q.updated_at > x.dismissed_at))
		ORDER BY r.tmdb_id LIMIT $1`, maxSeriesPickup)
	if err != nil {
		d.log.Warn("library: series request pickup failed", "err", err)
		return
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	var rootID *int64
	if len(ids) > 0 {
		var rid int64
		if err := d.db.QueryRow(ctx, `SELECT id FROM root_folders WHERE media_type='tv' ORDER BY id LIMIT 1`).Scan(&rid); err == nil {
			rootID = &rid
		}
	}
	d.fillMissingEpisodes(ctx, maxSeriesPickup)
	for _, id := range ids {
		m, err := d.seriesDetails(ctx, id, "en", true, false)
		if err != nil {
			d.log.Warn("library: could not read a requested series from TMDB", "tmdbId", id, "err", err)
			continue
		}
		sid, created, err := d.insertSeries(ctx, m, "request", rootID, nil, true, "en")
		if err != nil || !created {
			if err != nil {
				d.log.Warn("library: could not add a requested series", "tmdbId", id, "err", err)
			}
			continue
		}
		if err := d.storeEpisodes(ctx, sid, m); err != nil {
			d.log.Warn("library: could not store the episodes of a requested series", "tmdbId", id, "err", err)
			continue
		}
		d.copyRequestProfile(ctx, "library_series", "tv", id, sid)
		if err := d.monitorRequestedSeasons(ctx, sid, id); err != nil {
			d.log.Warn("library: could not apply the requested seasons", "tmdbId", id, "err", err)
		}
		if d.added != nil {
			go d.added("tv", sid)
		}
	}
}

// monitorRequestedSeasons makes a series that was just added from requests monitor the seasons that were asked for
// (all the approved and completed requests together) and no others. A request that names no seasons, or a movie-style
// request, asks for everything, which is how the series was stored before.
func (d *discoverAPI) monitorRequestedSeasons(ctx context.Context, seriesID, tmdbID int64) error {
	rows, err := d.db.Query(ctx, `SELECT seasons FROM media_requests WHERE media_type='tv' AND tmdb_id=$1 AND status IN (2,5)`, tmdbID)
	if err != nil {
		return err
	}
	want := map[int32]bool{}
	all := false
	for rows.Next() {
		var s []int32
		if err := rows.Scan(&s); err != nil {
			rows.Close()
			return err
		}
		if len(s) == 0 {
			all = true
		}
		for _, n := range s {
			want[n] = true
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil || all || len(want) == 0 {
		return err
	}
	seasons := make([]int32, 0, len(want))
	for n := range want {
		seasons = append(seasons, n)
	}
	tx, err := d.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `UPDATE library_seasons SET monitored = (season_number = ANY($2)) WHERE series_id=$1`, seriesID, seasons); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE library_episodes e SET monitored = COALESCE((SELECT s.monitored FROM library_seasons s WHERE s.series_id=e.series_id AND s.season_number=e.season_number), false) WHERE e.series_id=$1`, seriesID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// fillMissingEpisodes reads the episodes of series that have none (a TMDB read that failed when the series was added),
// at most limit of them per call.
func (d *discoverAPI) fillMissingEpisodes(ctx context.Context, limit int) {
	rows, err := d.db.Query(ctx, `SELECT s.id, s.tmdb_id, s.language FROM library_series s
		WHERE NOT EXISTS (SELECT 1 FROM library_episodes e WHERE e.series_id = s.id) ORDER BY s.id LIMIT $1`, limit)
	if err != nil {
		return
	}
	type row struct {
		id, tmdbID int64
		lang       string
	}
	var todo []row
	for rows.Next() {
		var x row
		if rows.Scan(&x.id, &x.tmdbID, &x.lang) == nil {
			todo = append(todo, x)
		}
	}
	rows.Close()
	for _, x := range todo {
		m, err := d.seriesDetails(ctx, x.tmdbID, x.lang, true, false)
		if err != nil {
			d.log.Warn("library: could not read the episodes of a series", "series", x.id, "err", err)
			continue
		}
		if err := d.storeEpisodes(ctx, x.id, m); err != nil {
			d.log.Warn("library: could not store the episodes of a series", "series", x.id, "err", err)
		}
	}
}

// seriesLibraryUsesRootPath reports whether a library series belongs to the root folder at path.
func (d *discoverAPI) seriesLibraryUsesRootPath(ctx context.Context, path string) (bool, error) {
	var used bool
	err := d.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM library_series s JOIN root_folders rf ON rf.id = s.root_folder_id WHERE rf.path = $1)`, path).Scan(&used)
	return used, err
}

// editorMonitoring is Episode Monitoring for many series in one request: {seriesIds, monitor}.
func (ls *librarySeries) editorMonitoring(w http.ResponseWriter, r *http.Request) {
	var in struct {
		SeriesIDs []int64 `json:"seriesIds"`
		Monitor   string  `json:"monitor"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.SeriesIDs) == 0 || len(in.SeriesIDs) > maxSeriesIDs {
		writeErr(w, http.StatusBadRequest, "Choose between 1 and "+strconv.Itoa(maxSeriesIDs)+" series.")
		return
	}
	if in.Monitor != "noChange" && !monitorModes[in.Monitor] {
		writeErr(w, http.StatusBadRequest, "That is not a monitoring option.")
		return
	}
	ctx := r.Context()
	rows, err := ls.d.db.Query(ctx, `SELECT id FROM library_series WHERE id = ANY($1)`, in.SeriesIDs)
	if err != nil {
		ls.d.dbFail(w, err, "update the monitoring")
		return
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			ls.d.dbFail(w, err, "update the monitoring")
			return
		}
		ids = append(ids, id)
	}
	rows.Close()
	updated := 0
	if in.Monitor != "noChange" {
		for _, id := range ids {
			if err := ls.d.applyMonitoring(ctx, id, in.Monitor); err != nil {
				ls.d.dbFail(w, err, "update the monitoring")
				return
			}
			updated++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": updated})
}

// monitorSeasonsOfRequest is what a request approved later does to a series that is already in the library: the seasons
// it asks for (every season when it names none) become monitored, with their episodes. It only adds, so seasons the
// user chose to stop monitoring, and are not in this request, stay as they are. A series that is not in the library
// yet is left to ensureRequestedSeries.
func (d *discoverAPI) monitorSeasonsOfRequest(ctx context.Context, requestID int64) error {
	var tmdbID int64
	var seasons []int32
	if err := d.db.QueryRow(ctx, `SELECT tmdb_id, seasons FROM media_requests WHERE id=$1 AND media_type='tv'`, requestID).Scan(&tmdbID, &seasons); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	if seasons == nil {
		seasons = []int32{}
	}
	tx, err := d.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `UPDATE library_seasons se SET monitored = true
		WHERE se.series_id IN (SELECT id FROM library_series WHERE tmdb_id=$1)
		AND (cardinality($2::int[]) = 0 OR se.season_number = ANY($2))`, tmdbID, seasons); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE library_episodes e SET monitored = true
		WHERE e.series_id IN (SELECT id FROM library_series WHERE tmdb_id=$1)
		AND (cardinality($2::int[]) = 0 OR e.season_number = ANY($2))
		AND EXISTS (SELECT 1 FROM library_seasons s WHERE s.series_id=e.series_id AND s.season_number=e.season_number AND s.monitored)`, tmdbID, seasons); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// seasonsOfRequest runs monitorSeasonsOfRequest for a request that was just approved; a failure is logged, not shown,
// because the request itself is already saved.
func (d *discoverAPI) seasonsOfRequest(ctx context.Context, requestID int64) {
	if err := d.monitorSeasonsOfRequest(ctx, requestID); err != nil {
		d.log.Warn("library: could not monitor the seasons of an approved request", "request", requestID, "err", err)
	}
}

// neighbors answers the series before and after one in the library's order (sort title, then id), which is what the
// arrows of a series page go to. It reads two rows, not the library.
func (ls *librarySeries) neighbors(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok || !ls.exists(w, r, id) {
		return
	}
	ctx := r.Context()
	one := func(q string) any {
		var nid int64
		var title string
		if err := ls.d.db.QueryRow(ctx, q, id).Scan(&nid, &title); err != nil {
			return nil
		}
		return map[string]any{"id": nid, "title": title}
	}
	const cur = `(SELECT sort_title FROM library_series WHERE id=$1)`
	writeJSON(w, http.StatusOK, map[string]any{
		"previous": one(`SELECT id, title FROM library_series WHERE (sort_title, id) < (` + cur + `, $1) ORDER BY sort_title DESC, id DESC LIMIT 1`),
		"next":     one(`SELECT id, title FROM library_series WHERE (sort_title, id) > (` + cur + `, $1) ORDER BY sort_title, id LIMIT 1`),
	})
}
