package server

import (
	"reflect"
	"testing"
)

func TestMovieRelease(t *testing.T) {
	for _, c := range []struct {
		in, title string
		year      int
		ok        bool
	}{
		{"The.Matrix.1999.1080p.BluRay.x264-GRP", "The Matrix", 1999, true},
		{"2001.A.Space.Odyssey.1968.2160p.UHD.BluRay.x265", "2001 A Space Odyssey", 1968, true},
		{"Blade.Runner.2049.2017.1080p.WEB-DL.DDP5.1", "Blade Runner 2049", 2017, true},
		{"Some Movie (2020) 720p WEBRip", "Some Movie", 2020, true},
		{"No.Year.Here.1080p.BluRay", "", 0, false},
	} {
		title, year, ok := movieRelease(c.in)
		if ok != c.ok || title != c.title || year != c.year {
			t.Errorf("%q: got %q %d %v", c.in, title, year, ok)
		}
	}
}

func TestEpisodeRelease(t *testing.T) {
	for _, c := range []struct {
		in   string
		want tvRelease
		ok   bool
	}{
		{"Breaking.Bad.S01E02.720p.HDTV.x264-GRP", tvRelease{Title: "Breaking Bad", Season: 1, Episodes: []int{2}}, true},
		{"Show.Name.S02E01E02.1080p.WEB-DL", tvRelease{Title: "Show Name", Season: 2, Episodes: []int{1, 2}}, true},
		{"Show.Name.S02E01-E03.1080p.WEB-DL", tvRelease{Title: "Show Name", Season: 2, Episodes: []int{1, 2, 3}}, true},
		{"Show Name 3x07 720p", tvRelease{Title: "Show Name", Season: 3, Episodes: []int{7}}, true},
		{"Breaking.Bad.S01.1080p.BluRay.x264-GRP", tvRelease{Title: "Breaking Bad", Season: 1, Pack: true}, true},
		{"Breaking Bad Season 2 720p", tvRelease{Title: "Breaking Bad", Season: 2, Pack: true}, true},
		{"Breaking.Bad.S01-S05.Complete.1080p", tvRelease{}, false},
		{"Breaking.Bad.Complete.Series.1080p", tvRelease{}, false},
		{"Some.Movie.2020.1080p", tvRelease{}, false},
	} {
		got, ok := episodeRelease(c.in)
		if ok != c.ok || (ok && !reflect.DeepEqual(got, c.want)) {
			t.Errorf("%q: got %+v %v", c.in, got, ok)
		}
	}
}

func TestSameTitle(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"The Matrix", "The Matrix", true},
		{"the matrix", "The Matrix!", true},
		{"Law & Order", "Law and Order", true},
		{"Show Name 2008", "Show Name", true},
		{"Show Name 2008 Extra", "Show Name", false},
		{"The Matrix Reloaded", "The Matrix", false},
		{"", "", false},
	} {
		if got := sameTitle(c.a, c.b); got != c.want {
			t.Errorf("%q vs %q: %v", c.a, c.b, got)
		}
	}
}
