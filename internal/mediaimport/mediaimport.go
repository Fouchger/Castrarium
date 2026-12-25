// Package mediaimport is Castrarium's explicit import step: it hardlinks a
// finished download from qBittorrent's save path into the right root
// folder, using a fixed naming convention, instead of relying on
// qBittorrent's own save-path configuration already pointing at the final
// location (see issue #260 and docs/flowdiagrams/01-current-state.md).
//
// A hardlink keeps the file on disk exactly once (no duplicate space, and
// qBittorrent can keep seeding the original path) as long as the source and
// destination are on the same filesystem, which they normally are: the app
// and qbittorrent containers both mount the same host directory at /data
// (see docker-compose.yml). When they aren't, Movie/Episode fall back to a
// full copy rather than failing the import.
package mediaimport

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ErrMultiFileTorrent is returned when contentPath is a directory rather
// than a single file. Extracting one episode's file out of a season-pack
// torrent isn't supported yet -- the same stated limitation
// internal/httpapi/download_monitor.go's CheckCompletedEpisodeDownloads
// already documents for grabs.
var ErrMultiFileTorrent = errors.New("mediaimport: multi-file torrents are not supported yet")

var invalidFilenameChars = regexp.MustCompile(`[<>:"/\\|?*]`)

// sanitize strips characters that aren't valid in a filename on common
// filesystems (Windows' restrictions are the strictest, so this also covers
// Linux/macOS hosts).
func sanitize(name string) string {
	return strings.TrimSpace(invalidFilenameChars.ReplaceAllString(name, ""))
}

// Movie imports contentPath (qBittorrent's reported content_path for a
// finished torrent) into rootFolder as "Title (Year)/Title (Year).ext". A
// quality-upgrade re-import (see issue #263) replaces whatever movie file
// is already in that folder, even one with a different container
// extension (a higher-quality release often carries one).
func Movie(contentPath, rootFolder, title string, year int) (string, error) {
	ext, err := singleFileExt(contentPath)
	if err != nil {
		return "", err
	}
	name := sanitize(fmt.Sprintf("%s (%d)", title, year))
	dir := filepath.Join(rootFolder, name)
	if err := removeExistingTitle(dir, name); err != nil {
		return "", err
	}
	dest := filepath.Join(dir, name+ext)
	if err := linkOrCopy(contentPath, dest); err != nil {
		return "", err
	}
	return dest, nil
}

// Episode imports contentPath into rootFolder as
// "Series (Year)/Season NN/Series (Year) - SxxEyy.ext", the per-episode
// equivalent of Movie (including Movie's own upgrade-replace behavior).
func Episode(contentPath, rootFolder, seriesTitle string, year, season, episode int) (string, error) {
	ext, err := singleFileExt(contentPath)
	if err != nil {
		return "", err
	}
	seriesName := sanitize(fmt.Sprintf("%s (%d)", seriesTitle, year))
	seasonFolder := fmt.Sprintf("Season %02d", season)
	dir := filepath.Join(rootFolder, seriesName, seasonFolder)
	baseName := sanitize(fmt.Sprintf("%s - S%02dE%02d", seriesName, season, episode))
	if err := removeExistingTitle(dir, baseName); err != nil {
		return "", err
	}
	dest := filepath.Join(dir, baseName+ext)
	if err := linkOrCopy(contentPath, dest); err != nil {
		return "", err
	}
	return dest, nil
}

// removeExistingTitle removes any file already in dir named baseName with
// any extension. Run before linking a release in, so a quality-upgrade
// import (#263) whose release carries a different container extension
// than the file it replaces doesn't leave the old one behind as an
// orphan -- mediaimport keeps no separate record of a title's previous
// file to compare against directly, only the naming convention itself.
// dir may not exist yet (a title's first import); that's not an error.
func removeExistingTitle(dir, baseName string) error {
	matches, err := filepath.Glob(filepath.Join(dir, baseName+".*"))
	if err != nil {
		return fmt.Errorf("mediaimport: checking %s for an existing file: %w", dir, err)
	}
	for _, m := range matches {
		if err := os.Remove(m); err != nil {
			return fmt.Errorf("mediaimport: removing existing %s: %w", m, err)
		}
	}
	return nil
}

// singleFileExt confirms contentPath is a single file (not a season-pack
// directory) and returns its extension.
func singleFileExt(contentPath string) (string, error) {
	info, err := os.Stat(contentPath)
	if err != nil {
		return "", fmt.Errorf("mediaimport: statting %s: %w", contentPath, err)
	}
	if info.IsDir() {
		return "", ErrMultiFileTorrent
	}
	return filepath.Ext(contentPath), nil
}

// linkOrCopy hardlinks src to dest, creating dest's parent directories
// first. An existing file at dest is replaced rather than duplicated --
// dest is derived entirely from the title/year/season/episode being
// imported, so anything already there is either this same import retried,
// or a stale file from an earlier failed run, never a different title. It
// falls back to a full copy when src and dest aren't on the same
// filesystem, since a hardlink can't span filesystems.
func linkOrCopy(src, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return fmt.Errorf("mediaimport: creating %s: %w", filepath.Dir(dest), err)
	}
	if _, err := os.Lstat(dest); err == nil {
		if err := os.Remove(dest); err != nil {
			return fmt.Errorf("mediaimport: replacing existing %s: %w", dest, err)
		}
	}
	if err := os.Link(src, dest); err == nil {
		return nil
	}
	return copyFile(src, dest)
}

func copyFile(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("mediaimport: opening %s: %w", src, err)
	}
	defer in.Close()

	out, err := os.Create(dest)
	if err != nil {
		return fmt.Errorf("mediaimport: creating %s: %w", dest, err)
	}
	defer out.Close()

	if _, err := io.Copy(out, in); err != nil {
		return fmt.Errorf("mediaimport: copying %s to %s: %w", src, dest, err)
	}
	return out.Close()
}
