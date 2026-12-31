package server

import "testing"

func TestVersionFor(t *testing.T) {
	for _, c := range []struct{ built, env, want string }{
		{"dev-abc1234", "0.0.3", "0.0.3"},
		{"dev", "0.1.0", "0.1.0"},
		{"dev-abc1234", "latest", "dev-abc1234"},
		{"dev-abc1234", "", "dev-abc1234"},
		{"0.0.2", "0.0.3", "0.0.2"},
	} {
		if got := versionFor(c.built, c.env); got != c.want {
			t.Errorf("versionFor(%q, %q) = %q, want %q", c.built, c.env, got, c.want)
		}
	}
}
