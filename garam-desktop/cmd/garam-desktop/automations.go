package main

import (
	"context"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// scheduler fires the automations while the app runs. It binds nothing to
// the page.
type scheduler struct {
	automations automation.Service
	// done closes when the scheduler has stopped.
	done chan struct{}
}

// ServiceStartup starts the scheduler, which ctx ends with the app.
func (s *scheduler) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	s.done = make(chan struct{})
	go func() {
		defer close(s.done)
		app.NewScheduler(s.automations, place.ClockSleep).Run(ctx, func(err error) { log.Print(err) })
	}()
	return nil
}

// ServiceShutdown waits for the scheduler to stop, so that no firing
// writes to the hub's database once main closes it. Wails ends the
// context ServiceStartup was given before it calls this.
func (s *scheduler) ServiceShutdown() error {
	if s.done != nil {
		<-s.done
	}
	return nil
}
