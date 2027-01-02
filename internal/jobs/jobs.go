// Package jobs is Castrarium's registry of scheduled background jobs (issue #361): each job has a name, a schedule, runs on
// its own, can be run now or cancelled, and its schedule can be changed and is then kept across restarts. System > Jobs
// shows and controls them, as Seerr's Settings > Jobs does.
package jobs

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrUnknown  = errors.New("unknown job")
	ErrRunning  = errors.New("the job is already running")
	ErrNotBusy  = errors.New("the job is not running")
	ErrInterval = errors.New("the interval must be between 1 second and 30 days")
)

const (
	MinInterval = time.Second
	MaxInterval = 30 * 24 * time.Hour
)

// Job is one scheduled piece of work. Run must stop soon after ctx ends.
type Job struct {
	ID       string
	Name     string
	Type     string // "process": runs inside Castrarium
	Interval time.Duration
	Run      func(ctx context.Context)
}

type state struct {
	job       Job
	interval  time.Duration
	next      time.Time
	running   bool
	cancel    context.CancelFunc
	lastStart time.Time
	lastEnd   time.Time
	runs      int
	poke      chan struct{}
}

// Status is what the page shows for a job.
type Status struct {
	ID              string     `json:"id"`
	Name            string     `json:"name"`
	Type            string     `json:"type"`
	Interval        int64      `json:"interval"` // seconds
	DefaultInterval int64      `json:"defaultInterval"`
	Running         bool       `json:"running"`
	NextExecution   *time.Time `json:"nextExecutionTime"`
	LastExecution   *time.Time `json:"lastExecutionTime"`
	LastDuration    int64      `json:"lastDurationMs"`
	Runs            int        `json:"runs"`
}

// Manager keeps the jobs. Create it with New, Register the jobs, then Start it once.
type Manager struct {
	db      *pgxpool.Pool // nil: schedules are not kept across restarts (tests)
	log     *slog.Logger
	mu      sync.Mutex
	jobs    map[string]*state
	order   []string
	ctx     context.Context
	started bool
}

func New(db *pgxpool.Pool, log *slog.Logger) *Manager {
	return &Manager{db: db, log: log, jobs: map[string]*state{}}
}

// Register adds a job. A job registered after Start begins at once.
func (m *Manager) Register(j Job) {
	if j.Type == "" {
		j.Type = "process"
	}
	s := &state{job: j, interval: j.Interval, poke: make(chan struct{}, 1)}
	m.mu.Lock()
	m.jobs[j.ID] = s
	m.order = append(m.order, j.ID)
	started := m.started
	if started {
		s.next = time.Now().Add(s.interval)
	}
	m.mu.Unlock()
	if started {
		go m.loop(m.ctx, s)
	}
}

// Start loads the saved schedules and starts every job's loop. It returns at once; the loops stop when ctx ends.
func (m *Manager) Start(ctx context.Context) {
	saved := map[string]time.Duration{}
	if m.db != nil {
		if rows, err := m.db.Query(ctx, `SELECT id, interval_seconds FROM job_schedules`); err == nil {
			for rows.Next() {
				var id string
				var sec int64
				if rows.Scan(&id, &sec) == nil {
					saved[id] = time.Duration(sec) * time.Second
				}
			}
			rows.Close()
		} else {
			m.log.Warn("jobs: could not read the saved schedules", "err", err)
		}
	}
	m.mu.Lock()
	m.ctx, m.started = ctx, true
	var all []*state
	for _, id := range m.order {
		s := m.jobs[id]
		if d, ok := saved[id]; ok && d >= MinInterval && d <= MaxInterval {
			s.interval = d
		}
		s.next = time.Now().Add(s.interval)
		all = append(all, s)
	}
	m.mu.Unlock()
	for _, s := range all {
		go m.loop(ctx, s)
	}
}

func (m *Manager) loop(ctx context.Context, s *state) {
	for {
		m.mu.Lock()
		wait := time.Until(s.next)
		m.mu.Unlock()
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-s.poke: // run now, or the schedule changed: look again
			t.Stop()
			m.mu.Lock()
			due := !s.next.After(time.Now())
			m.mu.Unlock()
			if !due {
				continue
			}
		case <-t.C:
		}
		m.execute(ctx, s)
	}
}

func (m *Manager) execute(ctx context.Context, s *state) {
	m.mu.Lock()
	if s.running {
		m.mu.Unlock()
		return
	}
	runCtx, cancel := context.WithCancel(ctx)
	s.running, s.cancel, s.lastStart = true, cancel, time.Now()
	m.mu.Unlock()
	func() {
		defer func() {
			if r := recover(); r != nil {
				m.log.Error("jobs: a job panicked", "label", "Jobs", "job", s.job.ID, "panic", r)
			}
		}()
		s.job.Run(runCtx)
	}()
	cancel()
	m.mu.Lock()
	s.running, s.cancel, s.lastEnd = false, nil, time.Now()
	s.runs++
	s.next = time.Now().Add(s.interval)
	m.mu.Unlock()
}

// RunNow starts the job now, unless it is running.
func (m *Manager) RunNow(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.jobs[id]
	switch {
	case s == nil:
		return ErrUnknown
	case s.running:
		return ErrRunning
	}
	s.next = time.Now()
	select {
	case s.poke <- struct{}{}:
	default:
	}
	return nil
}

// Cancel stops a running job. It runs again at its next scheduled time.
func (m *Manager) Cancel(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.jobs[id]
	switch {
	case s == nil:
		return ErrUnknown
	case !s.running || s.cancel == nil:
		return ErrNotBusy
	}
	s.cancel()
	return nil
}

// SetInterval changes a job's schedule and keeps it.
func (m *Manager) SetInterval(ctx context.Context, id string, d time.Duration) error {
	if d < MinInterval || d > MaxInterval {
		return ErrInterval
	}
	m.mu.Lock()
	s := m.jobs[id]
	if s == nil {
		m.mu.Unlock()
		return ErrUnknown
	}
	s.interval = d
	if !s.running {
		s.next = time.Now().Add(d)
	}
	m.mu.Unlock()
	select {
	case s.poke <- struct{}{}:
	default:
	}
	if m.db != nil {
		if d == s.job.Interval {
			_, err := m.db.Exec(ctx, `DELETE FROM job_schedules WHERE id=$1`, id)
			return err
		}
		_, err := m.db.Exec(ctx, `INSERT INTO job_schedules(id, interval_seconds) VALUES($1,$2)
			ON CONFLICT (id) DO UPDATE SET interval_seconds = EXCLUDED.interval_seconds`, id, int64(d/time.Second))
		return err
	}
	return nil
}

// List returns every job, in the order they were registered.
func (m *Manager) List() []Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Status, 0, len(m.order))
	for _, id := range m.order {
		s := m.jobs[id]
		st := Status{ID: id, Name: s.job.Name, Type: s.job.Type, Interval: int64(s.interval / time.Second),
			DefaultInterval: int64(s.job.Interval / time.Second), Running: s.running, Runs: s.runs}
		if !s.next.IsZero() && !s.running {
			n := s.next
			st.NextExecution = &n
		}
		if !s.lastEnd.IsZero() {
			l := s.lastEnd
			st.LastExecution = &l
			st.LastDuration = s.lastEnd.Sub(s.lastStart).Milliseconds()
		}
		out = append(out, st)
	}
	return out
}
