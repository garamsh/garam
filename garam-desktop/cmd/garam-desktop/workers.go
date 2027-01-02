package main

import (
	"context"
	"log"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/internal/worker"
)

// workerLoops gives the workers their turns and wakes their leads while
// the app runs. It binds nothing to the page.
type workerLoops struct {
	runs   *worker.Service
	teller *worker.Teller
	done   sync.WaitGroup
}

// ServiceStartup starts both loops, which ctx ends with the app.
func (w *workerLoops) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	failed := func(err error) { log.Print(err) }
	w.done.Go(func() { w.runs.Run(ctx, failed) })
	w.done.Go(func() { w.teller.Run(ctx, failed) })
	return nil
}

// ServiceShutdown waits for the loops, which write to the database until
// they end.
func (w *workerLoops) ServiceShutdown() error {
	w.done.Wait()
	return nil
}
