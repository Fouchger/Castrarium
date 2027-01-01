package organize

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestEpisodeFileNames(t *testing.T) {
	s := Series{Title: "Game Show", Year: 2011}
	cases := []struct {
		name         string
		e            Episode
		quality, ext string
		season, dail bool
		want         string
	}{
		{"standard", Episode{Season: 1, Numbers: []int{2}, Titles: []string{"Two"}}, "WEBDL-1080p", ".mkv", true, false, "Season 1/Game Show - S01E02 - Two WEBDL-1080p.mkv"},
		{"flat", Episode{Season: 1, Numbers: []int{2}, Titles: []string{"Two"}}, "HDTV-720p", ".mp4", false, false, "Game Show - S01E02 - Two HDTV-720p.mp4"},
		{"multi", Episode{Season: 1, Numbers: []int{2, 3}, Titles: []string{"Two", "Three"}}, "WEBDL-1080p", ".mkv", true, false, "Season 1/Game Show - S01E02-E03 - Two + Three WEBDL-1080p.mkv"},
		{"no title, unknown quality", Episode{Season: 2, Numbers: []int{1}}, "Unknown", ".mkv", true, false, "Season 2/Game Show - S02E01.mkv"},
		{"specials", Episode{Season: 0, Numbers: []int{1}, Titles: []string{"Special"}}, "DVD", ".mkv", true, false, "Specials/Game Show - S00E01 - Special DVD.mkv"},
		{"daily", Episode{Season: 1, Numbers: []int{2}, Titles: []string{"Two"}, AirDate: "2011-04-24"}, "HDTV-720p", ".mkv", true, true, "Season 1/Game Show - 2011-04-24 - Two HDTV-720p.mkv"},
		{"bad characters", Episode{Season: 1, Numbers: []int{1}, Titles: []string{"What? Yes: Maybe/No"}}, "", ".mkv", false, false, "Game Show - S01E01 - What! Yes - Maybe+No.mkv"},
	}
	for _, c := range cases {
		if got := EpisodeFile(s, c.e, c.quality, c.ext, c.season, c.dail); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	if got := Format("{Series TitleYear}", s, Episode{}, ""); got != "Game Show (2011)" {
		t.Errorf("series title year: %q", got)
	}
}

func TestMove(t *testing.T) {
	base := t.TempDir()
	mk := func(rel string) {
		p := filepath.Join(base, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mk("a.mkv")
	mk("taken.mkv")
	if err := Move(base, "a.mkv", "Season 1/b.mkv"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(base, "Season 1", "b.mkv")); err != nil {
		t.Fatal("not moved")
	}
	if err := Move(base, "Season 1/b.mkv", "taken.mkv"); err != ErrExists {
		t.Fatalf("overwrite: %v", err)
	}
	if err := Move(base, "Season 1/b.mkv", "../outside.mkv"); err != ErrUnsafePath {
		t.Fatalf("outside: %v", err)
	}
	if err := Move(base, "Season 1/b.mkv", "/abs.mkv"); err != ErrUnsafePath {
		t.Fatalf("absolute: %v", err)
	}
	if err := Move(base, "gone.mkv", "x.mkv"); err != ErrSourceGone {
		t.Fatalf("gone: %v", err)
	}
	if err := Move(base, "Season 1", "y"); err != ErrNotRegular {
		t.Fatalf("folder: %v", err)
	}
	PruneEmpty(base, "Season 1/b.mkv") // Season 1 still holds b.mkv: stays
	if _, err := os.Stat(filepath.Join(base, "Season 1")); err != nil {
		t.Fatal("pruned a folder with a file")
	}
	if err := Move(base, "Season 1/b.mkv", "c.mkv"); err != nil {
		t.Fatal(err)
	}
	PruneEmpty(base, "Season 1/b.mkv")
	if _, err := os.Stat(filepath.Join(base, "Season 1")); !os.IsNotExist(err) {
		t.Fatal("an empty season folder was kept")
	}
	if _, err := os.Stat(base); err != nil {
		t.Fatal("removed the base")
	}
}

func TestMovieNames(t *testing.T) {
	m := Movie{Title: "Spider-Man: No Way Home", Year: 2021}
	if got := MovieFile(m, "Bluray-1080p", ".mkv"); got != "Spider-Man - No Way Home (2021) Bluray-1080p.mkv" {
		t.Errorf("file: %q", got)
	}
	if got := MovieFolder(m); got != "Spider-Man - No Way Home (2021)" {
		t.Errorf("folder: %q", got)
	}
	if got := MovieFile(Movie{Title: "Heat"}, "Unknown", ".mkv"); got != "Heat.mkv" {
		t.Errorf("no year, no quality: %q", got)
	}
	// The default folder keeps the IMDb id (Radarr's {ImdbId}); a movie without one gets no empty brackets.
	with := Movie{Title: "10 Things I Hate About You", Year: 1999, ImdbID: "tt0147800", TmdbID: 4951}
	if got := MovieFolder(with); got != "10 Things I Hate About You (1999) (tt0147800)" {
		t.Errorf("folder with the IMDb id: %q", got)
	}
	if got := MovieFolder(Movie{Title: "Heat", Year: 1995}); got != "Heat (1995)" {
		t.Errorf("folder without an IMDb id: %q", got)
	}
	n := Default("movie")
	if got := n.MovieName("{Movie CleanTitle} {TmdbId}", with, ""); got != "10 Things I Hate About You 4951" {
		t.Errorf("tmdb token: %q", got)
	}
	if msg := n.Validate("movie"); msg != "" {
		t.Errorf("the default movie settings are refused: %s", msg)
	}
}

func TestMoveDir(t *testing.T) {
	base := t.TempDir()
	if err := os.MkdirAll(filepath.Join(base, "a", "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := MoveDir(base, "a", "b"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(base, "b", "x")); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(base, "c"), 0o755)
	if err := MoveDir(base, "b", "c"); !errors.Is(err, ErrExists) {
		t.Errorf("onto an existing folder: %v", err)
	}
	if err := MoveDir(base, "b", "../out"); err == nil {
		t.Error("outside the base")
	}
	if err := MoveDir(base, "b", "b/inner"); err == nil {
		t.Error("into itself")
	}
	if err := MoveDir(base, "zz", "y"); !errors.Is(err, ErrSourceGone) {
		t.Errorf("missing: %v", err)
	}
}

func TestTrackPath(t *testing.T) {
	tr := Track{Artist: "AC/DC", Album: "Back in Black", Title: "Hells Bells", Year: 1980, Disc: 1, Number: 1}
	if got := TrackPath(tr, ".flac"); got != "Back in Black (1980)/AC+DC - Back in Black - 01 - Hells Bells.flac" {
		t.Errorf("single disc: %q", got)
	}
	tr.MultiDisc, tr.Disc = true, 2
	if got := TrackPath(tr, ".flac"); got != "Back in Black (1980)/Disc 02/AC+DC - Back in Black - 01 - Hells Bells.flac" {
		t.Errorf("multi disc: %q", got)
	}
	if TrackPath(Track{Artist: "A", Album: "B", Number: 1}, ".mp3") != "" {
		t.Error("no title, no name")
	}
	if got := TrackPath(Track{Artist: "A", Album: "B", Title: "C", Number: 3}, ".mp3"); got != "B/A - B - 03 - C.mp3" {
		t.Errorf("no year: %q", got)
	}
	if ArtistFolder("Mot: ley") != "Mot - ley" {
		t.Errorf("artist folder: %q", ArtistFolder("Mot: ley"))
	}
}

func TestNamingSettings(t *testing.T) {
	s := Series{Title: "Show: Title"}
	multi := Episode{Season: 1, Numbers: []int{2, 3, 4}, Titles: []string{"A", "B", "C"}}
	for style, want := range map[string]string{
		"prefixedRange": "Show - Title - S01E02-E04 - A + B + C.mkv",
		"range":         "Show - Title - S01E02-04 - A + B + C.mkv",
		"extend":        "Show - Title - S01E02-03-04 - A + B + C.mkv",
		"repeat":        "Show - Title - S01E02E03E04 - A + B + C.mkv",
		"scene":         "Show - Title - S01E02-E03-E04 - A + B + C.mkv",
		"duplicate":     "Show - Title - S01E02.S01E03.S01E04 - A + B + C.mkv",
	} {
		n := Default("series")
		n.MultiEpisodeStyle = style
		n.StandardEpisode = "{Series Title} - S{season:00}E{episode:00} - {Episode Title}"
		if got := n.EpisodeFile(s, multi, "", ".mkv", false, false); got != want {
			t.Errorf("%s: %q, want %q", style, got, want)
		}
	}
	// colon replacement, illegal characters
	for mode, want := range map[string]string{"delete": "Show Title", "dash": "Show- Title", "spaceDash": "Show - Title", "spaceDashSpace": "Show - Title", "smart": "Show - Title"} {
		n := Default("series")
		n.Colon = mode
		n.StandardEpisode = "{Series Title}"
		if got := n.Format(n.StandardEpisode, s, Episode{}, ""); got != want && !(mode == "spaceDash" && got == "Show - Title") {
			t.Errorf("colon %s: %q, want %q", mode, got, want)
		}
	}
	n := Default("movie")
	n.ReplaceIllegal = false
	if got := n.MovieFile(Movie{Title: "A/B?: C", Year: 2000}, "", ".mkv"); got != "AB C (2000).mkv" {
		t.Errorf("illegal characters dropped: %q", got)
	}
	// anime and custom movie/music formats
	a := Default("series")
	a.AnimeEpisode = "{Series Title} - {episode:000} - {Episode Title}"
	if got := a.EpisodeFile(Series{Title: "Nar"}, Episode{Season: 1, Numbers: []int{7}, Titles: []string{"Seven"}, Anime: true}, "", ".mkv", false, false); got != "Nar - 007 - Seven.mkv" {
		t.Errorf("anime: %q", got)
	}
	mu := Default("music")
	mu.StandardTrack = "{Artist Name}/{Album Title}/{track:00} {Track Title}"
	if got := mu.TrackPath(Track{Artist: "A", Album: "B", Title: "C", Number: 2}, ".mp3"); got != "A/B/02 C.mp3" {
		t.Errorf("custom music format: %q", got)
	}
	// validation
	for _, c := range []struct {
		media string
		edit  func(*Naming)
		bad   bool
	}{
		{"series", func(n *Naming) {}, false},
		{"series", func(n *Naming) { n.StandardEpisode = "{Series Title}" }, true},             // cannot be read back
		{"series", func(n *Naming) { n.StandardEpisode = "{Nope} S{season}E{episode}" }, true}, // unknown token
		{"series", func(n *Naming) { n.StandardEpisode = "a/S{season}E{episode}" }, true},      // slash in a file name
		{"series", func(n *Naming) { n.Colon = "x" }, true},
		{"series", func(n *Naming) { n.MultiEpisodeStyle = "x" }, true},
		{"series", func(n *Naming) { n.DailyEpisode = "{Series Title} {Air-Date" }, true},
		{"movie", func(n *Naming) { n.StandardMovie = "{Quality Full}" }, true},
		{"movie", func(n *Naming) {}, false},
		{"music", func(n *Naming) { n.StandardTrack = "../{Album Title}/{track:00}" }, true},
		{"music", func(n *Naming) { n.StandardTrack = "{Album Title}/{track:00} {Track Title}" }, false},
		{"music", func(n *Naming) { n.MultiDiscTrack = "{Album Title}/{track:00}" }, true}, // no {medium}
	} {
		n := Default(c.media)
		c.edit(&n)
		if got := n.Validate(c.media); (got != "") != c.bad {
			t.Errorf("%s validate: %q (bad=%v)", c.media, got, c.bad)
		}
	}
}

func TestFindExtras(t *testing.T) {
	base := t.TempDir()
	touch := func(rel string) {
		p := filepath.Join(base, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("x"), 0o644)
	}
	for _, f := range []string{"Old.mkv", "Old.srt", "Old.en.srt", "Old.pt-BR.forced.SRT", "Old.idx", "Old.sub", "Old.nfo", "Old.mkv.bak", "Olden.srt",
		"Old.Extended.mkv", "Old.Extended.en.srt", "Other.srt", "Season 1/Ep.mkv", "Season 1/Ep.en.srt"} {
		touch(f)
	}
	videos := []string{"Old.mkv", "Old.Extended.mkv", "Season 1/Ep.mkv"}
	got := map[string]string{}
	for _, x := range FindExtras(base, "Old.mkv", "New (2020)/New (2020) WEBDL-1080p.mkv", videos) {
		got[x.From] = x.To
	}
	want := map[string]string{
		"Old.srt":              "New (2020)/New (2020) WEBDL-1080p.srt",
		"Old.en.srt":           "New (2020)/New (2020) WEBDL-1080p.en.srt",
		"Old.pt-BR.forced.SRT": "New (2020)/New (2020) WEBDL-1080p.pt-BR.forced.SRT",
		"Old.idx":              "New (2020)/New (2020) WEBDL-1080p.idx",
		"Old.sub":              "New (2020)/New (2020) WEBDL-1080p.sub",
	}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("%s: %q, want %q (all: %v)", k, got[k], v, got)
		}
	}
	// the longer video takes its own subtitles; another folder is its own
	ext := FindExtras(base, "Old.Extended.mkv", "X.mkv", videos)
	if len(ext) != 1 || ext[0].From != "Old.Extended.en.srt" || ext[0].To != "X.en.srt" {
		t.Fatalf("extended: %v", ext)
	}
	if s := FindExtras(base, "Season 1/Ep.mkv", "Season 1/S01E01.mkv", videos); len(s) != 1 || s[0].To != "Season 1/S01E01.en.srt" {
		t.Fatalf("season folder: %v", s)
	}
	// a file already at the new name is reported, and a link is not followed
	touch("X.en.srt")
	if len(FindExtras(base, "Old.Extended.mkv", "X.mkv", videos)) != 1 || FindExtras(base, "Old.Extended.mkv", "X.mkv", videos)[0].Status != "exists" {
		t.Fatal("exists")
	}
	outside := t.TempDir()
	os.WriteFile(filepath.Join(outside, "Old.en.srt"), []byte("x"), 0o644)
	if os.Symlink(outside, filepath.Join(base, "link")) == nil {
		if r := FindExtras(base, "link/Old.mkv", "Y.mkv", nil); len(r) != 0 {
			t.Fatalf("a folder that leads outside is not read: %v", r)
		}
	}
	// a name that does not change gives nothing
	if r := FindExtras(base, "Old.mkv", "Old.mkv", videos); len(r) != 0 {
		t.Fatalf("unchanged: %v", r)
	}
}

func TestMoveExtrasReportsWhatWasNotDone(t *testing.T) {
	base := t.TempDir()
	os.WriteFile(filepath.Join(base, "A.en.srt"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(base, "A.de.srt"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(base, "B.de.srt"), []byte("other"), 0o644) // already at the new name
	n, kept := MoveExtras(base, []Extra{{"A.en.srt", "B.en.srt", "rename"}, {"A.de.srt", "B.de.srt", "rename"}, {"A.xx.srt", "B.xx.srt", "rename"}, {"A.fr.srt", "B.fr.srt", "exists"}})
	if n != 1 || len(kept) != 3 {
		t.Fatalf("renamed %d, kept %v", n, kept)
	}
	if b, _ := os.ReadFile(filepath.Join(base, "B.de.srt")); string(b) != "other" {
		t.Fatal("an existing file must never be overwritten")
	}
	if _, err := os.Stat(filepath.Join(base, "A.de.srt")); err != nil {
		t.Fatal("the file that could not move stays where it is")
	}
}

func TestRemove(t *testing.T) {
	base := t.TempDir()
	outside := t.TempDir()
	os.MkdirAll(filepath.Join(base, "Season 1"), 0o755)
	os.WriteFile(filepath.Join(base, "Season 1", "a.mkv"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(outside, "keep.mkv"), []byte("x"), 0o644)
	if err := Remove(base, "Season 1/a.mkv"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(base, "Season 1", "a.mkv")); !os.IsNotExist(err) {
		t.Fatal("not removed")
	}
	if err := Remove(base, "Season 1/a.mkv"); err != ErrSourceGone {
		t.Fatalf("gone: %v", err)
	}
	for _, bad := range []string{"../x.mkv", "/etc/passwd", ""} {
		if err := Remove(base, bad); err == nil {
			t.Fatalf("%q must be refused", bad)
		}
	}
	if os.Symlink(outside, filepath.Join(base, "link")) == nil {
		if err := Remove(base, "link/keep.mkv"); err != ErrOutsideReal {
			t.Fatalf("through a link: %v", err)
		}
		if _, err := os.Stat(filepath.Join(outside, "keep.mkv")); err != nil {
			t.Fatal("outside file removed")
		}
	}
	if err := Remove(base, "Season 1"); err != ErrNotRegular {
		t.Fatalf("a folder: %v", err)
	}
}
