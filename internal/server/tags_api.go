package server

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strings"

	"castrarium/internal/auth"
)

// Settings > Tags and Auto Tagging (issue #451, Release v0.0.6). Tags are one shared list with no type; the page shows how many
// movies, series and artists use each (Radarr and Sonarr show the same counts). Auto Tagging rules have a type (movie or tv).
// Written for Castrarium after the Tags and Auto Tagging settings of Radarr and Sonarr.

type tagsAPI struct{ d *discoverAPI }

func newTagsAPI(d *discoverAPI) *tagsAPI { return &tagsAPI{d: d} }

func (ta *tagsAPI) routes(mux *http.ServeMux) {
	read := func(f http.HandlerFunc) http.Handler { return need(f) }
	write := func(f http.HandlerFunc) http.Handler { return need(f, auth.ManageSettings) }
	mux.Handle("GET /api/v1/tags", read(ta.list))
	mux.Handle("POST /api/v1/tags", write(ta.create))
	mux.Handle("PUT /api/v1/tags/{label}", write(ta.rename))
	mux.Handle("DELETE /api/v1/tags/{label}", write(ta.remove))
	mux.Handle("GET /api/v1/autotagging", read(ta.rules))
	mux.Handle("POST /api/v1/autotagging", write(ta.saveRule))
	mux.Handle("PUT /api/v1/autotagging/{id}", write(ta.saveRule))
	mux.Handle("DELETE /api/v1/autotagging/{id}", write(ta.deleteRule))
	mux.Handle("POST /api/v1/autotagging/apply", write(ta.apply))
}

// itemTables are the tables whose rows carry tag labels.
var itemTables = []struct{ key, table string }{{"movies", "library_movies"}, {"series", "library_series"}, {"artists", "library_artists"}}

func (ta *tagsAPI) list(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	type row struct {
		Label string         `json:"label"`
		Usage map[string]int `json:"usage"`
		Total int            `json:"total"`
	}
	m := map[string]*row{}
	get := func(l string) *row {
		if m[l] == nil {
			m[l] = &row{Label: l, Usage: map[string]int{}}
		}
		return m[l]
	}
	rs, err := ta.d.db.Query(ctx, `SELECT label FROM tags`)
	if err != nil {
		ta.d.dbFail(w, err, "read the tags")
		return
	}
	for rs.Next() {
		var l string
		if rs.Scan(&l) == nil {
			get(l)
		}
	}
	rs.Close()
	for _, it := range itemTables {
		rs, err := ta.d.db.Query(ctx, `SELECT t, count(*) FROM (SELECT unnest(tags) AS t FROM `+it.table+`) x GROUP BY t`)
		if err != nil {
			ta.d.dbFail(w, err, "count the tags")
			return
		}
		for rs.Next() {
			var l string
			var n int
			if rs.Scan(&l, &n) == nil {
				x := get(l)
				x.Usage[it.key], x.Total = n, x.Total+n
			}
		}
		rs.Close()
	}
	out := make([]*row, 0, len(m))
	for _, x := range m {
		out = append(out, x)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Label < out[j].Label })
	writeJSON(w, http.StatusOK, map[string]any{"tags": out})
}

func oneTag(s string) (string, bool) {
	c := cleanTags([]string{s})
	if len(c) != 1 || strings.ContainsAny(c[0], ",/") {
		return "", false
	}
	return c[0], true
}

func (ta *tagsAPI) create(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Label string `json:"label"`
	}
	if !decode(w, r, &in) {
		return
	}
	l, ok := oneTag(in.Label)
	if !ok {
		writeErr(w, http.StatusBadRequest, "A tag is one word or phrase of up to 50 characters, without commas.")
		return
	}
	if _, err := ta.d.db.Exec(r.Context(), `INSERT INTO tags(label) VALUES($1) ON CONFLICT DO NOTHING`, l); err != nil {
		ta.d.dbFail(w, err, "save the tag")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"label": l})
}

// rename changes the label in the list and on every item that carries it. Renaming onto an existing tag merges the two.
func (ta *tagsAPI) rename(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Label string `json:"label"`
	}
	if !decode(w, r, &in) {
		return
	}
	from, ok1 := oneTag(r.PathValue("label"))
	to, ok2 := oneTag(in.Label)
	if !ok1 || !ok2 {
		writeErr(w, http.StatusBadRequest, "A tag is one word or phrase of up to 50 characters, without commas.")
		return
	}
	if err := ta.changeLabel(r.Context(), from, to); err != nil {
		ta.d.dbFail(w, err, "rename the tag")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"label": to})
}

// changeLabel replaces from by to (to "" removes it) in the list, the items and the rules.
func (ta *tagsAPI) changeLabel(ctx context.Context, from, to string) error {
	tx, err := ta.d.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for _, it := range itemTables {
		q := `UPDATE ` + it.table + ` SET tags = (SELECT COALESCE(array_agg(DISTINCT x ORDER BY x),'{}') FROM unnest(array_replace(tags,$1,$2)) x) WHERE $1 = ANY(tags)`
		if to == "" {
			q = `UPDATE ` + it.table + ` SET tags = array_remove(tags,$1) WHERE $1 = ANY(tags)`
		}
		args := []any{from, to}
		if to == "" {
			args = args[:1]
		}
		if _, err := tx.Exec(ctx, q, args...); err != nil {
			return err
		}
	}
	rq := `UPDATE auto_tagging_rules SET tags = (SELECT COALESCE(array_agg(DISTINCT x ORDER BY x),'{}') FROM unnest(array_replace(tags,$1,$2)) x) WHERE $1 = ANY(tags)`
	if to == "" {
		rq = `UPDATE auto_tagging_rules SET tags = array_remove(tags,$1) WHERE $1 = ANY(tags)`
	}
	rargs := []any{from, to}
	if to == "" {
		rargs = rargs[:1]
	}
	if _, err := tx.Exec(ctx, rq, rargs...); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM tags WHERE label=$1`, from); err != nil {
		return err
	}
	if to != "" {
		if _, err := tx.Exec(ctx, `INSERT INTO tags(label) VALUES($1) ON CONFLICT DO NOTHING`, to); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (ta *tagsAPI) remove(w http.ResponseWriter, r *http.Request) {
	l, ok := oneTag(r.PathValue("label"))
	if !ok {
		writeErr(w, http.StatusBadRequest, "Unknown tag.")
		return
	}
	if err := ta.changeLabel(r.Context(), l, ""); err != nil {
		ta.d.dbFail(w, err, "delete the tag")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- Auto Tagging ----

type atCondition struct {
	Type  string `json:"type"`  // genre, network (series only) or year
	Op    string `json:"op"`    // genre and network: is; year: eq, gte, lte
	Value string `json:"value"` // the genre or network name, or the year
}

type atRule struct {
	ID                  int64         `json:"id"`
	Name                string        `json:"name"`
	MediaType           string        `json:"mediaType"`
	RemoveAutomatically bool          `json:"removeTagsAutomatically"`
	Conditions          []atCondition `json:"conditions"`
	Tags                []string      `json:"tags"`
}

func (ru *atRule) validate() string {
	ru.Name = strings.TrimSpace(ru.Name)
	ru.Tags = cleanTags(ru.Tags)
	switch {
	case ru.Name == "" || len(ru.Name) > 100:
		return "Give the rule a name."
	case ru.MediaType != "movie" && ru.MediaType != "tv":
		return "A rule is for movies or for series."
	case len(ru.Tags) == 0:
		return "Choose at least one tag."
	case len(ru.Conditions) == 0 || len(ru.Conditions) > 20:
		return "Add at least one condition."
	}
	for i, c := range ru.Conditions {
		c.Value = strings.TrimSpace(c.Value)
		ru.Conditions[i] = c
		switch c.Type {
		case "genre":
			if c.Op != "is" && c.Op != "isNot" || c.Value == "" {
				return "A genre condition needs is or is not, and a genre."
			}
		case "network":
			if ru.MediaType != "tv" {
				return "Network conditions are for series."
			}
			if c.Op != "is" && c.Op != "isNot" || c.Value == "" {
				return "A network condition needs is or is not, and a network."
			}
		case "year":
			if c.Op != "eq" && c.Op != "gte" && c.Op != "lte" || atoi(c.Value) < 1800 || atoi(c.Value) > 2200 {
				return "A year condition needs =, ≥ or ≤, and a year."
			}
		default:
			return "A condition is on genre, network or year."
		}
	}
	return ""
}

func atoi(s string) int {
	n := 0
	for _, ch := range s {
		if ch < '0' || ch > '9' || n > 100000 {
			return -1
		}
		n = n*10 + int(ch-'0')
	}
	if s == "" {
		return -1
	}
	return n
}

// matches: every condition must hold (Sonarr and Radarr ask for every "required" one; here they are all required).
func (ru atRule) matches(genres []string, network string, year int) bool {
	for _, c := range ru.Conditions {
		var ok bool
		switch c.Type {
		case "genre":
			has := false
			for _, g := range genres {
				if strings.EqualFold(g, c.Value) {
					has = true
				}
			}
			ok = has == (c.Op == "is")
		case "network":
			ok = strings.EqualFold(network, c.Value) == (c.Op == "is")
		case "year":
			y := atoi(c.Value)
			ok = c.Op == "eq" && year == y || c.Op == "gte" && year >= y || c.Op == "lte" && year <= y
		}
		if !ok {
			return false
		}
	}
	return true
}

func (ta *tagsAPI) loadRules(ctx context.Context) ([]atRule, error) {
	rs, err := ta.d.db.Query(ctx, `SELECT id, name, media_type, remove_tags_automatically, conditions, tags FROM auto_tagging_rules ORDER BY lower(name)`)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	out := []atRule{}
	for rs.Next() {
		var ru atRule
		var raw []byte
		if rs.Scan(&ru.ID, &ru.Name, &ru.MediaType, &ru.RemoveAutomatically, &raw, &ru.Tags) != nil {
			continue
		}
		_ = json.Unmarshal(raw, &ru.Conditions)
		out = append(out, ru)
	}
	return out, rs.Err()
}

func (ta *tagsAPI) rules(w http.ResponseWriter, r *http.Request) {
	rules, err := ta.loadRules(r.Context())
	if err != nil {
		ta.d.dbFail(w, err, "read the auto tagging rules")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rules": rules})
}

func (ta *tagsAPI) saveRule(w http.ResponseWriter, r *http.Request) {
	var ru atRule
	if !decode(w, r, &ru) {
		return
	}
	if msg := ru.validate(); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	raw, _ := json.Marshal(ru.Conditions)
	ctx := r.Context()
	var err error
	if id, ok := pathIDOpt(r); ok {
		var n int64
		err = ta.d.db.QueryRow(ctx, `UPDATE auto_tagging_rules SET name=$2, media_type=$3, remove_tags_automatically=$4, conditions=$5, tags=$6 WHERE id=$1 RETURNING id`,
			id, ru.Name, ru.MediaType, ru.RemoveAutomatically, raw, ru.Tags).Scan(&n)
		if err != nil {
			writeErr(w, http.StatusNotFound, "That rule does not exist.")
			return
		}
		ru.ID = id
	} else {
		err = ta.d.db.QueryRow(ctx, `INSERT INTO auto_tagging_rules(name, media_type, remove_tags_automatically, conditions, tags) VALUES($1,$2,$3,$4,$5) RETURNING id`,
			ru.Name, ru.MediaType, ru.RemoveAutomatically, raw, ru.Tags).Scan(&ru.ID)
		if err != nil {
			if strings.Contains(err.Error(), "auto_tagging_rules_name") {
				writeErr(w, http.StatusConflict, "A rule with that name exists.")
				return
			}
			ta.d.dbFail(w, err, "save the rule")
			return
		}
	}
	if _, err := ta.applyRules(ctx); err != nil {
		ta.d.dbFail(w, err, "apply the rules")
		return
	}
	writeJSON(w, http.StatusOK, ru)
}

func pathIDOpt(r *http.Request) (int64, bool) {
	s := r.PathValue("id")
	n := atoi(s)
	return int64(n), s != "" && n > 0
}

func (ta *tagsAPI) deleteRule(w http.ResponseWriter, r *http.Request) {
	id, ok := pathIDOpt(r)
	if !ok {
		writeErr(w, http.StatusNotFound, "That rule does not exist.")
		return
	}
	if _, err := ta.d.db.Exec(r.Context(), `DELETE FROM auto_tagging_rules WHERE id=$1`, id); err != nil {
		ta.d.dbFail(w, err, "delete the rule")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (ta *tagsAPI) apply(w http.ResponseWriter, r *http.Request) {
	n, err := ta.applyRules(r.Context())
	if err != nil {
		ta.d.dbFail(w, err, "apply the rules")
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"changed": n})
}

// applyRules gives each matching movie and series the tags of the rules; a rule that removes tags automatically also takes
// its tags off the items that no longer match. It returns how many items changed.
func (ta *tagsAPI) applyRules(ctx context.Context) (int, error) {
	rules, err := ta.loadRules(ctx)
	if err != nil {
		return 0, err
	}
	changed := 0
	for _, media := range []string{"movie", "tv"} {
		table, net := "library_movies", "''"
		if media == "tv" {
			table, net = "library_series", "network"
		}
		rs, err := ta.d.db.Query(ctx, `SELECT id, genres, `+net+`, year, tags FROM `+table)
		if err != nil {
			return changed, err
		}
		type item struct {
			id      int64
			genres  []string
			network string
			year    int
			tags    []string
		}
		var items []item
		for rs.Next() {
			var it item
			if rs.Scan(&it.id, &it.genres, &it.network, &it.year, &it.tags) == nil {
				items = append(items, it)
			}
		}
		rs.Close()
		for _, it := range items {
			next := append([]string{}, it.tags...)
			for _, ru := range rules {
				if ru.MediaType != media {
					continue
				}
				if ru.matches(it.genres, it.network, it.year) {
					next = append(next, ru.Tags...)
				} else if ru.RemoveAutomatically {
					drop := map[string]bool{}
					for _, t := range ru.Tags {
						drop[t] = true
					}
					kept := next[:0:0]
					for _, t := range next {
						if !drop[t] {
							kept = append(kept, t)
						}
					}
					next = kept
				}
			}
			next = cleanTags(next)
			if strings.Join(next, ",") != strings.Join(cleanTags(it.tags), ",") {
				if _, err := ta.d.db.Exec(ctx, `UPDATE `+table+` SET tags=$2 WHERE id=$1`, it.id, next); err != nil {
					return changed, err
				}
				changed++
			}
		}
	}
	return changed, nil
}
