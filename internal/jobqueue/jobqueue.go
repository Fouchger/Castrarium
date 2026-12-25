// Package jobqueue wraps a Redis-backed task queue (hibiken/asynq) so slow
// or fan-out work — indexer search across many sites, automatic grab
// scoring, and whatever Phases 1-3 of #186 add next — can run off the HTTP
// request path instead of blocking it.
//
// This is plumbing only (#244): it defines the client/server, starts a
// worker that drains the queue, and registers one smoke-test task to prove
// the round trip works. No real job types live here — each phase registers
// its own task type and handler against the shared Server.
package jobqueue

import (
	"context"
	"fmt"

	"github.com/hibiken/asynq"
)

// Queue holds the client used to enqueue tasks and the server/mux used to
// register handlers and run the worker loop. Callers get one Queue for the
// process: Enqueue from any request handler, RegisterHandler during
// startup (before Start), then Start once.
type Queue struct {
	client *asynq.Client
	mux    *asynq.ServeMux
	server *asynq.Server
}

// New connects a Queue to Redis at addr (host:port, e.g. "redis:6379" or
// config.Config.RedisAddr). It does not start the worker yet — call Start
// once every phase's handlers are registered.
func New(addr string) *Queue {
	redisOpt := asynq.RedisClientOpt{Addr: addr}
	mux := asynq.NewServeMux()
	return &Queue{
		client: asynq.NewClient(redisOpt),
		mux:    mux,
		server: asynq.NewServer(redisOpt, asynq.Config{
			// Modest default concurrency: this queue has no real job types
			// yet, and later phases can raise it once they know their own
			// workload (indexer fan-out, grab scoring, ...).
			Concurrency: 5,
		}),
	}
}

// RegisterHandler wires a task type to its handler. Call during startup,
// before Start — asynq's mux isn't safe to mutate once the server is
// running.
func (q *Queue) RegisterHandler(taskType string, handler asynq.HandlerFunc) {
	q.mux.HandleFunc(taskType, handler)
}

// Enqueue submits a task for the worker to pick up. The returned error is
// only about submitting the task (e.g. Redis unreachable) — the task's own
// result/error surfaces later, through whatever the handler does to make it
// observable (a log line today; a status table if a future phase needs
// one).
func (q *Queue) Enqueue(task *asynq.Task, opts ...asynq.Option) error {
	_, err := q.client.Enqueue(task, opts...)
	if err != nil {
		return fmt.Errorf("jobqueue: enqueue %s: %w", task.Type(), err)
	}
	return nil
}

// Start runs the worker loop that drains the queue, blocking until ctx is
// cancelled. Call it in its own goroutine, after every phase has registered
// its handlers.
func (q *Queue) Start(ctx context.Context) error {
	if err := q.server.Start(q.mux); err != nil {
		return fmt.Errorf("jobqueue: starting worker: %w", err)
	}
	go func() {
		<-ctx.Done()
		q.server.Shutdown()
	}()
	return nil
}

// Close releases the client's Redis connection. Safe to call even if Start
// was never called (nothing enqueued yet).
func (q *Queue) Close() error {
	return q.client.Close()
}
