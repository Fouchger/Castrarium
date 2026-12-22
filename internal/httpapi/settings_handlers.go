package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/Fouchger/Castrarium/internal/settingsapi"
)

// handlePublicSettings implements GET /api/v1/settings/public, the
// unauthenticated subset of settings the frontend needs before login.
func (s *Server) handlePublicSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := settingsapi.Get(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load settings.")
		return
	}
	writeJSON(w, http.StatusOK, settings.Public())
}

// handleGetMainSettings implements GET /api/v1/settings/main: the full
// settings row, admin-only, backing SettingsMain's General settings form.
func (s *Server) handleGetMainSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := settingsapi.Get(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load settings.")
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

type saveMainSettingsBody struct {
	ApplicationTitle       string `json:"applicationTitle"`
	ApplicationURL         string `json:"applicationUrl"`
	HideAvailable          bool   `json:"hideAvailable"`
	HideBlocklisted        bool   `json:"hideBlocklisted"`
	HideRequested          bool   `json:"hideRequested"`
	Locale                 string `json:"locale"`
	DiscoverRegion         string `json:"discoverRegion"`
	StreamingRegion        string `json:"streamingRegion"`
	OriginalLanguage       string `json:"originalLanguage"`
	PartialRequestsEnabled bool   `json:"partialRequestsEnabled"`
	EnableSpecialEpisodes  bool   `json:"enableSpecialEpisodes"`
	CacheImages            bool   `json:"cacheImages"`
	YoutubeURL             string `json:"youtubeUrl"`
	VersionCheck           bool   `json:"versionCheck"`
}

// handleSaveMainSettings implements POST /api/v1/settings/main: saves the
// General settings form fields (SettingsMain's "Save Changes" button).
// Fields upstream's SettingsMain also edits but this rewrite doesn't model
// yet (apiKey regeneration, blocklist region/language/tags) are left out
// here rather than faked.
func (s *Server) handleSaveMainSettings(w http.ResponseWriter, r *http.Request) {
	var body saveMainSettingsBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid settings payload.")
		return
	}
	if body.ApplicationTitle == "" {
		writeError(w, http.StatusBadRequest, "An application title is required.")
		return
	}

	ctx := r.Context()
	settings, err := settingsapi.Get(ctx, s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load settings.")
		return
	}

	settings.ApplicationTitle = body.ApplicationTitle
	settings.ApplicationURL = body.ApplicationURL
	settings.HideAvailable = body.HideAvailable
	settings.HideBlocklisted = body.HideBlocklisted
	settings.HideRequested = body.HideRequested
	settings.Locale = body.Locale
	settings.DiscoverRegion = body.DiscoverRegion
	settings.StreamingRegion = body.StreamingRegion
	settings.OriginalLanguage = body.OriginalLanguage
	settings.PartialRequestsEnabled = body.PartialRequestsEnabled
	settings.EnableSpecialEpisodes = body.EnableSpecialEpisodes
	settings.CacheImages = body.CacheImages
	settings.YoutubeURL = body.YoutubeURL
	settings.VersionCheck = body.VersionCheck

	if err := settingsapi.Save(ctx, s.DB, settings); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to save settings.")
		return
	}
	writeJSON(w, http.StatusOK, settings)
}
