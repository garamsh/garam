package main

import (
	"context"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	bottooldaemon "github.com/garamsh/garam/garam-desktop/internal/bottool/daemon"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// delivery runs the courier, and the server of the hub's tools, while
// the app runs. It binds nothing to the page.
type delivery struct {
	messages message.Service
	tools    *bottooldaemon.Server
}

// ServiceStartup starts the courier and the tools' server, which ctx
// ends with the app.
func (d *delivery) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	go app.NewCourier(d.messages, place.ClockSleep).Run(ctx, func(err error) { log.Print(err) })
	go d.tools.Run(ctx, func(err error) { log.Print(err) })
	return nil
}
