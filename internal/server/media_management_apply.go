package server

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"castrarium/internal/organize"
)

// What Media Management settings do to an import and to deleting files (issue #445). Settings that only the grab, refresh
// and monitoring engines read (episode title required, season pack upgrades, propers and repacks, analyse video, rescan,
// change file date, unmonitor deleted) are saved and shown; those engines read them when they use them.

var (
	errRejected = errors.New("the file type is on the rejected list")
	errNoSpace  = errors.New("not enough free space")
)

func hasExt(list, name string) bool {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	if ext == "" {
		return false
	}
	for _, e := range strings.Split(list, ",") {
		if e == ext {
			return true
		}
	}
	return false
}

// importFile puts one file of a download into the library under the settings: refused when its type is rejected or the
// disk would drop under the minimum free space, a hardlink when asked (a copy when linking is not possible, as across
// file systems), and the permissions and group applied afterwards.
func (m mediaMgmt) importFile(src, dst string) error {
	if hasExt(m.RejectedExtensions, src) {
		return errRejected
	}
	if !m.SkipFreeSpaceCheck {
		if info, err := os.Stat(src); err == nil {
			dir := filepath.Dir(dst)
			for dir != "" && dir != filepath.Dir(dir) {
				if _, err := os.Stat(dir); err == nil {
					break
				}
				dir = filepath.Dir(dir)
			}
			if free, ok := freeBytes(dir); ok && free-info.Size() < int64(m.MinimumFreeSpaceMB)<<20 {
				return fmt.Errorf("%w: %d MB free, at least %d MB must stay free", errNoSpace, free>>20, m.MinimumFreeSpaceMB)
			}
		}
	}
	var err error
	if m.UseHardlinks {
		if err = linkNew(src, dst); err != nil && !errors.Is(err, organize.ErrExists) {
			err = copyNew(src, dst) // not on the same file system, or the file system has no links
		}
	} else {
		err = copyNew(src, dst)
	}
	if err == nil {
		m.applyPermissions(dst)
	}
	return err
}

// linkNew makes dst a hardlink of src and leaves an existing dst alone.
func linkNew(src, dst string) error {
	if _, err := os.Lstat(dst); err == nil {
		return organize.ErrExists
	}
	if info, err := os.Stat(src); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", src)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.Link(src, dst)
}

// copyExtras copies the subtitle files of a video when Import Extra Files is on and their type is listed.
func (m mediaMgmt) copyExtras(srcBase, videoRel, toRel string, videos []string, libBase string) {
	if !m.ImportExtraFiles {
		return
	}
	for _, x := range organize.FindExtras(srcBase, videoRel, toRel, videos) {
		if x.Status == "rename" && hasExt(m.ExtraFileExtensions, x.From) {
			_ = m.importFile(filepath.Join(srcBase, filepath.FromSlash(x.From)), filepath.Join(libBase, filepath.FromSlash(x.To)))
		}
	}
}

// applyPermissions sets the mode and group of an imported file and of the folders above it that the import made.
func (m mediaMgmt) applyPermissions(file string) {
	if !m.SetPermissions {
		return
	}
	_ = os.Chmod(file, m.fileMode())
	if m.ChownGroup != "" {
		gid := -1
		if n, err := strconv.Atoi(m.ChownGroup); err == nil {
			gid = n
		} else if g, err := user.LookupGroup(m.ChownGroup); err == nil {
			gid, _ = strconv.Atoi(g.Gid)
		}
		if gid >= 0 {
			_ = os.Lchown(file, -1, gid)
		}
	}
}

// recycle moves a file or folder to the Recycling Bin instead of deleting it, when a bin is set. It returns false when there
// is no bin (the caller deletes). Entries older than the cleanup days are removed each time, so the bin does not grow.
func (m mediaMgmt) recycle(path string) (bool, error) {
	if m.RecycleBin == "" {
		return false, nil
	}
	if err := os.MkdirAll(m.RecycleBin, 0o755); err != nil {
		return true, err
	}
	m.purgeRecycleBin()
	dst := filepath.Join(m.RecycleBin, filepath.Base(path))
	if _, err := os.Lstat(dst); err == nil {
		dst += "." + time.Now().UTC().Format("20060102-150405")
	}
	if err := os.Rename(path, dst); err != nil {
		if err := copyTree(path, dst); err != nil { // another file system
			_ = os.RemoveAll(dst)
			return true, err
		}
		if err := os.RemoveAll(path); err != nil {
			return true, err
		}
	}
	now := time.Now()
	_ = os.Chtimes(dst, now, now) // the age in the bin counts from now
	return true, nil
}

// purgeRecycleBin removes what has been in the bin longer than RecycleCleanupDays (0 keeps everything).
func (m mediaMgmt) purgeRecycleBin() {
	if m.RecycleCleanupDays <= 0 || m.RecycleBin == "" {
		return
	}
	cut := time.Now().Add(-time.Duration(m.RecycleCleanupDays) * 24 * time.Hour)
	es, _ := os.ReadDir(m.RecycleBin)
	for _, e := range es {
		if i, err := e.Info(); err == nil && i.ModTime().Before(cut) {
			_ = os.RemoveAll(filepath.Join(m.RecycleBin, e.Name()))
		}
	}
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, e os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		to := filepath.Join(dst, rel)
		if e.IsDir() {
			return os.MkdirAll(to, 0o755)
		}
		if !e.Type().IsRegular() {
			return nil
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, in)
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		return err
	})
}

// removeEmptyDirs removes the empty folders from dir up towards (not including) stop, for Delete Empty Folders.
func removeEmptyDirs(dir, stop string) {
	for dir != stop && within(stop, dir) {
		es, err := os.ReadDir(dir)
		if err != nil || len(es) > 0 || os.Remove(dir) != nil {
			return
		}
		dir = filepath.Dir(dir)
	}
}

// removeOrRecycle deletes a file, or moves it to the Recycling Bin when one is set, and removes the folders it leaves empty
// when Delete Empty Folders is on.
func removeOrRecycle(m mediaMgmt, file string) error {
	done, err := m.recycle(file)
	if !done {
		err = os.Remove(file)
	}
	return err
}

// removeOrRecycleAll does the same for a folder and what is in it.
func removeOrRecycleAll(m mediaMgmt, dir string) error {
	done, err := m.recycle(dir)
	if !done {
		err = os.RemoveAll(dir)
	}
	return err
}
