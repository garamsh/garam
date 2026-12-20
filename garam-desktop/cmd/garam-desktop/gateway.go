package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/mvmd"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/garam-desktop/internal/tokenbroker"
)

// gatewayWait bounds how long the app's start waits for the gateway's
// first answer before it goes on.
const gatewayWait = 30 * time.Second

// mvmdStart is the gateway's and mvmd's part of the app's start, once
// the window is up: the egress gateway started as the owner's process
// (bot ADR 0096) with the token broker it asks served beside it
// (ADR-0346), the one admin prompt of a PC never set up and the
// gateway brought in step (ADR-0263), then the gateway's records of
// model usage read for as long as the app runs. It binds nothing to the
// page.
type mvmdStart struct {
	host    *mvmd.Service
	secrets secret.Service
	// gateway runs the egress gateway until the app ends; nil runs none.
	gateway *egress.Process
	// broker answers the gateway's requests for app connection tokens
	// once it runs (ADR-0346); nil answers none, and the gateway's asks
	// fail.
	broker *tokenbroker.Broker
	// usage reads the gateway's records of model usage once the start
	// has run, until the app ends.
	usage *app.LLMUsage
	// done closes when the start has ended.
	done chan struct{}
}

// ServiceStartup runs the start apart from the app's own, since the
// admin prompt waits on the owner; ctx ends it with the app.
func (m *mvmdStart) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	m.done = make(chan struct{})
	go func() {
		defer close(m.done)
		first := make(chan struct{})
		kept := make(chan struct{})
		if m.gateway != nil {
			go func() {
				defer close(kept)
				m.gateway.Keep(ctx, func(ctx context.Context, again bool) {
					if !again {
						if m.broker != nil {
							go func() {
								if err := m.broker.Serve(ctx, m.gateway.TokenBroker()); err != nil {
									slog.Error("serve the egress gateway's token broker", "error", err)
								}
							}()
						}
						close(first)
					}
					// A gateway holds its table in memory: one started again, or
					// one that answered after the set-up went on without it, gets
					// the hub's copies.
					if err := m.secrets.SyncGateway(ctx); err != nil {
						slog.Error("bring the egress gateway in step", "error", err)
					}
				})
			}()
			select {
			case <-first:
			case <-kept:
			case <-ctx.Done():
			case <-time.After(gatewayWait):
				// The set-up goes on without the gateway, which Keep goes on
				// trying to start; its first answer brings it in step below.
				slog.Warn("the egress gateway did not answer in time; the set-up goes on without it")
			}
			defer func() { <-kept }()
		}
		if err := app.StartMvmd(ctx, m.host, m.secrets); err != nil {
			slog.Error("set mvmd up and bring its egress gateway in step", "error", err)
		}
		if m.usage != nil {
			m.usage.Run(ctx)
		}
	}()
	return nil
}

// ServiceShutdown waits for the start to end, and the gateway with it,
// so that nothing writes to the hub's database once main closes it.
func (m *mvmdStart) ServiceShutdown() error {
	if m.done != nil {
		<-m.done
	}
	return nil
}

// gatewayProcess is the egress gateway the app runs, in
// egresssocket.DefaultDir(), and nil where there is no such folder or
// no gateway program: the app then keeps no secret in a gateway.
func gatewayProcess() *egress.Process {
	dir := egresssocket.DefaultDir()
	if dir == "" {
		slog.Warn("no folder for the egress gateway: neither XDG_STATE_HOME nor HOME names one")
		return nil
	}
	binary, err := egress.FindBinary()
	if err != nil {
		slog.Warn("no egress gateway program beside the app or on PATH", "program", egress.Binary, "error", err)
		return nil
	}
	return egress.NewProcess(binary, dir, slog.Default().With("component", "egress-gateway"))
}
