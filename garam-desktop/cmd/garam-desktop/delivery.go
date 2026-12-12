package main

import (
	"context"
	"log"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	bottooldaemon "github.com/garamsh/garam/garam-desktop/internal/bottool/daemon"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
)

// delivery runs the courier, and the server of the hub's tools, while
// the app runs. It binds nothing to the page.
type delivery struct {
	messages message.Service
	tools    *bottooldaemon.Server
	// registered and access are the carrier of the organizations' mail
	// to the bots registered with them, and of the record of who opened
	// those bots (ADR-0257).
	registered registeredbot.Service
	access     botaccess.Service
}

// carrierEvery is how often the carrier asks the organizations.
const carrierEvery = 30 * time.Second

// ServiceStartup starts the courier and the tools' server, which ctx
// ends with the app.
func (d *delivery) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	go app.NewCourier(d.messages, place.ClockSleep).Run(ctx, func(err error) { log.Print(err) })
	go d.tools.Run(ctx, func(err error) { log.Print(err) })
	go d.carry(ctx)
	return nil
}

// carry reads where each registration stands, carries each registered
// bot's mail with the bot's own credential and tells the organizations
// of the opens they have not been told of, until ctx ends. A failure is
// logged and the next round tries again: a PC that cannot reach garam.sh
// keeps its mail waiting.
func (d *delivery) carry(ctx context.Context) {
	tick := time.NewTicker(carrierEvery)
	defer tick.Stop()
	for {
		for _, step := range []func(context.Context) error{d.registered.Sync, d.registered.Deliver, d.access.Flush} {
			if err := step(ctx); err != nil && ctx.Err() == nil && !errorx.IsKind(err, errorx.KindUnauthenticated) {
				log.Print(err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
