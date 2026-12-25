package dockerctl

import (
	"context"
	"testing"
)

// TestComposeCommandStartsWithCompose guards against a regression (#238)
// where restructuring composeCommand's -f handling dropped the leading
// "compose" argument, turning every `docker compose ...` call into an
// invalid `docker -f ...` call that the Docker CLI rejects outright.
func TestComposeCommandStartsWithCompose(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("COMPOSE_PROJECT_DIR", dir)

	cmd := composeCommand(context.Background(), "up", "-d", "gluetun")
	// Args[0] is the program name ("docker"); Args[1] is the first real argument.
	if len(cmd.Args) < 2 || cmd.Args[1] != "compose" {
		t.Fatalf("composeCommand's first argument must be \"compose\"; got args: %v", cmd.Args)
	}
}

// TestRecreateAppComposeArgsHasNoDeps guards against a regression (#301)
// where RecreateApp's sibling container ran a plain `up -d app`: Compose
// then also evaluated app's depends_on (postgres, socket-proxy, cfsolver),
// and recreating socket-proxy mid-way cut off the very daemon connection
// (routed through it) that the in-flight "up" needed to finish, stranding
// those dependencies stopped-and-recreated-but-never-started.
func TestRecreateAppComposeArgsHasNoDeps(t *testing.T) {
	args := recreateAppComposeArgs()

	var sawUp, sawNoDeps, sawApp bool
	for i, a := range args {
		switch {
		case a == "up":
			sawUp = true
		case a == "--no-deps":
			sawNoDeps = true
		case a == "app" && i == len(args)-1:
			sawApp = true
		}
	}
	if !sawUp || !sawNoDeps || !sawApp {
		t.Fatalf("recreateAppComposeArgs must contain \"up\", \"--no-deps\" and end with \"app\"; got args: %v", args)
	}

	// --no-deps must come before app is named, matching real Compose CLI
	// syntax (a flag after the service name is treated as part of the
	// service's own command override instead).
	upIdx, noDepsIdx, appIdx := -1, -1, -1
	for i, a := range args {
		switch a {
		case "up":
			upIdx = i
		case "--no-deps":
			noDepsIdx = i
		case "app":
			appIdx = i
		}
	}
	if !(upIdx < noDepsIdx && noDepsIdx < appIdx) {
		t.Fatalf("expected order up < --no-deps < app; got args: %v", args)
	}
}
