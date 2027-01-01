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
