// Package jobs is a small interval-based scheduler — not a full cron
// implementation, just enough to run a registered job on a fixed interval,
// track its next run, and support a manual "Run Now" — backing
// Settings > Jobs & Cache's Jobs table.
package jobs

import (
	"context"
	"log"
	"sync"
	"time"
)

// RunFunc does one job run. It should block until the work is actually
// finished (even if it only kicks off a background goroutine elsewhere, as
// the Plex library scan job does) so Status().Running reflects real work in
// progress, not just this function's own return.
type RunFunc func(ctx context.Context)

// Job is one registered, recurring background task.
type Job struct {
	ID       string
	Name     string
	Interval time.Duration
	Run      RunFunc

	mu        sync.Mutex
	nextRunAt time.Time
	running   bool
}

// Status is a job's current state, as shown on the Jobs table.
type Status struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Running   bool      `json:"running"`
	NextRunAt time.Time `json:"nextRunAt"`
}

var (
	registryMu sync.Mutex
	registry   []*Job
)

// Register adds a job to the registry. Call during server startup, before
// StartAll.
func Register(id, name string, interval time.Duration, run RunFunc) *Job {
	j := &Job{ID: id, Name: name, Interval: interval, Run: run, nextRunAt: time.Now().Add(interval)}
	registryMu.Lock()
	registry = append(registry, j)
	registryMu.Unlock()
	return j
}

// StartAll launches every registered job's recurring loop. ctx's
// cancellation stops them all (there is currently nothing that cancels it
// before process exit, so in practice they run for the server's lifetime).
func StartAll(ctx context.Context) {
	registryMu.Lock()
	defer registryMu.Unlock()
	for _, j := range registry {
		go j.loop(ctx)
	}
}

func (j *Job) loop(ctx context.Context) {
	timer := time.NewTimer(j.Interval)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			j.runNow(ctx)
			timer.Reset(j.Interval)
		}
	}
}

func (j *Job) runNow(ctx context.Context) {
	j.mu.Lock()
	if j.running {
		j.mu.Unlock()
		return
	}
	j.running = true
	j.mu.Unlock()

	defer func() {
		if r := recover(); r != nil {
			log.Printf("job %s: recovered from panic: %v", j.ID, r)
		}
		j.mu.Lock()
		j.running = false
		j.nextRunAt = time.Now().Add(j.Interval)
		j.mu.Unlock()
	}()

	j.Run(ctx)
}

// RunNow triggers the job immediately, in the background, unless it is
// already running. Used by the Jobs table's "Run Now" button.
func (j *Job) RunNow() {
	go j.runNow(context.Background())
}

// Status returns this job's current state.
func (j *Job) Status() Status {
	j.mu.Lock()
	defer j.mu.Unlock()
	return Status{ID: j.ID, Name: j.Name, Running: j.running, NextRunAt: j.nextRunAt}
}

// List returns every registered job's current status, in registration
// order.
func List() []Status {
	registryMu.Lock()
	defer registryMu.Unlock()
	out := make([]Status, len(registry))
	for i, j := range registry {
		out[i] = j.Status()
	}
	return out
}

// ByID finds a registered job, or nil.
func ByID(id string) *Job {
	registryMu.Lock()
	defer registryMu.Unlock()
	for _, j := range registry {
		if j.ID == id {
			return j
		}
	}
	return nil
}
