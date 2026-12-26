package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
)

type saveUsersSettingsBody struct {
	LocalLogin         bool `json:"localLogin"`
	MediaServerLogin   bool `json:"mediaServerLogin"`
	NewPlexLogin       bool `json:"newPlexLogin"`
	DefaultPermissions int  `json:"defaultPermissions"`
}

// handleSaveUsersSettings implements POST /api/v1/settings/users, the sign-in
// policy behind Settings > Users. It is read back from GET /settings/main.
func (s *Server) handleSaveUsersSettings(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, ok := auth.UserFromContext(ctx)
	if !ok {
		writeError(w, http.StatusUnauthorized, "Please sign in.")
		return
	}
	var body saveUsersSettingsBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid settings payload.")
		return
	}
	if !body.LocalLogin && !body.MediaServerLogin {
		writeError(w, http.StatusBadRequest, "At least one authentication method must be selected.")
		return
	}
	if !canMakePermissionsChange(body.DefaultPermissions, user) {
		writeError(w, http.StatusForbidden, "You do not have permission to grant this level of access.")
		return
	}
	if !body.MediaServerLogin {
		// Without a password the owner would be locked out for good.
		owner, err := db.GetUserByID(ctx, s.DB, 1)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to save settings.")
			return
		}
		if owner.Password == "" {
			writeError(w, http.StatusBadRequest, "Set a password on the owner account before disabling media server sign-in.")
			return
		}
	}

	settings, err := settingsapi.Update(ctx, s.DB, func(m *settingsapi.Main) {
		m.LocalLogin = body.LocalLogin
		m.MediaServerLogin = body.MediaServerLogin
		m.NewPlexLogin = body.NewPlexLogin
		m.DefaultPermissions = body.DefaultPermissions
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to save settings.")
		return
	}
	writeJSON(w, http.StatusOK, settings)
}
