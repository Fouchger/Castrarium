package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"castrarium/internal/auth"
	"castrarium/internal/store"
)

// libraryRoutes registers the routes that read and write Castrarium's own data about titles: requests,
// issues, the watchlist and the blocklist. They follow Seerr's /request, /issue, /watchlist and /blocklist.
func (d *discoverAPI) libraryRoutes(mux *http.ServeMux) {
	h := func(f http.HandlerFunc, perms ...auth.Permission) http.Handler { return need(f, perms...) }
	mux.Handle("GET /api/v1/user/{id}/quota", h(d.getUserQuota))
	mux.Handle("POST /api/v1/request", h(d.createRequest))
	mux.Handle("GET /api/v1/request", h(d.listRequests))
	mux.Handle("GET /api/v1/request/count", h(d.requestCount))
	mux.Handle("GET /api/v1/request/{id}", h(d.getRequest))
	mux.Handle("POST /api/v1/request/{id}/approve", h(d.setRequestStatus(reqApproved), auth.ManageRequests))
	mux.Handle("POST /api/v1/request/{id}/decline", h(d.setRequestStatus(reqDeclined), auth.ManageRequests))
	mux.Handle("PUT /api/v1/request/{id}", h(d.updateRequest))
	mux.Handle("POST /api/v1/request/{id}/retry", h(d.retryRequest, auth.ManageRequests))
	mux.Handle("DELETE /api/v1/request/{id}", h(d.deleteRequest))

	mux.Handle("DELETE /api/v1/media/{tmdbId}", h(d.clearMedia, auth.ManageRequests))
	mux.Handle("POST /api/v1/media/{tmdbId}/available", h(d.markAvailable, auth.ManageRequests))

	mux.Handle("POST /api/v1/issue", h(d.createIssue))
	mux.Handle("GET /api/v1/issue", h(d.listIssues))
	mux.Handle("GET /api/v1/issue/count", h(d.issueCount))
	mux.Handle("GET /api/v1/issue/{id}", h(d.getIssue))
	mux.Handle("POST /api/v1/issue/{id}/comment", h(d.commentIssue))
	mux.Handle("POST /api/v1/issue/{id}/{status}", h(d.setIssueStatus))
	mux.Handle("DELETE /api/v1/issue/{id}", h(d.deleteIssue))

	mux.Handle("POST /api/v1/watchlist", h(d.addWatchlist))
	mux.Handle("DELETE /api/v1/watchlist/{tmdbId}", h(d.removeWatchlist))
	mux.Handle("GET /api/v1/user/{id}/watchlist", h(d.userWatchlist))
	mux.Handle("GET /api/v1/blocklist", h(d.listBlocklist))
	mux.Handle("POST /api/v1/blocklist", h(d.addBlocklist, auth.ManageBlocklist))
	mux.Handle("DELETE /api/v1/blocklist/{tmdbId}", h(d.removeBlocklist, auth.ManageBlocklist))

	mux.Handle("GET /api/v1/movie/{id}/ratingscombined", h(d.movieRatings))
	mux.Handle("GET /api/v1/tv/{id}/ratings", h(d.tvRatings))
}

// ---- shared helpers ----

func pathInt(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	n, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || n <= 0 {
		writeErr(w, http.StatusNotFound, "not found")
		return 0, false
	}
	return n, true
}

// paging reads take and skip with Seerr's defaults.
func paging(q url.Values, def int) (take, skip int) {
	take, _ = strconv.Atoi(q.Get("take"))
	skip, _ = strconv.Atoi(q.Get("skip"))
	if take < 1 || take > 100 {
		take = def
	}
	if skip < 0 {
		skip = 0
	}
	return
}

func pageInfo(take, skip int, total int64) map[string]int64 {
	pages := (total + int64(take) - 1) / int64(take)
	return map[string]int64{"pages": pages, "pageSize": int64(take), "results": total, "page": int64(skip/take) + 1}
}

func (d *discoverAPI) dbFail(w http.ResponseWriter, err error, what string) {
	d.log.Warn("database request failed", "what", what, "err", err)
	writeErr(w, http.StatusInternalServerError, "Unable to "+what+".")
}

func validKind(s string) bool { return s == "movie" || s == "tv" }

// ---- creating requests ----

type createReq struct {
	MediaType string          `json:"mediaType"`
	MediaID   int64           `json:"mediaId"`
	TVDBID    int64           `json:"tvdbId"`
	Seasons   json.RawMessage `json:"seasons"`
	Is4K      bool            `json:"is4k"`
	// IgnoreQuota asks for the request not to count against the limit; only someone who manages requests may.
	IgnoreQuota bool `json:"ignoreQuota"`
	// ProfileID is the quality profile asked for (advanced requesters only); none means the kind's default.
	ProfileID int64 `json:"profileId"`
}

// parseSeasons reads "all" or a list of numbers. all is true for "all".
func parseSeasons(raw json.RawMessage) (list []int, all bool, ok bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, false, true
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return nil, s == "all", s == "all"
	}
	if json.Unmarshal(raw, &list) != nil {
		return nil, false, false
	}
	return list, false, true
}

func (d *discoverAPI) createRequest(w http.ResponseWriter, r *http.Request) {
	who := identityOf(r).User
	var in createReq
	if !decode(w, r, &in) {
		return
	}
	if !validKind(in.MediaType) || in.MediaID <= 0 {
		writeErr(w, http.StatusBadRequest, "Invalid media type or id.")
		return
	}
	if in.Is4K {
		writeErr(w, http.StatusBadRequest, "4K requests are not supported.")
		return
	}
	// Seerr: REQUEST, or the movie/series permission, lets a user request that kind.
	typePerm, autoPerm := auth.RequestMovie, auth.AutoApproveMovie
	if in.MediaType == "tv" {
		typePerm, autoPerm = auth.RequestTV, auth.AutoApproveTV
	}
	if !auth.HasAny(who.Permissions, auth.Request, typePerm) {
		writeErr(w, http.StatusForbidden, "You do not have permission to make requests of this type.")
		return
	}
	// Request limit (Seerr): someone who manages requests may ask for a request not to count, but only where a limit applies.
	quota, err := d.userQuota(r.Context(), who.ID)
	if err != nil {
		d.dbFail(w, err, "check the request limit")
		return
	}
	limitNow := quota.Movie
	if in.MediaType == "tv" {
		limitNow = quota.TV
	}
	canBypass := auth.HasAny(who.Permissions, auth.ManageRequests)
	ignoreQuota := in.IgnoreQuota && canBypass && limitNow.Limit > 0
	if !ignoreQuota {
		if in.IgnoreQuota && !canBypass {
			writeErr(w, http.StatusForbidden, "You do not have permission to bypass user quota limits.")
			return
		}
		if limitNow.Restricted {
			if in.MediaType == "tv" {
				writeErr(w, http.StatusForbidden, "Series Quota exceeded.")
			} else {
				writeErr(w, http.StatusForbidden, "Movie Quota exceeded.")
			}
			return
		}
	}
	if in.ProfileID > 0 && !canChooseProfile(who.Permissions) {
		writeErr(w, http.StatusForbidden, "You do not have permission to modify the request profile.")
		return
	}
	profile, found, err := d.profileFor(r.Context(), in.MediaType, in.ProfileID)
	if err != nil {
		d.dbFail(w, err, "check the quality profile")
		return
	}
	if !found {
		writeErr(w, http.StatusBadRequest, "That quality profile does not exist for this kind of request.")
		return
	}
	id := strconv.FormatInt(in.MediaID, 10)
	b, err := d.fetch(r.Context(), "/"+in.MediaType+"/"+id, url.Values{"language": {"en"}}, tmdbStaticTTL)
	if err != nil {
		d.fail(w, err, "the title")
		return
	}
	var seasons []int32
	if in.MediaType == "tv" {
		var tv struct {
			Seasons []struct {
				N int `json:"season_number"`
			} `json:"seasons"`
		}
		_ = json.Unmarshal(b, &tv)
		partial, special := d.requestPrefs(r.Context())
		valid := map[int]bool{}
		for _, s := range tv.Seasons {
			if s.N > 0 || (s.N == 0 && special) {
				valid[s.N] = true
			}
		}
		list, all, ok := parseSeasons(in.Seasons)
		if !ok {
			writeErr(w, http.StatusBadRequest, "Invalid seasons.")
			return
		}
		if all || !partial { // without partial requests the whole series is requested, whatever was sent
			list = list[:0]
			for n := range valid {
				list = append(list, n)
			}
		}
		if len(list) == 0 {
			writeErr(w, http.StatusBadRequest, "No seasons selected.")
			return
		}
		seen := map[int]bool{}
		for _, n := range list {
			if !valid[n] {
				writeErr(w, http.StatusBadRequest, "Invalid seasons.")
				return
			}
			if !seen[n] {
				seen[n] = true
				seasons = append(seasons, int32(n))
			}
		}
		sort.Slice(seasons, func(i, j int) bool { return seasons[i] < seasons[j] })
	}

	status := reqPending
	if auth.HasAny(who.Permissions, auth.AutoApprove, autoPerm) {
		status = reqApproved
	}
	ctx := r.Context()
	tx, err := d.db.Begin(ctx)
	if err != nil {
		d.dbFail(w, err, "create the request")
		return
	}
	defer tx.Rollback(ctx)
	// One writer per title at a time, so two clicks cannot both pass the duplicate check.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, in.MediaType+":"+id); err != nil {
		d.dbFail(w, err, "create the request")
		return
	}
	var blocked, have bool
	// A series that holds only some of its seasons can still be requested (for the others).
	if in.MediaType == "tv" {
		d.ensureSeasonTotals(ctx, []int64{in.MediaID})
	}
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM media_blocklist WHERE media_type=$1 AND tmdb_id=$2),
		(EXISTS(SELECT 1 FROM media_items WHERE media_type=$1 AND tmdb_id=$2) AND NOT ($1 = 'tv' AND `+seasonPartialSQL("$2")+`)) OR ($1 = 'movie' AND EXISTS(SELECT 1 FROM media_overrides WHERE media_type=$1 AND tmdb_id=$2))
		OR ($1 = 'movie' AND EXISTS(SELECT 1 FROM library_movies lm JOIN library_movie_files lf ON lf.movie_id = lm.id WHERE lm.tmdb_id=$2))`, in.MediaType, in.MediaID).Scan(&blocked, &have); err != nil {
		d.dbFail(w, err, "create the request")
		return
	}
	if blocked {
		writeErr(w, http.StatusPreconditionFailed, "This title is blocklisted.")
		return
	}
	if have {
		writeErr(w, http.StatusConflict, "This title is already available.")
		return
	}
	if in.MediaType == "movie" {
		var dup bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM media_requests WHERE media_type='movie' AND tmdb_id=$1 AND status IN (1,2))`, in.MediaID).Scan(&dup); err != nil {
			d.dbFail(w, err, "create the request")
			return
		}
		if dup {
			writeErr(w, http.StatusConflict, "Request for this media already exists.")
			return
		}
	} else {
		rows, err := tx.Query(ctx, `SELECT seasons FROM media_requests WHERE media_type='tv' AND tmdb_id=$1 AND status IN (1,2)`, in.MediaID)
		if err != nil {
			d.dbFail(w, err, "create the request")
			return
		}
		taken := map[int32]bool{}
		for rows.Next() {
			var s []int32
			if rows.Scan(&s) == nil {
				for _, n := range s {
					taken[n] = true
				}
			}
		}
		rows.Close()
		var ov []int32
		_ = tx.QueryRow(ctx, `SELECT seasons FROM media_overrides WHERE media_type='tv' AND tmdb_id=$1`, in.MediaID).Scan(&ov)
		for _, n := range ov {
			taken[n] = true
		}
		for _, n := range libSeasonsOf(ctx, tx, in.MediaID) {
			taken[n] = true
		}
		fresh := seasons[:0:0]
		for _, n := range seasons {
			if !taken[n] {
				fresh = append(fresh, n)
			}
		}
		if len(fresh) == 0 {
			writeErr(w, http.StatusConflict, "Request for this media already exists.")
			return
		}
		seasons = fresh
	}
	if in.MediaType == "tv" && !ignoreQuota && quota.TV.Limit > 0 && len(seasons) > *quota.TV.Remaining {
		writeErr(w, http.StatusForbidden, "Series Quota exceeded.")
		return
	}
	var tvdb any
	if in.TVDBID > 0 {
		tvdb = in.TVDBID
	}
	var modBy any
	if status == reqApproved {
		modBy = who.ID
	}
	if seasons == nil {
		seasons = []int32{}
	}
	var newID int64
	var profileArg any
	if profile > 0 {
		profileArg = profile
	}
	if err := tx.QueryRow(ctx, `INSERT INTO media_requests(media_type, tmdb_id, tvdb_id, requested_by, modified_by, status, seasons, ignore_quota, profile_id, is_auto)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id`, in.MediaType, in.MediaID, tvdb, who.ID, modBy, status, seasons, ignoreQuota, profileArg, isAutoRequest(r.Context())).Scan(&newID); err != nil {
		d.dbFail(w, err, "create the request")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		d.dbFail(w, err, "create the request")
		return
	}
	if status == reqApproved && in.MediaType == "movie" {
		d.ensureRequestedMovies(ctx)
	}
	if status == reqApproved && in.MediaType == "tv" {
		d.seasonsOfRequest(ctx, newID)
	}
	out, err := d.requestJSON(ctx, []int64{newID})
	if err != nil || len(out) == 0 {
		d.dbFail(w, errOr(err), "read the request")
		return
	}
	writeJSON(w, http.StatusCreated, out[0])
}

func errOr(err error) error {
	if err == nil {
		return errors.New("not found")
	}
	return err
}

// ---- reading requests ----

func canViewAllRequests(u int64) bool { return auth.HasAny(u, auth.ManageRequests, auth.RequestView) }

// requestJSON renders requests (in the order of ids) with their media block.
func (d *discoverAPI) requestJSON(ctx context.Context, ids []int64) ([]map[string]any, error) {
	rows, err := d.queryReqs(ctx, `WHERE r.id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	return d.renderRequests(ctx, rows, ids)
}

func (d *discoverAPI) renderRequests(ctx context.Context, rows []reqRow, order []int64) ([]map[string]any, error) {
	var keys []titleKey
	for _, r := range rows {
		keys = append(keys, titleKey{r.Kind, r.TMDB})
	}
	states, err := d.loadStates(ctx, keys, false)
	if err != nil {
		return nil, err
	}
	who := callerOf(ctx)
	withEmail := who != nil && auth.Has(who.User.Permissions, auth.ManageUsers)
	var pl store.Plex
	var jf store.Jellyfin
	if d.settings != nil {
		for _, s := range states {
			if s.lib != nil {
				pl, _ = d.settings.Plex(ctx)
				jf, _ = d.settings.Jellyfin(ctx)
				break
			}
		}
	}
	byID := map[int64]map[string]any{}
	for _, r := range rows {
		o := r.json(withEmail)
		st := states[titleKey{r.Kind, r.TMDB}]
		m := r.mediaJSON(max(st.status(), 1))
		m["downloadStatus"] = st.downloadJSON()
		if st != nil {
			if link, _, ok := mediaLink(st.lib, pl, jf); ok {
				m["mediaUrl"] = link
			}
		}
		o["media"] = m
		byID[r.ID] = o
	}
	out := []map[string]any{}
	if order == nil {
		for _, r := range rows {
			out = append(out, byID[r.ID])
		}
		return out, nil
	}
	for _, id := range order {
		if o, ok := byID[id]; ok {
			out = append(out, o)
		}
	}
	return out, nil
}

func canRemoveRequest(uid, perms int64, r reqRow) bool {
	return auth.Has(perms, auth.ManageRequests) || (r.Requester.ID == uid && r.Status == reqPending)
}

func (d *discoverAPI) listRequests(w http.ResponseWriter, r *http.Request) {
	who := identityOf(r).User
	d.syncRequests(r.Context())
	d.ensureSeasonTotals(r.Context(), nil) // the status filters compare the library's seasons with TMDB's
	q := r.URL.Query()
	take, skip := paging(q, 10)
	where, args := []string{requestFilter(q.Get("filter"))}, []any{}
	owner := int64(0)
	by, _ := strconv.ParseInt(q.Get("requestedBy"), 10, 64)
	if !canViewAllRequests(who.Permissions) {
		if by > 0 && by != who.ID {
			writeErr(w, http.StatusForbidden, "You do not have permission to view this user's requests.")
			return
		}
		owner = who.ID
	} else if by > 0 {
		owner = by
	}
	if owner > 0 {
		args = append(args, owner)
		where = append(where, "r.requested_by = $"+strconv.Itoa(len(args)))
	}
	if mt := q.Get("mediaType"); validKind(mt) {
		args = append(args, mt)
		where = append(where, "r.media_type = $"+strconv.Itoa(len(args)))
	}
	col := "r.id"
	switch q.Get("sort") {
	case "added":
		col = "r.created_at"
	case "modified":
		col = "r.updated_at"
	}
	dir := "DESC"
	if q.Get("sortDirection") == "asc" {
		dir = "ASC"
	}
	cond := strings.Join(where, " AND ")
	var total int64
	if err := d.db.QueryRow(r.Context(), `SELECT count(*) FROM media_requests r WHERE `+cond, args...).Scan(&total); err != nil {
		d.dbFail(w, err, "retrieve requests")
		return
	}
	args = append(args, take, skip)
	rows, err := d.queryReqs(r.Context(), `WHERE `+cond+` ORDER BY `+col+` `+dir+`, r.id `+dir+` LIMIT $`+strconv.Itoa(len(args)-1)+` OFFSET $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		d.dbFail(w, err, "retrieve requests")
		return
	}
	out, err := d.renderRequests(r.Context(), rows, nil)
	if err != nil {
		d.dbFail(w, err, "retrieve requests")
		return
	}
	// Requests never go to Radarr or Sonarr, so there are no service errors to report.
	writeJSON(w, http.StatusOK, map[string]any{"pageInfo": pageInfo(take, skip, total), "results": out,
		"serviceErrors": map[string]any{"radarr": []any{}, "sonarr": []any{}}})
}

func (d *discoverAPI) loadRequest(w http.ResponseWriter, r *http.Request) (reqRow, bool) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return reqRow{}, false
	}
	rows, err := d.queryReqs(r.Context(), `WHERE r.id = $1`, id)
	if err != nil {
		d.dbFail(w, err, "retrieve the request")
		return reqRow{}, false
	}
	if len(rows) == 0 {
		writeErr(w, http.StatusNotFound, "Request not found.")
		return reqRow{}, false
	}
	return rows[0], true
}

func (d *discoverAPI) getRequest(w http.ResponseWriter, r *http.Request) {
	who := identityOf(r).User
	req, ok := d.loadRequest(w, r)
	if !ok {
		return
	}
	if req.Requester.ID != who.ID && !canViewAllRequests(who.Permissions) {
		writeErr(w, http.StatusForbidden, "You do not have permission to view this request.")
		return
	}
	out, err := d.renderRequests(r.Context(), []reqRow{req}, nil)
	if err != nil {
		d.dbFail(w, err, "retrieve the request")
		return
	}
	writeJSON(w, http.StatusOK, out[0])
}

func (d *discoverAPI) setRequestStatus(status int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		who := identityOf(r).User
		req, ok := d.loadRequest(w, r)
		if !ok {
			return
		}
		if req.Status != reqPending {
			writeErr(w, http.StatusConflict, "Only pending requests can be approved or declined.")
			return
		}
		if _, err := d.db.Exec(r.Context(), `UPDATE media_requests SET status=$1, modified_by=$2, updated_at=now() WHERE id=$3`, status, who.ID, req.ID); err != nil {
			d.dbFail(w, err, "update the request")
			return
		}
		if status == reqApproved && req.Kind == "movie" {
			d.ensureRequestedMovies(r.Context())
		}
		if status == reqApproved && req.Kind == "tv" {
			d.seasonsOfRequest(r.Context(), req.ID)
		}
		out, err := d.requestJSON(r.Context(), []int64{req.ID})
		if err != nil || len(out) == 0 {
			d.dbFail(w, errOr(err), "read the request")
			return
		}
		writeJSON(w, http.StatusOK, out[0])
	}
}

func (d *discoverAPI) deleteRequest(w http.ResponseWriter, r *http.Request) {
	who := identityOf(r).User
	req, ok := d.loadRequest(w, r)
	if !ok {
		return
	}
	if !canRemoveRequest(who.ID, who.Permissions, req) {
		writeErr(w, http.StatusUnauthorized, "You do not have permission to delete this request.")
		return
	}
	if _, err := d.db.Exec(r.Context(), `DELETE FROM media_requests WHERE id=$1`, req.ID); err != nil {
		d.dbFail(w, err, "remove the request")
		return
	}
	if req.Kind == "movie" {
		d.dropRequestedMovie(r.Context(), req.TMDB)
	}
	w.WriteHeader(http.StatusNoContent)
}

// dropRequestedMovie removes the "Requested" placeholder a request made in the movie library once the last request for
// that movie is gone. Only an entry the request made (source 'request') with no folder and no files goes; a movie the
// person added or imported, or one with files, stays.
func (d *discoverAPI) dropRequestedMovie(ctx context.Context, tmdbID int64) {
	if _, err := d.db.Exec(ctx, `DELETE FROM library_movies m WHERE m.tmdb_id=$1 AND m.source='request' AND m.path IS NULL
		AND NOT EXISTS (SELECT 1 FROM library_movie_files f WHERE f.movie_id=m.id)
		AND NOT EXISTS (SELECT 1 FROM media_requests r WHERE r.media_type='movie' AND r.tmdb_id=m.tmdb_id)`, tmdbID); err != nil {
		d.log.Warn("library: could not remove the placeholder of a deleted request", "tmdbId", tmdbID, "err", err)
	}
}

func (d *discoverAPI) requestCount(w http.ResponseWriter, r *http.Request) {
	who := identityOf(r).User
	d.syncRequests(r.Context())
	d.ensureSeasonTotals(r.Context(), nil)
	where, args := "true", []any{}
	if !canViewAllRequests(who.Permissions) {
		where, args = "r.requested_by = $1", []any{who.ID}
	}
	var c struct{ total, movie, tv, pending, approved, declined, processing, available, completed int64 }
	err := d.db.QueryRow(r.Context(), `SELECT count(*), count(*) FILTER (WHERE r.media_type='movie'), count(*) FILTER (WHERE r.media_type='tv'),
		count(*) FILTER (WHERE r.status=1), count(*) FILTER (WHERE r.status=2), count(*) FILTER (WHERE r.status=3),
		count(*) FILTER (WHERE r.status=2 AND `+mediaStatusSQL+` <> 5), count(*) FILTER (WHERE r.status=5 AND `+mediaStatusSQL+` = 5), count(*) FILTER (WHERE r.status=5)
		FROM media_requests r WHERE `+where, args...).Scan(&c.total, &c.movie, &c.tv, &c.pending, &c.approved, &c.declined, &c.processing, &c.available, &c.completed)
	if err != nil {
		d.dbFail(w, err, "retrieve request counts")
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"total": c.total, "movie": c.movie, "tv": c.tv, "pending": c.pending, "approved": c.approved,
		"declined": c.declined, "processing": c.processing, "available": c.available, "completed": c.completed})
}

// requestPrefs reads the two Settings > General switches that shape a series request: whether seasons may be picked
// (default yes) and whether season 0 (specials) may be requested (default no).
func (d *discoverAPI) requestPrefs(ctx context.Context) (partial, special bool) {
	if d.settings == nil {
		return true, false
	}
	m, err := d.settings.Main(ctx)
	if err != nil {
		return true, false
	}
	return m.PartialRequests, m.SpecialEpisodes
}
