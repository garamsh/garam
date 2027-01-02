package main

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	bottooldaemon "github.com/garamsh/garam/garam-desktop/internal/bottool/daemon"
	"github.com/garamsh/garam/garam-desktop/internal/errand"
	"github.com/garamsh/garam/garam-desktop/internal/givenwork"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/presence"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/garam-desktop/internal/tokenbroker"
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
	// tellRuns tells garam how the runs of those bots go on (ADR-0481).
	tellRuns func(ctx context.Context) error
	// given starts those bots on what waits in their Inbox.
	given *givenwork.Service
	// egress narrows each registered bot's declared hosts by its
	// organization's decision (bot ADR 0083).
	egress *app.EgressNarrower
	// apps binds each registered bot the app connections its
	// organization allows it (ADR-0346); nil binds none.
	apps *tokenbroker.Binder
	// appsHeld says whether they are to be bound now; nil has them always
	// bound.
	appsHeld func() bool
	// presence tells garam what this PC's bots are doing (ADR-0398).
	presence presence.Service
	// errands runs the tasks given to the owner's personal bots
	// (ADR-0398).
	errands *errand.Service
	// sweep removes what requests from outside left in an earlier run.
	sweep func(context.Context)
	// running is done once the errands at work have stopped.
	running sync.WaitGroup
}

// carrierEvery is how often the carrier asks the organizations.
const carrierEvery = 30 * time.Second

// runsEvery is how often the turns of the registered bots are looked at
// for what garam is to be told of them. Nothing is asked of garam where
// none is due.
const runsEvery = 2 * time.Second

// ServiceStartup starts the courier and the tools' server, which ctx
// ends with the app.
func (d *delivery) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	go app.NewCourier(d.messages, place.ClockSleep).Run(ctx, func(err error) { log.Print(err) })
	go d.tools.Run(ctx, func(err error) { log.Print(err) })
	go d.carry(ctx)
	go d.followRuns(ctx)
	d.running.Go(func() { d.errands.Run(ctx, func(err error) { log.Print(err) }) })
	d.running.Go(func() { d.sweep(ctx) })
	go d.presence.Run(ctx, func(err error) { log.Print(err) })
	return nil
}

// ServiceShutdown tells garam this PC runs no bot any more. A failure
// is logged and holds no quit: what garam holds ages out. The errands
// at work are waited for, which their quit bounds.
func (d *delivery) ServiceShutdown() error {
	d.running.Wait()
	if err := d.presence.Quit(context.Background()); err != nil {
		log.Print(err)
	}
	return nil
}

// HandOver is the end where another app follows, which goes on telling
// garam of this PC's bots.
func (d *delivery) HandOver() { d.running.Wait() }

// onlyWhile is run, and nothing while held says no. A nil held holds
// nothing back.
func onlyWhile(held func() bool, run func(context.Context) error) func(context.Context) error {
	return func(ctx context.Context) error {
		if held != nil && !held() {
			return nil
		}
		return run(ctx)
	}
}

// followRuns tells garam of the registered bots' runs until ctx ends. A
// failure is logged and the next round tries again.
func (d *delivery) followRuns(ctx context.Context) {
	tick := time.NewTicker(runsEvery)
	defer tick.Stop()
	for {
		if err := d.tellRuns(ctx); err != nil && ctx.Err() == nil {
			log.Print(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// carry reads where each registration stands, binds each registered
// bot's app connections, carries each registered bot's mail with the
// bot's delegated token, starts the bots on what they were given and
// tells the organizations of the opens they have not been told of, until
// ctx ends. A failure is logged and the next round tries again: a PC that
// cannot reach garam.sh keeps its mail waiting.
func (d *delivery) carry(ctx context.Context) {
	tick := time.NewTicker(carrierEvery)
	defer tick.Stop()
	type step struct {
		run func(context.Context) error
		// signedOut is whether a refusal for want of a sign-in is no news:
		// a PC signed out of garam.sh is refused by these every round. The
		// trace is told with the bot's delegated token, so a refusal of that
		// is logged.
		signedOut bool
	}
	steps := []step{{d.registered.Sync, true}, {d.egress.Narrow, true}}
	if d.apps != nil {
		steps = append(steps, step{onlyWhile(d.appsHeld, d.apps.Bind), true})
	}
	steps = append(steps, step{d.registered.Deliver, true}, step{d.given.Pass, true}, step{d.access.Flush, false})
	for {
		for _, step := range steps {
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
