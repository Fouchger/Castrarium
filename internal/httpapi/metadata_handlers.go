package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/Fouchger/Castrarium/internal/settingsapi"
	"github.com/Fouchger/Castrarium/internal/tmdb"
	"github.com/Fouchger/Castrarium/internal/tvdb"
)

// testResultString mirrors upstream's getTestResultString(testValue): -1
// (never attempted) -> "not tested", 0 (attempted, threw) -> "failed",
// 1 (succeeded) -> "ok".
func testResultString(v int) string {
	switch v {
	case -1:
		return "not tested"
	case 1:
		return "ok"
	default:
		return "failed"
	}
}

// testMetadataProviders runs TVDB.Test()/a cheap TMDB call for whichever
// providers are requested, the Go equivalent of upstream's shared test logic
// in both PUT / and POST /test.
func testMetadataProviders(testTmdb, testTvdb bool) (tmdbResult, tvdbResult string, success bool) {
	tmdbVal, tvdbVal := -1, -1

	if testTvdb {
		tvdbVal = 0
		if err := tvdb.Test(); err == nil {
			tvdbVal = 1
		}
	}
	if testTmdb {
		tmdbVal = 0
		if _, err := tmdb.GetTvDetails(1054); err == nil {
			tmdbVal = 1
		}
	}

	return testResultString(tmdbVal), testResultString(tvdbVal), tmdbVal != 0 && tvdbVal != 0
}

// handleGetMetadataSettings implements GET /api/v1/settings/metadatas.
func (s *Server) handleGetMetadataSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := settingsapi.Get(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load settings.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"tv":    settings.MetadataSettings.Tv,
		"anime": settings.MetadataSettings.Anime,
	})
}

type saveMetadataSettingsBody struct {
	Tv    string `json:"tv"`
	Anime string `json:"anime"`
}

// handleSaveMetadataSettings implements PUT /api/v1/settings/metadatas: it
// tests whichever providers the submitted values use, and only saves if
// none of the tested providers failed, mirroring upstream's combined
// test-then-save behavior.
func (s *Server) handleSaveMetadataSettings(w http.ResponseWriter, r *http.Request) {
	var body saveMetadataSettingsBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid settings payload.")
		return
	}

	useTmdb := body.Tv == settingsapi.MetadataProviderTmdb || body.Anime == settingsapi.MetadataProviderTmdb
	useTvdb := body.Tv == settingsapi.MetadataProviderTvdb || body.Anime == settingsapi.MetadataProviderTvdb
	tmdbResult, tvdbResult, success := testMetadataProviders(useTmdb, useTvdb)

	if !success {
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"success": false,
			"tests":   map[string]string{"tmdb": tmdbResult, "tvdb": tvdbResult},
		})
		return
	}

	ctx := r.Context()
	settings, err := settingsapi.Get(ctx, s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load settings.")
		return
	}
	settings.MetadataSettings = settingsapi.MetadataSettings{Tv: body.Tv, Anime: body.Anime}
	if err := settingsapi.Save(ctx, s.DB, settings); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to save settings.")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"tv":      body.Tv,
		"anime":   body.Anime,
		"tests":   map[string]string{"tmdb": tmdbResult, "tvdb": tvdbResult},
	})
}

type testMetadataProvidersBody struct {
	Tmdb bool `json:"tmdb"`
	Tvdb bool `json:"tvdb"`
}

// handleTestMetadataProviders implements POST /api/v1/settings/metadatas/test.
func (s *Server) handleTestMetadataProviders(w http.ResponseWriter, r *http.Request) {
	var body testMetadataProvidersBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}

	tmdbResult, tvdbResult, success := testMetadataProviders(body.Tmdb, body.Tvdb)
	status := http.StatusOK
	if !success {
		status = http.StatusInternalServerError
	}
	writeJSON(w, status, map[string]any{
		"success": success,
		"tests":   map[string]string{"tmdb": tmdbResult, "tvdb": tvdbResult},
	})
}
