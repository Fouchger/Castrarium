package organize

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Errors of the mover. None of them leaves a half-moved file: a rename is one step.
var (
	ErrUnsafePath  = errors.New("organize: path is not inside the folder")
	ErrSourceGone  = errors.New("organize: the file is not there")
	ErrNotRegular  = errors.New("organize: not a regular file")
	ErrExists      = errors.New("organize: a file is already at the new name")
	ErrOutsideReal = errors.New("organize: the folder leads outside the series folder")
)

// clean checks a slash-separated path relative to base: no drive, no "..", not empty.
func clean(rel string) (string, error) {
	if rel == "" || strings.ContainsRune(rel, 0) || filepath.IsAbs(rel) || strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, `\`) {
		return "", ErrUnsafePath
	}
	p := filepath.Clean(filepath.FromSlash(rel))
	if p == "." || p == ".." || strings.HasPrefix(p, ".."+string(filepath.Separator)) || filepath.VolumeName(p) != "" {
		return "", ErrUnsafePath
	}
	return p, nil
}

// Move renames the file at base/from to base/to (both relative, slash-separated) and makes the folders the new
// name needs. It never overwrites, never follows a link, and never leaves base: the folder of the new name must
// resolve to a place inside base. base must be a real (symlink-free) directory.
func Move(base, from, to string) error {
	f, err := clean(from)
	if err != nil {
		return err
	}
	t, err := clean(to)
	if err != nil {
		return err
	}
	src, dst := filepath.Join(base, f), filepath.Join(base, t)
	info, err := os.Lstat(src)
	if err != nil {
		if os.IsNotExist(err) {
			return ErrSourceGone
		}
		return err
	}
	if !info.Mode().IsRegular() {
		return ErrNotRegular
	}
	if src == dst {
		return nil
	}
	if _, err := os.Lstat(dst); err == nil {
		return ErrExists
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	realDir, err := filepath.EvalSymlinks(filepath.Dir(dst))
	if err != nil {
		return err
	}
	if !inside(base, realDir) {
		return ErrOutsideReal
	}
	realSrcDir, err := filepath.EvalSymlinks(filepath.Dir(src))
	if err != nil || !inside(base, realSrcDir) {
		return ErrOutsideReal
	}
	return os.Rename(src, dst)
}

// inside reports whether p is base or below it.
func inside(base, p string) bool {
	rel, err := filepath.Rel(base, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// PruneEmpty removes the folder of rel (slash-separated, relative to base) and its parents while they are empty,
// and stops at base, which is never removed.
func PruneEmpty(base, rel string) {
	dir := filepath.Dir(filepath.Join(base, filepath.FromSlash(rel)))
	for inside(base, dir) && dir != base {
		if err := os.Remove(dir); err != nil { // fails while the folder holds anything
			return
		}
		dir = filepath.Dir(dir)
	}
}

// MoveDir renames the folder at base/from to base/to (both relative, slash-separated), like Move does for a file:
// never over an existing folder, never outside base, and the parent of the new name must resolve inside base.
func MoveDir(base, from, to string) error {
	f, err := clean(from)
	if err != nil {
		return err
	}
	t, err := clean(to)
	if err != nil {
		return err
	}
	src, dst := filepath.Join(base, f), filepath.Join(base, t)
	info, err := os.Lstat(src)
	if err != nil {
		if os.IsNotExist(err) {
			return ErrSourceGone
		}
		return err
	}
	if !info.IsDir() {
		return ErrNotRegular
	}
	if src == dst {
		return nil
	}
	if inside(src, dst) {
		return ErrUnsafePath // a folder cannot go inside itself
	}
	if _, err := os.Lstat(dst); err == nil {
		return ErrExists
	} else if !os.IsNotExist(err) {
		return err
	}
	realParent, err := filepath.EvalSymlinks(filepath.Dir(dst))
	if err != nil {
		return err
	}
	if !inside(base, realParent) {
		return ErrOutsideReal
	}
	return os.Rename(src, dst)
}

// Remove deletes one regular file of a library folder, given by its path relative to base (the real path of the
// folder). It refuses a path that leaves the folder, a link, anything that is not a regular file, and a file whose
// folder leads outside base through a link. A file that is already gone is ErrSourceGone.
func Remove(base, rel string) error {
	r, err := clean(rel)
	if err != nil {
		return err
	}
	p := filepath.Join(base, r)
	info, err := os.Lstat(p)
	if err != nil {
		if os.IsNotExist(err) {
			return ErrSourceGone
		}
		return err
	}
	if !info.Mode().IsRegular() {
		return ErrNotRegular
	}
	realDir, err := filepath.EvalSymlinks(filepath.Dir(p))
	if err != nil || !inside(base, realDir) {
		return ErrOutsideReal
	}
	return os.Remove(p)
}
