package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/Fouchger/Castrarium/internal/settingsapi"
)

// handleGetUISettings implements GET /api/v1/settings/ui, backing the
// Settings > UI page (Calendar/Movies/Dates/Style sections, matching
// Radarr's/Sonarr's own UI settings tab — see issue #268).
func (s *Server) handleGetUISettings(w http.ResponseWriter, r *http.Request) {
	settings, err := settingsapi.Get(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load settings.")
		return
	}
	writeJSON(w, http.StatusOK, uiSettingsResponse{
		UISettings:        settings.UI,
		Theme:             settings.Theme,
		ColorImpairedMode: settings.ColorImpairedMode,
	})
}

// uiSettingsResponse bundles settingsapi.UISettings together with Theme and
// ColorImpairedMode: those two already lived on the settings row before this
// page existed (see issue #75), but Radarr/Sonarr show them on this same
// page's Style section, so the frontend edits all three as one form even
// though they're stored as separate Go fields.
type uiSettingsResponse struct {
	settingsapi.UISettings
	Theme             string `json:"theme"`
	ColorImpairedMode bool   `json:"colorImpairedMode"`
}

// handleSaveUISettings implements POST /api/v1/settings/ui.
func (s *Server) handleSaveUISettings(w http.ResponseWriter, r *http.Request) {
	var body uiSettingsResponse
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid settings payload.")
		return
	}

	ctx := r.Context()
	settings, err := settingsapi.Get(ctx, s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load settings.")
		return
	}

	if body.CalendarFirstDayOfWeek == "sunday" || body.CalendarFirstDayOfWeek == "monday" {
		settings.UI.CalendarFirstDayOfWeek = body.CalendarFirstDayOfWeek
	}
	if body.MovieRuntimeFormat == "hoursMinutes" || body.MovieRuntimeFormat == "minutes" {
		settings.UI.MovieRuntimeFormat = body.MovieRuntimeFormat
	}
	switch body.ShortDateFormat {
	case "monthDayYear", "slashUS", "slashEU", "iso":
		settings.UI.ShortDateFormat = body.ShortDateFormat
	}
	switch body.LongDateFormat {
	case "dayMonthYear", "dayDateMonthYear":
		settings.UI.LongDateFormat = body.LongDateFormat
	}
	if body.TimeFormat == "12h" || body.TimeFormat == "24h" {
		settings.UI.TimeFormat = body.TimeFormat
	}
	switch body.CalendarWeekColumnHeader {
	case "dayDate", "dayFullDate", "shortDate", "dayOnly":
		settings.UI.CalendarWeekColumnHeader = body.CalendarWeekColumnHeader
	}
	settings.UI.ShowRelativeDates = body.ShowRelativeDates

	if body.Theme == "light" || body.Theme == "dark" || body.Theme == "auto" {
		settings.Theme = body.Theme
	}
	settings.ColorImpairedMode = body.ColorImpairedMode

	if err := settingsapi.Save(ctx, s.DB, settings); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to save settings.")
		return
	}

	writeJSON(w, http.StatusOK, uiSettingsResponse{
		UISettings:        settings.UI,
		Theme:             settings.Theme,
		ColorImpairedMode: settings.ColorImpairedMode,
	})
}
