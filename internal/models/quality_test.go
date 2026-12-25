package models

import "testing"

func TestIsCutoffUnmet(t *testing.T) {
	cases := []struct {
		fileQuality, cutoff string
		want                bool
	}{
		{"WEBDL-1080p", "Bluray-1080p", true},
		{"Bluray-1080p", "WEBDL-1080p", false},
		{"Bluray-1080p", "Bluray-1080p", false},
		{"", "WEBDL-1080p", true}, // no file quality on record ranks as Unknown
	}
	for _, c := range cases {
		if got := IsCutoffUnmet(c.fileQuality, c.cutoff); got != c.want {
			t.Errorf("IsCutoffUnmet(%q, %q) = %v, want %v", c.fileQuality, c.cutoff, got, c.want)
		}
	}
}
