package jobqueue

import (
	"context"
	"time"

	"github.com/hibiken/asynq"

	"github.com/Fouchger/Castrarium/internal/applog"
)

// TypeSmokeTest is the one task type this phase defines: a trivial
// round-trip to prove a task enqueued via Queue.Enqueue actually runs on
// the worker (see #244's verification step). No later phase should enqueue
// this in production code — it exists for RunSmokeTest below.
const TypeSmokeTest = "smoketest:ping"

// RegisterSmokeTestHandler wires TypeSmokeTest to a handler that just logs
// that it ran. Call before Start, alongside every other phase's handler
// registration.
func (q *Queue) RegisterSmokeTestHandler() {
	q.RegisterHandler(TypeSmokeTest, func(ctx context.Context, t *asynq.Task) error {
		applog.Infof("JobQueue", "smoke test task ran: %s", string(t.Payload()))
		return nil
	})
}

// RunSmokeTest enqueues one TypeSmokeTest task carrying the current time,
// so the resulting log line shows a real round trip (enqueued now, logged
// a moment later by the worker) rather than a handler that could just as
// well have run inline.
func RunSmokeTest(q *Queue) error {
	payload := []byte("enqueued at " + time.Now().Format(time.RFC3339))
	return q.Enqueue(asynq.NewTask(TypeSmokeTest, payload))
}
