package httpapi

import "testing"

func TestPickRootFolder(t *testing.T) {
	tv := []string{"tv", "series", "show"}
	for _, tc := range []struct {
		name        string
		paths       []string
		same, other map[string]int
		want        string
	}{
		{"most used", []string{"/a", "/b"}, map[string]int{"/a": 1, "/b": 3}, nil, "/b"},
		{"name", []string{"/data/movies", "/data/TV Shows"}, nil, nil, "/data/TV Shows"},
		{"not the other library's", []string{"/a", "/b"}, nil, map[string]int{"/a": 2}, "/b"},
		{"first", []string{"/a", "/b"}, nil, nil, "/a"},
	} {
		if got := pickRootFolder(tc.paths, tc.same, tc.other, tv); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
