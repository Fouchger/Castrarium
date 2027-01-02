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
	return tail(string(out), 12), err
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
		raw, err := c.run.Run(ctx, "docker", "inspect", "--format", `{{.State.Status}} {{if .State.Health}}{{.State.Health.Status}}{{end}}`, name)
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

// AppUID is the user the app, and qBittorrent (PUID/PGID in the compose file), run as.
const AppUID = "65532"

// PrepareDownloaderFolders makes the folders the downloaders write to, and gives them to the app's user. An install made by
// an older version, or upgraded by an older upgrade.sh, has none of them, or has appdata/qbittorrent owned by root because
// Docker made it when it recreated the app: the app (uid 65532, read-only, no capabilities) cannot fix that itself. So a
// short-lived helper container from the app's own image does it as root, on the host folders, with only the capabilities
// mkdir and chown need and no network. The host path of the appdata folder is read from the app's own mount of
// /downloaders/qbittorrent (its parent is appdata); the downloads folder is data/downloads of the project folder. It
// returns when the helper has finished.
func (c *Controller) PrepareDownloaderFolders(ctx context.Context) error {
	if err := c.Configured(); err != nil {
		return err
	}
	raw, err := c.run.Run(ctx, "docker", "inspect", "--format", `{{range .Mounts}}{{if eq .Destination "/downloaders/qbittorrent"}}{{.Source}}{{end}}{{end}}`, Service)
	qbt := strings.TrimRight(strings.TrimSpace(string(raw)), "/")
	if err != nil || !strings.HasPrefix(qbt, "/") || strings.LastIndex(qbt, "/") == 0 {
		return errors.New("cannot work out where the appdata folder is on the host (the app has no /downloaders/qbittorrent mount)")
	}
	appdata := qbt[:strings.LastIndex(qbt, "/")]
	image, err := c.appImage(ctx)
	if err != nil {
		return err
	}
	script := `mkdir -p /appdata/qbittorrent /appdata/gluetun /hostdata/downloads && chown -R ` + AppUID + `:` + AppUID + ` /appdata/qbittorrent && chown ` + AppUID + `:` + AppUID + ` /hostdata/downloads`
	args := []string{"run", "--rm", "--user", "0", "--entrypoint", "sh", "--network", "none", "--read-only",
		"--cap-drop", "ALL", "--cap-add", "CHOWN", "--cap-add", "DAC_OVERRIDE", "--cap-add", "FOWNER", "--security-opt", "no-new-privileges:true",
		"-v", appdata + ":/appdata", "-v", strings.TrimRight(c.cfg.HostDir, "/") + "/data:/hostdata", image, "-c", script}
	if out, err := c.run.Run(ctx, "docker", args...); err != nil {
		return fmt.Errorf("preparing the downloader folders: %w: %s", err, strings.TrimSpace(tail(string(out), 4)))
	}
	return nil
}
