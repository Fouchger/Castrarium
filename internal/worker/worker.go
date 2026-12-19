// Package worker runs Castrarium's background job consumers.
package worker

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fouchger/Castrarium/internal/queue"
)

// Deps bundles what job handlers need. Domain modules (indexers, downloads,
// library scans, subtitles, release automation, ...) add their own
// dependencies here as they're ported in.
type Deps struct {
	DB *pgxpool.Pool
}

// Mux builds the asynq task-type -> handler mapping. Any number of
// processes can run a server against this mux to scale workers out
// horizontally.
func Mux(_ Deps) *asynq.ServeMux {
	mux := asynq.NewServeMux()
	mux.HandleFunc(queue.TypeHealthCheckPing, handleHealthCheckPing)
	return mux
}

func handleHealthCheckPing(ctx context.Context, t *asynq.Task) error {
	var payload struct {
		Note string `json:"note"`
	}
	if err := json.Unmarshal(t.Payload(), &payload); err != nil {
		return err
	}
	slog.InfoContext(ctx, "health check ping processed", "note", payload.Note)
	return nil
}
