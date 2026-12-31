package app

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
)

// TaskMover copies the personal Cowork's tasks into task files
// (disk.Store).
type TaskMover interface {
	MoveTasks(ctx context.Context) (personaltask.Copied, error)
	UnopenedTasks(ctx context.Context) ([]string, error)
	TasksMoved() bool
}

// The waits before a move that failed is tried again.
const (
	firstMoveRetry = time.Minute
	lastMoveRetry  = 30 * time.Minute
)

// TaskMoving makes the personal tasks of the pages that are tasks, tries
// again what failed while the app runs, and holds what is left.
type TaskMoving struct {
	// life ends the retries with the app.
	life   context.Context
	ready  <-chan struct{}
	cowork TaskMover
	sleep  func(context.Context, time.Duration) error
	then   func(context.Context, []string) error

	mu                sync.Mutex
	unmoved, unopened []string
	retrying          bool
	moved             bool
}

// NewTaskMoving returns a TaskMoving that retries until life ends.
func NewTaskMoving(life context.Context, ready <-chan struct{}, cowork TaskMover,
	sleep func(context.Context, time.Duration) error,
) *TaskMoving {
	return &TaskMoving{life: life, ready: ready, cowork: cowork, sleep: sleep}
}

// Then has f run after each move that leaves the tasks moved, given the
// tasks it made, before Moved says so. It is set before the first Move.
func (m *TaskMoving) Then(f func(ctx context.Context, made []string) error) { m.then = f }

// Move makes the tasks once ready is closed and not before: only then is
// this version the one that stays (ADR-0475 decision 20, ADR-0395). One
// that fails is tried again later, but for a locked Cowork, whose
// opening calls Move.
func (m *TaskMoving) Move(ctx context.Context) error {
	select {
	case <-m.ready:
	default:
		return nil
	}
	err := m.move(ctx)
	if err != nil && !page.IsLocked(err) {
		m.mu.Lock()
		defer m.mu.Unlock()
		if !m.retrying {
			m.retrying = true
			go m.retry()
		}
	}
	return err
}

// Moved says a move has made the tasks. From then on the records are
// what is written and the pages are not (ADR-0475 decision 20).
func (m *TaskMoving) Moved() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.moved
}

// Left are the pages whose task was not made and the tasks whose record
// does not open, as the last move found them.
func (m *TaskMoving) Left() (unmoved, unopened []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.unmoved, m.unopened
}

func (m *TaskMoving) move(ctx context.Context) error {
	done, err := m.cowork.MoveTasks(ctx)
	if n := len(done.Diverged); n > 0 {
		slog.InfoContext(ctx, "pages written by an earlier version differ from their tasks", "pages", n)
	}
	unopened, lerr := m.cowork.UnopenedTasks(ctx)
	if lerr != nil {
		slog.WarnContext(ctx, "the personal tasks were not listed", "error", lerr)
	}
	if m.then != nil && m.cowork.TasksMoved() {
		if terr := m.then(ctx, done.Made); terr != nil {
			slog.WarnContext(ctx, "the Inbox was not settled after the tasks moved", "error", terr)
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.unmoved, m.unopened = done.Failed, unopened
	m.moved = m.moved || m.cowork.TasksMoved()
	return err
}

func (m *TaskMoving) retry() {
	defer func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.retrying = false
	}()
	for wait := firstMoveRetry; m.sleep(m.life, wait) == nil; wait = min(2*wait, lastMoveRetry) {
		err := m.move(m.life)
		if err == nil || page.IsLocked(err) {
			return
		}
		slog.WarnContext(m.life, "the personal tasks were not all moved", "error", err)
	}
}
