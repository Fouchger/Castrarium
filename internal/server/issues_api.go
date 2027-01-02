package server

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"castrarium/internal/auth"
)

// Issues: Seerr's /issue routes. Titles are identified by TMDB id; the body carries mediaType, which Seerr
// does not need because it keeps its own media rows. Without mediaType the library is asked.

const maxMessage = 4000

type commentRow struct {
	ID      int64
	IssueID int64
	User    userRef
	Message string
	Created time.Time
	Updated time.Time
}

func canViewAllIssues(perms int64) bool {
	return auth.HasAny(perms, auth.ManageIssues, auth.ViewIssues)
}

func (d *discoverAPI) comments(ctx context.Context, ids []int64) (map[int64][]commentRow, error) {
	out := map[int64][]commentRow{}
	rows, err := d.db.Query(ctx, `SELECT c.id, c.issue_id, c.user_id, `+dispExpr("u")+`, u.email, u.avatar, c.message, c.created_at, c.updated_at
		FROM issue_comments c JOIN users u ON u.id = c.user_id WHERE c.issue_id = ANY($1) ORDER BY c.id`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var c commentRow
		if err := rows.Scan(&c.ID, &c.IssueID, &c.User.ID, &c.User.Name, &c.User.Email, &c.User.Avatar, &c.Message, &c.Created, &c.Updated); err != nil {
			return nil, err
		}
		out[c.IssueID] = append(out[c.IssueID], c)
	}
	return out, rows.Err()
}

func (d *discoverAPI) renderIssues(ctx context.Context, rows []issueRow) ([]map[string]any, error) {
	ids := make([]int64, len(rows))
	keys := make([]titleKey, len(rows))
	for i, x := range rows {
		ids[i], keys[i] = x.ID, titleKey{x.Kind, x.TMDB}
	}
	cm, err := d.comments(ctx, ids)
	if err != nil {
		return nil, err
	}
	states, err := d.loadStates(ctx, keys, false)
	if err != nil {
		return nil, err
	}
	who := callerOf(ctx)
	withEmail := who != nil && auth.Has(who.User.Permissions, auth.ManageUsers)
	out := make([]map[string]any, len(rows))
	for i, x := range rows {
		media := map[string]any{"id": x.TMDB, "tmdbId": x.TMDB, "mediaType": x.Kind, "status": max(states[keys[i]].status(), 1), "status4k": 1}
		o := x.json(media, withEmail)
		cs := []any{}
		for _, c := range cm[x.ID] {
			cs = append(cs, map[string]any{"id": c.ID, "message": c.Message, "user": c.User.json(withEmail), "createdAt": c.Created, "updatedAt": c.Updated})
		}
		o["comments"] = cs
		out[i] = o
	}
	return out, nil
}

func (d *discoverAPI) issueByID(w http.ResponseWriter, r *http.Request) (issueRow, bool) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return issueRow{}, false
	}
	rows, err := d.queryIssues(r.Context(), `WHERE i.id = $1`, id)
	if err != nil {
		d.dbFail(w, err, "retrieve the issue")
		return issueRow{}, false
	}
	if len(rows) == 0 {
		writeErr(w, http.StatusNotFound, "Issue not found.")
		return issueRow{}, false
	}
	return rows[0], true
}

func (d *discoverAPI) respondIssue(w http.ResponseWriter, r *http.Request, id int64, code int) {
	rows, err := d.queryIssues(r.Context(), `WHERE i.id = $1`, id)
	if err != nil || len(rows) == 0 {
		d.dbFail(w, errOr(err), "read the issue")
		return
	}
	out, err := d.renderIssues(r.Context(), rows)
	if err != nil {
		d.dbFail(w, err, "read the issue")
		return
	}
	writeJSON(w, code, out[0])
}

func (d *discoverAPI) createIssue(w http.ResponseWriter, r *http.Request) {
	who := identityOf(r).User
	if !auth.HasAny(who.Permissions, auth.ManageIssues, auth.CreateIssues) {
		writeErr(w, http.StatusForbidden, "you do not have permission to do this")
		return
	}
	var in struct {
		IssueType      int    `json:"issueType"`
		Message        string `json:"message"`
		MediaID        int64  `json:"mediaId"`
		MediaType      string `json:"mediaType"`
		ProblemSeason  int    `json:"problemSeason"`
		ProblemEpisode int    `json:"problemEpisode"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.Message = strings.TrimSpace(in.Message)
	if in.IssueType < 1 || in.IssueType > 4 || in.Message == "" || len(in.Message) > maxMessage || in.MediaID <= 0 ||
		in.ProblemSeason < 0 || in.ProblemSeason > 999 || in.ProblemEpisode < 0 || in.ProblemEpisode > 9999 {
		writeErr(w, http.StatusBadRequest, "Invalid issue.")
		return
	}
	ctx := r.Context()
	if !validKind(in.MediaType) {
		rows, err := d.db.Query(ctx, `SELECT DISTINCT media_type FROM media_items WHERE tmdb_id=$1`, in.MediaID)
		if err != nil {
			d.dbFail(w, err, "create the issue")
			return
		}
		var kinds []string
		for rows.Next() {
			var k string
			if rows.Scan(&k) == nil {
				kinds = append(kinds, k)
			}
		}
		rows.Close()
		if len(kinds) != 1 {
			writeErr(w, http.StatusNotFound, "Media does not exist.")
			return
		}
		in.MediaType = kinds[0]
	}
	// Only a title that is in the library can be reported, as in Seerr: the page offers the button for an available title
	// (a series that is partly available too), and the API refuses the rest.
	key := titleKey{in.MediaType, in.MediaID}
	states, err := d.loadStates(ctx, []titleKey{key}, false)
	if err != nil {
		d.dbFail(w, err, "create the issue")
		return
	}
	switch st := states[key].status(); {
	case st == 0:
		writeErr(w, http.StatusNotFound, "Media does not exist.")
		return
	case st == mediaAvailable || (st == mediaPartial && in.MediaType == "tv"):
	default:
		writeErr(w, http.StatusConflict, "Only a title that is available can be reported.")
		return
	}
	if _, err := d.fetch(ctx, "/"+in.MediaType+"/"+strconv.FormatInt(in.MediaID, 10), url.Values{"language": {"en"}}, tmdbStaticTTL); err != nil {
		d.fail(w, err, "the title")
		return
	}
	if in.MediaType == "movie" {
		in.ProblemSeason, in.ProblemEpisode = 0, 0
	}
	tx, err := d.db.Begin(ctx)
	if err != nil {
		d.dbFail(w, err, "create the issue")
		return
	}
	defer tx.Rollback(ctx)
	var id int64
	if err := tx.QueryRow(ctx, `INSERT INTO issues(issue_type, media_type, tmdb_id, problem_season, problem_episode, created_by)
		VALUES($1,$2,$3,$4,$5,$6) RETURNING id`, in.IssueType, in.MediaType, in.MediaID, in.ProblemSeason, in.ProblemEpisode, who.ID).Scan(&id); err != nil {
		d.dbFail(w, err, "create the issue")
		return
	}
	if _, err := tx.Exec(ctx, `INSERT INTO issue_comments(issue_id, user_id, message) VALUES($1,$2,$3)`, id, who.ID, in.Message); err != nil {
		d.dbFail(w, err, "create the issue")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		d.dbFail(w, err, "create the issue")
		return
	}
	d.respondIssue(w, r, id, http.StatusCreated)
}

func (d *discoverAPI) listIssues(w http.ResponseWriter, r *http.Request) {
	who := identityOf(r).User
	if !auth.HasAny(who.Permissions, auth.ManageIssues, auth.ViewIssues, auth.CreateIssues) {
		writeErr(w, http.StatusForbidden, "you do not have permission to do this")
		return
	}
	q := r.URL.Query()
	take, skip := paging(q, 10)
	where, args := []string{"true"}, []any{}
	switch q.Get("filter") {
	case "open":
		where = append(where, "i.status = 1")
	case "resolved":
		where = append(where, "i.status = 2")
	}
	owner := int64(0)
	if !canViewAllIssues(who.Permissions) {
		owner = who.ID
	} else if v, err := strconv.ParseInt(q.Get("createdBy"), 10, 64); err == nil && v > 0 {
		owner = v
	}
	if owner > 0 {
		args = append(args, owner)
		where = append(where, "i.created_by = $"+strconv.Itoa(len(args)))
	}
	col := "i.created_at"
	if q.Get("sort") == "modified" {
		col = "i.updated_at"
	}
	cond := strings.Join(where, " AND ")
	var total int64
	if err := d.db.QueryRow(r.Context(), `SELECT count(*) FROM issues i WHERE `+cond, args...).Scan(&total); err != nil {
		d.dbFail(w, err, "retrieve issues")
		return
	}
	args = append(args, take, skip)
	rows, err := d.queryIssues(r.Context(), `WHERE `+cond+` ORDER BY `+col+` DESC, i.id DESC LIMIT $`+strconv.Itoa(len(args)-1)+` OFFSET $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		d.dbFail(w, err, "retrieve issues")
		return
	}
	out, err := d.renderIssues(r.Context(), rows)
	if err != nil {
		d.dbFail(w, err, "retrieve issues")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"pageInfo": pageInfo(take, skip, total), "results": out})
}

func (d *discoverAPI) issueCount(w http.ResponseWriter, r *http.Request) {
	who := identityOf(r).User
	if !auth.HasAny(who.Permissions, auth.ManageIssues, auth.ViewIssues, auth.CreateIssues) {
		writeErr(w, http.StatusForbidden, "you do not have permission to do this")
		return
	}
	where, args := "true", []any{}
	if !canViewAllIssues(who.Permissions) {
		where, args = "created_by = $1", []any{who.ID}
	}
	var total, video, audio, subs, others, open, closed int64
	err := d.db.QueryRow(r.Context(), `SELECT count(*), count(*) FILTER (WHERE issue_type=1), count(*) FILTER (WHERE issue_type=2),
		count(*) FILTER (WHERE issue_type=3), count(*) FILTER (WHERE issue_type=4), count(*) FILTER (WHERE status=1), count(*) FILTER (WHERE status=2)
		FROM issues WHERE `+where, args...).Scan(&total, &video, &audio, &subs, &others, &open, &closed)
	if err != nil {
		d.dbFail(w, err, "retrieve issue counts")
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"total": total, "video": video, "audio": audio, "subtitles": subs, "others": others, "open": open, "closed": closed})
}

func (d *discoverAPI) getIssue(w http.ResponseWriter, r *http.Request) {
	who := identityOf(r).User
	x, ok := d.issueByID(w, r)
	if !ok {
		return
	}
	if x.Creator.ID != who.ID && !canViewAllIssues(who.Permissions) {
		writeErr(w, http.StatusForbidden, "You do not have permission to view this issue.")
		return
	}
	d.respondIssue(w, r, x.ID, http.StatusOK)
}

func (d *discoverAPI) commentIssue(w http.ResponseWriter, r *http.Request) {
	who := identityOf(r).User
	x, ok := d.issueByID(w, r)
	if !ok {
		return
	}
	if x.Creator.ID != who.ID && !auth.Has(who.Permissions, auth.ManageIssues) {
		writeErr(w, http.StatusForbidden, "You do not have permission to comment on this issue.")
		return
	}
	var in struct {
		Message string `json:"message"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.Message = strings.TrimSpace(in.Message)
	if in.Message == "" || len(in.Message) > maxMessage {
		writeErr(w, http.StatusBadRequest, "Invalid comment.")
		return
	}
	if _, err := d.db.Exec(r.Context(), `INSERT INTO issue_comments(issue_id, user_id, message) VALUES($1,$2,$3)`, x.ID, who.ID, in.Message); err != nil {
		d.dbFail(w, err, "add the comment")
		return
	}
	_, _ = d.db.Exec(r.Context(), `UPDATE issues SET updated_at=now() WHERE id=$1`, x.ID)
	d.respondIssue(w, r, x.ID, http.StatusOK)
}

func (d *discoverAPI) setIssueStatus(w http.ResponseWriter, r *http.Request) {
	who := identityOf(r).User
	x, ok := d.issueByID(w, r)
	if !ok {
		return
	}
	if x.Creator.ID != who.ID && !auth.Has(who.Permissions, auth.ManageIssues) {
		writeErr(w, http.StatusForbidden, "You do not have permission to modify this issue.")
		return
	}
	var st int
	switch r.PathValue("status") {
	case "open":
		st = issueOpen
	case "resolved":
		st = issueResolved
	default:
		writeErr(w, http.StatusBadRequest, "You must provide a valid status.")
		return
	}
	if _, err := d.db.Exec(r.Context(), `UPDATE issues SET status=$1, modified_by=$2, updated_at=now() WHERE id=$3`, st, who.ID, x.ID); err != nil {
		d.dbFail(w, err, "update the issue")
		return
	}
	d.respondIssue(w, r, x.ID, http.StatusOK)
}

func (d *discoverAPI) deleteIssue(w http.ResponseWriter, r *http.Request) {
	who := identityOf(r).User
	x, ok := d.issueByID(w, r)
	if !ok {
		return
	}
	if x.Creator.ID != who.ID && !auth.Has(who.Permissions, auth.ManageIssues) {
		writeErr(w, http.StatusForbidden, "You do not have permission to delete this issue.")
		return
	}
	if _, err := d.db.Exec(r.Context(), `DELETE FROM issues WHERE id=$1`, x.ID); err != nil {
		d.dbFail(w, err, "delete the issue")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
