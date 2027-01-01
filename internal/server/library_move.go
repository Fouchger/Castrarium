// Parts of this file are a translation of Sonarr (GPL-3.0), https://github.com/Sonarr/Sonarr:
// src/NzbDrone.Core/Tv/MoveSeriesService.cs (moving a series' folder when its root folder or path is changed).
// See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.

package server

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// Moving a library item's folder when its root folder or path is changed ("Move Files" in the edit dialogs, as
// Sonarr asks "would you like to move the files?"). The folder is renamed inside one file system: Castrarium does
// not copy and delete, so a move to another drive is refused, with a message that says how to do it by hand.

// moveTarget is where the folder of an item goes when it is given a new root folder (keeping its folder name) or an
// explicit new path. It is "" when nothing moves: the item has no folder, or the folder is already there.
func moveTarget(cur *string, wantRoot *rootRow, newPath *string) string {
	if cur == nil || strings.TrimSpace(*cur) == "" {
		return ""
	}
	var dest string
	switch {
	case newPath != nil:
		dest = *newPath
	case wantRoot != nil:
		dest = filepath.Join(wantRoot.Path, filepath.Base(*cur))
	default:
		return ""
	}
	if filepath.Clean(dest) == filepath.Clean(*cur) {
		return ""
	}
	return filepath.Clean(dest)
}

// moveFolder renames the folder src (inside one of roots) to dest (inside one of roots). It returns a message and
// status when the move is refused; the folder has not moved then.
func moveFolder(roots []rootRow, src, dest string) (msg string, status int) {
	realSrc, _, err := safeDirIn(roots, src)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "The folder to move is not there. Save the new path without Move Files.", http.StatusConflict
		}
		return "The folder to move is not inside a root folder.", http.StatusConflict
	}
	root, ok := containingRoot(roots, dest)
	if !ok {
		return "The new path must be inside a root folder.", http.StatusBadRequest
	}
	realRoot, err := filepath.EvalSymlinks(filepath.Clean(root.Path))
	if err != nil {
		return "The new root folder is not there.", http.StatusConflict
	}
	rel, err := filepath.Rel(filepath.Clean(root.Path), dest)
	if err != nil || rel == "." {
		return "The new path must be inside a root folder.", http.StatusBadRequest
	}
	realDest := filepath.Join(realRoot, rel)
	if within(realSrc, realDest) {
		return "A folder cannot be moved into itself.", http.StatusBadRequest
	}
	if _, err := os.Lstat(realDest); err == nil {
		return "Something is already at the new path.", http.StatusConflict
	} else if !os.IsNotExist(err) {
		return "The new path cannot be read.", http.StatusConflict
	}
	// the folders above the new one are made one by one, none of them through a link
	cur := realRoot
	parts := strings.Split(filepath.ToSlash(filepath.Dir(rel)), "/")
	for _, p := range parts {
		if p == "." || p == "" {
			continue
		}
		cur = filepath.Join(cur, p)
		info, err := os.Lstat(cur)
		switch {
		case os.IsNotExist(err):
			if err := os.Mkdir(cur, 0o755); err != nil {
				return "The new folder cannot be created.", http.StatusConflict
			}
		case err != nil:
			return "The new path cannot be read.", http.StatusConflict
		case !info.IsDir() || info.Mode()&os.ModeSymlink != 0:
			return "The new path goes through something that is not a plain folder.", http.StatusConflict
		}
	}
	if err := os.Rename(realSrc, realDest); err != nil {
		if errors.Is(err, syscall.EXDEV) || strings.Contains(strings.ToLower(err.Error()), "cross-device") || strings.Contains(err.Error(), "different disk") {
			return "The new root folder is on another drive or file system. Castrarium moves folders only within one file system: move the folder yourself, then save the new path without Move Files.", http.StatusConflict
		}
		return "The folder could not be moved.", http.StatusConflict
	}
	return "", 0
}

// undoMove puts a folder moved by moveFolder back, when what came after the move failed.
func undoMove(roots []rootRow, from, to string) {
	realTo, _, err := safeDirIn(roots, to)
	if err != nil {
		return
	}
	if rt, ok := containingRoot(roots, from); ok {
		if realRoot, err := filepath.EvalSymlinks(filepath.Clean(rt.Path)); err == nil {
			if rel, err := filepath.Rel(filepath.Clean(rt.Path), from); err == nil {
				_ = os.Rename(realTo, filepath.Join(realRoot, rel))
			}
		}
	}
}
