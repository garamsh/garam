package main

import (
	"context"
	"log/slog"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/product"
)

// resume asks, while the app runs, the wakes of the moves the waker
// never answered. It binds nothing to the page.
type resume struct {
	products product.Service
	// done closes when the asking has stopped.
	done chan struct{}
}

// ServiceStartup starts the asking, at once and then every minute,
// which ctx ends with the app. The waker answers a wake asked twice,
// as by a hand-on and a pass at once, under its first outcome.
func (r *resume) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	r.done = make(chan struct{})
	go func() {
		defer close(r.done)
		app.NewResumer(r.products, place.ClockSleep).Run(ctx, func(err error) {
			slog.Error("ask again the wakes of items moved", "error", err)
		})
	}()
	return nil
}

// ServiceShutdown waits for the asking to stop, so that no pass writes
// to the hub's database once main closes it. Wails ends the context
// ServiceStartup was given before it calls this.
func (r *resume) ServiceShutdown() error {
	if r.done != nil {
		<-r.done
	}
	return nil
}
