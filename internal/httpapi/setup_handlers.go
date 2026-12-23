package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/plexapi"
	"github.com/Fouchger/Castrarium/internal/plexsync"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
	"github.com/go-chi/chi/v5"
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

type plexConnectionResponse struct {
	Protocol string `json:"protocol"`
	Address  string `json:"address"`
	Port     int    `json:"port"`
	URI      string `json:"uri"`
	Local    bool   `json:"local"`
	Status   int    `json:"status,omitempty"`
	Message  string `json:"message,omitempty"`
}

type plexDeviceServerResponse struct {
	Name       string                   `json:"name"`
	Connection []plexConnectionResponse `json:"connection"`
}

// handleGetPlexDeviceServers implements GET /api/v1/settings/plex/devices/servers:
// lists the Plex Media Servers the current user's Plex account owns, every
// connection each one advertises, tested for reachability — the Go
// equivalent of upstream's GET /plex/devices/servers.
func (s *Server) handleGetPlexDeviceServers(w http.ResponseWriter, r *http.Request) {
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

	servers := plexapi.TestConnections(plexapi.Servers(devices), user.PlexToken)
	out := make([]plexDeviceServerResponse, 0, len(servers))
	for _, d := range servers {
		conns := make([]plexConnectionResponse, 0, len(d.Connections))
		for _, c := range d.Connections {
			conns = append(conns, plexConnectionResponse{
				Protocol: c.Protocol,
				Address:  c.Address,
				Port:     c.Port,
				URI:      c.URI,
				Local:    c.Local == "1",
				Status:   c.Status,
				Message:  c.Message,
			})
		}
		out = append(out, plexDeviceServerResponse{Name: d.Name, Connection: conns})
	}
	writeJSON(w, http.StatusOK, out)
}

type plexSettingsResponse struct {
	Name      string                `json:"name"`
	IP        string                `json:"ip"`
	Port      int                   `json:"port"`
	UseSSL    bool                  `json:"useSsl"`
	WebAppURL string                `json:"webAppUrl,omitempty"`
	Libraries []settingsapi.Library `json:"libraries"`
}

func plexResponse(settings settingsapi.Main) plexSettingsResponse {
	libraries := settings.Plex.Libraries
	if libraries == nil {
		libraries = []settingsapi.Library{}
	}
	return plexSettingsResponse{
		Name:      settings.Plex.Name,
		IP:        settings.Plex.IP,
		Port:      settings.Plex.Port,
		UseSSL:    settings.Plex.UseSSL,
		WebAppURL: settings.Plex.WebAppURL,
		Libraries: libraries,
	}
}

// handleGetPlexSettings implements GET /api/v1/settings/plex: the currently
// saved Plex server connection and its library list.
func (s *Server) handleGetPlexSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := settingsapi.Get(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load settings.")
		return
	}
	writeJSON(w, http.StatusOK, plexResponse(settings))
}

type savePlexSettingsBody struct {
	IP        string `json:"ip"`
	Port      int    `json:"port"`
	UseSSL    bool   `json:"useSsl"`
	WebAppURL string `json:"webAppUrl"`
}

// handleSavePlexSettings implements POST /api/v1/settings/plex: saves the
// server connection details (manually entered or picked from a preset),
// confirms it's reachable and reads its name/machine ID, and switches the
// configured media server to Plex — the Go equivalent of SettingsPlex's
// "Save Changes" button. Its library list is left untouched, synced
// separately via POST /plex/library/sync (SettingsPlex's "Sync Libraries").
func (s *Server) handleSavePlexSettings(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, ok := auth.UserFromContext(ctx)
	if !ok || user.PlexToken == "" {
		writeError(w, http.StatusBadRequest, "No Plex account linked.")
		return
	}

	var body savePlexSettingsBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.IP == "" || body.Port == 0 {
		writeError(w, http.StatusBadRequest, "Server connection details required.")
		return
	}

	identity, err := plexapi.NewServerClient(body.IP, body.Port, body.UseSSL, user.PlexToken).GetStatus()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to reach that Plex server.")
		return
	}

	settings, err := settingsapi.Get(ctx, s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load settings.")
		return
	}

	settings.MediaServerType = models.MediaServerTypePlex
	settings.Plex.Name = identity.FriendlyName
	settings.Plex.MachineID = identity.MachineIdentifier
	settings.Plex.IP = body.IP
	settings.Plex.Port = body.Port
	settings.Plex.UseSSL = body.UseSSL
	settings.Plex.WebAppURL = body.WebAppURL

	if err := settingsapi.Save(ctx, s.DB, settings); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to save settings.")
		return
	}
	writeJSON(w, http.StatusOK, plexResponse(settings))
}

// handleSyncPlexLibraries implements POST /api/v1/settings/plex/library/sync:
// fetches the saved server's library sections and merges them into the
// saved list (preserving which ones are already enabled), the Go
// equivalent of SettingsPlex's "Sync Libraries" button.
func (s *Server) handleSyncPlexLibraries(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, ok := auth.UserFromContext(ctx)
	if !ok || user.PlexToken == "" {
		writeError(w, http.StatusBadRequest, "No Plex account linked.")
		return
	}

	settings, err := settingsapi.Get(ctx, s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load settings.")
		return
	}
	if settings.Plex.IP == "" {
		writeError(w, http.StatusBadRequest, "No Plex server configured.")
		return
	}

	libraries, err := plexapi.NewServerClient(settings.Plex.IP, settings.Plex.Port, settings.Plex.UseSSL, user.PlexToken).GetLibraries()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to reach that Plex server.")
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
	settings.Plex.Libraries = newLibraries

	if err := settingsapi.Save(ctx, s.DB, settings); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to save settings.")
		return
	}
	writeJSON(w, http.StatusOK, plexResponse(settings))
}

type updatePlexLibraryBody struct {
	Enabled bool `json:"enabled"`
}

// handleUpdatePlexLibrary implements PUT /api/v1/settings/plex/library/{libraryId}:
// toggles a single already-discovered library's enabled state.
func (s *Server) handleUpdatePlexLibrary(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	libraryID := chi.URLParam(r, "libraryId")

	var body updatePlexLibraryBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}

	settings, err := settingsapi.Get(ctx, s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load settings.")
		return
	}

	for i := range settings.Plex.Libraries {
		if settings.Plex.Libraries[i].ID == libraryID {
			settings.Plex.Libraries[i].Enabled = body.Enabled
			break
		}
	}

	if err := settingsapi.Save(ctx, s.DB, settings); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to save settings.")
		return
	}
	writeJSON(w, http.StatusOK, plexResponse(settings))
}

// handleGetPlexSyncStatus implements GET /api/v1/settings/plex/sync: the
// manual library scan's current progress, polled by the settings page.
func (s *Server) handleGetPlexSyncStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, plexsync.Get())
}

type plexSyncControlBody struct {
	Start  bool `json:"start"`
	Cancel bool `json:"cancel"`
}

// handlePlexSyncControl implements POST /api/v1/settings/plex/sync: starts
// or cancels a manual library scan.
func (s *Server) handlePlexSyncControl(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var body plexSyncControlBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}

	if body.Cancel {
		plexsync.Cancel()
		writeJSON(w, http.StatusOK, plexsync.Get())
		return
	}

	if body.Start {
		user, ok := auth.UserFromContext(ctx)
		if !ok || user.PlexToken == "" {
			writeError(w, http.StatusBadRequest, "No Plex account linked.")
			return
		}
		settings, err := settingsapi.Get(ctx, s.DB)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to load settings.")
			return
		}
		if err := plexsync.Start(s.DB, user.PlexToken, settings.Plex); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, plexsync.Get())
}
