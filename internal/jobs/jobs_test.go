package jobs

import (
	"context"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"
)

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("never happened: %s", what)
}

func TestScheduleRunNowCancelAndInterval(t *testing.T) {
	m := New(nil, quiet())
	var runs atomic.Int32
	blocked := make(chan struct{})
	m.Register(Job{ID: "fast", Name: "Fast", Interval: 50 * time.Millisecond, Run: func(ctx context.Context) { runs.Add(1) }})
	m.Register(Job{ID: "slow", Name: "Slow", Interval: time.Hour, Run: func(ctx context.Context) {
		close(blocked)
		<-ctx.Done()
	}})
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	m.Start(ctx)

	waitFor(t, "the fast job runs on its own", func() bool { return runs.Load() >= 2 })
	l := m.List()
	if len(l) != 2 || l[0].ID != "fast" || l[1].ID != "slow" || l[1].Interval != 3600 || l[1].NextExecution == nil {
		t.Fatalf("list: %+v", l)
	}

	if err := m.Cancel("slow"); err != ErrNotBusy {
		t.Fatalf("cancel of an idle job: %v", err)
	}
	if err := m.RunNow("slow"); err != nil {
		t.Fatal(err)
	}
	<-blocked
	waitFor(t, "slow is running", func() bool { return m.List()[1].Running })
	if m.List()[1].NextExecution != nil {
		t.Fatal("a running job has no next execution")
	}
	if err := m.RunNow("slow"); err != ErrRunning {
		t.Fatalf("run twice: %v", err)
	}
	if err := m.Cancel("slow"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "cancelled job ends", func() bool { s := m.List()[1]; return !s.Running && s.LastExecution != nil && s.NextExecution != nil })

	before := runs.Load()
	if err := m.SetInterval(ctx, "fast", time.Hour); err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond)
	if n := runs.Load(); n > before+1 {
		t.Fatalf("the new schedule is not used: %d -> %d", before, n)
	}
	if m.List()[0].Interval != 3600 || m.List()[0].DefaultInterval != 0 {
		t.Fatalf("interval: %+v", m.List()[0])
	}
	if err := m.SetInterval(ctx, "fast", 0); err != ErrInterval {
		t.Fatalf("zero interval: %v", err)
	}
	if err := m.SetInterval(ctx, "nope", time.Minute); err != ErrUnknown {
		t.Fatalf("unknown: %v", err)
	}
	if err := m.RunNow("nope"); err != ErrUnknown {
		t.Fatalf("unknown run: %v", err)
	}
}

func TestAPanicDoesNotKillTheLoop(t *testing.T) {
	m := New(nil, quiet())
	var runs atomic.Int32
	m.Register(Job{ID: "p", Name: "P", Interval: 20 * time.Millisecond, Run: func(ctx context.Context) { runs.Add(1); panic("boom") }})
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	m.Start(ctx)
	waitFor(t, "runs again after a panic", func() bool { return runs.Load() >= 2 })
}
