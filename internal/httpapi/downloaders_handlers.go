package httpapi

import (
	"encoding/json"
	"net/http"
	"path/filepath"

	"github.com/Fouchger/Castrarium/internal/dockerctl"
	"github.com/Fouchger/Castrarium/internal/downloaders"
	"github.com/Fouchger/Castrarium/internal/qbittorrent"
	"github.com/go-chi/chi/v5"
)

// handleGetGluetunSettings implements GET /api/v1/settings/gluetun.
func (s *Server) handleGetGluetunSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := downloaders.GetGluetunSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load gluetun settings.")
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

// handleSaveGluetunSettings implements POST /api/v1/settings/gluetun: writes
// the submitted values into .env (see internal/downloaders) so the next
// "Up"/"Restart" picks them up.
func (s *Server) handleSaveGluetunSettings(w http.ResponseWriter, r *http.Request) {
	var body downloaders.GluetunSettings
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid settings payload.")
		return
	}
	if body.VPNType != "openvpn" && body.VPNType != "wireguard" {
		writeError(w, http.StatusBadRequest, "vpnType must be \"openvpn\" or \"wireguard\".")
		return
	}
	if err := downloaders.SaveGluetunSettings(body); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to save gluetun settings.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleGetQbittorrentSettings implements GET /api/v1/settings/qbittorrent.
func (s *Server) handleGetQbittorrentSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := downloaders.GetQbittorrentSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load qbittorrent settings.")
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

// handleSaveQbittorrentSettings implements POST /api/v1/settings/qbittorrent.
// When a username/password is set, it also writes them directly into
// qBittorrent.conf (see internal/qbittorrent): qbittorrent has no
// environment variable for this, so saving to .env alone wouldn't actually
// change its login. Stops qbittorrent first if it was running (its own
// config file must not be touched while it still has it open — qbittorrent
// can flush its in-memory copy back to disk at any time, silently undoing
// the change) and restarts it afterward if it was.
func (s *Server) handleSaveQbittorrentSettings(w http.ResponseWriter, r *http.Request) {
	var body downloaders.QbittorrentSettings
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid settings payload.")
		return
	}
	if err := downloaders.SaveQbittorrentSettings(body); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to save qbittorrent settings.")
		return
	}

	result := struct {
		CredentialsApplied *bool  `json:"credentialsApplied,omitempty"`
		CredentialsError   string `json:"credentialsError,omitempty"`
	}{}

	if body.Username != "" && body.Password != "" {
		applied := false
		result.CredentialsApplied = &applied
		ctx := r.Context()

		status, statusErr := dockerctl.GetStatus(ctx, dockerctl.Qbittorrent)
		wasRunning := statusErr == nil && status.Running

		if wasRunning {
			if err := dockerctl.Stop(ctx, dockerctl.Qbittorrent); err != nil {
				result.CredentialsError = "Unable to stop qbittorrent to apply the new credentials: " + err.Error()
				writeJSON(w, http.StatusOK, result)
				return
			}
		}

		confPath := qbittorrent.ConfigPath(filepath.Join(dockerctl.ProjectDir(), "appdata", "qbittorrent"))
		if err := qbittorrent.SetWebUICredentials(confPath, body.Username, body.Password); err != nil {
			result.CredentialsError = err.Error()
		} else {
			applied = true
		}

		if wasRunning {
			if err := dockerctl.Up(ctx, dockerctl.Qbittorrent); err != nil && result.CredentialsError == "" {
				result.CredentialsError = "Credentials saved, but qbittorrent failed to restart: " + err.Error()
			}
		}
	}

	writeJSON(w, http.StatusOK, result)
}

// handleGetDockerHubSettings implements GET /api/v1/settings/dockerhub.
func (s *Server) handleGetDockerHubSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := downloaders.GetDockerHubSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load Docker Hub settings.")
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

// handleSaveDockerHubSettings implements POST /api/v1/settings/dockerhub:
// saves the credentials to .env, then attempts a live `docker login` so
// Settings reports right away whether they actually work (see
// dockerctl.Login). Saving blank values clears the credentials but does not
// explicitly log out.
func (s *Server) handleSaveDockerHubSettings(w http.ResponseWriter, r *http.Request) {
	var body downloaders.DockerHubSettings
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid settings payload.")
		return
	}
	if err := downloaders.SaveDockerHubSettings(body); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to save Docker Hub settings.")
		return
	}

	result := struct {
		LoginSucceeded *bool  `json:"loginSucceeded,omitempty"`
		LoginError     string `json:"loginError,omitempty"`
	}{}

	if body.Username != "" && body.Password != "" {
		succeeded := false
		result.LoginSucceeded = &succeeded
		if err := dockerctl.Login(r.Context(), body.Username, body.Password); err != nil {
			result.LoginError = err.Error()
		} else {
			succeeded = true
		}
	}

	writeJSON(w, http.StatusOK, result)
}

// handleDownloaderStatus implements GET /api/v1/settings/{gluetun,qbittorrent}/status,
// reporting the sibling container's run state via internal/dockerctl.
func handleDownloaderStatus(service dockerctl.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		status, err := dockerctl.GetStatus(r.Context(), service)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to read container status.")
			return
		}
		writeJSON(w, http.StatusOK, status)
	}
}

// handleDownloaderAction implements POST
// /api/v1/settings/{gluetun,qbittorrent}/{up,stop,restart,pull}: the four
// docker-compose actions the Downloaders pages' buttons trigger.
func handleDownloaderAction(service dockerctl.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var err error
		switch chi.URLParam(r, "action") {
		case "up":
			err = dockerctl.Up(r.Context(), service)
		case "stop":
			err = dockerctl.Stop(r.Context(), service)
		case "restart":
			err = dockerctl.Restart(r.Context(), service)
		case "pull":
			err = dockerctl.Pull(r.Context(), service)
		default:
			writeError(w, http.StatusNotFound, "Unknown action.")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
