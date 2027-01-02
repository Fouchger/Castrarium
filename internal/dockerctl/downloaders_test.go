package dockerctl

import (
	"context"
	"strings"
	"testing"
)

type envFake struct {
	fakeRunner
	env []string
}

func (f *envFake) RunEnv(ctx context.Context, env []string, name string, args ...string) ([]byte, error) {
	f.env = env
	return f.Run(ctx, name, args...)
}

func TestRunDownloaders(t *testing.T) {
	f := &envFake{}
	c := New(Config{ProjectDir: project(t), ProjectName: "castrarium", HostDir: "/srv/c", DockerHost: "tcp://socket-proxy:2375"}, f)
	for action, verb := range map[string]string{"start": "up -d", "restart": "up -d --force-recreate", "stop": "stop", "pull": "pull --quiet"} {
		f.calls = nil
		if _, err := c.RunDownloaders(context.Background(), action, []string{"X=1"}); err != nil {
			t.Fatalf("%s: %v", action, err)
		}
		line := strings.Join(f.calls[0].args, " ")
		if !strings.Contains(line, "--profile downloaders "+verb+" gluetun qbittorrent") || !strings.Contains(line, "-p castrarium") {
			t.Errorf("%s ran: %s", action, line)
		}
		if strings.Contains(line, " castrarium ") && strings.HasSuffix(line, " castrarium") {
			t.Errorf("the app's own service must never be in the command: %s", line)
		}
	}
	if len(f.env) != 1 || f.env[0] != "X=1" {
		t.Fatalf("the settings go through the environment: %v", f.env)
	}
	if _, err := c.RunDownloaders(context.Background(), "down -v", nil); err == nil {
		t.Fatal("an unknown action must be refused")
	}
	// Without the socket proxy nothing runs.
	if _, err := New(Config{ProjectDir: project(t)}, f).RunDownloaders(context.Background(), "start", nil); err == nil {
		t.Fatal("no socket proxy must be refused")
	}
}

func TestDownloaderStates(t *testing.T) {
	f := &fakeRunner{outputs: map[string]string{"inspect --type container --format {{.State.Status}} {{if .State.Health}}{{.State.Health.Status}}{{end}} castrarium-gluetun": "running unhealthy\n",
		"inspect --type container --format {{.State.Status}} {{if .State.Health}}{{.State.Health.Status}}{{end}} castrarium-qbittorrent": "Error: No such object: castrarium-qbittorrent"},
		fail: map[string]bool{"inspect --type container --format {{.State.Status}} {{if .State.Health}}{{.State.Health.Status}}{{end}} castrarium-qbittorrent": true}}
	c := New(Config{ProjectDir: project(t), DockerHost: "tcp://socket-proxy:2375"}, f)
	st, err := c.DownloaderStates(context.Background())
	if err != nil || len(st) != 2 || !st[0].Running || st[0].Health != "unhealthy" || st[1].Exists {
		t.Fatalf("states: %+v %v", st, err)
	}
}

func TestFailureReason(t *testing.T) {
	out := " Container castrarium-gluetun  Starting\n Container castrarium-gluetun  Started\n Container castrarium-gluetun  Waiting\nservice \"gluetun\" is unhealthy\ndependency failed to start: container castrarium-gluetun is unhealthy\n"
	if got := failureReason(out); got != "dependency failed to start: container castrarium-gluetun is unhealthy" {
		t.Fatalf("reason: %q", got)
	}
	if got := failureReason("Error response from daemon: pull access denied\n"); got != "pull access denied" {
		t.Fatalf("reason: %q", got)
	}
	if got := failureReason(" Container x  Started\n"); got != "" {
		t.Fatalf("no reason in the output: %q", got)
	}
	f := &envFake{fakeRunner: fakeRunner{outputs: map[string]string{"compose": out}, fail: map[string]bool{"compose": true}}}
	c := New(Config{ProjectDir: project(t), ProjectName: "castrarium", HostDir: "/srv/c", DockerHost: "tcp://socket-proxy:2375"}, f)
	_, err := c.RunDownloaders(context.Background(), "start", nil)
	if err == nil || !strings.Contains(err.Error(), "castrarium-gluetun is unhealthy") || strings.Contains(err.Error(), "exit") {
		t.Fatalf("the error must carry the reason, not the exit status: %v", err)
	}
}
