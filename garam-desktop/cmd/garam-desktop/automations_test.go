package main

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/internal/automation"
)

// slowFire is automations whose firing outlasts the app's context.
type slowFire struct {
	automation.Service
	started  chan struct{}
	once     sync.Once
	finished atomic.Bool
}

func (f *slowFire) Fire(ctx context.Context) error {
	f.once.Do(func() { close(f.started) })
	<-ctx.Done()
	// A write to the database still under way as the app quits.
	time.Sleep(50 * time.Millisecond)
	f.finished.Store(true)
	return ctx.Err()
}

func (f *slowFire) Run(context.Context, func(error)) {}

// FireGitHub runs beside Fire and may run before or after the context
// ends.
func (f *slowFire) FireGitHub(context.Context) error { return nil }

func TestSchedulerShutdownWaitsForAFiring(t *testing.T) {
	fire := &slowFire{started: make(chan struct{})}
	s := &scheduler{automations: fire}
	ctx, quit := context.WithCancel(t.Context())
	if err := s.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	<-fire.started
	quit()
	if err := s.ServiceShutdown(); err != nil {
		t.Fatal(err)
	}
	if !fire.finished.Load() {
		t.Fatal("the shutdown returned while a firing still ran")
	}
}
