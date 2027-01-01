package upgrade

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var versionDefault = regexp.MustCompile(`CASTRARIUM_VERSION:-[^}]*}`)

type run struct {
	e     Env
	r     Runner
	st    *Status
	image string // registry/name of the app image, without a tag
}

func (u *run) step(phase, msg string) {
	if phase != "" {
		u.st.Phase = phase
	}
	if msg != "" {
		u.st.Steps = append(u.st.Steps, time.Now().UTC().Format("15:04:05")+" "+msg)
	}
	_ = writeStatus(u.e.Workspace, u.st)
}

func (u *run) end(state, msg string) *Status {
	u.st.State, u.st.Message = state, msg
	u.step("", msg)
	return u.st
}

func (u *run) docker(ctx context.Context, args ...string) (string, error) {
	out, err := u.r.Run(ctx, "docker", args...)
	return strings.TrimSpace(string(out)), err
}

func (u *run) ws(name string) string { return filepath.Join(u.e.Workspace, name) }

// composeArgs is the start of every compose call: the compose file (and the override of Settings > Folders when
// there is one) of the stack, under the stack's own project name.
func (u *run) composeArgs(file string) []string {
	a := []string{"compose", "-f", file}
	if _, err := os.Stat(u.ws("docker-compose.override.yml")); err == nil && file == u.ws("docker-compose.yml") {
		a = append(a, "-f", u.ws("docker-compose.override.yml"))
	}
	return append(a, "--project-directory", u.e.Workspace, "-p", u.e.Project)
}

// waitHealthy succeeds when the app container is healthy and gives up early when it is restarting, unhealthy or gone for good.
func (u *run) waitHealthy(ctx context.Context) bool {
	deadline := time.Now().Add(u.e.Wait)
	for time.Now().Before(deadline) {
		out, err := u.docker(ctx, "inspect", "-f", `{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}|{{.State.Status}}`, App)
		h, state := "missing", "missing"
		if err == nil {
			if p := strings.SplitN(out, "|", 2); len(p) == 2 {
				h, state = p[0], p[1]
			}
		}
		switch {
		case h == "healthy":
			return true
		case state == "exited" || state == "dead" || state == "restarting" || h == "unhealthy":
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(u.e.Poll):
		}
	}
	return false
}

func (u *run) runningImageTag(ctx context.Context) string {
	out, err := u.docker(ctx, "inspect", "-f", "{{.Config.Image}}", App)
	if err != nil {
		return ""
	}
	return out
}

// Execute does the upgrade and returns how it ended; the status file has every step on the way. It never panics
// on a refusal: a refusal is a finished status with state "refused" and nothing changed.
func Execute(ctx context.Context, e Env, r Runner, fetch Fetch) *Status {
	if e.Wait == 0 {
		e.Wait = 180 * time.Second
	}
	if e.Poll == 0 {
		e.Poll = 3 * time.Second
	}
	u := &run{e: e, r: r, st: &Status{State: "running", Phase: "checking", From: e.From, By: e.By, Helper: e.Helper, StartedAt: time.Now().UTC(), Steps: []string{}}}
	if err := Lock(ctx, r, e.Workspace, e.Helper); err != nil {
		return u.end("refused", "Another upgrade is running. Wait for it to finish.")
	}
	defer Unlock(e.Workspace)
	u.step("checking", "Checking the newest version")

	plan, err := Preflight(ctx, e, r, fetch)
	if err != nil {
		var ref *Refusal
		if asRefusal(err, &ref) {
			return u.end("refused", ref.Msg)
		}
		return u.end("refused", err.Error())
	}
	u.st.To = plan.Target
	u.step("", "Upgrading "+e.From+" to "+plan.Target)

	// the image name comes from the running container; only its tag is replaced, by the version of main's RELEASE file
	u.image = ImageRepo
	if cur := u.runningImageTag(ctx); cur != "" {
		if i := strings.LastIndex(cur, ":"); i > strings.LastIndex(cur, "/") {
			u.image = cur[:i]
		} else {
			u.image = cur
		}
	}
	target := u.image + ":" + plan.Target
	if e.NoPull {
		if _, err := u.docker(ctx, "image", "inspect", target); err != nil {
			return u.end("refused", target+" is not on this host. Nothing was changed.")
		}
	} else if _, err := u.docker(ctx, "manifest", "inspect", target); err != nil {
		if _, err2 := u.docker(ctx, "image", "inspect", target); err2 != nil {
			return u.end("refused", target+" is not published (yet). Nothing was changed.")
		}
	}

	// Locksmith is part of the stack from v0.0.4 on: its image of the same version must exist too, and it is big.
	newHasSolver := HasService(string(plan.Compose), Solver)
	solverTarget := SolverRepo + ":" + plan.Target
	if newHasSolver {
		_, haveLocal := u.docker(ctx, "image", "inspect", solverTarget)
		if e.NoPull {
			if haveLocal != nil {
				return u.end("refused", solverTarget+" is not on this host. Nothing was changed.")
			}
		} else if _, err := u.docker(ctx, "manifest", "inspect", solverTarget); err != nil && haveLocal != nil {
			return u.end("refused", solverTarget+" is not published (yet). Nothing was changed.")
		}
		if haveLocal != nil {
			u.step("", "Locksmith (the Cloudflare solver) is about 3.5 GB and will be pulled too.")
			// Only a warning: this page sees the install folder's disk, not necessarily the one Docker keeps its images on.
			// ./upgrade.sh, which runs on the host, checks Docker's own disk and refuses.
			if e.Free != nil {
				if free := e.Free(e.Workspace); free >= 0 && free < solverSize {
					u.step("", fmt.Sprintf("Warning: only %d MiB are free next to the install folder. If Docker keeps its images on the same disk the pull will fail and the upgrade will go back; free some space, or run ./upgrade.sh, which checks Docker's disk.", free>>20))
				}
			}
		}
	}

	// ---- back up the database and read the backup back ----
	u.step("backup", "Backing up the database")
	dumpName := fmt.Sprintf("castrarium-%s-v%s.dump", time.Now().Format("20060102-150405"), e.From)
	netOut, err := u.docker(ctx, "inspect", "-f", `{{range $k, $v := .NetworkSettings.Networks}}{{$k}} {{end}}`, PGContainer)
	nets := strings.Fields(netOut)
	pgOut, err2 := u.docker(ctx, "inspect", "-f", "{{.Config.Image}}", PGContainer)
	if err != nil || err2 != nil || len(nets) == 0 || pgOut == "" {
		return u.end("refused", "The database container ("+PGContainer+") could not be inspected, so it cannot be backed up. Nothing was changed. Run ./upgrade.sh instead.")
	}
	if err := os.MkdirAll(BackupDir(e.Workspace), 0o755); err != nil {
		return u.end("refused", "The backups folder cannot be created: "+err.Error()+". Nothing was changed.")
	}
	partial := filepath.Join(BackupDir(e.Workspace), dumpName+".partial")
	final := filepath.Join(BackupDir(e.Workspace), dumpName)
	if out, err := u.docker(ctx, "run", "--rm", "--user", "65532:65532", "--network", nets[0],
		"-e", "PGPASSWORD="+e.DBPassword, "-e", "H="+e.DBHost, "-e", "U="+e.DBUser, "-e", "D="+e.DBName,
		"-v", strings.TrimRight(e.HostDir, "/")+"/backups:/backups", pgOut,
		"sh", "-c", `pg_dump -h "$H" -U "$U" -d "$D" -Fc -f /backups/`+dumpName+`.partial && pg_restore -l /backups/`+dumpName+`.partial >/dev/null`); err != nil {
		_ = os.Remove(partial)
		return u.end("refused", "The database backup failed, so nothing was changed. "+firstLine(out))
	}
	if st, err := os.Stat(partial); err != nil || st.Size() == 0 {
		_ = os.Remove(partial)
		return u.end("refused", "The database backup is empty, so nothing was changed.")
	}
	if err := os.Rename(partial, final); err != nil {
		return u.end("refused", "The backup could not be saved: "+err.Error())
	}
	_ = os.Chmod(final, 0o600)
	u.st.Backup = "backups/" + dumpName
	u.step("", "Backup written: "+u.st.Backup)

	// ---- the new compose file, the old one kept ----
	u.step("compose", "Checking the compose file of "+plan.Target)
	newCompose := versionDefault.ReplaceAllString(string(plan.Compose), "CASTRARIUM_VERSION:-"+plan.Target+"}")
	newPath := u.ws("docker-compose.yml.new")
	if err := os.WriteFile(newPath, []byte(newCompose), 0o644); err != nil {
		return u.end("refused", "The new compose file could not be written: "+err.Error()+". Nothing was changed (the backup is kept).")
	}
	if _, err := u.docker(ctx, append(u.composeArgs(newPath), "config", "-q")...); err != nil {
		_ = os.Remove(newPath)
		return u.end("refused", "The compose file of the new version is not valid. Nothing was changed (the backup is kept).")
	}
	cur, prev := u.ws("docker-compose.yml"), u.ws("docker-compose.yml.previous")
	old, err := os.ReadFile(cur)
	if err != nil {
		_ = os.Remove(newPath)
		return u.end("refused", "docker-compose.yml cannot be read: "+err.Error())
	}
	mode := os.FileMode(0o644)
	if st, err := os.Stat(cur); err == nil {
		mode = st.Mode().Perm()
	}
	if err := os.WriteFile(prev, old, mode); err != nil {
		_ = os.Remove(newPath)
		return u.end("refused", "The old compose file could not be kept: "+err.Error()+". Nothing was changed.")
	}
	_ = os.Chmod(newPath, mode)
	if err := os.Rename(newPath, cur); err != nil {
		return u.end("refused", "The new compose file could not be put in place: "+err.Error()+". Nothing was changed.")
	}
	oldHasSolver := HasService(string(old), Solver)
	envFile := u.ws(".env")
	prevEnv, hadEnv := envLine(envFile, "CASTRARIUM_VERSION")
	if hadEnv {
		_ = setEnv(envFile, "CASTRARIUM_VERSION", plan.Target)
	}
	rollback := func(why string) *Status {
		u.step("rollback", why+" Going back to "+e.From)
		_ = os.WriteFile(cur, old, mode)
		if hadEnv {
			_ = setEnv(envFile, "CASTRARIUM_VERSION", prevEnv)
		}
		back := []string{"up", "-d", "--no-deps", App}
		if oldHasSolver {
			back = append(back, Solver)
		}
		_, _ = u.docker(ctx, append(u.composeArgs(cur), back...)...)
		if u.waitHealthy(ctx) {
			u.step("", e.From+" is running again.")
		} else {
			u.step("", e.From+" is not healthy either: run docker compose logs --tail 50 castrarium")
		}
		return u.end("rolledback", why+" Castrarium "+e.From+" was put back. The database backup is kept in "+u.st.Backup+"; if "+e.From+" will not run against the database, restore it with ./upgrade.sh --restore "+u.st.Backup+".")
	}

	// ---- pull and recreate the app (and Locksmith), nothing else ----
	if !e.NoPull {
		u.step("pull", "Pulling "+target)
		pull := []string{"pull", App}
		if newHasSolver {
			pull = append(pull, Solver)
		}
		if out, err := u.docker(ctx, append(u.composeArgs(cur), pull...)...); err != nil {
			return rollback("Pulling the new image failed (" + firstLine(out) + ").")
		}
	}
	if newHasSolver {
		// First, so the browser warms up while the app migrates. The app does not wait for it and works without it,
		// so a solver that will not start is reported, not rolled back.
		u.step("solver", "Starting Locksmith on "+plan.Target)
		if out, err := u.docker(ctx, append(u.composeArgs(cur), "up", "-d", "--no-deps", Solver)...); err != nil {
			u.step("", "Locksmith did not start ("+firstLine(out)+"). Castrarium works without it; only sites behind a Cloudflare check are affected. See: docker compose logs solver")
		}
	}
	u.step("restart", "Restarting Castrarium on "+plan.Target+" (this page reconnects)")
	if out, err := u.docker(ctx, append(u.composeArgs(cur), "up", "-d", "--no-deps", App)...); err != nil {
		return rollback("Starting the new version failed (" + firstLine(out) + ").")
	}

	// ---- wait for it ----
	u.step("wait", "Waiting for "+plan.Target+" to become healthy (migrations run now)")
	if u.waitHealthy(ctx) && strings.HasSuffix(u.runningImageTag(ctx), ":"+plan.Target) {
		return u.end("done", "Castrarium "+plan.Target+" is running and healthy (it was "+e.From+"). The database backup is "+u.st.Backup+"; the old compose file is docker-compose.yml.previous.")
	}
	logs, _ := u.docker(ctx, "logs", "--tail", "25", App)
	for _, l := range strings.Split(logs, "\n") {
		if l = strings.TrimSpace(l); l != "" && len(u.st.Steps) < 150 {
			u.st.Steps = append(u.st.Steps, "  "+firstLine(l))
		}
	}
	return rollback("Castrarium " + plan.Target + " did not become healthy.")
}

func asRefusal(err error, into **Refusal) bool {
	r, ok := err.(*Refusal)
	if ok {
		*into = r
	}
	return ok
}

func envLine(path, key string) (string, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	val, found := "", false
	for _, l := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimRight(l, "\r"), key+"="); ok {
			val, found = v, true
		}
	}
	return val, found
}

// setEnv changes the value of a line that is already in the file; it never adds a line.
func setEnv(path, key, value string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := strings.Split(string(b), "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, key+"=") {
			lines[i] = key + "=" + value
		}
	}
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	return os.WriteFile(path, []byte(strings.Join(lines, "\n")), st.Mode().Perm())
}
