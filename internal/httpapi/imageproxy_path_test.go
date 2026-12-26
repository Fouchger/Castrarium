package httpapi

import "testing"

func TestValidImagePath(t *testing.T) {
	for _, ok := range []string{"t/p/w600_and_h900_bestv2/abc.jpg", "t/p/w780_filter(duotone,032541,01b4e4)/a.jpg"} {
		if !validImagePath(ok) {
			t.Errorf("rejected %q", ok)
		}
	}
	for _, bad := range []string{"", "../x", "a//b", "a?b=1", "@evil.test/a"} {
		if validImagePath(bad) {
			t.Errorf("allowed %q", bad)
		}
	}
}
