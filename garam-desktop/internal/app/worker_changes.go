package app

import (
	"context"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/worker"
)

// changingWorkers is the workers' records, which calls changed after
// each write that changes how a worker reads, so that the page reads
// them again.
type changingWorkers struct {
	worker.Repository
	changed func()
}

func (r changingWorkers) told(err error) error {
	if err == nil {
		r.changed()
	}
	return err
}

// Create implements worker.Repository.
func (r changingWorkers) Create(ctx context.Context, w worker.Worker, first worker.Turn) error {
	return r.told(r.Repository.Create(ctx, w, first))
}

// Apply implements worker.Repository.
func (r changingWorkers) Apply(ctx context.Context, id string, e worker.Event, at time.Time) (worker.Worker, error) {
	w, err := r.Repository.Apply(ctx, id, e, at)
	return w, r.told(err)
}

// SetKept implements worker.Repository.
func (r changingWorkers) SetKept(ctx context.Context, id string, bytes *int64) error {
	return r.told(r.Repository.SetKept(ctx, id, bytes))
}

// FailTurn implements worker.Repository.
func (r changingWorkers) FailTurn(ctx context.Context, turn string, why worker.Why, at time.Time) (worker.Worker, error) {
	w, err := r.Repository.FailTurn(ctx, turn, why, at)
	return w, r.told(err)
}

// QueueTurn implements worker.Repository.
func (r changingWorkers) QueueTurn(ctx context.Context, t worker.Turn) (worker.Worker, error) {
	w, err := r.Repository.QueueTurn(ctx, t)
	return w, r.told(err)
}

// BeginTurn implements worker.Repository.
func (r changingWorkers) BeginTurn(ctx context.Context, turn string, at time.Time) (worker.Worker, error) {
	w, err := r.Repository.BeginTurn(ctx, turn, at)
	return w, r.told(err)
}

// EndTurn implements worker.Repository.
func (r changingWorkers) EndTurn(
	ctx context.Context, turn, result string, failed worker.Why, at time.Time,
) (worker.Worker, error) {
	w, err := r.Repository.EndTurn(ctx, turn, result, failed, at)
	return w, r.told(err)
}

// RequeueTurn implements worker.Repository.
func (r changingWorkers) RequeueTurn(
	ctx context.Context, turn string, held worker.Event, at time.Time,
) (worker.Worker, error) {
	w, err := r.Repository.RequeueTurn(ctx, turn, held, at)
	return w, r.told(err)
}

// Ask implements worker.Repository.
func (r changingWorkers) Ask(ctx context.Context, q worker.Question) error {
	return r.told(r.Repository.Ask(ctx, q))
}

// Forget implements worker.Repository.
func (r changingWorkers) Forget(ctx context.Context, bot string) error {
	return r.told(r.Repository.Forget(ctx, bot))
}
