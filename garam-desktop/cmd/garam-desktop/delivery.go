package main

import (
	"context"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// delivery runs the courier while the app runs. It binds nothing to the
// page.
type delivery struct {
	messages message.Service
}

// ServiceStartup starts the courier, which ctx ends with the app.
func (d *delivery) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	go app.NewCourier(d.messages, place.ClockSleep).Run(ctx, func(err error) { log.Print(err) })
	return nil
}
