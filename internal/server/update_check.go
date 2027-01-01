package server

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/store"
)

// The "Upgrade available" notice (#271, part 3 of #241). Once a day, and when System opens, the app reads the
// version line of the RELEASE file on main, compares it with its own version and tells people who may manage
// settings. It is a notice only: the version text read from GitHub is shown, never used to build a command, a
// URL to fetch or an image tag, and it is accepted only as X.Y.Z. One request, no personal data in it (the
// User-Agent carries the app version). A dev build, a setting turned off, or GitHub being unreachable means
// nothing is shown and nothing else is affected.

const (
	defaultUpdateURL = "https://raw.githubusercontent.com/Fouchger/Castrarium/main/RELEASE"
	updateEvery      = 24 * time.Hour
	updateRetryAfter = 5 * time.Minute // the shortest time between two requests, whoever asks
	releasesPage     = "https://github.com/Fouchger/Castrarium/releases/tag/"
)

var plainVersion = regexp.MustCompile(`^[0-9]{1,6}\.[0-9]{1,6}\.[0-9]{1,6}$`)

// parseRelease reads the "version=X.Y.Z" line of a RELEASE file; anything that is not a plain X.Y.Z is refused.
func parseRelease(body string) (string, error) {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if v, ok := strings.CutPrefix(line, "version="); ok {
			v = strings.TrimSpace(v)
			if plainVersion.MatchString(v) {
				return v, nil
			}
			return "", errors.New("the version line is not X.Y.Z")
		}
	}
	return "", errors.New("no version line")
}

// newerVersion reports whether latest is a higher X.Y.Z than current. Anything else (a dev build, "latest") is not.
func newerVersion(current, latest string) bool {
	if !plainVersion.MatchString(current) || !plainVersion.MatchString(latest) {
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

type updateAPI struct {
	settings *store.Settings
	log      *slog.Logger
	client   *http.Client
	url      string
	current  string
	envOff   bool // CASTRARIUM_UPDATE_CHECK=false: the check is off and the setting cannot turn it on

	mu        sync.Mutex
	latest    string
	checkedAt time.Time // last good answer
	triedAt   time.Time // last request, good or not
	failed    bool      // the last request did not give a version
}

func newUpdateAPI(s *store.Settings, log *slog.Logger, o Options) *updateAPI {
	u := &updateAPI{settings: s, log: log, url: o.UpdateURL, current: o.CurrentVersion, envOff: o.UpdateCheckOff,
		client: &http.Client{Timeout: 8 * time.Second}}
	if u.url == "" {
		u.url = defaultUpdateURL
	}
	if u.current == "" {
		u.current = Version
	}
	return u
}

func (u *updateAPI) routes(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/system/update", need(u.get, auth.ManageSettings))
	mux.Handle("PUT /api/v1/system/update", need(u.put, auth.ManageSettings))
}

func (u *updateAPI) dev() bool { return !plainVersion.MatchString(u.current) }

// fetch asks GitHub once. Callers hold no lock.
func (u *updateAPI) fetch(ctx context.Context) {
	u.mu.Lock()
	u.triedAt = time.Now()
	u.mu.Unlock()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.url, nil)
	var v string
	if err == nil {
		req.Header.Set("User-Agent", "Castrarium/"+u.current)
		var resp *http.Response
		if resp, err = u.client.Do(req); err == nil {
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				err = errors.New("status " + strconv.Itoa(resp.StatusCode))
			} else {
				var b []byte
				if b, err = io.ReadAll(io.LimitReader(resp.Body, 4096)); err == nil {
					v, err = parseRelease(string(b))
				}
			}
		}
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if err != nil {
		u.failed = true
		u.log.Warn("update check: no answer", "err", err)
		return
	}
	u.failed, u.latest, u.checkedAt = false, v, time.Now()
}

func (u *updateAPI) get(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	set, err := u.settings.Updates(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Unable to read the setting.")
		return
	}
	enabled := set.Check && !u.envOff
	if enabled && !u.dev() {
		u.mu.Lock()
		due := time.Since(u.triedAt) > updateRetryAfter &&
			(r.URL.Query().Get("refresh") == "1" || u.checkedAt.IsZero() || time.Since(u.checkedAt) > updateEvery)
		u.mu.Unlock()
		if due {
			u.fetch(ctx)
		}
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	out := map[string]any{"enabled": enabled, "setting": set.Check, "forcedOff": u.envOff, "current": u.current, "dev": u.dev(), "failed": u.failed && enabled}
	if enabled && !u.dev() && u.latest != "" {
		out["latest"] = u.latest
		out["checkedAt"] = u.checkedAt
		if newerVersion(u.current, u.latest) {
			out["available"] = true
			out["notesUrl"] = releasesPage + u.latest
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (u *updateAPI) put(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled *bool `json:"enabled"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Enabled == nil {
		writeErr(w, http.StatusBadRequest, "enabled must be true or false.")
		return
	}
	if err := u.settings.SaveUpdates(r.Context(), store.Updates{Check: *in.Enabled}); err != nil {
		writeErr(w, http.StatusInternalServerError, "Unable to save the setting.")
		return
	}
	u.get(w, r)
}
