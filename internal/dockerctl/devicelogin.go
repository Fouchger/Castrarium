package dockerctl

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/creack/pty"
)

// DeviceLoginStatus is the lifecycle of one docker login device-code
// attempt (see DeviceLoginState).
type DeviceLoginStatus string

const (
	DeviceLoginPending   DeviceLoginStatus = "pending"
	DeviceLoginSucceeded DeviceLoginStatus = "succeeded"
	DeviceLoginFailed    DeviceLoginStatus = "failed"
)

// DeviceLoginState is a snapshot of the current (or most recently
// finished) attempt started by StartDeviceLogin, for Settings to poll.
type DeviceLoginState struct {
	Status          DeviceLoginStatus
	UserCode        string
	VerificationURL string
	Username        string // set once Status == DeviceLoginSucceeded
	Error           string // set once Status == DeviceLoginFailed
}

// deviceLoginTimeout bounds how long an attempt is left running waiting
// for the browser step. Docker's own device-code tenant issues a few-
// hundred-second expiry (see docker/cli's internal/oauth/api), but that
// number isn't a contract either -- this is just a generous ceiling so a
// forgotten tab doesn't leave the subprocess running forever.
const deviceLoginTimeout = 15 * time.Minute

var (
	deviceLoginMu     sync.Mutex
	deviceLoginState  DeviceLoginState
	deviceLoginCancel context.CancelFunc
)

// ansiEscapePattern strips the bold/underline SGR codes docker login
// wraps its device code and URL in (it's built for a real terminal) before
// the two patterns below try to match the plain text.
var ansiEscapePattern = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

// userCodePattern and verificationURLPattern match the two lines docker
// login prints once it has a device code. Confirmed against the actual
// Alpine docker-cli package (v29) rather than assumed from docker/cli's
// source alone, since the exact wording had already drifted from it. This
// scraping is this feature's whole caveat (see issue #114): nothing here
// is a contract docker promises to keep, just today's CLI output.
var (
	userCodePattern        = regexp.MustCompile(`device confirmation code is:\s*(\S+)`)
	verificationURLPattern = regexp.MustCompile(`(https://login\.docker\.com/\S*)`)
)

// ErrDeviceLoginInProgress is returned by StartDeviceLogin when one is
// already running.
var ErrDeviceLoginInProgress = errors.New("a Docker Hub sign-in is already in progress")

// dockerIndexServer is the registry host docker login's credential store
// keys Docker Hub's own entry under -- see docker/cli's
// internal/registry.IndexServer. The existing username/password Login
// above authenticates against the same host.
const dockerIndexServer = "https://index.docker.io/v1/"

// StartDeviceLogin runs the real `docker login` CLI (no username given,
// so it takes Docker's own web-based device-code path) through a pseudo-
// terminal. Docker CLI 27.2.1+ refuses that flow outright without a real
// TTY on stdin ("cannot perform an interactive login from a non-TTY
// device") -- confirmed against the actual installed version before this
// was written. The pty makes our piped exec.Cmd look like a real
// terminal to that check, without reimplementing Docker's OAuth flow or
// borrowing its client credentials ourselves (see issue #114 for why
// that alternative was rejected).
//
// onSuccess is called once, from a background goroutine, with the
// username and Hub access token docker login itself obtained and wrote
// to the Docker credential store (read back from ~/.docker/config.json
// once the CLI exits 0) -- the caller uses it to persist those the same
// way the existing PAT form does, since dockerctl can't import
// internal/downloaders itself (that package already imports this one,
// for EnvPath).
func StartDeviceLogin(onSuccess func(username, password string)) error {
	deviceLoginMu.Lock()
	defer deviceLoginMu.Unlock()
	if deviceLoginCancel != nil {
		return ErrDeviceLoginInProgress
	}

	ctx, cancel := context.WithTimeout(context.Background(), deviceLoginTimeout)
	cmd := exec.CommandContext(ctx, "docker", "login")
	ptmx, err := pty.Start(cmd)
	if err != nil {
		cancel()
		return fmt.Errorf("starting docker login: %w", err)
	}

	deviceLoginState = DeviceLoginState{Status: DeviceLoginPending}
	deviceLoginCancel = cancel

	go runDeviceLogin(ctx, cmd, ptmx, onSuccess)
	return nil
}

// CancelDeviceLogin stops an in-progress attempt, if any -- e.g. the
// Settings modal was closed before the user finished the browser step.
func CancelDeviceLogin() {
	deviceLoginMu.Lock()
	cancel := deviceLoginCancel
	deviceLoginMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// GetDeviceLoginState returns the current (or last finished) attempt's
// state.
func GetDeviceLoginState() DeviceLoginState {
	deviceLoginMu.Lock()
	defer deviceLoginMu.Unlock()
	return deviceLoginState
}

func setDeviceLoginUserCode(code string) {
	deviceLoginMu.Lock()
	deviceLoginState.UserCode = code
	deviceLoginMu.Unlock()
}

func setDeviceLoginVerificationURL(url string) {
	deviceLoginMu.Lock()
	deviceLoginState.VerificationURL = url
	deviceLoginMu.Unlock()
}

func finishDeviceLogin(status DeviceLoginStatus, username, errMsg string) {
	deviceLoginMu.Lock()
	deviceLoginState.Status = status
	deviceLoginState.Username = username
	deviceLoginState.Error = errMsg
	deviceLoginCancel = nil
	deviceLoginMu.Unlock()
}

func runDeviceLogin(ctx context.Context, cmd *exec.Cmd, ptmx *os.File, onSuccess func(username, password string)) {
	defer ptmx.Close()

	var lastLine string
	scanner := bufio.NewScanner(ptmx)
	scanner.Buffer(make([]byte, 4096), 64*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(ansiEscapePattern.ReplaceAllString(scanner.Text(), ""))
		if line == "" {
			continue
		}
		lastLine = line

		if m := userCodePattern.FindStringSubmatch(line); m != nil {
			setDeviceLoginUserCode(m[1])
		}
		if m := verificationURLPattern.FindStringSubmatch(line); m != nil {
			setDeviceLoginVerificationURL(m[1])
		}
	}
	// A pty read ends in an I/O error once the child exits, rather than a
	// clean EOF -- expected, not itself a failure signal; cmd.Wait's exit
	// status below is what actually decides success.

	waitErr := cmd.Wait()

	switch {
	case ctx.Err() == context.DeadlineExceeded:
		finishDeviceLogin(DeviceLoginFailed, "", "timed out waiting for sign-in -- try again")
	case ctx.Err() == context.Canceled:
		finishDeviceLogin(DeviceLoginFailed, "", "canceled")
	case waitErr != nil:
		msg := lastLine
		if msg == "" {
			msg = waitErr.Error()
		}
		finishDeviceLogin(DeviceLoginFailed, "", msg)
	default:
		username, password, err := readStoredCredentials()
		if err != nil {
			finishDeviceLogin(DeviceLoginFailed, "", fmt.Sprintf("signed in, but could not read back the stored credentials: %v", err))
			return
		}
		finishDeviceLogin(DeviceLoginSucceeded, username, "")
		if onSuccess != nil {
			onSuccess(username, password)
		}
	}
}

// dockerConfigPath mirrors docker CLI's own resolution of where
// ~/.docker/config.json lives, so readStoredCredentials finds whatever
// docker login (run above as a subprocess, in this same container) just
// wrote, however HOME/DOCKER_CONFIG end up set in this image.
func dockerConfigPath() string {
	if dir := os.Getenv("DOCKER_CONFIG"); dir != "" {
		return filepath.Join(dir, "config.json")
	}
	home := os.Getenv("HOME")
	if home == "" {
		if h, err := os.UserHomeDir(); err == nil {
			home = h
		}
	}
	return filepath.Join(home, ".docker", "config.json")
}

// readStoredCredentials reads back the username/password docker login's
// device-code flow wrote into the credential store for Docker Hub, the
// same place -- and same base64("user:pass") shape -- a plain `docker
// login -u/--password-stdin` run (see Login above) would leave there.
func readStoredCredentials() (username, password string, err error) {
	raw, err := os.ReadFile(dockerConfigPath())
	if err != nil {
		return "", "", err
	}

	var cfg struct {
		Auths map[string]struct {
			Auth string `json:"auth"`
		} `json:"auths"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return "", "", err
	}

	entry, ok := cfg.Auths[dockerIndexServer]
	if !ok || entry.Auth == "" {
		return "", "", fmt.Errorf("no stored credentials for %s", dockerIndexServer)
	}

	decoded, err := base64.StdEncoding.DecodeString(entry.Auth)
	if err != nil {
		return "", "", err
	}
	parts := strings.SplitN(string(decoded), ":", 2)
	if len(parts) != 2 {
		return "", "", errors.New("unexpected credential format")
	}
	return parts[0], parts[1], nil
}
