// Parts of this file are a translation of Sonarr, Radarr and Lidarr (GPL-3.0): the naming settings of
// src/NzbDrone.Core/Organizer/NamingConfig.cs and the example names of its Naming settings page
// (NamingConfigResource, FileNameBuilder.GetSampleResult). See THIRD_PARTY_LICENSES/*/NOTICE.md.

package server

import (
	"context"
	"encoding/json"
	"net/http"

	"castrarium/internal/auth"
	"castrarium/internal/organize"
)

// naming loads the naming settings of an app ("series", "movie" or "music"): what was saved, over the defaults.
func (d *discoverAPI) naming(ctx context.Context, media string) organize.Naming {
	n := organize.Default(media)
	var raw []byte
	if err := d.db.QueryRow(ctx, `SELECT config FROM naming_config WHERE media_type=$1`, media).Scan(&raw); err == nil {
		// a saved row was validated; a field it does not have keeps its default
		_ = json.Unmarshal(raw, &n)
	}
	return n
}

type namingAPI struct{ d *discoverAPI }

func newNamingAPI(d *discoverAPI) *namingAPI { return &namingAPI{d: d} }

func (na *namingAPI) routes(mux *http.ServeMux) {
	read := func(f http.HandlerFunc) http.Handler { return need(f) }
	write := func(f http.HandlerFunc) http.Handler { return need(f, auth.ManageSettings) }
	mux.Handle("GET /api/v1/settings/naming", read(na.get))
	mux.Handle("PUT /api/v1/settings/naming/{media}", write(na.put))
	mux.Handle("POST /api/v1/settings/naming/{media}/example", write(na.example))
}

func validMedia(m string) bool {
	for _, x := range organize.MediaTypes {
		if x == m {
			return true
		}
	}
	return false
}

// get is GET /settings/naming: the settings and the defaults of every app, and the choices of the selects.
func (na *namingAPI) get(w http.ResponseWriter, r *http.Request) {
	cur, def := map[string]organize.Naming{}, map[string]organize.Naming{}
	for _, m := range organize.MediaTypes {
		cur[m], def[m] = na.d.naming(r.Context(), m), organize.Default(m)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"settings": cur, "defaults": def,
		"colonReplacements": organize.ColonModes, "multiEpisodeStyles": organize.MultiEpisodeStyles,
	})
}

// put is PUT /settings/naming/{media}: validated before it is saved.
func (na *namingAPI) put(w http.ResponseWriter, r *http.Request) {
	media := r.PathValue("media")
	if !validMedia(media) {
		writeErr(w, http.StatusNotFound, "Unknown media type.")
		return
	}
	n := organize.Default(media)
	if !decode(w, r, &n) {
		return
	}
	if msg := n.Validate(media); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	raw, _ := json.Marshal(n)
	if _, err := na.d.db.Exec(r.Context(), `INSERT INTO naming_config(media_type, config) VALUES($1,$2)
		ON CONFLICT (media_type) DO UPDATE SET config=EXCLUDED.config, updated_at=now()`, media, raw); err != nil {
		na.d.dbFail(w, err, "save the naming settings")
		return
	}
	writeJSON(w, http.StatusOK, n)
}

// example is POST /settings/naming/{media}/example: the names these settings would give to a sample, so the page
// can show what a format does while it is edited. Nothing is saved.
func (na *namingAPI) example(w http.ResponseWriter, r *http.Request) {
	media := r.PathValue("media")
	if !validMedia(media) {
		writeErr(w, http.StatusNotFound, "Unknown media type.")
		return
	}
	n := organize.Default(media)
	if !decode(w, r, &n) {
		return
	}
	if msg := n.Validate(media); msg != "" {
		writeJSON(w, http.StatusOK, map[string]any{"error": msg})
		return
	}
	var ex []map[string]string
	add := func(label, name string) { ex = append(ex, map[string]string{"label": label, "name": name}) }
	switch media {
	case "series":
		s := organize.Series{Title: "The Series Title! (2010)", Year: 0}
		e := organize.Episode{Season: 1, Numbers: []int{1}, Titles: []string{"Episode Title (1)"}}
		two := organize.Episode{Season: 1, Numbers: []int{1, 2}, Titles: []string{"Episode Title (1)", "Episode Title (2)"}}
		daily := organize.Episode{Season: 1, Numbers: []int{1}, Titles: []string{"Episode Title (1)"}, AirDate: "2013-10-30"}
		add("Single episode", n.EpisodeFile(s, e, "HDTV-720p", ".mkv", false, false))
		add("Multi-episode", n.EpisodeFile(s, two, "HDTV-720p", ".mkv", false, false))
		add("Daily episode", n.EpisodeFile(s, daily, "HDTV-720p", ".mkv", false, true))
		add("Season folder", n.SeasonFolderName(1))
		add("Specials folder", n.SeasonFolderName(0))
	case "movie":
		m := organize.Movie{Title: "The Movie: Title", Year: 2010, ImdbID: "tt1375666", TmdbID: 27205}
		add("Movie file", n.MovieFile(m, "Bluray-1080p", ".mkv"))
		add("Movie folder", n.MovieFolderName(m))
	case "music":
		t := organize.Track{Artist: "Artist Name", Album: "Album Title", Title: "Track Title", Year: 2019, Disc: 1, Number: 1}
		add("Single disc", n.TrackPath(t, ".flac"))
		t.MultiDisc, t.Disc = true, 2
		add("Multi-disc", n.TrackPath(t, ".flac"))
		add("Artist folder", n.ArtistFolderName("Artist Name"))
	}
	writeJSON(w, http.StatusOK, map[string]any{"examples": ex})
}
