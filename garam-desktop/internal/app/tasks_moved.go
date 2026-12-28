package app

import (
	"context"
	"log/slog"

	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
)

// TaskMover copies the personal Cowork's tasks into task files
// (disk.Store).
type TaskMover interface {
	MoveTasks(ctx context.Context) (personaltask.Copied, error)
}

// MoveTasks makes the personal tasks of the pages that are tasks, once
// ready is closed and not before: only then is this version the one that
// stays (ADR-0475 decision 20, ADR-0395).
func MoveTasks(ctx context.Context, ready <-chan struct{}, cowork TaskMover) error {
	select {
	case <-ready:
	default:
		return nil
	}
	done, err := cowork.MoveTasks(ctx)
	if n := len(done.Diverged); n > 0 {
		slog.InfoContext(ctx, "pages written by an earlier version differ from their tasks", "pages", n)
	}
	return err
}
