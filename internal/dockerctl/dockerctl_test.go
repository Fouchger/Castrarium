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
