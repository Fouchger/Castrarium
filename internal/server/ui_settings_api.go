package server

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"castrarium/internal/auth"
)

// Settings > UI (issue #452, Release v0.0.6): how dates, times, the week, the theme and the language are shown, one page for
// movies and series. Defaults are the ones Fouchger confirmed: week starts Monday, short date "25 Mar 2014", long date
// "Tuesday, 25 March 2014", 24-hour time. Every signed-in person reads them; Manage Settings changes them. The page formats
// in the browser (web/static/js/uiformat.js); the server keeps and validates the choices.

type uiSettings struct {
	FirstDayOfWeek    int    `json:"firstDayOfWeek"`    // 0 Sunday, 1 Monday, 6 Saturday
	WeekColumnHeader  string `json:"weekColumnHeader"`  // token format, e.g. "ddd MM/dd"
	ShortDateFormat   string `json:"shortDateFormat"`   // token format, e.g. "d MMM yyyy"
	LongDateFormat    string `json:"longDateFormat"`    // token format, e.g. "dddd, d MMMM yyyy"
	TimeFormat        string `json:"timeFormat"`        // "24h" or "12h"
	TimeZone          string `json:"timeZone"`          // an IANA name; empty is the browser's own zone
	ShowRelativeDates bool   `json:"showRelativeDates"` // Today, Yesterday, Tomorrow
	Theme             string `json:"theme"`             // auto, light, dark
	HeaderColor       string `json:"headerColor"`       // full, none
	ColorImpaired     bool   `json:"colorImpairedMode"`
	Language          string `json:"language"`          // UI language; English until the translations (#117)
	RuntimeFormat     string `json:"runtimeFormat"`     // "hm" (1h 15m) or "minutes" (75 minutes)
	MovieInfoLanguage string `json:"movieInfoLanguage"` // language of movie titles and overviews
}

func defaultUISettings() uiSettings {
	return uiSettings{FirstDayOfWeek: 1, WeekColumnHeader: "ddd MM/dd", ShortDateFormat: "d MMM yyyy", LongDateFormat: "dddd, d MMMM yyyy",
		TimeFormat: "24h", ShowRelativeDates: true, Theme: "auto", HeaderColor: "full", Language: "en", RuntimeFormat: "hm", MovieInfoLanguage: "en"}
}

var (
	uiWeekHeaders = []string{"ddd MM/dd", "ddd M/d", "ddd dd/MM", "ddd d/M", "ddd", "MM/dd", "dd/MM"}
	uiShortDates  = []string{"d MMM yyyy", "MMM d yyyy", "MMM d, yyyy", "dd/MM/yyyy", "MM/dd/yyyy", "yyyy-MM-dd"}
	uiLongDates   = []string{"dddd, d MMMM yyyy", "dddd, MMMM d, yyyy", "MMMM d, yyyy", "d MMMM yyyy"}
)

func inList(v string, list []string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func (u uiSettings) validate() string {
	switch {
	case u.FirstDayOfWeek != 0 && u.FirstDayOfWeek != 1 && u.FirstDayOfWeek != 6:
		return "First Day of Week is Sunday, Monday or Saturday."
	case !inList(u.WeekColumnHeader, uiWeekHeaders):
		return "Week Column Header is not one of the choices."
	case !inList(u.ShortDateFormat, uiShortDates):
		return "Short Date Format is not one of the choices."
	case !inList(u.LongDateFormat, uiLongDates):
		return "Long Date Format is not one of the choices."
	case u.TimeFormat != "24h" && u.TimeFormat != "12h":
		return "Time Format is 24-hour or 12-hour."
	case u.Theme != "auto" && u.Theme != "light" && u.Theme != "dark":
		return "Theme is Auto, Light or Dark."
	case u.HeaderColor != "full" && u.HeaderColor != "none":
		return "Header Color is Full Color or None."
	case u.RuntimeFormat != "hm" && u.RuntimeFormat != "minutes":
		return "Runtime Format is hours and minutes, or minutes."
	case len(u.Language) < 2 || len(u.Language) > 10 || len(u.MovieInfoLanguage) < 2 || len(u.MovieInfoLanguage) > 10:
		return "Choose a language."
	}
	if u.TimeZone != "" {
		if _, err := time.LoadLocation(u.TimeZone); err != nil {
			return "Time Zone is not a known time zone."
		}
	}
	return ""
}

func (d *discoverAPI) uiSettings(ctx context.Context) uiSettings {
	u := defaultUISettings()
	var raw []byte
	if err := d.db.QueryRow(ctx, `SELECT config FROM ui_settings WHERE id=1`).Scan(&raw); err == nil {
		_ = json.Unmarshal(raw, &u) // a field a saved row lacks keeps its default
	}
	return u
}

type uiSettingsAPI struct{ d *discoverAPI }

func newUISettingsAPI(d *discoverAPI) *uiSettingsAPI { return &uiSettingsAPI{d: d} }

func (ua *uiSettingsAPI) routes(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/settings/ui", need(ua.get))
	mux.Handle("PUT /api/v1/settings/ui", need(ua.put, auth.ManageSettings))
}

func (ua *uiSettingsAPI) get(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"settings": ua.d.uiSettings(r.Context()), "defaults": defaultUISettings(),
		"choices": map[string]any{"weekColumnHeader": uiWeekHeaders, "shortDateFormat": uiShortDates, "longDateFormat": uiLongDates}})
}

func (ua *uiSettingsAPI) put(w http.ResponseWriter, r *http.Request) {
	u := defaultUISettings()
	if !decode(w, r, &u) {
		return
	}
	if msg := u.validate(); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	raw, _ := json.Marshal(u)
	if _, err := ua.d.db.Exec(r.Context(), `INSERT INTO ui_settings(id, config) VALUES(1,$1)
		ON CONFLICT (id) DO UPDATE SET config=EXCLUDED.config, updated_at=now()`, raw); err != nil {
		ua.d.dbFail(w, err, "save the UI settings")
		return
	}
	writeJSON(w, http.StatusOK, u)
}
