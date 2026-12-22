// Package dockerctl lets Settings > Downloaders control the gluetun and
// qbittorrent sibling containers defined in docker-compose.yml, by shelling
// out to the `docker compose` CLI over the host's Docker socket (mounted at
// /var/run/docker.sock — see docker-compose.yml's comment on what that
// grants). Every exported function takes a Service, never a raw string, so
// a caller can only ever target gluetun or qbittorrent — never an arbitrary
// container name built from user input.
package dockerctl

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"
)

// Service is one of the two containers this package is allowed to control.
type Service string

const (
	Gluetun     Service = "gluetun"
	Qbittorrent Service = "qbittorrent"
)

// containerName maps a Service to the fixed container_name docker-compose.yml
// gives it, used for `docker inspect` status lookups.
func (s Service) containerName() string {
	return "castrarium-" + string(s)
}

// ProjectDir is where docker-compose.yml and .env live, as mounted into
// this container (see docker-compose.yml's app.volumes and
// COMPOSE_PROJECT_DIR). Defaults to /workspace for the shipped compose
// file; overridable for tests or an unusual deployment layout.
func ProjectDir() string {
	if dir := os.Getenv("COMPOSE_PROJECT_DIR"); dir != "" {
		return dir
	}
	return "/workspace"
}

// EnvPath is the .env file Settings > Downloaders reads and writes,
// alongside docker-compose.yml in ProjectDir.
func EnvPath() string {
	return filepath.Join(ProjectDir(), ".env")
}

// ProjectName is the Compose project gluetun/qbittorrent are brought up
// under. Without this pinned explicitly, Compose would default it to the
// basename of ProjectDir as mounted in this container ("workspace"), which
// groups them separately from the main app/postgres stack in tools like
// Docker Desktop instead of alongside them under "castrarium".
func ProjectName() string {
	if name := os.Getenv("COMPOSE_PROJECT_NAME"); name != "" {
		return name
	}
	return "castrarium"
}

func composeCommand(ctx context.Context, args ...string) *exec.Cmd {
	dir := ProjectDir()
	full := append([]string{
		"compose",
		"-f", filepath.Join(dir, "docker-compose.yml"),
		"--project-directory", dir,
		"-p", ProjectName(),
	}, args...)
	cmd := exec.CommandContext(ctx, "docker", full...)
	cmd.Dir = dir
	return cmd
}

func run(ctx context.Context, args ...string) error {
	cmd := composeCommand(ctx, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("docker %v: %w: %s", args, err, string(out))
	}
	return nil
}

// Up starts a service (creating/recreating its container if needed), the
// Go equivalent of the Downloaders page's "Up" button.
func Up(ctx context.Context, s Service) error {
	return run(ctx, "up", "-d", string(s))
}

// Stop stops a service's container without removing it.
func Stop(ctx context.Context, s Service) error {
	return run(ctx, "stop", string(s))
}

// Restart restarts a service's container.
func Restart(ctx context.Context, s Service) error {
	return run(ctx, "restart", string(s))
}

// Pull pulls the latest image for a service. It does not restart the
// container — call Up afterward (or Restart, if it's already running) to
// actually switch to the new image, matching how `docker compose pull`
// behaves on its own.
func Pull(ctx context.Context, s Service) error {
	return run(ctx, "pull", string(s))
}

// Logs returns the tail of a service's container logs. Used to recover
// qbittorrent's one-time, auto-generated first-boot WebUI password (see
// internal/qbittorrent), which the image only ever writes to its log
// output, never to an environment variable or file.
func Logs(ctx context.Context, s Service, tailLines int) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", "logs", "--tail", strconv.Itoa(tailLines), s.containerName())
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("docker logs %s: %w", s.containerName(), err)
	}
	return string(out), nil
}

// Status is a container's run state, the Go equivalent of `docker inspect`'s
// .State, trimmed to what the Downloaders page's status badge needs.
type Status struct {
	// Exists is false when the container has never been created (before
	// the first "Up"), as distinct from Running=false (created, stopped).
	Exists  bool   `json:"exists"`
	Running bool   `json:"running"`
	Status  string `json:"status,omitempty"` // docker's own State.Status: running, exited, created, ...
	Health  string `json:"health,omitempty"` // State.Health.Status, if the image defines a healthcheck
	Error   string `json:"error,omitempty"`  // State.Error, if docker recorded a start failure
}

type inspectState struct {
	Status string `json:"Status"`
	Health *struct {
		Status string `json:"Status"`
	} `json:"Health,omitempty"`
	Error string `json:"Error"`
}

// GetStatus reports whether a service's container exists and is running.
// A container that was never created (e.g. before the first "Up") is not
// an error: Status.Exists is simply false.
func GetStatus(ctx context.Context, s Service) (Status, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .State}}", s.containerName())
	out, err := cmd.Output()
	if err != nil {
		// `docker inspect` on a nonexistent container exits non-zero with
		// no usable State JSON — treated as "not created yet", not an error.
		return Status{Exists: false}, nil
	}

	var state inspectState
	if err := json.Unmarshal(out, &state); err != nil {
		return Status{}, err
	}

	st := Status{Exists: true, Running: state.Status == "running", Status: state.Status, Error: state.Error}
	if state.Health != nil {
		st.Health = state.Health.Status
	}
	return st, nil
}
