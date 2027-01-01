// Package upgrade is the in-app Upgrade button (#276): the same steps as release/upgrade.sh, run by a helper
// container (a second copy of the app image started through the socket proxy) so that replacing the app does not
// stop them. The target version comes only from main's RELEASE file; nothing the person or the request says is
// used to pick a version, an image tag or a command. Progress and outcome are kept in a file in the compose
// folder, not in the memory of the app that is being replaced.
//
// The steps follow release/upgrade.sh: refuse early with instructions, back up the database and read the backup
// back, keep the old compose file beside the new one, recreate only the app, wait until it is healthy, and go back
// to the old version on its own when it is not. The script stays the fallback.
package upgrade

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	StatusFile = "upgrade-status.json"
	LockFile   = "upgrade.lock"
	App        = "castrarium"
	PGContainer = "castrarium-postgres"
	ImageRepo  = "ghcr.io/fouchger/castrarium"
	Solver     = "solver" // Locksmith, the Cloudflare solver: a service of the stack since v0.0.4
	SolverRepo = "ghcr.io/fouchger/castrarium-solver"
	solverSize = 4 << 30 // the solver image is about 3.5 GB; a little room on top
	dbMinFree  = 50 << 20 // even an empty database needs some room for a backup
)

var plain = regexp.MustCompile(`^[0-9]{1,6}\.[0-9]{1,6}\.[0-9]{1,6}$`)

// ParseRelease reads the "version=X.Y.Z" line of a RELEASE file; anything that is not a plain X.Y.Z is refused.
func ParseRelease(body string) (string, error) {
	for _, line := range strings.Split(body, "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "version="); ok {
			v = strings.TrimSpace(v)
			if plain.MatchString(v) {
				return v, nil
			}
			return "", errors.New("the version line is not X.Y.Z")
		}
	}
	return "", errors.New("no version line")
}

// Plain reports whether v is a plain X.Y.Z (a dev build is not).
func Plain(v string) bool { return plain.MatchString(v) }

// Newer reports whether latest is a higher X.Y.Z than current. Anything else (a dev build, "latest") is not.
func Newer(current, latest string) bool {
	if !Plain(current) || !Plain(latest) {
		return false
	}
	c, l := strings.Split(current, "."), strings.Split(latest, ".")
	for i := 0; i < 3; i++ {
		a, _ := strconv.Atoi(c[i])
		b, _ := strconv.Atoi(l[i])
		if a != b {
			return b > a
		}
	}
	return false
}

var pgImage = regexp.MustCompile(`(?m)^\s*image:\s*["']?postgres:([0-9]+)`)

// ComposePostgresMajor is the Postgres major version a compose file asks for (0 when it names none).
func ComposePostgresMajor(compose string) int {
	if m := pgImage.FindStringSubmatch(compose); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return 0
}

var imageMajor = regexp.MustCompile(`postgres:([0-9]+)`)

// ImagePostgresMajor is the major version in an image reference such as postgres:19-alpine (0 when there is none).
func ImagePostgresMajor(image string) int {
	if m := imageMajor.FindStringSubmatch(image); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return 0
}

// ---- status file ----

// Status is what the page shows. State is one of running, done, rolledback, failed, refused.
type Status struct {
	State     string    `json:"state"`
	Phase     string    `json:"phase"`
	From      string    `json:"from"`
	To        string    `json:"to,omitempty"`
	By        string    `json:"by,omitempty"` // the person who pressed the button (display name or id)
	Backup    string    `json:"backup,omitempty"`
	Message   string    `json:"message,omitempty"`
	Helper    string    `json:"helper,omitempty"`
	Audited   bool      `json:"audited,omitempty"` // the app has written the outcome to its log
	Steps     []string  `json:"steps"`
	StartedAt time.Time `json:"startedAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func BackupDir(workspace string) string { return filepath.Join(workspace, "backups") }

func ReadStatus(workspace string) (*Status, error) {
	b, err := os.ReadFile(filepath.Join(BackupDir(workspace), StatusFile))
	if err != nil {
		return nil, err
	}
	var s Status
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// WriteStatus saves the status file (atomically).
func WriteStatus(workspace string, s *Status) error { return writeStatus(workspace, s) }

func writeStatus(workspace string, s *Status) error {
	s.UpdatedAt = time.Now().UTC()
	if len(s.Steps) > 200 {
		s.Steps = s.Steps[len(s.Steps)-200:]
	}
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	dir := BackupDir(workspace)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "status-*.tmp")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	tmp.Close()
	_ = os.Chmod(tmp.Name(), 0o644)
	return os.Rename(tmp.Name(), filepath.Join(dir, StatusFile))
}

// ---- lock ----

// Runner runs the docker CLI (tests inject a fake).
type Runner interface {
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}

// Lock takes the upgrade lock for the helper container called helper. It fails when another upgrade holds it; a
// lock whose helper container is not running any more is stale and is taken over.
func Lock(ctx context.Context, r Runner, workspace, helper string) error {
	dir := BackupDir(workspace)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("the backups folder cannot be created: %w", err)
	}
	p := filepath.Join(dir, LockFile)
	for try := 0; try < 2; try++ {
		f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			_, _ = f.WriteString(helper)
			return f.Close()
		}
		if !errors.Is(err, os.ErrExist) {
			return err
		}
		held, _ := os.ReadFile(p)
		name := strings.TrimSpace(string(held))
		if name != "" && name != helper {
			if out, err := r.Run(ctx, "docker", "inspect", "-f", "{{.State.Running}}", name); err == nil && strings.TrimSpace(string(out)) == "true" {
				return ErrBusy
			}
		}
		if name == helper {
			return nil
		}
		// stale (the helper is gone), or nobody was named: take it over, within an hour at most
		if st, err := os.Stat(p); err == nil && name == "" && time.Since(st.ModTime()) < time.Minute {
			return ErrBusy
		}
		_ = os.Remove(p)
	}
	return ErrBusy
}

// ErrBusy means another upgrade is running.
var ErrBusy = errors.New("another upgrade is running")

func Unlock(workspace string) { _ = os.Remove(filepath.Join(BackupDir(workspace), LockFile)) }

// ---- the refusals ----

// Refusal is a reason not to start, written for the person: what is wrong and what to do.
type Refusal struct{ Msg string }

func (r *Refusal) Error() string { return r.Msg }

// Env is everything the steps need. Nothing in it names a version to install.
type Env struct {
	Workspace  string // the compose folder as this container sees it (/workspace)
	HostDir    string // the same folder as the Docker host sees it
	Project    string // compose project name
	ReleaseURL string // main's RELEASE file; the compose file is its sibling docker-compose.yml
	From       string // the version that runs now
	By         string // who pressed the button
	Helper     string // name of the helper container
	DBHost, DBUser, DBName, DBPassword string
	DBSize     int64 // bytes, read by the app
	NoPull     bool  // the images were loaded by hand (tests, offline hosts)
	Wait       time.Duration
	Poll       time.Duration
	Free       func(path string) int64 // free bytes at path, -1 when unknown
}

// Fetch returns the body at url (small files only).
type Fetch func(ctx context.Context, url string) ([]byte, error)

func (e Env) composeURL() string {
	i := strings.LastIndex(e.ReleaseURL, "/")
	return e.ReleaseURL[:i+1] + "docker-compose.yml"
}

// Plan is what Preflight found when nothing stops the upgrade.
type Plan struct {
	Target  string
	Compose []byte // main's docker-compose.yml, as downloaded
}

// Preflight refuses, with instructions, when the upgrade should not start. It changes nothing.
func Preflight(ctx context.Context, e Env, r Runner, fetch Fetch) (*Plan, error) {
	if !Plain(e.From) {
		return nil, &Refusal{"This is a development build (" + e.From + "); it cannot be upgraded from here."}
	}
	if err := proxyAllows(ctx, r); err != nil {
		return nil, err
	}
	body, err := fetch(ctx, e.ReleaseURL)
	if err != nil {
		return nil, &Refusal{"The newest version could not be read from GitHub just now. Try again later, or run ./upgrade.sh."}
	}
	target, err := ParseRelease(string(body))
	if err != nil {
		return nil, &Refusal{"The newest version could not be read from GitHub (" + err.Error() + "). Run ./upgrade.sh instead."}
	}
	if !Newer(e.From, target) {
		return nil, &Refusal{"Castrarium " + e.From + " is not older than the newest version (" + target + "), so there is nothing to upgrade."}
	}
	compose, err := fetch(ctx, e.composeURL())
	if err != nil {
		return nil, &Refusal{"The compose file of the new version could not be downloaded. Nothing was changed. Try again later, or run ./upgrade.sh."}
	}
	if want := ComposePostgresMajor(string(compose)); want != 0 {
		out, err := r.Run(ctx, "docker", "inspect", "-f", "{{.Config.Image}}", PGContainer)
		have := ImagePostgresMajor(strings.TrimSpace(string(out)))
		if err != nil || have == 0 {
			return nil, &Refusal{"The running database container (" + PGContainer + ") could not be checked, so the upgrade did not start. Run ./upgrade.sh instead."}
		}
		if have != want {
			return nil, &Refusal{fmt.Sprintf("Version %s moves the database from PostgreSQL %d to %d. That needs a dump and restore by hand, which neither this button nor ./upgrade.sh does. Follow the release notes.", target, have, want)}
		}
	}
	free := int64(-1)
	if e.Free != nil {
		if free = e.Free(BackupDir(e.Workspace)); free < 0 {
			free = e.Free(e.Workspace) // the backups folder is not there yet
		}
	}
	need := e.DBSize
	if need < dbMinFree {
		need = dbMinFree
	}
	if free >= 0 && free < need {
		return nil, &Refusal{fmt.Sprintf("Not enough free space for the backup: the database is %d MiB and %d MiB are free where backups are kept (the backups folder in the install folder). Free some space first. Nothing was changed.", e.DBSize>>20, free>>20)}
	}
	return &Plan{Target: target, Compose: compose}, nil
}

// proxyAllows checks that the socket proxy lets the helper do what the steps need, and says what to change when not.
func proxyAllows(ctx context.Context, r Runner) error {
	for _, c := range []struct{ area string; args []string }{
		{"CONTAINERS", []string{"ps", "-q"}}, {"IMAGES", []string{"image", "ls", "-q"}}, {"NETWORKS", []string{"network", "ls", "-q"}},
	} {
		if out, err := r.Run(ctx, "docker", c.args...); err != nil {
			low := strings.ToLower(string(out))
			if strings.Contains(low, "403") || strings.Contains(low, "forbidden") {
				return &Refusal{"The socket proxy does not allow what the upgrade needs. In docker-compose.yml set " + c.area + ": 1 (with IMAGES: 1, NETWORKS: 1, CONTAINERS: 1 and POST: 1) under socket-proxy, run docker compose up -d, and try again."}
			}
			return &Refusal{"The Docker API cannot be reached through the socket proxy (" + firstLine(string(out)) + "). Check that the socket-proxy container is running, or run ./upgrade.sh."}
		}
	}
	return nil
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 160 {
		s = s[:160]
	}
	return s
}

// HasService reports whether a compose file defines the named service (a top-level service key).
func HasService(compose, name string) bool {
	return regexp.MustCompile(`(?m)^  ` + regexp.QuoteMeta(name) + `:\s*$`).MatchString(strings.ReplaceAll(compose, "\r\n", "\n"))
}
