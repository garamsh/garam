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
}

// ServiceStartup starts the scheduler, which ctx ends with the app.
func (s *scheduler) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	go app.NewScheduler(s.automations, place.ClockSleep).Run(ctx, func(err error) { log.Print(err) })
	return nil
}
