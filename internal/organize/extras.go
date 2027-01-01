// Parts of this file are a translation of Radarr (GPL-3.0), https://github.com/Radarr/Radarr:
// src/NzbDrone.Core/Extras/Subtitles/SubtitleFileExtensions.cs (which extensions are subtitle files),
// Extras/Subtitles/ExistingSubtitleImporter.cs and SubtitleService.MoveFilesAfterRename (a subtitle file belongs to
// the video whose file name it starts with, and keeps what comes after that name when the video is renamed).
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md. Sonarr does the same for episodes.

package organize

import (
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// subtitleExt are the extensions Radarr and Sonarr treat as subtitle files (SubtitleFileExtensions).
var subtitleExt = map[string]bool{".aqt": true, ".ass": true, ".idx": true, ".jss": true, ".psb": true, ".rt": true, ".smi": true,
	".srt": true, ".ssa": true, ".sub": true, ".sup": true, ".txt": true, ".utf": true, ".utf8": true, ".utf-8": true, ".vtt": true}

// Extra is a subtitle file that sits beside a video and is renamed with it. Status is rename, or exists when a
// file is already at the new name.
type Extra struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Status string `json:"status"`
}

// FindExtras lists the subtitle files next to the video videoRel (relative to base, slash-separated) that go with
// it, and the names they get when the video becomes toRel. A file goes with the video when its name starts with
// the video's name (without extension) and a dot, and ends in a subtitle extension: "Movie.en.srt" and
// "Movie.sub" go with "Movie.mkv". Everything between the video's name and the extension (language, "forced",
// "sdh") is kept. videos are all the video files of the library in that folder; a file that also starts with the
// name of a longer video ("Movie.Extended.srt" and "Movie.mkv" / "Movie.Extended.mkv") goes to the longer one.
// Links and folders are ignored, and a folder that leads outside base is not read.
func FindExtras(base, videoRel, toRel string, videos []string) []Extra {
	dir, name := path.Split(videoRel)
	stem := strings.TrimSuffix(name, path.Ext(name))
	if stem == "" {
		return nil
	}
	toStem := strings.TrimSuffix(toRel, path.Ext(toRel))
	fdir := filepath.Join(base, filepath.FromSlash(dir))
	if real, err := filepath.EvalSymlinks(fdir); err != nil || !inside(base, real) {
		return nil
	}
	entries, err := os.ReadDir(fdir)
	if err != nil {
		return nil
	}
	var longer []string // stems of the other videos in this folder that are longer than ours
	for _, v := range videos {
		if d, n := path.Split(v); d == dir && n != name {
			if s := strings.TrimSuffix(n, path.Ext(n)); len(s) > len(stem) && startsWithFold(s, stem+".") {
				longer = append(longer, s)
			}
		}
	}
	var out []Extra
	for _, e := range entries {
		n := e.Name()
		if e.Type()&os.ModeType != 0 || n == name || !startsWithFold(n, stem+".") {
			continue
		}
		rest := n[len(stem):]
		if !subtitleExt[strings.ToLower(path.Ext(rest))] {
			continue
		}
		mine := true
		for _, l := range longer {
			if startsWithFold(n, l+".") {
				mine = false
				break
			}
		}
		if !mine {
			continue
		}
		x := Extra{From: dir + n, To: toStem + rest, Status: "rename"}
		if x.From == x.To {
			continue
		}
		if _, err := os.Lstat(filepath.Join(base, filepath.FromSlash(x.To))); err == nil {
			x.Status = "exists"
		}
		out = append(out, x)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].From < out[j].From })
	return out
}

func startsWithFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

// MoveExtras renames the extras whose status is rename and returns how many were renamed and the From names of
// the ones that were not (already at the new name, gone, or failed). It never overwrites.
func MoveExtras(base string, extras []Extra) (renamed int, notDone []string) {
	for _, x := range extras {
		if x.Status != "rename" {
			notDone = append(notDone, x.From)
			continue
		}
		if err := Move(base, x.From, x.To); err != nil {
			notDone = append(notDone, x.From)
			continue
		}
		renamed++
	}
	return renamed, notDone
}
