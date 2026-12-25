package httpapi

import "testing"

func TestParseCardigannSize(t *testing.T) {
	cases := []struct {
		in   string
		want int64
	}{
		{"1.5 GB", int64(1.5 * (1 << 30))},
		{"500 MB", 500 * (1 << 20)},
		{"2 KB", 2 * (1 << 10)},
		{"3 TB", 3 * (1 << 40)},
		{"", 0},
		{"not a size", 0},
		{"GB", 0},
	}
	for _, c := range cases {
		if got := parseCardigannSize(c.in); got != c.want {
			t.Errorf("parseCardigannSize(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}
