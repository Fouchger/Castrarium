package httpapi

import "testing"

func TestImageProxyURL(t *testing.T) {
	got, ok := imageProxyURL("tmdb", "t/p/w600_and_h900_bestv2/abc.jpg")
	if !ok || got != "https://image.tmdb.org/t/p/w600_and_h900_bestv2/abc.jpg" {
		t.Fatalf("got %q %v", got, ok)
	}
	if _, ok := imageProxyURL("tmdb", "t/p/w780_filter(duotone,032541,01b4e4)/a.jpg"); !ok {
		t.Fatal("duotone path rejected")
	}
	for _, bad := range [][2]string{
		{"other", "a.jpg"}, {"tmdb", ""}, {"tmdb", "../x"}, {"tmdb", "/evil.test/a"},
		{"tmdb", "a//b"}, {"tmdb", "a?b=1"}, {"tvdb", "@evil.test/a"},
	} {
		if got, ok := imageProxyURL(bad[0], bad[1]); ok {
			t.Errorf("%v allowed as %q", bad, got)
		}
	}
}
