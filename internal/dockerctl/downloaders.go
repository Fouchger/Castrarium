package dockerctl

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// The downloaders are the compose profile "downloaders": gluetun (the VPN container) and qBittorrent, which shares
// gluetun's network so it has no route of its own when the VPN is down.
const (
	// DownloadersProfile is the compose profile both services belong to.
	DownloadersProfile = "downloaders"
	// GluetunContainer and QBittorrentContainer are their fixed container names.
	GluetunContainer     = "castrarium-gluetun"
	QBittorrentContainer = "castrarium-qbittorrent"
)

// EnvRunner is a Runner that can also pass environment variables to the child process. The VPN secrets go that way, so
// they are never written to a file: compose reads them from its own environment and hands them to the Docker API.
type EnvRunner interface {
	RunEnv(ctx context.Context, env []string, name string, args ...string) ([]byte, error)
}

func (execRunner) RunEnv(ctx context.Context, env []string, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), env...)
	return cmd.CombinedOutput()
}

// DownloaderActions are the verbs the setup page offers.
var DownloaderActions = map[string]bool{"start": true, "stop": true, "restart": true, "pull": true}

// downloadersArgs is the compose command line for an action. Compose runs in this container against the project folder
// (/workspace); it never touches the app's own service.
func (c *Controller) downloadersArgs(ctx context.Context, action string) ([]string, error) {
	// Absolute file names: this process does not run in the project folder.
	a := []string{"compose", "-f", filepath.Join(c.cfg.ProjectDir, "docker-compose.yml")}
	if _, err := os.Stat(c.OverridePath()); err == nil {
		a = append(a, "-f", c.OverridePath())
	}
	a = append(a, "--project-directory", c.cfg.ProjectDir, "-p", c.projectName(ctx), "--profile", DownloadersProfile)
	services := []string{"gluetun", "qbittorrent"}
	switch action {
	case "start":
		a = append(a, "up", "-d")
	case "restart":
		a = append(a, "up", "-d", "--force-recreate")
	case "stop":
		a = append(a, "stop")
	case "pull":
		a = append(a, "pull", "--quiet")
	default:
		return nil, fmt.Errorf("unknown action %q", action)
	}
	return append(a, services...), nil
}

// RunDownloaders runs an action on the downloaders profile with env (KEY=VALUE) in the compose process's environment. It
// returns the last lines compose printed, to show the admin when it fails.
func (c *Controller) RunDownloaders(ctx context.Context, action string, env []string) (string, error) {
	if err := c.Configured(); err != nil {
		return "", err
	}
	args, err := c.downloadersArgs(ctx, action)
	if err != nil {
		return "", err
	}
	var out []byte
	if er, ok := c.run.(EnvRunner); ok {
		out, err = er.RunEnv(ctx, env, "docker", args...)
	} else if len(env) == 0 {
		out, err = c.run.Run(ctx, "docker", args...)
	} else {
		return "", errors.New("this runner cannot pass the VPN settings to compose")
	}
	if err != nil {
		if why := failureReason(string(out)); why != "" {
			err = errors.New(why)
		}
	}
	return tail(string(out), 12), err
}

// failureReason picks the line of compose's output that says why it failed ("dependency failed to start: container
// castrarium-gluetun is unhealthy"), so the page shows it instead of "exit status 1". Empty when nothing in the output
// looks like a reason.
func failureReason(out string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		l := strings.TrimSpace(lines[i])
		low := strings.ToLower(l)
		if l != "" && (strings.Contains(low, "dependency failed") || strings.Contains(low, "unhealthy") || strings.Contains(low, "error") ||
			strings.Contains(low, "denied") || strings.Contains(low, "failed") || strings.Contains(low, "no such") || strings.Contains(low, "cannot")) {
			return strings.TrimPrefix(l, "Error response from daemon: ")
		}
	}
	return ""
}

// State is one downloader container as docker reports it.
type State struct {
	Name    string `json:"name"`
	Exists  bool   `json:"exists"`
	Status  string `json:"status"` // running, exited, restarting, created...
	Health  string `json:"health"` // healthy, unhealthy, starting, or empty when the image has no check
	Running bool   `json:"running"`
}

// DownloaderStates reads both containers. A container that does not exist is reported as such, not as an error.
func (c *Controller) DownloaderStates(ctx context.Context) ([]State, error) {
	if c.cfg.DockerHost == "" {
		return nil, errors.New("DOCKER_HOST is not set")
	}
	var out []State
	for _, name := range []string{GluetunContainer, QBittorrentContainer} {
		// --type container: without it docker also looks for an image, a network, a service... when there is no such container,
		// and the socket proxy answers 403 to the lookups it does not allow (issue #574).
		raw, err := c.run.Run(ctx, "docker", "inspect", "--type", "container", "--format", `{{.State.Status}} {{if .State.Health}}{{.State.Health.Status}}{{end}}`, name)
		s := State{Name: name}
		if err != nil {
			if strings.Contains(strings.ToLower(string(raw)), "no such") {
				out = append(out, s)
				continue
			}
			return nil, fmt.Errorf("docker inspect %s: %s", name, firstLine(string(raw), err))
		}
		f := strings.Fields(string(raw))
		s.Exists = true
		if len(f) > 0 {
			s.Status = f[0]
			s.Running = f[0] == "running"
		}
		if len(f) > 1 {
			s.Health = f[1]
		}
		out = append(out, s)
	}
	return out, nil
}

func tail(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
