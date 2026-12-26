package httpapi

import (
	"errors"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// hostFSRoot is where docker-compose.yml mounts the host folders, read-only,
// purely so they can be browsed (#300). A variable so tests can point it at a
// temporary directory.
var hostFSRoot = "/hostfs"

// hostBrowseDirs are the only host folders mounted there.
var hostBrowseDirs = []string{"mnt", "srv"}

var (
	errHostPathNotAllowed = errors.New("Only folders under /mnt and /srv can be browsed. Other paths can still be typed.")
	errHostNotMounted     = errors.New("The host folders aren't mounted into this app yet. Recreate the containers with the current docker-compose.yml to browse them, or type the path.")
	errHostNotDirectory   = errors.New("That path isn't a folder this app can see.")
)

// listHostDirectory lists the subfolders of a folder on the Docker host.
// Paths in and out are host paths; "/" stands for the list of browsable roots.
func listHostDirectory(hostPath string) (browseFilesystemResponse, error) {
	hostPath = path.Clean("/" + hostPath)
	resp := browseFilesystemResponse{Path: hostPath, Directories: []string{}}

	if hostPath == "/" {
		for _, dir := range hostBrowseDirs {
			if info, err := os.Stat(filepath.Join(hostFSRoot, dir)); err == nil && info.IsDir() {
				resp.Directories = append(resp.Directories, dir)
			}
		}
		if len(resp.Directories) == 0 {
			return resp, errHostNotMounted
		}
		return resp, nil
	}

	top, _, _ := strings.Cut(strings.TrimPrefix(hostPath, "/"), "/")
	if !slices.Contains(hostBrowseDirs, top) {
		return resp, errHostPathNotAllowed
	}
	mounted := filepath.Join(hostFSRoot, top)
	if _, err := os.Stat(mounted); err != nil {
		return resp, errHostNotMounted
	}
	// A symlink must not lead the listing outside the mounted folder.
	root, err := filepath.EvalSymlinks(mounted)
	if err != nil {
		return resp, errHostNotDirectory
	}
	target, err := filepath.EvalSymlinks(filepath.Join(hostFSRoot, filepath.FromSlash(hostPath)))
	if err != nil {
		return resp, errHostNotDirectory
	}
	if rel, err := filepath.Rel(root, target); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return resp, errHostPathNotAllowed
	}
	entries, err := os.ReadDir(target)
	if err != nil {
		return resp, errHostNotDirectory
	}
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			resp.Directories = append(resp.Directories, e.Name())
		}
	}
	sort.Strings(resp.Directories)
	parent := path.Dir(hostPath)
	resp.Parent = &parent
	return resp, nil
}

// handleBrowseHostFilesystem is the ?root=host mode of the folder browser.
func handleBrowseHostFilesystem(w http.ResponseWriter, r *http.Request) {
	resp, err := listHostDirectory(r.URL.Query().Get("path"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}
