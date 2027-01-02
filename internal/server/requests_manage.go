package server

import (
	"encoding/json"
	"net/http"
	"net/url"
	"sort"
	"strconv"

	"castrarium/internal/auth"
)

// ---- the filter on GET /request (Seerr's table) ----

// Castrarium works out a title's media status from the library, the manual overrides, the blocklist and the
// requests (see titleState.status); this is the same rule in SQL for the request alias r. A title with a completed request that is no longer in the library is DELETED (7).
const mediaStatusSQL = `(CASE
	WHEN EXISTS (SELECT 1 FROM media_overrides mo WHERE mo.media_type=r.media_type AND mo.tmdb_id=r.tmdb_id) THEN 5
	WHEN r.media_type='tv' AND EXISTS (SELECT 1 FROM media_items mi WHERE mi.media_type='tv' AND mi.tmdb_id=r.tmdb_id)
		AND ` + partialR + ` THEN 4
	WHEN EXISTS (SELECT 1 FROM media_items mi WHERE mi.media_type=r.media_type AND mi.tmdb_id=r.tmdb_id) THEN 5
	WHEN r.media_type='movie' AND EXISTS (SELECT 1 FROM library_movies lm JOIN library_movie_files lf ON lf.movie_id = lm.id WHERE lm.tmdb_id=r.tmdb_id) THEN 5
	WHEN EXISTS (SELECT 1 FROM media_blocklist mb WHERE mb.media_type=r.media_type AND mb.tmdb_id=r.tmdb_id) THEN 6
	WHEN EXISTS (SELECT 1 FROM media_requests q WHERE q.media_type=r.media_type AND q.tmdb_id=r.tmdb_id AND q.status=2) THEN 3
	WHEN EXISTS (SELECT 1 FROM media_requests q WHERE q.media_type=r.media_type AND q.tmdb_id=r.tmdb_id AND q.status=1) THEN 2
	WHEN EXISTS (SELECT 1 FROM media_requests q WHERE q.media_type=r.media_type AND q.tmdb_id=r.tmdb_id AND q.status=5) THEN 7
	ELSE 1 END)`

// requestFilter is the WHERE condition for a filter name. Blocklisted titles are left out of every filter.
func requestFilter(f string) string {
	const notBlocked = mediaStatusSQL + " <> 6"
	const unfinished = mediaStatusSQL + " IN (1,2,3,4)"
	switch f {
	case "pending":
		return "r.status = 1 AND " + notBlocked
	case "approved":
		return "r.status = 2 AND " + notBlocked
	case "processing":
		return "r.status = 2 AND " + unfinished
	case "unavailable":
		return "r.status IN (1,2) AND " + unfinished
	case "available":
		return "r.status = 5 AND " + mediaStatusSQL + " = 5"
	case "completed":
		return "r.status = 5 AND " + notBlocked
	case "deleted":
		return "r.status = 5 AND " + mediaStatusSQL + " = 7"
	case "failed":
		return "r.status = 4 AND " + notBlocked
	}
	return "r.status IN (1,2,3,4,5) AND " + notBlocked
}

// ---- retry ----

// retryRequest is POST /request/{id}/retry: a failed request goes back to approved.
func (d *discoverAPI) retryRequest(w http.ResponseWriter, r *http.Request) {
	who := identityOf(r).User
	req, ok := d.loadRequest(w, r)
	if !ok {
		return
	}
	if req.Status != reqFailed {
		writeErr(w, http.StatusConflict, "Only failed requests can be retried.")
		return
	}
	if _, err := d.db.Exec(r.Context(), `UPDATE media_requests SET status=$1, modified_by=$2, updated_at=now() WHERE id=$3`, reqApproved, who.ID, req.ID); err != nil {
		d.dbFail(w, err, "retry the request")
		return
	}
	if req.Kind == "movie" {
		d.ensureRequestedMovies(r.Context())
	}
	if req.Kind == "tv" {
		d.seasonsOfRequest(r.Context(), req.ID)
	}
	d.writeRequest(w, r, req.ID, http.StatusOK)
}

func (d *discoverAPI) writeRequest(w http.ResponseWriter, r *http.Request, id int64, code int) {
	out, err := d.requestJSON(r.Context(), []int64{id})
	if err != nil || len(out) == 0 {
		d.dbFail(w, errOr(err), "read the request")
		return
	}
	writeJSON(w, code, out[0])
}

// ---- edit ----

type updateReq struct {
	MediaType string `json:"mediaType"`
	Seasons   []int  `json:"seasons"`
	UserID    int64  `json:"userId"`
	// ProfileID changes the quality profile of the request (advanced requesters only); 0 clears it.
	ProfileID *int64 `json:"profileId"`
}

// updateRequest is PUT /request/{id}: change the seasons of a pending series request, or who it is for.
func (d *discoverAPI) updateRequest(w http.ResponseWriter, r *http.Request) {
	who := identityOf(r).User
	req, ok := d.loadRequest(w, r)
	if !ok {
		return
	}
	manage := auth.Has(who.Permissions, auth.ManageRequests)
	owner := req.Requester.ID == who.ID
	if !manage && !(owner && (req.Kind == "tv" || auth.Has(who.Permissions, auth.RequestAdvanced))) {
		writeErr(w, http.StatusForbidden, "You do not have permission to modify this request.")
		return
	}
	var in updateReq
	if !decode(w, r, &in) {
		return
	}
	if req.Status != reqPending {
		writeErr(w, http.StatusConflict, "Only pending requests can be modified.")
		return
	}
	ctx := r.Context()
	newUser := int64(0)
	if in.UserID > 0 && in.UserID != req.Requester.ID {
		if !auth.HasAny(who.Permissions, auth.ManageUsers, auth.ManageRequests) {
			writeErr(w, http.StatusForbidden, "You do not have permission to modify the request user.")
			return
		}
		var exists bool
		if err := d.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1)`, in.UserID).Scan(&exists); err != nil {
			d.dbFail(w, err, "update the request")
			return
		}
		if !exists {
			writeErr(w, http.StatusNotFound, "User not found.")
			return
		}
		newUser = in.UserID
	}

	if in.ProfileID != nil {
		if !canChooseProfile(who.Permissions) {
			writeErr(w, http.StatusForbidden, "You do not have permission to modify the request profile.")
			return
		}
		var arg any
		if *in.ProfileID > 0 {
			p, found, err := d.profileFor(ctx, req.Kind, *in.ProfileID)
			if err != nil {
				d.dbFail(w, err, "check the quality profile")
				return
			}
			if !found {
				writeErr(w, http.StatusBadRequest, "That quality profile does not exist for this kind of request.")
				return
			}
			arg = p
		}
		if _, err := d.db.Exec(ctx, `UPDATE media_requests SET profile_id=$2, updated_at=now() WHERE id=$1`, req.ID, arg); err != nil {
			d.dbFail(w, err, "update the request")
			return
		}
	}

	var seasons []int32
	changeSeasons := false
	if req.Kind == "tv" {
		if len(in.Seasons) == 0 {
			writeErr(w, http.StatusBadRequest, "Missing seasons. If you want to cancel a series request, use the DELETE method.")
			return
		}
		b, err := d.fetch(ctx, "/tv/"+strconv.FormatInt(req.TMDB, 10), url.Values{"language": {"en"}}, tmdbStaticTTL)
		if err != nil {
			d.fail(w, err, "the title")
			return
		}
		var tv struct {
			Seasons []struct {
				N int `json:"season_number"`
			} `json:"seasons"`
		}
		_ = json.Unmarshal(b, &tv)
		_, special := d.requestPrefs(ctx)
		valid := map[int]bool{}
		for _, s := range tv.Seasons {
			if s.N > 0 || (s.N == 0 && special) {
				valid[s.N] = true
			}
		}
		for _, n := range in.Seasons {
			if !valid[n] {
				writeErr(w, http.StatusBadRequest, "Invalid seasons.")
				return
			}
		}
		tx, err := d.db.Begin(ctx)
		if err != nil {
			d.dbFail(w, err, "update the request")
			return
		}
		defer tx.Rollback(ctx)
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "tv:"+strconv.FormatInt(req.TMDB, 10)); err != nil {
			d.dbFail(w, err, "update the request")
			return
		}
		// Seasons another open request or a manual mark already covers cannot be added here.
		taken := map[int32]bool{}
		rows, err := tx.Query(ctx, `SELECT seasons FROM media_requests WHERE media_type='tv' AND tmdb_id=$1 AND status IN (1,2,5) AND id <> $2`, req.TMDB, req.ID)
		if err != nil {
			d.dbFail(w, err, "update the request")
			return
		}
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
		_ = tx.QueryRow(ctx, `SELECT seasons FROM media_overrides WHERE media_type='tv' AND tmdb_id=$1`, req.TMDB).Scan(&ov)
		for _, n := range ov {
			taken[n] = true
		}
		for _, n := range libSeasonsOf(ctx, tx, req.TMDB) {
			taken[n] = true
		}
		current := map[int32]bool{}
		for _, n := range req.Seasons {
			current[n] = true
		}
		seen := map[int32]bool{}
		for _, n := range in.Seasons {
			n32 := int32(n)
			if seen[n32] || (!current[n32] && taken[n32]) {
				continue
			}
			seen[n32] = true
			seasons = append(seasons, n32)
		}
		if len(seasons) == 0 {
			writeErr(w, http.StatusAccepted, "No seasons available to request")
			return
		}
		sort.Slice(seasons, func(i, j int) bool { return seasons[i] < seasons[j] })
		changeSeasons = !sameSeasons(seasons, req.Seasons)
		if changeSeasons || newUser > 0 {
			if _, err := tx.Exec(ctx, `UPDATE media_requests SET seasons = CASE WHEN $2 THEN $3::int[] ELSE seasons END,
				requested_by = CASE WHEN $4 > 0 THEN $4 ELSE requested_by END, updated_at=now() WHERE id=$1`, req.ID, changeSeasons, seasons, newUser); err != nil {
				d.dbFail(w, err, "update the request")
				return
			}
		}
		if err := tx.Commit(ctx); err != nil {
			d.dbFail(w, err, "update the request")
			return
		}
	} else if newUser > 0 {
		if _, err := d.db.Exec(ctx, `UPDATE media_requests SET requested_by=$2, updated_at=now() WHERE id=$1`, req.ID, newUser); err != nil {
			d.dbFail(w, err, "update the request")
			return
		}
	}
	d.writeRequest(w, r, req.ID, http.StatusOK)
}

func sameSeasons(a, b []int32) bool {
	if len(a) != len(b) {
		return false
	}
	x := append([]int32{}, b...)
	sort.Slice(x, func(i, j int) bool { return x[i] < x[j] })
	for i := range a {
		if a[i] != x[i] {
			return false
		}
	}
	return true
}
