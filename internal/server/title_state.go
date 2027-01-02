package server

import (
	"context"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/jellyfin"
	"castrarium/internal/store"

	"github.com/jackc/pgx/v5"
)

// Seerr's MediaStatus values that Castrarium produces.
const (
	mediaPending     = 2
	mediaProcessing  = 3
	mediaPartial     = 4
	mediaBlocklisted = 6
	mediaDeleted     = 7 // was in the library (a completed request says so) and is not any more
)

// Seerr's request and issue statuses.
const (
	reqPending   = 1
	reqApproved  = 2
	reqDeclined  = 3
	reqFailed    = 4
	reqCompleted = 5

	issueOpen     = 1
	issueResolved = 2
)

// callerOf returns the signed-in user stored in the request context, or nil.
func callerOf(ctx context.Context) *identity {
	id, _ := ctx.Value(ctxKey{}).(*identity)
	return id
}

type titleKey struct {
	kind string
	id   int64
}

func (k titleKey) String() string { return k.kind + ":" + strconv.FormatInt(k.id, 10) }

// userRef is the part of a user that other users may see.
type userRef struct {
	ID     int64
	Name   string
	Email  string
	Avatar string
}

func (u userRef) json(withEmail bool) map[string]any {
	o := map[string]any{"id": u.ID, "displayName": u.Name, "avatar": u.Avatar}
	if withEmail {
		o["email"] = u.Email
	}
	return o
}

// userJSON is nil for a missing user (for example a modifier who was deleted).
func userJSON(u userRef, withEmail bool) any {
	if u.ID == 0 {
		return nil
	}
	return u.json(withEmail)
}

// dispExpr is the SQL for a user's display name, matching store.User.DisplayName.
func dispExpr(a string) string {
	return "COALESCE(NULLIF(" + a + ".username,''),NULLIF(" + a + ".plex_username,''),NULLIF(" + a + ".jellyfin_username,''),COALESCE(" + a + ".email,''))"
}

// ---- requests ----

type reqRow struct {
	ID        int64
	Kind      string
	TMDB      int64
	TVDB      int64
	Status    int
	Seasons   []int32
	Created   time.Time
	Updated   time.Time
	Requester userRef
	Modifier  userRef
	// ProfileID and ProfileName are the quality profile the request asked for; 0 and "" when none.
	ProfileID   int64
	IsAuto      bool // made by the Plex watchlist sync (Auto-Request)
	ProfileName string
}

// reqSQL is the select list and joins shared by every request query.
const reqSQL = `SELECT r.id, r.media_type, r.tmdb_id, COALESCE(r.tvdb_id,0), r.status, r.seasons, r.created_at, r.updated_at,
	r.requested_by, ` + "REQDISP_U" + `, u.email, u.avatar,
	COALESCE(r.modified_by,0), COALESCE(` + "REQDISP_M" + `,''), COALESCE(m.email,''), COALESCE(m.avatar,''), COALESCE(r.profile_id,0), COALESCE(qp.name,''), r.is_auto
	FROM media_requests r JOIN users u ON u.id = r.requested_by LEFT JOIN users m ON m.id = r.modified_by LEFT JOIN quality_profiles qp ON qp.id = r.profile_id`

func requestSQL() string {
	s := strings.Replace(reqSQL, "REQDISP_U", dispExpr("u"), 1)
	return strings.Replace(s, "REQDISP_M", dispExpr("m"), 1)
}

func scanReq(rows pgx.Rows) (reqRow, error) {
	var r reqRow
	err := rows.Scan(&r.ID, &r.Kind, &r.TMDB, &r.TVDB, &r.Status, &r.Seasons, &r.Created, &r.Updated,
		&r.Requester.ID, &r.Requester.Name, &r.Requester.Email, &r.Requester.Avatar,
		&r.Modifier.ID, &r.Modifier.Name, &r.Modifier.Email, &r.Modifier.Avatar, &r.ProfileID, &r.ProfileName, &r.IsAuto)
	return r, err
}

// queryReqs runs the request select with a WHERE/ORDER/LIMIT tail.
func (d *discoverAPI) queryReqs(ctx context.Context, tail string, args ...any) ([]reqRow, error) {
	rows, err := d.db.Query(ctx, requestSQL()+" "+tail, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []reqRow{}
	for rows.Next() {
		r, err := scanReq(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ---- issues (summary rows, used in mediaInfo and the issue API) ----

type issueRow struct {
	ID       int64
	Type     int
	Status   int
	Kind     string
	TMDB     int64
	Season   int
	Episode  int
	Creator  userRef
	Modifier userRef
	Message  string // the first comment, which is the report itself
	Created  time.Time
	Updated  time.Time
}

func issueSQL() string {
	return `SELECT i.id, i.issue_type, i.status, i.media_type, i.tmdb_id, i.problem_season, i.problem_episode,
	i.created_by, ` + dispExpr("u") + `, u.email, u.avatar,
	COALESCE(i.modified_by,0), COALESCE(` + dispExpr("m") + `,''), COALESCE(m.email,''), COALESCE(m.avatar,''), i.created_at, i.updated_at,
	COALESCE((SELECT c.message FROM issue_comments c WHERE c.issue_id = i.id ORDER BY c.id LIMIT 1), '')
	FROM issues i JOIN users u ON u.id = i.created_by LEFT JOIN users m ON m.id = i.modified_by`
}

func scanIssue(rows pgx.Rows) (issueRow, error) {
	var i issueRow
	err := rows.Scan(&i.ID, &i.Type, &i.Status, &i.Kind, &i.TMDB, &i.Season, &i.Episode,
		&i.Creator.ID, &i.Creator.Name, &i.Creator.Email, &i.Creator.Avatar,
		&i.Modifier.ID, &i.Modifier.Name, &i.Modifier.Email, &i.Modifier.Avatar, &i.Created, &i.Updated, &i.Message)
	return i, err
}

func (d *discoverAPI) queryIssues(ctx context.Context, tail string, args ...any) ([]issueRow, error) {
	rows, err := d.db.Query(ctx, issueSQL()+" "+tail, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []issueRow{}
	for rows.Next() {
		i, err := scanIssue(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

// ---- the state of a title ----

type libRef struct{ source, extID string }

type titleState struct {
	lib      *libRef
	libFile  bool // movie: Castrarium's own movie library holds a file for it
	blocked  bool
	override []int32 // non-nil: marked available by hand (tv: these seasons)

	libSeasons   []int32 // tv: seasons the media server holds (specials left out)
	totalSeasons []int32 // tv: seasons TMDB lists (specials left out), nil when not known yet

	reqs   []reqRow
	issues []issueRow

	downloads []downloadItem // running downloads for the title (#431)
}

// status is Seerr's MediaStatus for the title, or 0 when nothing is known about it.
func (s *titleState) status() int {
	switch {
	case s == nil:
		return 0
	case s.override != nil:
		return mediaAvailable
	case s.partial():
		return mediaPartial
	case s.lib != nil || s.libFile:
		return mediaAvailable
	case s.blocked:
		return mediaBlocklisted
	}
	st, done := 0, false
	for _, r := range s.reqs {
		switch r.Status {
		case reqCompleted:
			done = true
		case reqPending:
			if st < mediaPending {
				st = mediaPending
			}
		case reqApproved:
			st = mediaProcessing
		}
	}
	if st == 0 && done {
		return mediaDeleted
	}
	return st
}

// maxMediaInfoIssues bounds the issues listed in a title's mediaInfo.
const maxMediaInfoIssues = 50

// loadSeasons fills libSeasons and totalSeasons of the series in out (ids are tv ids that are in the library).
func (d *discoverAPI) loadSeasons(ctx context.Context, ids []int64, out map[titleKey]*titleState) error {
	d.ensureSeasonTotals(ctx, ids)
	rows, err := d.db.Query(ctx, `SELECT mi.tmdb_id, s.season_number FROM media_item_seasons s JOIN media_items mi ON mi.id = s.media_item_id
		WHERE mi.media_type='tv' AND mi.tmdb_id = ANY($1) AND s.season_number > 0 GROUP BY 1, 2 ORDER BY 1, 2`, ids)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		var n int32
		if rows.Scan(&id, &n) == nil {
			if s := out[titleKey{"tv", id}]; s != nil {
				s.libSeasons = append(s.libSeasons, n)
			}
		}
	}
	rows.Close()
	rows, err = d.db.Query(ctx, `SELECT tmdb_id, seasons FROM tv_season_totals WHERE tmdb_id = ANY($1)`, ids)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		var ss []int32
		if rows.Scan(&id, &ss) == nil {
			if s := out[titleKey{"tv", id}]; s != nil {
				s.totalSeasons = ss
			}
		}
	}
	rows.Close()
	return nil
}

// loadStates reads, for each title, the library entry, blocklist entry, requests and (optionally) issues.
func (d *discoverAPI) loadStates(ctx context.Context, keys []titleKey, withIssues bool) (map[titleKey]*titleState, error) {
	out := map[titleKey]*titleState{}
	if len(keys) == 0 {
		return out, nil
	}
	ids := make([]int64, 0, len(keys))
	seen := map[int64]bool{}
	for _, k := range keys {
		if !seen[k.id] {
			seen[k.id] = true
			ids = append(ids, k.id)
		}
	}
	want := map[titleKey]bool{}
	for _, k := range keys {
		want[k] = true
	}
	get := func(k titleKey) *titleState {
		if !want[k] {
			return nil
		}
		s := out[k]
		if s == nil {
			s = &titleState{}
			out[k] = s
		}
		return s
	}
	rows, err := d.db.Query(ctx, `SELECT DISTINCT ON (media_type, tmdb_id) tmdb_id, media_type, source, external_id
		FROM media_items WHERE tmdb_id = ANY($1) ORDER BY media_type, tmdb_id, id`, ids)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var mt, src, ext string
		if rows.Scan(&id, &mt, &src, &ext) == nil {
			if s := get(titleKey{mt, id}); s != nil {
				s.lib = &libRef{src, ext}
			}
		}
	}
	rows.Close()
	var tvLib []int64
	for k, s := range out {
		if k.kind == "tv" && s.lib != nil {
			tvLib = append(tvLib, k.id)
		}
	}
	if len(tvLib) > 0 {
		if err := d.loadSeasons(ctx, tvLib, out); err != nil {
			return nil, err
		}
	}
	rows, err = d.db.Query(ctx, `SELECT m.tmdb_id FROM library_movies m WHERE m.tmdb_id = ANY($1)
		AND EXISTS (SELECT 1 FROM library_movie_files f WHERE f.movie_id = m.id)`, ids)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			if s := get(titleKey{"movie", id}); s != nil {
				s.libFile = true
			}
		}
	}
	rows.Close()
	rows, err = d.db.Query(ctx, `SELECT tmdb_id, media_type FROM media_blocklist WHERE tmdb_id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var mt string
		if rows.Scan(&id, &mt) == nil {
			if s := get(titleKey{mt, id}); s != nil {
				s.blocked = true
			}
		}
	}
	rows.Close()
	rows, err = d.db.Query(ctx, `SELECT tmdb_id, media_type, seasons FROM media_overrides WHERE tmdb_id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var mt string
		var ss []int32
		if rows.Scan(&id, &mt, &ss) == nil {
			if s := get(titleKey{mt, id}); s != nil {
				s.override = append([]int32{}, ss...)
			}
		}
	}
	rows.Close()
	if err := d.loadDownloads(ctx, ids, get); err != nil {
		return nil, err
	}
	reqs, err := d.queryReqs(ctx, `WHERE r.tmdb_id = ANY($1) ORDER BY r.id`, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range reqs {
		if s := get(titleKey{r.Kind, r.TMDB}); s != nil {
			s.reqs = append(s.reqs, r)
		}
	}
	if withIssues {
		// Every issue of the title, open or resolved; the latest maxMediaInfoIssues of each title, newest first.
		iss, err := d.queryIssues(ctx, `WHERE i.tmdb_id = ANY($1) AND (SELECT count(*) FROM issues j
			WHERE j.media_type = i.media_type AND j.tmdb_id = i.tmdb_id AND j.id > i.id) < $2 ORDER BY i.id DESC`, ids, maxMediaInfoIssues)
		if err != nil {
			return nil, err
		}
		for _, i := range iss {
			if s := get(titleKey{i.Kind, i.TMDB}); s != nil {
				s.issues = append(s.issues, i)
			}
		}
	}
	return out, nil
}

// mediaLink builds the "play on the media server" address for a library item. It returns false when the
// settings do not hold what the link needs, so no link is invented.
func mediaLink(l *libRef, pl store.Plex, jf store.Jellyfin) (link, server string, ok bool) {
	if l == nil || l.extID == "" {
		return "", "", false
	}
	switch l.source {
	case "plex":
		if pl.MachineID == "" {
			return "", "", false
		}
		base := strings.TrimRight(strings.TrimSpace(pl.WebAppURL), "/")
		if base == "" {
			base = "https://app.plex.tv/desktop"
		}
		return base + "#!/server/" + url.PathEscape(pl.MachineID) + "/details?key=" + url.QueryEscape("/library/metadata/"+l.extID), "plex", true
	case "jellyfin":
		if jf.Host == "" || jf.ServerID == "" {
			return "", "", false
		}
		base, err := jellyfin.Addr{Host: jf.Host, Port: jf.Port, URLBase: jf.URLBase, UseSSL: jf.UseSSL}.BaseURL()
		if err != nil {
			return "", "", false
		}
		return base + "/web/index.html#!/details?id=" + url.QueryEscape(l.extID) + "&serverId=" + url.QueryEscape(jf.ServerID), "jellyfin", true
	}
	return "", "", false
}

func canSeeIssues(id *identity) bool {
	return id != nil && auth.HasAny(id.User.Permissions, auth.ManageIssues, auth.ViewIssues)
}

// mediaInfoJSON is Seerr's mediaInfo for a title, or nil when nothing is known about it.
func mediaInfoJSON(k titleKey, s *titleState, pl store.Plex, jf store.Jellyfin, withEmail bool) map[string]any {
	st := s.status()
	if st == 0 {
		return nil
	}
	reqs := []any{}
	seasons := map[int32]int{}
	for _, r := range s.reqs {
		reqs = append(reqs, r.json(withEmail))
		if r.Status == reqPending || r.Status == reqApproved {
			ss := mediaPending
			if r.Status == reqApproved {
				ss = mediaProcessing
			}
			for _, n := range r.Seasons {
				if seasons[n] < ss {
					seasons[n] = ss
				}
			}
		}
	}
	for _, n := range s.override {
		seasons[n] = mediaAvailable
	}
	if s.lib != nil {
		for _, n := range s.libSeasons {
			seasons[n] = mediaAvailable
		}
	}
	iss := []any{}
	for _, i := range s.issues {
		iss = append(iss, i.json(nil, withEmail))
	}
	info := map[string]any{"id": k.id, "tmdbId": k.id, "mediaType": k.kind, "status": st, "status4k": 1,
		"downloadStatus": s.downloadJSON(), "watchlists": []any{}, "requests": reqs, "issues": iss}
	if link, srv, ok := mediaLink(s.lib, pl, jf); ok {
		info["mediaUrl"], info["mediaServer"] = link, srv
	}
	if k.kind == "tv" {
		ns := make([]int, 0, len(seasons))
		for n := range seasons {
			ns = append(ns, int(n))
		}
		sort.Ints(ns)
		ss := []any{}
		for _, n := range ns {
			ss = append(ss, map[string]any{"id": k.id*1000 + int64(n), "seasonNumber": n, "status": seasons[int32(n)]})
		}
		info["seasons"] = ss
	}
	return info
}

// markInfo adds Seerr's mediaInfo to every title the library, the requests or the blocklist know about.
func (d *discoverAPI) markInfo(ctx context.Context, items []map[string]any) {
	var keys []titleKey
	for _, it := range items {
		if mt, _ := it["mediaType"].(string); mt == "movie" || mt == "tv" {
			if id, ok := it["id"].(int64); ok {
				keys = append(keys, titleKey{mt, id})
			}
		}
	}
	if len(keys) == 0 || d.db == nil {
		return
	}
	who := callerOf(ctx)
	states, err := d.loadStates(ctx, keys, canSeeIssues(who))
	if err != nil {
		d.log.Warn("discover: library lookup failed", "err", err)
		return
	}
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
	withEmail := who != nil && auth.Has(who.User.Permissions, auth.ManageUsers)
	for _, it := range items {
		mt, _ := it["mediaType"].(string)
		id, ok := it["id"].(int64)
		if !ok {
			continue
		}
		k := titleKey{mt, id}
		if info := mediaInfoJSON(k, states[k], pl, jf, withEmail); info != nil {
			it["mediaInfo"] = info
		}
	}
}

// onWatchlist reports whether the signed-in user has the title on their watchlist.
func (d *discoverAPI) onWatchlist(ctx context.Context, kind string, id int64) bool {
	who := callerOf(ctx)
	if who == nil || d.db == nil {
		return false
	}
	var one int
	err := d.db.QueryRow(ctx, `SELECT 1 FROM user_watchlist_items WHERE user_id=$1 AND media_type=$2 AND tmdb_id=$3`, who.User.ID, kind, id).Scan(&one)
	return err == nil
}

func (r reqRow) mediaJSON(status int) map[string]any {
	m := map[string]any{"id": r.TMDB, "tmdbId": r.TMDB, "mediaType": r.Kind, "status": status, "status4k": 1}
	if r.TVDB != 0 {
		m["tvdbId"] = r.TVDB
	} else {
		m["tvdbId"] = nil
	}
	return m
}

// json is a request as nested inside mediaInfo (no media block).
func (r reqRow) json(withEmail bool) map[string]any {
	seasons := []any{}
	for _, n := range r.Seasons {
		seasons = append(seasons, map[string]any{"id": r.ID*1000 + int64(n), "seasonNumber": n, "status": r.Status})
	}
	o := map[string]any{"id": r.ID, "status": r.Status, "type": r.Kind, "is4k": false, "isAutoRequest": r.IsAuto, "seasons": seasons,
		"requestedBy": r.Requester.json(withEmail), "modifiedBy": userJSON(r.Modifier, withEmail),
		"createdAt": r.Created, "updatedAt": r.Updated, "profileId": nil, "profileName": nil}
	if r.ProfileID > 0 {
		o["profileId"], o["profileName"] = r.ProfileID, r.ProfileName
	}
	return o
}

// json is an issue; media is the optional media block.
func (i issueRow) json(media map[string]any, withEmail bool) map[string]any {
	o := map[string]any{"id": i.ID, "issueType": i.Type, "status": i.Status, "problemSeason": i.Season, "problemEpisode": i.Episode,
		"createdBy": i.Creator.json(withEmail), "modifiedBy": userJSON(i.Modifier, withEmail), "createdAt": i.Created, "updatedAt": i.Updated,
		"mediaType": i.Kind, "tmdbId": i.TMDB, "message": i.Message}
	if media != nil {
		o["media"] = media
	}
	return o
}
