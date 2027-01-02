package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"castrarium/internal/auth"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Settings > Custom Formats (issue #447): one shared list of named rules on release attributes, as in Sonarr and Radarr. A
// format has specifications; a quality profile gives each format a score, a minimum score and an "upgrade until" score.
// How a format matches follows Sonarr and Radarr: every Required specification must match, and of the others at least one
// must (when there are any); a Negate flips what a specification says. The specification types are the ones that can be
// read from a release as an indexer lists it (title, size, indexer), and the names in this file are our own.

const (
	specTitle      = "releaseTitle"
	specGroup      = "releaseGroup"
	specEdition    = "edition"
	specLanguage   = "language"
	specIndexer    = "indexer"
	specSize       = "size"
	specSource     = "source"
	specResolution = "resolution"
	specModifier   = "qualityModifier"
)

// specTypes lists them with the kind of value each takes, for the page.
var specTypes = []map[string]any{
	{"type": specTitle, "name": "Release Title", "value": "regex"},
	{"type": specGroup, "name": "Release Group", "value": "regex"},
	{"type": specEdition, "name": "Edition", "value": "regex"},
	{"type": specLanguage, "name": "Language", "value": "select", "options": []string{}},
	{"type": specIndexer, "name": "Indexer", "value": "regex"},
	{"type": specSize, "name": "Size", "value": "size"},
	{"type": specSource, "name": "Source", "value": "select", "options": []string{"Bluray", "Remux", "WEBDL", "WEBRip", "HDTV", "DVD", "TELESYNC", "CAM"}},
	{"type": specResolution, "name": "Resolution", "value": "select", "options": []string{"2160p", "1080p", "720p", "576p", "480p"}},
	{"type": specModifier, "name": "Quality Modifier", "value": "select", "options": []string{"Remux", "BR-DISK", "Raw-HD", "Regional", "Screener"}},
}

type formatSpec struct {
	Type     string  `json:"type"`
	Name     string  `json:"name"`
	Value    string  `json:"value"`         // a regex, or one of the options
	Min      float64 `json:"min,omitempty"` // size, GB
	Max      float64 `json:"max,omitempty"`
	Negate   bool    `json:"negate"`
	Required bool    `json:"required"`
}

type customFormat struct {
	ID                  int64        `json:"id"`
	Name                string       `json:"name"`
	IncludeWhenRenaming bool         `json:"includeWhenRenaming"`
	Specs               []formatSpec `json:"specifications"`
}

// releaseInfo is what a format looks at.
type releaseInfo struct {
	Title, Indexer string
	Size           int64
}

var (
	reModifier = map[string]*regexp.Regexp{
		"Remux":    regexp.MustCompile(`(?i)\bremux\b`),
		"BR-DISK":  regexp.MustCompile(`(?i)\b(?:bd25|bd50|bdmv|complete[ .]bluray|bluray[ .]disc)\b`),
		"Raw-HD":   regexp.MustCompile(`(?i)\braw-?hd\b`),
		"Regional": regexp.MustCompile(`(?i)\bregional\b`),
		"Screener": regexp.MustCompile(`(?i)\b(?:dvdscr|scr|screener)\b`),
	}
)

func (s formatSpec) matches(rel releaseInfo) bool {
	var ok bool
	q := parseQuality(rel.Title)
	switch s.Type {
	case specTitle:
		ok = regexMatch(s.Value, rel.Title)
	case specGroup:
		ok = q.Group != "" && regexMatch(s.Value, q.Group)
	case specEdition:
		ok = regexMatch(s.Value, rel.Title)
	case specIndexer:
		ok = regexMatch(s.Value, rel.Indexer)
	case specLanguage:
		for _, l := range q.Languages {
			if strings.EqualFold(l, s.Value) {
				ok = true
			}
		}
		if strings.EqualFold(s.Value, "English") && len(q.Languages) == 0 {
			ok = true // a release that names no language is taken as English, as the Queue shows Unknown only when nothing is known
		}
	case specSize:
		gb := float64(rel.Size) / (1 << 30)
		ok = gb >= s.Min && (s.Max <= 0 || gb <= s.Max)
	case specSource:
		ok = strings.EqualFold(q.Source, s.Value)
	case specResolution:
		ok = strings.EqualFold(q.Resolution, s.Value)
	case specModifier:
		if re := reModifier[s.Value]; re != nil {
			ok = re.MatchString(rel.Title)
		}
	}
	return ok != s.Negate
}

func regexMatch(pattern, s string) bool {
	re, err := regexp.Compile("(?i)" + pattern)
	return err == nil && re.MatchString(s)
}

// matches reports whether a release has the format.
func (f customFormat) matches(rel releaseInfo) bool {
	if len(f.Specs) == 0 {
		return false
	}
	anyOptional, optionalHit := false, false
	for _, s := range f.Specs {
		m := s.matches(rel)
		if s.Required {
			if !m {
				return false
			}
			continue
		}
		anyOptional = true
		optionalHit = optionalHit || m
	}
	return !anyOptional || optionalHit
}

// validate checks a format from a person or an import; it returns what is wrong, or "".
func (f *customFormat) validate() string {
	f.Name = strings.TrimSpace(f.Name)
	if f.Name == "" || len(f.Name) > 100 {
		return "A custom format needs a name (up to 100 characters)."
	}
	if len(f.Specs) == 0 {
		return "A custom format needs at least one specification."
	}
	if len(f.Specs) > 50 {
		return "A custom format can have up to 50 specifications."
	}
	known := map[string]map[string]any{}
	for _, t := range specTypes {
		known[t["type"].(string)] = t
	}
	for i := range f.Specs {
		s := &f.Specs[i]
		t := known[s.Type]
		if t == nil {
			return fmt.Sprintf("Specification %d has an unknown type.", i+1)
		}
		if s.Name = strings.TrimSpace(s.Name); s.Name == "" {
			s.Name = t["name"].(string)
		}
		switch t["value"] {
		case "regex":
			if s.Value = strings.TrimSpace(s.Value); s.Value == "" || len(s.Value) > 1000 {
				return fmt.Sprintf("%s needs a regular expression (up to 1000 characters).", s.Name)
			}
			if _, err := regexp.Compile("(?i)" + s.Value); err != nil {
				return fmt.Sprintf("%s: the regular expression is not valid.", s.Name)
			}
		case "size":
			if s.Min < 0 || s.Max < 0 || (s.Max > 0 && s.Max < s.Min) || s.Max > 100000 {
				return fmt.Sprintf("%s: give a minimum and a larger maximum in GB.", s.Name)
			}
			if s.Min == 0 && s.Max == 0 {
				return fmt.Sprintf("%s needs a minimum or a maximum.", s.Name)
			}
		case "select":
			if s.Type == specLanguage {
				if s.Value = strings.TrimSpace(s.Value); s.Value == "" {
					return s.Name + " needs a language."
				}
				break
			}
			ok := false
			for _, o := range t["options"].([]string) {
				ok = ok || o == s.Value
			}
			if !ok {
				return fmt.Sprintf("%s: choose one of the listed values.", s.Name)
			}
		}
	}
	return ""
}

// ---- storage and API ----

func (d *discoverAPI) loadFormats(ctx context.Context) []customFormat { return loadFormats(ctx, d.db) }

// loadFormats reads every custom format.
func loadFormats(ctx context.Context, db *pgxpool.Pool) []customFormat {
	rows, err := db.Query(ctx, `SELECT id, name, include_when_renaming, specs FROM custom_formats ORDER BY lower(name)`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []customFormat
	for rows.Next() {
		var f customFormat
		var raw []byte
		if rows.Scan(&f.ID, &f.Name, &f.IncludeWhenRenaming, &raw) == nil {
			_ = json.Unmarshal(raw, &f.Specs)
			out = append(out, f)
		}
	}
	return out
}

// formatNames are the names of the formats a release has, in the order of the list.
func formatNames(all []customFormat, rel releaseInfo) []string {
	out := []string{}
	for _, f := range all {
		if f.matches(rel) {
			out = append(out, f.Name)
		}
	}
	return out
}

// score is the sum of the profile's scores of the formats a release has.
func score(all []customFormat, scores map[string]int, rel releaseInfo) int {
	n := 0
	for _, f := range all {
		if f.matches(rel) {
			n += scores[strconv.FormatInt(f.ID, 10)]
		}
	}
	return n
}

func (d *discoverAPI) customFormatRoutes(mux *http.ServeMux) {
	w := func(f http.HandlerFunc) http.Handler { return need(f, auth.ManageSettings) }
	mux.Handle("GET /api/v1/customformat", w(d.listFormats))
	mux.Handle("POST /api/v1/customformat", w(d.saveFormat))
	mux.Handle("PUT /api/v1/customformat/{id}", w(d.saveFormat))
	mux.Handle("DELETE /api/v1/customformat/{id}", w(d.deleteFormat))
	mux.Handle("POST /api/v1/customformat/test", w(d.testFormats))
}

func (d *discoverAPI) listFormats(w http.ResponseWriter, r *http.Request) {
	list := d.loadFormats(r.Context())
	if list == nil {
		list = []customFormat{}
	}
	types := append([]map[string]any(nil), specTypes...)
	langs := []string{"English"}
	for _, l := range langList {
		langs = append(langs, l.name)
	}
	for i, t := range types {
		if t["type"] == specLanguage {
			c := map[string]any{}
			for k, v := range t {
				c[k] = v
			}
			c["options"] = langs
			types[i] = c
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"formats": list, "specificationTypes": types})
}

func (d *discoverAPI) saveFormat(w http.ResponseWriter, r *http.Request) {
	var id int64
	if v := r.PathValue("id"); v != "" {
		var ok bool
		if id, ok = pathInt(w, r, "id"); !ok {
			return
		}
	}
	var f customFormat
	if !decode(w, r, &f) {
		return
	}
	if msg := f.validate(); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	raw, _ := json.Marshal(f.Specs)
	var err error
	if id == 0 {
		err = d.db.QueryRow(r.Context(), `INSERT INTO custom_formats(name, include_when_renaming, specs) VALUES($1,$2,$3) RETURNING id`, f.Name, f.IncludeWhenRenaming, raw).Scan(&id)
	} else {
		var tag pgconn.CommandTag
		tag, err = d.db.Exec(r.Context(), `UPDATE custom_formats SET name=$2, include_when_renaming=$3, specs=$4, updated_at=now() WHERE id=$1`, id, f.Name, f.IncludeWhenRenaming, raw)
		if err == nil && tag.RowsAffected() == 0 {
			writeErr(w, http.StatusNotFound, "Custom format not found.")
			return
		}
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		writeErr(w, http.StatusConflict, "A custom format with that name already exists.")
		return
	}
	if err != nil {
		d.dbFail(w, err, "save the custom format")
		return
	}
	f.ID = id
	writeJSON(w, http.StatusOK, f)
}

// deleteFormat removes a format and its scores from every profile.
func (d *discoverAPI) deleteFormat(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	tag, err := d.db.Exec(r.Context(), `DELETE FROM custom_formats WHERE id=$1`, id)
	if err != nil {
		d.dbFail(w, err, "delete the custom format")
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "Custom format not found.")
		return
	}
	_, _ = d.db.Exec(r.Context(), `UPDATE quality_profiles SET format_scores = format_scores - $1::text WHERE format_scores ? $1::text`, strconv.FormatInt(id, 10))
	writeJSON(w, http.StatusOK, map[string]any{"id": id})
}

// testFormats is POST /customformat/test {title, size, indexer}: which formats a release name has. Nothing is saved; a
// format that is given in the body (not saved yet) is tried as well.
func (d *discoverAPI) testFormats(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title   string        `json:"title"`
		Indexer string        `json:"indexer"`
		SizeGB  float64       `json:"sizeGb"`
		Format  *customFormat `json:"format"`
	}
	if !decode(w, r, &in) {
		return
	}
	rel := releaseInfo{Title: in.Title, Indexer: in.Indexer, Size: int64(in.SizeGB * (1 << 30))}
	out := map[string]any{"formats": formatNames(d.loadFormats(r.Context()), rel)}
	if in.Format != nil {
		if msg := in.Format.validate(); msg != "" {
			out["error"] = msg
		} else {
			out["matches"] = in.Format.matches(rel)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// profileScores validates the format scores a profile body carries: only existing formats, scores within +-1,000,000.
func (d *discoverAPI) profileScores(ctx context.Context, in map[string]int) (map[string]int, string) {
	out := map[string]int{}
	if len(in) == 0 {
		return out, ""
	}
	have := map[string]bool{}
	for _, f := range d.loadFormats(ctx) {
		have[strconv.FormatInt(f.ID, 10)] = true
	}
	for k, v := range in {
		if !have[k] {
			return nil, "A score names a custom format that does not exist."
		}
		if v < -1_000_000 || v > 1_000_000 {
			return nil, "A score must be between -1,000,000 and 1,000,000."
		}
		if v != 0 {
			out[k] = v
		}
	}
	return out, ""
}

func scoresOf(raw []byte) map[string]int {
	m := map[string]int{}
	_ = json.Unmarshal(raw, &m)
	return m
}

// saveFormatScores stores the custom format scores, the minimum score and the "upgrade until" score of a profile when the
// body carries them; a body without them leaves them alone. It returns what is wrong, or "".
func (d *discoverAPI) saveFormatScores(ctx context.Context, id int64, in profileIn) string {
	if in.FormatScores != nil {
		scores, msg := d.profileScores(ctx, in.FormatScores)
		if msg != "" {
			return msg
		}
		raw, _ := json.Marshal(scores)
		if _, err := d.db.Exec(ctx, `UPDATE quality_profiles SET format_scores=$2 WHERE id=$1`, id, raw); err != nil {
			return "The custom format scores could not be saved."
		}
	}
	for col, v := range map[string]*int{"min_format_score": in.MinFormatScore, "cutoff_format_score": in.CutoffFormatScore} {
		if v == nil {
			continue
		}
		if *v < -1_000_000 || *v > 1_000_000 {
			return "A score must be between -1,000,000 and 1,000,000."
		}
		if _, err := d.db.Exec(ctx, `UPDATE quality_profiles SET `+col+`=$2 WHERE id=$1`, id, *v); err != nil {
			return "The custom format scores could not be saved."
		}
	}
	return ""
}
