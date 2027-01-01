package worker_test

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/worker"
)

func (p *pc) Clone(context.Context, worker.Worker, worker.Clone) (string, error) {
	return "base", nil
}

func (p *pc) Take(context.Context, worker.Worker, worker.Pick) (worker.Taking, error) {
	return worker.Taking{}, nil
}

func (p *pc) Unsaved(context.Context, worker.Worker) (worker.Unsaved, error) {
	return worker.Unsaved{}, nil
}

func (p *pc) Remove(context.Context, string) error { return nil }

func (p *pc) Dismissed(context.Context, worker.Worker) error { return nil }
