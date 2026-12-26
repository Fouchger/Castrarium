package dockerctl

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestWriteMountsOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("COMPOSE_PROJECT_DIR", dir)

	mounts := []Mount{
		{Name: "movies", HostPath: "/mnt/TB10a/movies", MountApp: true, MountQbittorrent: true},
		{Name: "music", HostPath: "/mnt/TB5a/music", MountApp: false, MountQbittorrent: true},
	}
	if err := WriteMountsOverride(mounts); err != nil {
		t.Fatalf("WriteMountsOverride: %v", err)
	}

	out, err := os.ReadFile(filepath.Join(dir, "docker-compose.override.yml"))
	if err != nil {
		t.Fatalf("reading override file: %v", err)
	}
	content := string(out)

	for _, want := range []string{
		"  app:",
		"    volumes:",
		"      - /mnt/TB10a/movies:/data/movies",
		"  qbittorrent:",
		"      - /mnt/TB5a/music:/data/music",
	} {
		if !strings.Contains(content, want) {
			t.Errorf("override file missing %q; got:\n%s", want, content)
		}
	}
	// music only targets qbittorrent, never app.
	if strings.Contains(content, "/data/music") && strings.Contains(content[:strings.Index(content, "qbittorrent:")], "/data/music") {
		t.Errorf("music mount leaked into app's volumes; got:\n%s", content)
	}
}

func TestWriteMountsOverrideEmpty(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("COMPOSE_PROJECT_DIR", dir)

	if err := WriteMountsOverride(nil); err != nil {
		t.Fatalf("WriteMountsOverride(nil): %v", err)
	}
	out, err := os.ReadFile(filepath.Join(dir, "docker-compose.override.yml"))
	if err != nil {
		t.Fatalf("reading override file: %v", err)
	}
	if !strings.Contains(string(out), "services:") {
		t.Errorf("expected a valid services: document even when empty; got:\n%s", out)
	}
}

func TestWriteMountsOverrideIgnoresUnsafePaths(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("COMPOSE_PROJECT_DIR", dir)

	if err := WriteMountsOverride([]Mount{
		{Name: "bad", HostPath: "/mnt/a\n    privileged: true", MountApp: true},
		{Name: "colon", HostPath: "/mnt/a:/etc", MountApp: true},
		{Name: "odd", HostPath: "/mnt/a $HOME #{x}", MountApp: true},
	}); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(filepath.Join(dir, "docker-compose.override.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Services map[string]map[string]any `yaml:"services"`
	}
	if err := yaml.Unmarshal(out, &doc); err != nil {
		t.Fatalf("not valid YAML: %v\n%s", err, out)
	}
	app := doc.Services["app"]
	if len(app) != 1 {
		t.Fatalf("unexpected keys on app:\n%s", out)
	}
	volumes := app["volumes"].([]any)
	if len(volumes) != 1 || volumes[0] != "/mnt/a $$HOME #{x}:/data/odd" {
		t.Fatalf("unexpected volumes %q", volumes)
	}
}
