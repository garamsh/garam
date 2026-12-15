package main

import (
	"context"
	"log"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	bottooldaemon "github.com/garamsh/garam/garam-desktop/internal/bottool/daemon"
	"github.com/garamsh/garam/garam-desktop/internal/hostedbot"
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
	// those bots (ADR-0258).
	registered registeredbot.Service
	access     botaccess.Service
	// hosted are the bots this PC hosts for organizations (ADR-0315),
	// whose unfinished steps each round finishes.
	hosted hostedbot.Service
	// egress narrows each registered bot's declared hosts by its
	// organization's decision (bot ADR 0083).
	egress *app.EgressNarrower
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
		for _, step := range []struct {
			run func(context.Context) error
			// signedOut is whether a refusal for want of a sign-in is no news:
			// a PC signed out of garam.sh is refused by these every round. The
			// trace is told with the bot's own credential, so a refusal of that
			// is logged.
			signedOut bool
		}{{d.registered.Sync, true}, {d.hosted.Resume, true}, {d.egress.Narrow, true}, {d.registered.Deliver, true}, {d.registered.Present, true}, {d.access.Flush, false}} {
			err := step.run(ctx)
			if err != nil && ctx.Err() == nil && !(step.signedOut && errorx.IsKind(err, errorx.KindUnauthenticated)) {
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
