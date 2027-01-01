// Request limits (quotas). Behaviour follows Seerr (MIT, https://github.com/seerr-team/seerr): User.getQuota in
// server/entity/User.ts, the quota checks in MediaRequest.request (server/entity/MediaRequest.ts) and the
// GET /user/{id}/quota route in server/routes/user/index.ts. The code is written anew. See
// THIRD_PARTY_LICENSES/seerr/NOTICE.md.
package server

import (
	"context"
	"net/http"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/store"
)

// quotaKind is one half of a user's quota: movies, or series seasons.
type quotaKind struct {
	Days       int  `json:"days"`
	Limit      int  `json:"limit"`
	Used       int  `json:"used"`
	Remaining  *int `json:"remaining,omitempty"`
	Restricted bool `json:"restricted"`
}

type quotaStatus struct {
	Movie quotaKind `json:"movie"`
	TV    quotaKind `json:"tv"`
}

func pick(own *int, global int) int {
	if own != nil {
		return *own
	}
	return global
}

// userQuota works out how much of a user's request limit is used. A user who may manage users has no limit.
// A limit of 0 means unlimited; days of 0 means the count is not limited to a period.
func (d *discoverAPI) userQuota(ctx context.Context, userID int64) (quotaStatus, error) {
	var perms int64
	var mLimit, mDays, tLimit, tDays *int
	err := d.db.QueryRow(ctx, `SELECT permissions, movie_quota_limit, movie_quota_days, tv_quota_limit, tv_quota_days FROM users WHERE id=$1`, userID).
		Scan(&perms, &mLimit, &mDays, &tLimit, &tDays)
	if err != nil {
		return quotaStatus{}, err
	}
	def := store.DefaultMain().DefaultQuotas
	if d.settings != nil {
		if m, err := d.settings.Main(ctx); err == nil {
			def = m.DefaultQuotas
		}
	}
	bypass := auth.HasAny(perms, auth.ManageUsers)
	var q quotaStatus
	q.Movie.Limit, q.Movie.Days = pick(mLimit, def.Movie.Limit), pick(mDays, def.Movie.Days)
	q.TV.Limit, q.TV.Days = pick(tLimit, def.TV.Limit), pick(tDays, def.TV.Days)
	if bypass {
		q.Movie.Limit, q.TV.Limit = 0, 0
	}
	since := func(days int) time.Time {
		if days <= 0 {
			return time.Time{}
		}
		return time.Now().AddDate(0, 0, -days)
	}
	if q.Movie.Limit > 0 {
		if err := d.db.QueryRow(ctx, `SELECT count(*) FROM media_requests WHERE requested_by=$1 AND media_type='movie' AND status<>3 AND NOT ignore_quota AND created_at > $2`,
			userID, since(q.Movie.Days)).Scan(&q.Movie.Used); err != nil {
			return q, err
		}
	}
	if q.TV.Limit > 0 {
		if err := d.db.QueryRow(ctx, `SELECT COALESCE(sum(cardinality(seasons)),0) FROM media_requests WHERE requested_by=$1 AND media_type='tv' AND status<>3 AND NOT ignore_quota AND created_at > $2`,
			userID, since(q.TV.Days)).Scan(&q.TV.Used); err != nil {
			return q, err
		}
	}
	for _, k := range []*quotaKind{&q.Movie, &q.TV} {
		if k.Limit > 0 {
			r := k.Limit - k.Used
			if r < 0 {
				r = 0
			}
			k.Remaining = &r
			k.Restricted = r <= 0
		}
	}
	return q, nil
}

// getUserQuota is GET /user/{id}/quota: the user themself, or someone who may manage both users and requests.
func (d *discoverAPI) getUserQuota(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	who := identityOf(r).User
	if id != who.ID && !auth.Has(who.Permissions, auth.ManageUsers, auth.ManageRequests) {
		writeErr(w, http.StatusForbidden, "You do not have permission to view this user's request limits.")
		return
	}
	q, err := d.userQuota(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "User not found.")
		return
	}
	writeJSON(w, http.StatusOK, q)
}
