package main

import (
	"context"
	"log/slog"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/mvmd"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// mvmdStart is mvmd's part of the app's start, once the window is up:
// the one admin prompt of a PC never set up, a due renewal and the
// egress gateway brought in step (ADR-0263), then the daemon handed
// mvmd's link and the LLM gateway's usage events read for as long as
// the app runs (bot ADR 0086, ADR-0304). It binds nothing to the page.
type mvmdStart struct {
	host    *mvmd.Service
	secrets secret.Service
	// link hands the daemon mvmd's link once the start has run, until
	// the app ends; nil without a daemon.
	link *app.MvmdLink
	// usage reads the LLM gateway's usage events once the start has
	// run, until the app ends.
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
		if err := app.StartMvmd(ctx, m.host, m.secrets); err != nil {
			slog.Error("set mvmd up and bring its egress gateway in step", "error", err)
		}
		var running sync.WaitGroup
		if m.link != nil {
			running.Go(func() { m.link.Run(ctx) })
		}
		if m.usage != nil {
			running.Go(func() { m.usage.Run(ctx) })
		}
		running.Wait()
	}()
	return nil
}

// ServiceShutdown waits for the start to end, so that nothing writes to
// the hub's database once main closes it.
func (m *mvmdStart) ServiceShutdown() error {
	if m.done != nil {
		<-m.done
	}
	return nil
}
