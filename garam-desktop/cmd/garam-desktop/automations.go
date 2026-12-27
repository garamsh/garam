package main

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/githubwait"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// scheduler fires the automations while the app runs, and takes the
// requests from outside that wait for them. It binds nothing to
// the page.
type scheduler struct {
	automations automation.Service
	// done closes when the scheduler has stopped.
	done chan struct{}
}

// ServiceStartup starts the scheduler, which ctx ends with the app.
func (s *scheduler) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	s.done = make(chan struct{})
	failed := func(err error) { log.Print(err) }
	var fetching sync.WaitGroup
	fetching.Go(func() { s.automations.Run(ctx, failed) })
	go func() {
		defer close(s.done)
		defer fetching.Wait()
		app.NewScheduler(s.automations, place.ClockSleep).Run(ctx, failed)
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

// meetings wakes the bots the personal Cowork's meetings name when each
// starts, while the app runs (ADR-0295). It binds nothing to the page.
type meetings struct {
	wakes *app.MeetingWakes
	// done closes when the sweeps have stopped.
	done chan struct{}
}

// ServiceStartup starts the sweeps, which ctx ends with the app.
func (m *meetings) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	m.done = make(chan struct{})
	go func() {
		defer close(m.done)
		m.wakes.Run(ctx, func(err error) { log.Print(err) })
	}()
	return nil
}

// ServiceShutdown waits for the sweeps to stop, so that no wake writes
// to the hub's database once main closes it.
func (m *meetings) ServiceShutdown() error {
	if m.done != nil {
		<-m.done
	}
	return nil
}

// githubWaits ends bots' waits for GitHub while the app runs
// (ADR-0450 decision 22). It binds nothing to the page.
type githubWaits struct {
	waits *githubwait.Service
	// done closes when the sweeps have stopped.
	done chan struct{}
}

// ServiceStartup starts the sweeps, which ctx ends with the app.
func (w *githubWaits) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	w.done = make(chan struct{})
	go func() {
		defer close(w.done)
		w.waits.Run(ctx, place.ClockSleep, func(err error) { log.Print(err) })
	}()
	return nil
}

// closeWait is how long the app's closing waits for the sweep in hand,
// over the time a token's renewal may take.
const closeWait = 15 * time.Second

// ServiceShutdown waits for the sweep in hand.
func (w *githubWaits) ServiceShutdown() error {
	if w.done != nil {
		select {
		case <-w.done:
		case <-time.After(closeWait):
		}
	}
	return nil
}
