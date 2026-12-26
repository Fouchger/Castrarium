package autosearch

import (
	"testing"

	"github.com/Fouchger/Castrarium/internal/indexers"
	"github.com/Fouchger/Castrarium/internal/models"
)

func rel(title string, size int64) candidate {
	return candidate{release: indexers.Release{Title: title, Size: size}, indexerName: "TestIndexer"}
}

func TestSelectBestRelease(t *testing.T) {
	movie := models.MovieLibraryEntry{Title: "The Matrix", Year: 1999, QualityCutoff: "WEBDL-1080p"}

	candidates := []candidate{
		rel("The.Matrix.1999.WEBRip.720p.x264-GROUP", 2_000_000_000),           // below cutoff
		rel("The.Matrix.Reloaded.1999.WEBDL.1080p.x264-GROUP", 4_000_000_000),  // title mismatch (different movie)
		rel("The.Matrix.2003.WEBDL.1080p.x264-GROUP", 4_000_000_000),          // year mismatch
		rel("The.Matrix.1999.WEBDL.1080p.x264-GROUP", 4_000_000_000),          // good match, smaller
		rel("The.Matrix.1999.Bluray.2160p.x265-GROUP", 15_000_000_000),        // best match: higher quality
	}

	best, ok := selectBestRelease(movie, candidates)
	if !ok {
		t.Fatal("expected a match, got none")
	}
	if best.release.Title != "The.Matrix.1999.Bluray.2160p.x265-GROUP" {
		t.Errorf("got %q, want the 2160p Bluray release", best.release.Title)
	}
}

func TestSelectBestRelease_SizeTiebreak(t *testing.T) {
	movie := models.MovieLibraryEntry{Title: "Arrival", Year: 2016, QualityCutoff: "Unknown"}

	candidates := []candidate{
		rel("Arrival.2016.WEBDL.1080p.x264-GROUP", 3_000_000_000),
		rel("Arrival.2016.WEBDL.1080p.x264-BETTER", 6_000_000_000),
	}

	best, ok := selectBestRelease(movie, candidates)
	if !ok {
		t.Fatal("expected a match, got none")
	}
	if best.release.Title != "Arrival.2016.WEBDL.1080p.x264-BETTER" {
		t.Errorf("got %q, want the larger same-quality release", best.release.Title)
	}
}

func TestSelectBestRelease_NoneMatch(t *testing.T) {
	movie := models.MovieLibraryEntry{Title: "Arrival", Year: 2016, QualityCutoff: "Remux-2160p"}

	candidates := []candidate{
		rel("Arrival.2016.WEBDL.1080p.x264-GROUP", 3_000_000_000),
		rel("Some.Other.Movie.2016.Remux.2160p-GROUP", 30_000_000_000),
	}

	if _, ok := selectBestRelease(movie, candidates); ok {
		t.Error("expected no match (cutoff too high / title mismatch), got one")
	}
}

func TestTitleMatches(t *testing.T) {
	cases := []struct {
		movieTitle, releaseTitle string
		want                     bool
	}{
		{"The Matrix", "The.Matrix.1999.1080p.WEBDL.x264-GROUP", true},
		{"The Matrix", "The.Matrix.Reloaded.1999.1080p.WEBDL.x264-GROUP", false},
		{"Arrival", "Some.Other.Movie.2016.2160p.Remux-GROUP", false},
		{"12 Angry Men", "12.Angry.Men.1957.Bluray.1080p", true},
		{"1917", "1917.2019.1080p.BluRay.x264-GROUP", true},
		{"1917", "1917.1080p.BluRay.x264-GROUP", true},
		{"Rocky II", "Rocky.II.1979.1080p.BluRay.x264-GROUP", true},
		{"Rocky II", "Rocky.1976.1080p.BluRay.x264-GROUP", false},
		{"Severance", "Severance.S01E02.1080p.WEB-DL.x264-GROUP", true},
		{"Severance", "Severance.Reunion.S01E02.1080p.WEB-DL.x264-GROUP", false},
	}
	for _, c := range cases {
		got := titleMatches(c.movieTitle, c.releaseTitle)
		if got != c.want {
			t.Errorf("titleMatches(%q, %q) = %v, want %v", c.movieTitle, c.releaseTitle, got, c.want)
		}
	}
}

func TestYearMatches(t *testing.T) {
	if !yearMatches(1999, "The.Matrix.1999.1080p.WEBDL") {
		t.Error("expected matching year to pass")
	}
	if yearMatches(1999, "The.Matrix.2003.1080p.WEBDL") {
		t.Error("expected a clearly different year to fail")
	}
	if !yearMatches(1999, "The.Matrix.1080p.WEBDL") {
		t.Error("expected no year token at all to pass (not a clear mismatch)")
	}
	if !yearMatches(0, "Anything.Title.Here") {
		t.Error("expected movieYear 0 to always pass")
	}
}
