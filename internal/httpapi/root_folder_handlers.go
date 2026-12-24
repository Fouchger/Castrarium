package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"
	"syscall"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/go-chi/chi/v5"
)

type addRootFolderBody struct {
	Path string `json:"path"`
}

// statRootFolder reports whether path is a directory the app container can
// see, and how much free space is left on its filesystem — the same two
// things Radarr's own Root Folders list shows per entry.
func statRootFolder(path string) (accessible bool, freeBytes int64) {
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return false, 0
	}
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return true, 0
	}
	return true, int64(stat.Bavail) * int64(stat.Bsize)
}

// handleListRootFolders implements GET /api/v1/rootfolder.
func (s *Server) handleListRootFolders(w http.ResponseWriter, r *http.Request) {
	folders, err := db.ListRootFolders(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve root folders.")
		return
	}
	for i := range folders {
		folders[i].Accessible, folders[i].FreeSpaceBytes = statRootFolder(folders[i].Path)
	}
	writeJSON(w, http.StatusOK, folders)
}

// handleAddRootFolder implements POST /api/v1/rootfolder. The path must
// already be mounted into the app container (via docker-compose.yml) —
// this only registers it, the same as Radarr itself never creates the
// Docker mount.
func (s *Server) handleAddRootFolder(w http.ResponseWriter, r *http.Request) {
	var body addRootFolderBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Path == "" {
		writeError(w, http.StatusBadRequest, "A path is required.")
		return
	}
	accessible, _ := statRootFolder(body.Path)
	if !accessible {
		writeError(w, http.StatusBadRequest, "That path isn't a directory this app can see. Mount it into the app container first (see docker-compose.yml's CASTRARIUM_HOST_DIR data volume).")
		return
	}
	folder, err := db.AddRootFolder(r.Context(), s.DB, body.Path)
	if errors.Is(err, db.ErrRootFolderExists) {
		writeError(w, http.StatusConflict, "That root folder is already registered.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to add this root folder.")
		return
	}
	folder.Accessible, folder.FreeSpaceBytes = statRootFolder(folder.Path)
	writeJSON(w, http.StatusCreated, folder)
}

// handleRemoveRootFolder implements DELETE /api/v1/rootfolder/{id}.
func (s *Server) handleRemoveRootFolder(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	if err := db.RemoveRootFolder(r.Context(), s.DB, id); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to remove this root folder.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
