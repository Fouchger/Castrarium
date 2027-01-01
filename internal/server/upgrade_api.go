package server

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/dockerctl"
	"castrarium/internal/upgrade"

	"github.com/jackc/pgx/v5/pgxpool"
)

// The Upgrade button (#276). POST starts a helper container (internal/upgrade does the steps; cmd/castrarium
// upgrade-helper runs them) and returns at once; GET shows the state from the status file in the compose folder,
// which survives the restart of the app. The request says nothing about a version: the helper reads main's
// RELEASE file itself. Only people with ManageSettings reach either.

type upgradeAPI struct {
	db  *pgxpool.Pool
	ua  *updateAPI
	ctl *dockerctl.Controller
	log *slog.Logger
	url string
}

func newUpgradeAPI(db *pgxpool.Pool, ua *updateAPI, ctl *dockerctl.Controller, log *slog.Logger, o Options) *upgradeAPI {
	u := &upgradeAPI{db: db, ua: ua, ctl: ctl, log: log, url: ua.url}
	u.auditOutcome()
	return u
}

// auditStatus logs a finished upgrade once. The app that started the upgrade is gone by then, so the app that
// answers the first status request after the outcome (or the first start after it) writes the line.
func (u *upgradeAPI) auditStatus(st *upgrade.Status) {
	if st == nil || st.State == "running" || st.Audited {
		return
	}
	u.log.Info("upgrade: finished", "result", st.State, "from", st.From, "to", st.To, "by", st.By, "backup", st.Backup, "message", st.Message)
	st.Audited = true
	_ = upgrade.WriteStatus(u.ctl.Dir(), st)
}

// auditOutcome writes the result of the last upgrade to the log once, after the restart (the helper cannot write
// to the log of an app that was replaced).
func (u *upgradeAPI) auditOutcome() {
	if st, err := upgrade.ReadStatus(u.ctl.Dir()); err == nil {
		u.auditStatus(st)
	}
}

func (u *upgradeAPI) routes(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/system/upgrade", need(u.get, auth.ManageSettings))
	mux.Handle("POST /api/v1/system/upgrade", need(u.start, auth.ManageSettings))
}

func (u *upgradeAPI) get(w http.ResponseWriter, _ *http.Request) {
	out := map[string]any{"current": u.ua.current, "supported": true}
	if err := u.ctl.Configured(); err != nil {
		out["supported"], out["reason"] = false, err.Error()+". The button needs the release compose file; run ./upgrade.sh in the install folder instead."
	} else if !upgrade.Plain(u.ua.current) {
		out["supported"], out["reason"] = false, "This is a development build."
	}
	if st, err := upgrade.ReadStatus(u.ctl.Dir()); err == nil {
		out["status"] = st
		u.auditStatus(st)
	}
	writeJSON(w, http.StatusOK, out)
}

func httpFetch(ctx context.Context, from string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, from, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Castrarium/"+Version)
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
}

func (u *upgradeAPI) start(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := identityOf(r)
	by, uid := "", int64(0)
	if id != nil {
		by, uid = id.User.Username, id.User.ID
		if by == "" {
			by = fmt.Sprintf("user %d", uid)
		}
	}
	if err := u.ctl.Configured(); err != nil {
		writeErr(w, http.StatusConflict, "The Upgrade button cannot work here ("+err.Error()+"). Run ./upgrade.sh in the install folder instead.")
		return
	}
	pu, err := url.Parse(os.Getenv("CASTRARIUM_DATABASE_URL"))
	if err != nil || pu.User == nil || pu.Host == "" {
		writeErr(w, http.StatusConflict, "The database address of this app cannot be read, so it cannot be backed up from here. Run ./upgrade.sh instead.")
		return
	}
	pw, _ := pu.User.Password()
	var size int64
	if err := u.db.QueryRow(ctx, `SELECT pg_database_size(current_database())`).Scan(&size); err != nil {
		writeErr(w, http.StatusInternalServerError, "Unable to read the size of the database.")
		return
	}
	dir := u.ctl.Dir()
	helper := "castrarium-upgrade-" + newBootID()
	e := upgrade.Env{Workspace: dir, HostDir: u.ctl.HostDirectory(), Project: u.ctl.ProjectOf(ctx), ReleaseURL: u.url, From: u.ua.current, By: by, Helper: helper,
		DBHost: pu.Hostname(), DBUser: pu.User.Username(), DBName: strings.TrimPrefix(pu.Path, "/"), DBPassword: pw, DBSize: size, Free: upgrade.FreeSpace}
	if _, err := upgrade.Preflight(ctx, e, u.ctl.Docker(), httpFetch); err != nil {
		if ref, ok := err.(*upgrade.Refusal); ok {
			u.log.Info("upgrade: refused", "user", uid, "from", e.From, "why", ref.Msg)
			writeErr(w, http.StatusConflict, ref.Msg)
			return
		}
		writeErr(w, http.StatusInternalServerError, "Unable to check the upgrade.")
		return
	}
	if err := upgrade.Lock(ctx, u.ctl.Docker(), dir, helper); err != nil {
		writeErr(w, http.StatusConflict, "Another upgrade is running. Wait for it to finish.")
		return
	}
	st := &upgrade.Status{State: "running", Phase: "starting", From: e.From, By: by, Helper: helper, StartedAt: time.Now().UTC(), Steps: []string{time.Now().UTC().Format("15:04:05") + " Starting the upgrade helper"}}
	_ = upgrade.WriteStatus(dir, st)
	helperEnv := map[string]string{
		"CASTRARIUM_UPGRADE_FROM": e.From, "CASTRARIUM_UPGRADE_BY": by, "CASTRARIUM_UPGRADE_HELPER": helper,
		"CASTRARIUM_UPGRADE_DB_HOST": e.DBHost, "CASTRARIUM_UPGRADE_DB_USER": e.DBUser, "CASTRARIUM_UPGRADE_DB_NAME": e.DBName,
		"CASTRARIUM_UPGRADE_DB_PASSWORD": e.DBPassword, "CASTRARIUM_UPGRADE_DB_SIZE": fmt.Sprint(size),
	}
	for _, k := range []string{"CASTRARIUM_UPGRADE_NO_PULL", "CASTRARIUM_UPGRADE_WAIT"} {
		if v := os.Getenv(k); v != "" {
			helperEnv[k] = v
		}
	}
	if u.url != "" {
		helperEnv["CASTRARIUM_UPDATE_URL"] = u.url
	}
	if err := u.ctl.StartHelper(ctx, helper, helperEnv, "upgrade-helper"); err != nil {
		upgrade.Unlock(dir)
		msg := "The upgrade helper could not be started. Nothing was changed. Run ./upgrade.sh instead."
		low := strings.ToLower(err.Error())
		if strings.Contains(low, "403") || strings.Contains(low, "forbidden") {
			msg = "The socket proxy does not allow starting the upgrade helper. In docker-compose.yml set CONTAINERS: 1, IMAGES: 1, NETWORKS: 1 and POST: 1 under socket-proxy, run docker compose up -d, and try again."
		}
		st.State, st.Message = "failed", msg
		_ = upgrade.WriteStatus(dir, st)
		u.log.Warn("upgrade: the helper did not start", "user", uid, "err", err)
		writeErr(w, http.StatusBadGateway, msg)
		return
	}
	u.log.Info("upgrade: started", "user", uid, "by", by, "from", e.From, "helper", helper)
	writeJSON(w, http.StatusAccepted, map[string]any{"status": st})
}

