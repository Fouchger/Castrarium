package server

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

// hostFSRoot is where docker-compose.yml mounts the Docker host's /mnt and /srv, read-only and only so they can
// be browsed. A variable so tests can point it at a temporary directory.
var hostFSRoot = "/hostfs"

// hostBrowseDirs are the only host folders mounted there. Other host paths can still be typed in.
var hostBrowseDirs = []string{"mnt", "srv"}

var (
	errHostPathNotAllowed = errors.New("Only folders under /mnt and /srv can be browsed. Other paths can still be typed in.")
	errHostNotMounted     = errors.New("The host folders are not mounted into this app (docker-compose.yml mounts them at /hostfs; on Windows they do not exist). Type the host path instead.")
	errHostNotDirectory   = errors.New("That path is not a folder this app can see.")
)

type browseResponse struct {
	Path        string   `json:"path"`
	Parent      *string  `json:"parent"`
	Directories []string `json:"directories"`
}

// listHostDirectory lists the sub-folders of a folder on the Docker host. Paths in and out are host paths;
// "/" stands for the browsable roots (/mnt and /srv).
func listHostDirectory(hostPath string) (browseResponse, error) {
	hostPath = path.Clean("/" + strings.ReplaceAll(hostPath, "\\", "/"))
	resp := browseResponse{Path: hostPath, Directories: []string{}}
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

func browseHost(w http.ResponseWriter, r *http.Request) {
	resp, err := listHostDirectory(r.URL.Query().Get("path"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// dataRoot is where the app sees every library folder (docker-compose.yml mounts the host's data folder here,
// and each external folder at /data/<name>). A variable so tests can point it at a temporary directory.
var dataRoot = "/data"

// listDataDirectory lists the sub-folders of a folder inside this container. Only dataRoot and below can be
// listed; the empty path means dataRoot.
func listDataDirectory(p string) (browseResponse, error) {
	if p == "" {
		p = dataRoot
	}
	clean, err := cleanDataPath(p)
	if err != nil {
		return browseResponse{}, err
	}
	resp := browseResponse{Path: clean, Directories: []string{}}
	real, err := filepath.EvalSymlinks(filepath.FromSlash(clean))
	if err != nil {
		return resp, errHostNotDirectory
	}
	if !withinData(real) {
		return resp, errors.New("That path is outside the data folder.")
	}
	entries, err := os.ReadDir(real)
	if err != nil {
		return resp, errHostNotDirectory
	}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), ".") && isDir(filepath.Join(real, e.Name())) {
			resp.Directories = append(resp.Directories, e.Name())
		}
	}
	sort.Strings(resp.Directories)
	if clean != path.Clean(dataRoot) {
		parent := path.Dir(clean)
		resp.Parent = &parent
	}
	return resp, nil
}

func isDir(p string) bool {
	info, err := os.Stat(p) // follows symlinks, so a linked folder inside /data counts as a folder
	return err == nil && info.IsDir()
}

// cleanDataPath returns p cleaned if it is dataRoot or inside it, and rejects ".." and anything outside.
func cleanDataPath(p string) (string, error) {
	if p == "" || strings.ContainsRune(p, 0) {
		return "", errors.New("A path is required.")
	}
	for _, seg := range strings.Split(strings.ReplaceAll(p, "\\", "/"), "/") {
		if seg == ".." {
			return "", errors.New("Paths cannot contain '..'.")
		}
	}
	c := path.Clean(p)
	root := path.Clean(dataRoot)
	if c != root && !strings.HasPrefix(c, root+"/") {
		return "", errors.New("Only folders under " + root + " can be used. Map a host folder in Settings > External Folders first.")
	}
	return c, nil
}

// withinData reports whether an already symlink-resolved path is dataRoot or inside it.
func withinData(real string) bool {
	root, err := filepath.EvalSymlinks(filepath.FromSlash(dataRoot))
	if err != nil {
		root = filepath.FromSlash(dataRoot)
	}
	rel, err := filepath.Rel(root, real)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func evalSymlinks(p string) (string, error) { return filepath.EvalSymlinks(filepath.FromSlash(p)) }
