package server

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/jobs"
)

func TestSystemJobs(t *testing.T) {
	e := setupTitles(t)
	e.owner("owner@example.com", "owner-password")
	o := e.client()
	want(t, "owner login", o.login("owner@example.com", "owner-password"), 200)
	plain, _ := e.member(t, o, "jobsplain@example.com", auth.Request|auth.ManageSettings)

	code, _ := plain.do("GET", "/api/v1/system/jobs", nil)
	want(t, "only admins see the jobs", code, 403)
	code, list := o.doList("GET", "/api/v1/system/jobs")
	want(t, "jobs", code, 200)
	byID := map[string]map[string]any{}
	for _, j := range list {
		byID[j["id"].(string)] = j
	}
	for _, id := range []string{"import-downloads", "watchlist-sync", "blocklist-tags"} {
		j := byID[id]
		if j == nil || j["name"] == "" || j["type"] != "process" || j["interval"].(float64) < 1 || j["nextExecutionTime"] == nil {
			t.Fatalf("job %s: %v", id, j)
		}
	}

	code, _ = o.do("POST", "/api/v1/system/jobs/nope/run", nil)
	want(t, "unknown job", code, 404)
	code, _ = o.do("POST", "/api/v1/system/jobs/watchlist-sync/cancel", nil)
	want(t, "cancel an idle job", code, 409)
	code, _ = o.do("POST", "/api/v1/system/jobs/watchlist-sync/run", nil)
	want(t, "run now", code, 200)
	for i := 0; i < 100; i++ {
		_, l := o.doList("GET", "/api/v1/system/jobs")
		for _, j := range l {
			if j["id"] == "watchlist-sync" && j["lastExecutionTime"] != nil {
				goto ran
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("run now never ran the job")
ran:
	code, _ = o.do("PUT", "/api/v1/system/jobs/watchlist-sync/schedule", map[string]any{"interval": 0})
	want(t, "a zero interval", code, 400)
	code, _ = o.do("PUT", "/api/v1/system/jobs/watchlist-sync/schedule", map[string]any{"interval": 600})
	want(t, "change the schedule", code, 200)
	var sec int
	if err := e.pool.QueryRow(context.Background(), `SELECT interval_seconds FROM job_schedules WHERE id='watchlist-sync'`).Scan(&sec); err != nil || sec != 600 {
		t.Fatalf("saved schedule: %d %v", sec, err)
	}
	// a restart reads it back
	m := jobs.New(e.pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	m.Register(jobs.Job{ID: "watchlist-sync", Name: "x", Interval: 3 * time.Minute, Run: func(context.Context) {}})
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	m.Start(ctx)
	if got := m.List()[0].Interval; got != 600 {
		t.Fatalf("after a restart: %d", got)
	}
	// back to the built-in interval forgets the override
	code, _ = o.do("PUT", "/api/v1/system/jobs/watchlist-sync/schedule", map[string]any{"interval": 180})
	want(t, "back to the default", code, 200)
	var n int
	_ = e.pool.QueryRow(context.Background(), `SELECT count(*) FROM job_schedules`).Scan(&n)
	if n != 0 {
		t.Fatalf("override kept: %d", n)
	}
}
