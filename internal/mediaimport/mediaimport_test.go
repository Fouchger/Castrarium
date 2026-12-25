package mediaimport

import (
	"os"
	"path/filepath"
	"testing"
)

func writeSourceFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing source file: %v", err)
	}
	return path
}

func TestMovie(t *testing.T) {
	root := t.TempDir()
	src := writeSourceFile(t, t.TempDir(), "Some.Movie.2024.1080p.mkv", "movie bytes")

	dest, err := Movie(src, root, "Some: Movie?", 2024)
	if err != nil {
		t.Fatalf("Movie: %v", err)
	}
	want := filepath.Join(root, "Some Movie (2024)", "Some Movie (2024).mkv")
	if dest != want {
		t.Errorf("dest = %q, want %q", dest, want)
	}
	assertSameContent(t, src, dest)
	assertHardlinked(t, src, dest)
}

func TestMovieIsIdempotent(t *testing.T) {
	root := t.TempDir()
	src := writeSourceFile(t, t.TempDir(), "movie.mkv", "first import")

	dest1, err := Movie(src, root, "Repeat", 2024)
	if err != nil {
		t.Fatalf("first Movie: %v", err)
	}

	// A second import of the same release (e.g. the job re-running after a
	// transient failure) must not error or duplicate -- it replaces the
	// existing destination file.
	dest2, err := Movie(src, root, "Repeat", 2024)
	if err != nil {
		t.Fatalf("second Movie: %v", err)
	}
	if dest1 != dest2 {
		t.Errorf("destination changed between imports: %q vs %q", dest1, dest2)
	}
	assertSameContent(t, src, dest2)
}

func TestMovieUpgradeWithDifferentExtensionRemovesOldFile(t *testing.T) {
	root := t.TempDir()
	srcDir := t.TempDir()

	oldSrc := writeSourceFile(t, srcDir, "old.mkv", "original quality")
	if _, err := Movie(oldSrc, root, "Upgrade Me", 2024); err != nil {
		t.Fatalf("first import: %v", err)
	}
	oldDest := filepath.Join(root, "Upgrade Me (2024)", "Upgrade Me (2024).mkv")
	if _, err := os.Stat(oldDest); err != nil {
		t.Fatalf("expected the first import's file to exist: %v", err)
	}

	newSrc := writeSourceFile(t, srcDir, "new.mp4", "upgraded quality")
	newDest, err := Movie(newSrc, root, "Upgrade Me", 2024)
	if err != nil {
		t.Fatalf("upgrade import: %v", err)
	}

	if _, err := os.Stat(oldDest); !os.IsNotExist(err) {
		t.Errorf("expected the old .mkv file to be removed after the upgrade, stat err = %v", err)
	}
	assertSameContent(t, newSrc, newDest)
}

func TestEpisodeUpgradeWithDifferentExtensionRemovesOldFile(t *testing.T) {
	root := t.TempDir()
	srcDir := t.TempDir()

	oldSrc := writeSourceFile(t, srcDir, "old.mkv", "original quality")
	if _, err := Episode(oldSrc, root, "Upgrade Show", 2023, 1, 2); err != nil {
		t.Fatalf("first import: %v", err)
	}
	oldDest := filepath.Join(root, "Upgrade Show (2023)", "Season 01", "Upgrade Show (2023) - S01E02.mkv")
	if _, err := os.Stat(oldDest); err != nil {
		t.Fatalf("expected the first import's file to exist: %v", err)
	}

	newSrc := writeSourceFile(t, srcDir, "new.mp4", "upgraded quality")
	newDest, err := Episode(newSrc, root, "Upgrade Show", 2023, 1, 2)
	if err != nil {
		t.Fatalf("upgrade import: %v", err)
	}

	if _, err := os.Stat(oldDest); !os.IsNotExist(err) {
		t.Errorf("expected the old .mkv file to be removed after the upgrade, stat err = %v", err)
	}
	assertSameContent(t, newSrc, newDest)
}

func TestEpisode(t *testing.T) {
	root := t.TempDir()
	src := writeSourceFile(t, t.TempDir(), "Show.S01E02.1080p.mkv", "episode bytes")

	dest, err := Episode(src, root, "Some Show", 2023, 1, 2)
	if err != nil {
		t.Fatalf("Episode: %v", err)
	}
	want := filepath.Join(root, "Some Show (2023)", "Season 01", "Some Show (2023) - S01E02.mkv")
	if dest != want {
		t.Errorf("dest = %q, want %q", dest, want)
	}
	assertSameContent(t, src, dest)
	assertHardlinked(t, src, dest)
}

func TestMultiFileTorrentRejected(t *testing.T) {
	srcDir := t.TempDir()
	root := t.TempDir()

	if _, err := Movie(srcDir, root, "Season Pack", 2024); err != ErrMultiFileTorrent {
		t.Errorf("Movie(directory) error = %v, want ErrMultiFileTorrent", err)
	}
	if _, err := Episode(srcDir, root, "Season Pack", 2024, 1, 1); err != ErrMultiFileTorrent {
		t.Errorf("Episode(directory) error = %v, want ErrMultiFileTorrent", err)
	}
}

func TestMovieMissingSource(t *testing.T) {
	root := t.TempDir()
	if _, err := Movie(filepath.Join(root, "does-not-exist.mkv"), root, "Missing", 2024); err == nil {
		t.Error("expected an error for a missing source file, got nil")
	}
}

func TestSanitize(t *testing.T) {
	cases := map[string]string{
		"Some: Movie?":     "Some Movie",
		`Who / What <You>`: "Who  What You",
		"Plain Title":      "Plain Title",
	}
	for in, want := range cases {
		if got := sanitize(in); got != want {
			t.Errorf("sanitize(%q) = %q, want %q", in, got, want)
		}
	}
}

func assertSameContent(t *testing.T, src, dest string) {
	t.Helper()
	want, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("reading source: %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("reading destination: %v", err)
	}
	if string(got) != string(want) {
		t.Errorf("destination content = %q, want %q", got, want)
	}
}

func assertHardlinked(t *testing.T, src, dest string) {
	t.Helper()
	srcInfo, err := os.Stat(src)
	if err != nil {
		t.Fatalf("statting source: %v", err)
	}
	destInfo, err := os.Stat(dest)
	if err != nil {
		t.Fatalf("statting destination: %v", err)
	}
	if !os.SameFile(srcInfo, destInfo) {
		t.Error("expected destination to be a hardlink of the source (same inode), it was not")
	}
}
