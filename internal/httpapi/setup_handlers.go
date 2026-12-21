package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/plexapi"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
)

// handleInitializeSettings implements POST /api/v1/settings/initialize, the
// final step of the Setup wizard: flips the one-way `initialized` flag so
// the app stops redirecting every route to /setup.
func (s *Server) handleInitializeSettings(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	settings, err := settingsapi.Get(ctx, s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load settings.")
		return
	}
	settings.Initialized = true
	if err := settingsapi.Save(ctx, s.DB, settings); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to save settings.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"initialized": true})
}

type plexDeviceResponse struct {
	Name      string `json:"name"`
	MachineID string `json:"machineId"`
	IP        string `json:"ip"`
	Port      int    `json:"port"`
	UseSSL    bool   `json:"useSsl"`
}

// handleGetPlexDevices implements GET /api/v1/settings/plex/devices: lists
// the Plex Media Servers the current user's Plex account owns, the setup
// wizard's server-picker step.
func (s *Server) handleGetPlexDevices(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok || user.PlexToken == "" {
		writeError(w, http.StatusBadRequest, "No Plex account linked.")
		return
	}

	devices, err := plexapi.NewClient(user.PlexToken).GetDevices()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load Plex servers.")
		return
	}

	servers := plexapi.Servers(devices)
	out := make([]plexDeviceResponse, 0, len(servers))
	for _, d := range servers {
		conn, ok := plexapi.BestConnection(d, user.PlexToken)
		if !ok {
			continue
		}
		out = append(out, plexDeviceResponse{
			Name:      d.Name,
			MachineID: d.ClientIdentifier,
			IP:        conn.Address,
			Port:      conn.Port,
			UseSSL:    conn.UseSSL(),
		})
	}
	writeJSON(w, http.StatusOK, out)
}

type plexSettingsResponse struct {
	Name      string                `json:"name"`
	IP        string                `json:"ip"`
	Port      int                   `json:"port"`
	UseSSL    bool                  `json:"useSsl"`
	Libraries []settingsapi.Library `json:"libraries"`
}

// handleGetPlexSettings implements GET /api/v1/settings/plex: the currently
// saved Plex server connection and its library list.
func (s *Server) handleGetPlexSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := settingsapi.Get(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load settings.")
		return
	}
	writeJSON(w, http.StatusOK, plexSettingsResponse{
		Name:      settings.Plex.Name,
		IP:        settings.Plex.IP,
		Port:      settings.Plex.Port,
		UseSSL:    settings.Plex.UseSSL,
		Libraries: settings.Plex.Libraries,
	})
}

type selectPlexServerBody struct {
	Name      string `json:"name"`
	MachineID string `json:"machineId"`
	IP        string `json:"ip"`
	Port      int    `json:"port"`
	UseSSL    bool   `json:"useSsl"`
}

// handleSelectPlexServer implements POST /api/v1/settings/plex: saves the
// chosen server's connection details, switches the configured media server
// to Plex, and fetches its library list (all initially disabled), the Go
// equivalent of SettingsPlex's "Save Changes" + PlexAPI.syncLibraries().
func (s *Server) handleSelectPlexServer(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, ok := auth.UserFromContext(ctx)
	if !ok || user.PlexToken == "" {
		writeError(w, http.StatusBadRequest, "No Plex account linked.")
		return
	}

	var body selectPlexServerBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.IP == "" {
		writeError(w, http.StatusBadRequest, "Server connection details required.")
		return
	}

	libraries, err := plexapi.NewServerClient(body.IP, body.Port, body.UseSSL, user.PlexToken).GetLibraries()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to reach that Plex server.")
		return
	}

	settings, err := settingsapi.Get(ctx, s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load settings.")
		return
	}

	newLibraries := make([]settingsapi.Library, 0, len(libraries))
	for _, l := range libraries {
		if l.Type != "movie" && l.Type != "show" {
			continue
		}
		if l.Agent == "com.plexapp.agents.none" {
			continue
		}
		enabled := false
		for _, existing := range settings.Plex.Libraries {
			if existing.ID == l.Key {
				enabled = existing.Enabled
				break
			}
		}
		newLibraries = append(newLibraries, settingsapi.Library{
			ID:      l.Key,
			Name:    l.Title,
			Type:    l.Type,
			Enabled: enabled,
		})
	}

	settings.MediaServerType = models.MediaServerTypePlex
	settings.Plex = settingsapi.PlexSettings{
		Name:      body.Name,
		MachineID: body.MachineID,
		IP:        body.IP,
		Port:      body.Port,
		UseSSL:    body.UseSSL,
		Libraries: newLibraries,
	}
	if err := settingsapi.Save(ctx, s.DB, settings); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to save settings.")
		return
	}
	writeJSON(w, http.StatusOK, plexSettingsResponse{
		Name:      settings.Plex.Name,
		IP:        settings.Plex.IP,
		Port:      settings.Plex.Port,
		UseSSL:    settings.Plex.UseSSL,
		Libraries: settings.Plex.Libraries,
	})
}

type updatePlexLibrariesBody struct {
	Libraries []struct {
		ID      string `json:"id"`
		Enabled bool   `json:"enabled"`
	} `json:"libraries"`
}

// handleUpdatePlexLibraries implements POST /api/v1/settings/plex/libraries:
// toggles which already-discovered libraries are enabled.
func (s *Server) handleUpdatePlexLibraries(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var body updatePlexLibrariesBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}

	settings, err := settingsapi.Get(ctx, s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load settings.")
		return
	}

	enabledByID := make(map[string]bool, len(body.Libraries))
	for _, l := range body.Libraries {
		enabledByID[l.ID] = l.Enabled
	}
	for i := range settings.Plex.Libraries {
		if v, ok := enabledByID[settings.Plex.Libraries[i].ID]; ok {
			settings.Plex.Libraries[i].Enabled = v
		}
	}

	if err := settingsapi.Save(ctx, s.DB, settings); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to save settings.")
		return
	}
	writeJSON(w, http.StatusOK, plexSettingsResponse{
		Name:      settings.Plex.Name,
		IP:        settings.Plex.IP,
		Port:      settings.Plex.Port,
		UseSSL:    settings.Plex.UseSSL,
		Libraries: settings.Plex.Libraries,
	})
}
