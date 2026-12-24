package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"regexp"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/dockerctl"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/go-chi/chi/v5"
)

// validMountName matches a name short and plain enough to use as both a
// unique /data/<name> path segment and a YAML/shell-safe token in the
// generated docker-compose.override.yml — see dockerctl.WriteMountsOverride.
var validMountName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

type externalMountBody struct {
	Name             string `json:"name"`
	HostPath         string `json:"hostPath"`
	MountApp         bool   `json:"mountApp"`
	MountQbittorrent bool   `json:"mountQbittorrent"`
}

// handleListExternalMounts implements GET /api/v1/settings/externalmounts.
func (s *Server) handleListExternalMounts(w http.ResponseWriter, r *http.Request) {
	mounts, err := db.ListExternalMounts(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve external folder mappings.")
		return
	}
	writeJSON(w, http.StatusOK, mounts)
}

// handleAddExternalMount implements POST /api/v1/settings/externalmounts.
// The host path isn't validated against this container's own filesystem
// (unlike Root Folders) — it generally isn't visible here yet, that's the
// whole point of registering it.
func (s *Server) handleAddExternalMount(w http.ResponseWriter, r *http.Request) {
	var body externalMountBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body.")
		return
	}
	if !validMountName.MatchString(body.Name) {
		writeError(w, http.StatusBadRequest, "Name must be lowercase letters, numbers, - or _, up to 63 characters.")
		return
	}
	if !filepath.IsAbs(body.HostPath) {
		writeError(w, http.StatusBadRequest, "Host path must be absolute.")
		return
	}
	if !body.MountApp && !body.MountQbittorrent {
		writeError(w, http.StatusBadRequest, "Select at least one of App or qBittorrent.")
		return
	}

	mount, err := db.AddExternalMount(r.Context(), s.DB, models.ExternalMount{
		Name:             body.Name,
		HostPath:         body.HostPath,
		MountApp:         body.MountApp,
		MountQbittorrent: body.MountQbittorrent,
	})
	if errors.Is(err, db.ErrExternalMountExists) {
		writeError(w, http.StatusConflict, "That name is already in use.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to add this mapping.")
		return
	}

	if err := s.applyExternalMounts(r.Context(), mount.MountApp, mount.MountQbittorrent); err != nil {
		applog.Warnf("External Folders", "applying mapping %q: %v", mount.Name, err)
		writeError(w, http.StatusInternalServerError, "Mapping was saved, but applying it failed: "+err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, mount)
}

// handleRemoveExternalMount implements DELETE /api/v1/settings/externalmounts/{id}.
func (s *Server) handleRemoveExternalMount(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	mount, err := db.GetExternalMount(r.Context(), s.DB, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "That mapping doesn't exist.")
		return
	}
	if err := db.RemoveExternalMount(r.Context(), s.DB, id); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to remove this mapping.")
		return
	}

	if err := s.applyExternalMounts(r.Context(), mount.MountApp, mount.MountQbittorrent); err != nil {
		applog.Warnf("External Folders", "un-applying mapping %q: %v", mount.Name, err)
		writeError(w, http.StatusInternalServerError, "Mapping was removed, but updating the running container(s) failed: "+err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// applyExternalMounts regenerates docker-compose.override.yml from every
// currently-registered mapping, then recreates whichever of app/
// qbittorrent the caller says were affected by the change that just
// happened (recreateApp/recreateQbittorrent come from the mapping that
// was just added or removed, not from a diff of the whole table — a
// mapping that doesn't target a given container never changes what that
// container sees, so there's nothing to recreate there).
func (s *Server) applyExternalMounts(ctx context.Context, recreateApp, recreateQbittorrent bool) error {
	mounts, err := db.ListExternalMounts(ctx, s.DB)
	if err != nil {
		return err
	}
	ctlMounts := make([]dockerctl.Mount, len(mounts))
	for i, m := range mounts {
		ctlMounts[i] = dockerctl.Mount{
			Name:             m.Name,
			HostPath:         m.HostPath,
			MountApp:         m.MountApp,
			MountQbittorrent: m.MountQbittorrent,
		}
	}
	if err := dockerctl.WriteMountsOverride(ctlMounts); err != nil {
		return err
	}

	if recreateQbittorrent {
		if status, err := dockerctl.GetStatus(ctx, dockerctl.Qbittorrent); err == nil && status.Exists {
			if err := dockerctl.Up(ctx, dockerctl.Qbittorrent); err != nil {
				return err
			}
		}
	}
	if recreateApp {
		// Recreates this very container — see dockerctl.RecreateApp's own
		// doc comment for why that needs a sibling container instead of a
		// plain Up. It returns once that sibling has started, not once the
		// recreate has finished: this request's own response still makes
		// it back to the browser before the container it's running in
		// disappears.
		if err := dockerctl.RecreateApp(ctx); err != nil {
			return err
		}
	}
	return nil
}
