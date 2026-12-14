package main

import (
	"context"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/internal/app"
)

// coworkShares keeps the shared personal pages and their copies on the
// platform in step while the app runs (platform ADR-0299). It binds
// nothing to the page.
type coworkShares struct {
	sync *app.CoworkShareSync
	// done closes when the syncs have stopped.
	done chan struct{}
}

// ServiceStartup starts the syncs, which ctx ends with the app.
func (c *coworkShares) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	c.done = make(chan struct{})
	go func() {
		defer close(c.done)
		c.sync.Run(ctx, func(err error) { log.Printf("sync the shared Cowork pages: %v", err) })
	}()
	return nil
}

// ServiceShutdown waits for the syncs to stop, so that none writes to
// the personal Cowork once main closes it.
func (c *coworkShares) ServiceShutdown() error {
	if c.done != nil {
		<-c.done
	}
	return nil
}
