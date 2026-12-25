package main

import (
	"context"
	"log/slog"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// beginner is a service that works by itself from the app's start on.
type beginner interface {
	ServiceStartup(ctx context.Context, options application.ServiceOptions) error
}

// onceReady is a beginner that begins only once ready is closed, which
// is at the start of every version that was ready before
// (launched.Run.Ready). It binds nothing to the page.
type onceReady struct {
	service beginner
	ready   <-chan struct{}
	// begun is closed once the service has begun or never will, and
	// begins says which.
	begun  chan struct{}
	begins bool
}

func newOnceReady(ready <-chan struct{}, service beginner) *onceReady {
	return &onceReady{service: service, ready: ready}
}

// ServiceStartup implements application.ServiceStartup.
func (o *onceReady) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	o.begun = make(chan struct{})
	select {
	case <-o.ready:
		defer close(o.begun)
		o.begins = true
		return o.service.ServiceStartup(ctx, options)
	default:
	}
	go func() {
		defer close(o.begun)
		select {
		case <-ctx.Done():
			return
		case <-o.ready:
		}
		o.begins = true
		if err := o.service.ServiceStartup(ctx, options); err != nil {
			slog.Error("a part of the app did not start", "error", err)
		}
	}()
	return nil
}

// ServiceShutdown implements application.ServiceShutdown. Wails ends the
// context ServiceStartup was given before it calls this.
func (o *onceReady) ServiceShutdown() error {
	if o.begun == nil {
		return nil
	}
	<-o.begun
	if s, ok := o.service.(application.ServiceShutdown); ok && o.begins {
		return s.ServiceShutdown()
	}
	return nil
}
