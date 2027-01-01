// Package dockerctl lets the app map host folders into its own container (Settings > External Folders).
//
// It writes docker-compose.override.yml (one bind mount per folder, at /data/<name>) and then recreates the
// app container with the `docker` CLI. The CLI never touches the real Docker socket: it talks to a
// tecnativa/docker-socket-proxy sidecar (DOCKER_HOST=tcp://socket-proxy:2375) that exposes only the API areas
// compose needs. Ported from Castrarium V1 (internal/dockerctl), same author, GPL-3.0.
package dockerctl

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

const (
	// Service is the compose service (and container name) this app runs as.
	Service = "castrarium"
	// OverrideFile is the file WriteMountsOverride maintains in the compose project directory.
	OverrideFile = "docker-compose.override.yml"

	defaultProjectDir  = "/workspace"
	defaultProjectName = "castrarium"
)

// Runner runs the docker CLI. Tests inject a fake; production uses exec.
type Runner interface {
	// Run runs name with args and returns its combined output.
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
	LookPath(name string) (string, error)
}

type execRunner struct{}

func (execRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}

func (execRunner) LookPath(name string) (string, error) { return exec.LookPath(name) }

// Config says where the compose project lives. FromEnv fills it from the environment.
type Config struct {
	ProjectDir  string // compose project as seen from inside this container (COMPOSE_PROJECT_DIR, default /workspace)
	ProjectName string // COMPOSE_PROJECT_NAME; empty means: read it from this container's own compose label
	HostDir     string // the same project directory as the Docker host sees it (CASTRARIUM_HOST_DIR)
	DockerHost  string // DOCKER_HOST, normally tcp://socket-proxy:2375
	// SocketNetwork is the network the socket proxy is on; empty means <project>_socket.
	SocketNetwork string
}

// FromEnv reads CASTRARIUM_HOST_DIR, COMPOSE_PROJECT_DIR, COMPOSE_PROJECT_NAME, DOCKER_HOST and
// CASTRARIUM_SOCKET_NETWORK.
func FromEnv() Config {
	dir := os.Getenv("COMPOSE_PROJECT_DIR")
	if dir == "" {
		dir = defaultProjectDir
	}
	return Config{
		ProjectDir:    dir,
		ProjectName:   os.Getenv("COMPOSE_PROJECT_NAME"),
		HostDir:       os.Getenv("CASTRARIUM_HOST_DIR"),
		DockerHost:    os.Getenv("DOCKER_HOST"),
		SocketNetwork: os.Getenv("CASTRARIUM_SOCKET_NETWORK"),
	}
}

// Controller maps folders and recreates the app container.
type Controller struct {
	cfg Config
	run Runner
}

// New returns a Controller; a nil runner means the real docker CLI.
func New(cfg Config, r Runner) *Controller {
	if r == nil {
		r = execRunner{}
	}
	if cfg.ProjectDir == "" {
		cfg.ProjectDir = defaultProjectDir
	}
	return &Controller{cfg: cfg, run: r}
}

func (c *Controller) HostDir() string { return c.cfg.HostDir }

// OverridePath is where WriteMountsOverride writes.
func (c *Controller) OverridePath() string { return filepath.Join(c.cfg.ProjectDir, OverrideFile) }

// Availability says whether External Folders can work here, and if not, why.
type Availability struct {
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}

// Available checks, without changing anything, that the docker CLI, the socket proxy and the compose project
// are all reachable. The reason is shown to the admin as is.
func (c *Controller) Available(ctx context.Context) Availability {
	no := func(format string, a ...any) Availability {
		return Availability{Reason: "External Folders not available: " + fmt.Sprintf(format, a...)}
	}
	if c.cfg.DockerHost == "" {
		return no("socket proxy missing (DOCKER_HOST is not set; add the socket-proxy service from docker-compose.yml)")
	}
	if _, err := c.run.LookPath("docker"); err != nil {
		return no("the docker CLI is not installed in this image")
	}
	if c.cfg.HostDir == "" {
		return no("CASTRARIUM_HOST_DIR is not set (set it in .env to this install's absolute host path)")
	}
	if _, err := os.Stat(filepath.Join(c.cfg.ProjectDir, "docker-compose.yml")); err != nil {
		return no("no docker-compose.yml in %s (mount the project folder there)", c.cfg.ProjectDir)
	}
	if out, err := c.run.Run(ctx, "docker", "version", "--format", "{{.Server.Version}}"); err != nil {
		return no("socket proxy missing or unreachable at %s: %s", c.cfg.DockerHost, firstLine(string(out), err))
	}
	return Availability{Available: true}
}

func firstLine(out string, err error) string {
	out = strings.TrimSpace(out)
	if out == "" {
		return err.Error()
	}
	line, _, _ := strings.Cut(out, "\n")
	return line
}

// Mount is one host-folder-to-container mapping: HostPath appears in the app at /data/<Name>.
type Mount struct {
	Name     string
	HostPath string
}

// ContainerPath is where the app sees the folder.
func (m Mount) ContainerPath() string { return "/data/" + m.Name }

var (
	namePattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
	drivePattern = regexp.MustCompile(`^[A-Za-z]:/`)
)

// ValidName reports whether name is usable as the /data/<name> segment.
func ValidName(name string) bool { return namePattern.MatchString(name) }

// ValidateHostPath rejects a host path that is not absolute, or that would change the meaning of the compose
// volume entry it is written into. Linux paths (/mnt/nas) and Windows drive paths with forward slashes
// (D:/media) are accepted; a colon is only allowed in the drive-letter form.
func ValidateHostPath(p string) error {
	if p == "" || len(p) > 4096 {
		return errors.New("Host path is required (up to 4096 characters).")
	}
	if strings.ContainsFunc(p, unicode.IsControl) {
		return errors.New("Host path cannot contain control characters.")
	}
	if p != strings.TrimSpace(p) {
		return errors.New("Host path cannot start or end with a space.")
	}
	rest := p
	switch {
	case strings.HasPrefix(p, "/"):
	case drivePattern.MatchString(p):
		rest = p[2:]
	default:
		return errors.New("Host path must be absolute: /mnt/nas/movies, or D:/media on Windows.")
	}
	if strings.ContainsAny(rest, ":\\\"") {
		return errors.New("Host path cannot contain ':', '\\' or '\"' (on Windows use forward slashes: D:/media).")
	}
	for _, seg := range strings.Split(rest, "/") {
		if seg == ".." {
			return errors.New("Host path cannot contain '..'.")
		}
	}
	if rest == "/" {
		return errors.New("Map a folder, not the whole drive or file system.")
	}
	return nil
}

func validateMount(m Mount) error {
	if !ValidName(m.Name) {
		return errors.New("invalid name")
	}
	return ValidateHostPath(m.HostPath)
}

// OverrideYAML renders docker-compose.override.yml for mounts. Invalid rows are left out (and returned in
// skipped) so a bad old row can still be removed in the UI. No mounts gives a no-op "services: {}".
func OverrideYAML(mounts []Mount) (yaml string, skipped []string) {
	var vols []string
	for _, m := range mounts {
		if err := validateMount(m); err != nil {
			skipped = append(skipped, m.Name)
			continue
		}
		// Compose expands "$" in values; "$$" is a literal one.
		host := strings.ReplaceAll(m.HostPath, "$", "$$")
		vols = append(vols, fmt.Sprintf("%s:%s", host, m.ContainerPath()))
	}
	sort.Strings(vols)
	var b strings.Builder
	b.WriteString("# Generated by Castrarium (Settings > External Folders). Do not edit by hand: it is\n")
	b.WriteString("# overwritten on every change there.\n")
	if len(vols) == 0 {
		b.WriteString("services: {}\n")
		return b.String(), skipped
	}
	b.WriteString("services:\n  " + Service + ":\n    volumes:\n")
	for _, v := range vols {
		b.WriteString("      - \"" + v + "\"\n") // validated: no quote, backslash or control character
	}
	return b.String(), skipped
}

// WriteMountsOverride regenerates the override file (atomically). It only writes: RecreateApp applies it.
// It returns the names of mounts that were left out as invalid.
func (c *Controller) WriteMountsOverride(mounts []Mount) ([]string, error) {
	content, skipped := OverrideYAML(mounts)
	tmp, err := os.CreateTemp(c.cfg.ProjectDir, ".override-*.tmp")
	if err != nil {
		return skipped, fmt.Errorf("writing %s: %w", OverrideFile, err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(content); err != nil {
		tmp.Close()
		return skipped, err
	}
	if err := tmp.Chmod(0o644); err != nil && !errors.Is(err, os.ErrPermission) {
		tmp.Close()
		return skipped, err
	}
	if err := tmp.Close(); err != nil {
		return skipped, err
	}
	if err := os.Rename(tmp.Name(), c.OverridePath()); err != nil {
		return skipped, fmt.Errorf("writing %s: %w", OverrideFile, err)
	}
	return skipped, nil
}

// projectName is the compose project this stack runs under. Compose would otherwise name it after the folder
// ("workspace"), which would try to create a second set of containers beside the real ones.
func (c *Controller) projectName(ctx context.Context) string {
	if c.cfg.ProjectName != "" {
		return c.cfg.ProjectName
	}
	out, err := c.run.Run(ctx, "docker", "inspect", "--format", `{{index .Config.Labels "com.docker.compose.project"}}`, Service)
	if name := strings.TrimSpace(string(out)); err == nil && name != "" && !strings.ContainsAny(name, " \t\r\n") {
		return name
	}
	return defaultProjectName
}

func (c *Controller) socketNetwork(ctx context.Context, project string) string {
	if c.cfg.SocketNetwork != "" {
		return c.cfg.SocketNetwork
	}
	name := project + "_socket"
	if _, err := c.run.Run(ctx, "docker", "network", "inspect", name); err == nil {
		return name
	}
	return project + "_default"
}

// appImage is the image the running app container was created from.
func (c *Controller) appImage(ctx context.Context) (string, error) {
	out, err := c.run.Run(ctx, "docker", "inspect", "--format", "{{.Config.Image}}", Service)
	img := strings.TrimSpace(string(out))
	if err != nil || img == "" {
		return "", fmt.Errorf("container %q not found; cannot work out which image to recreate it from", Service)
	}
	return img, nil
}

// RecreateApp recreates the app container so it picks up the new override file. It cannot do that with a plain
// `docker compose up` child process: that process lives in the container being replaced and dies with it. So it
// starts a short-lived sibling container (same image, entrypoint sh) on the socket-proxy network, which runs
// `docker compose up -d --no-deps castrarium` outside this container's lifecycle. The sibling waits a few seconds
// first, so the HTTP response that triggered this reaches the browser before this process is stopped. RecreateApp
// returns as soon as the sibling has started; it does not wait for the recreate.
//
// --no-deps matters: without it compose also considers recreating socket-proxy, which would cut off the very
// connection the sibling is using.
func (c *Controller) RecreateApp(ctx context.Context) error {
	if c.cfg.HostDir == "" {
		return errors.New("CASTRARIUM_HOST_DIR is not set; refusing to recreate the app against an unknown host directory")
	}
	if !strings.HasPrefix(c.cfg.DockerHost, "tcp://") {
		return errors.New("DOCKER_HOST must point at the socket proxy (tcp://socket-proxy:2375)")
	}
	image, err := c.appImage(ctx)
	if err != nil {
		return err
	}
	project := c.projectName(ctx)
	args := []string{"run", "--rm", "-d",
		"--entrypoint", "sh",
		"--network", c.socketNetwork(ctx, project),
		"-e", "DOCKER_HOST=" + c.cfg.DockerHost,
		"-e", "CASTRARIUM_HOST_DIR=" + c.cfg.HostDir,
		"-v", c.cfg.HostDir + ":/workspace",
		"-w", "/workspace",
		image,
		"-c", `sleep 3; exec docker "$@"`, "sh",
	}
	args = append(args, c.composeUpArgs(project)...)
	if out, err := c.run.Run(ctx, "docker", args...); err != nil {
		return fmt.Errorf("starting the helper container: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Docker is the runner of the docker CLI this controller uses; Dir is the project folder as this container sees it.
func (c *Controller) Docker() Runner { return c.run }
func (c *Controller) Dir() string     { return c.cfg.ProjectDir }

// HostDirectory and Project say where the stack lives, for the upgrade helper.
func (c *Controller) HostDirectory() string { return c.cfg.HostDir }
func (c *Controller) ProjectOf(ctx context.Context) string { return c.projectName(ctx) }

// Configured says whether the app can start a helper at all: it needs the host folder and the socket proxy.
func (c *Controller) Configured() error {
	if c.cfg.HostDir == "" {
		return errors.New("CASTRARIUM_HOST_DIR is not set")
	}
	if !strings.HasPrefix(c.cfg.DockerHost, "tcp://") {
		return errors.New("DOCKER_HOST does not point at the socket proxy (tcp://socket-proxy:2375)")
	}
	return nil
}

// StartHelper starts a detached, read-only container called name from the image the app runs, with the compose
// folder mounted as /workspace, on the socket network (to reach the proxy) and on the app's other networks (to
// reach the internet), and runs "castrarium <args...>" in it. It returns once the container has started; the
// container is removed when it ends. env is passed to it as it is (values go to the Docker API only).
func (c *Controller) StartHelper(ctx context.Context, name string, env map[string]string, args ...string) error {
	if err := c.Configured(); err != nil {
		return err
	}
	image, err := c.appImage(ctx)
	if err != nil {
		return err
	}
	project := c.projectName(ctx)
	sock := c.socketNetwork(ctx, project)
	out, err := c.run.Run(ctx, "docker", "inspect", "--format", "{{range $k, $v := .NetworkSettings.Networks}}{{$k}} {{end}}", Service)
	if err != nil {
		return fmt.Errorf("reading the networks of the app: %w", err)
	}
	var others []string
	for _, n := range strings.Fields(string(out)) {
		if n != sock {
			others = append(others, n)
		}
	}
	create := []string{"create", "--name", name, "--rm", "--read-only", "--tmpfs", "/tmp", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true",
		"--network", sock, "-e", "HOME=/tmp", "-e", "DOCKER_HOST=" + c.cfg.DockerHost, "-e", "CASTRARIUM_HOST_DIR=" + c.cfg.HostDir,
		"-e", "COMPOSE_PROJECT_NAME=" + project, "-v", c.cfg.HostDir + ":/workspace", "-w", "/workspace"}
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		create = append(create, "-e", k+"="+env[k])
	}
	create = append(create, image)
	create = append(create, args...)
	if out, err := c.run.Run(ctx, "docker", create...); err != nil {
		return fmt.Errorf("creating the helper container: %w: %s", err, strings.TrimSpace(string(out)))
	}
	fail := func(what string, out []byte, err error) error {
		_, _ = c.run.Run(context.Background(), "docker", "rm", "-f", name)
		return fmt.Errorf("%s: %w: %s", what, err, strings.TrimSpace(string(out)))
	}
	for _, n := range others {
		if out, err := c.run.Run(ctx, "docker", "network", "connect", n, name); err != nil {
			return fail("connecting the helper to "+n, out, err)
		}
	}
	if out, err := c.run.Run(ctx, "docker", "start", name); err != nil {
		return fail("starting the helper container", out, err)
	}
	return nil
}

// composeUpArgs is what the sibling runs. Its /workspace is the host project directory, so relative names work.
func (c *Controller) composeUpArgs(project string) []string {
	a := []string{"compose", "-f", "docker-compose.yml"}
	// Compose only merges the override on its own when no -f is given, so name it when it exists.
	if _, err := os.Stat(c.OverridePath()); err == nil {
		a = append(a, "-f", OverrideFile)
	}
	return append(a, "--project-directory", "/workspace", "-p", project, "up", "-d", "--no-deps", Service)
}
