package main

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/internal/app"
)

// beginner is a service that works by itself from the app's start on.
type beginner interface {
	ServiceStartup(ctx context.Context, options application.ServiceOptions) error
}

// handsOver is a beginner that ends in another way where another app
// goes on with its work at once.
type handsOver interface{ HandOver() }

// background is what the app does by itself, each part a service that
// Wails starts.
type background struct {
	// ready is closed as the parts may begin: at the start of every
	// version that was ready before (launched.Run.Ready), and in the
	// place of another app once that one is gone.
	ready <-chan struct{}
	parts []*onceReady
}

func newBackground(ready <-chan struct{}) *background { return &background{ready: ready} }

// of is service as a part. It binds nothing to the page.
func (b *background) of(service beginner) application.Service {
	part := newOnceReady(b.ready, service)
	b.parts = append(b.parts, part)
	return app.Bound(part)
}

// handOver ends every part for the app that follows this one, and waits
// for them for no longer than limit.
func (b *background) handOver(limit time.Duration) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		var ending sync.WaitGroup
		for _, part := range b.parts {
			ending.Go(func() {
				if err := part.end(true); err != nil {
					slog.Error("a part of the app did not end", "error", err)
				}
			})
		}
		ending.Wait()
	}()
	select {
	case <-done:
	case <-time.After(limit):
		slog.Warn("a part of the app still ends as another app follows")
	}
}

// onceReady is a beginner that begins only once ready is closed.
type onceReady struct {
	service beginner
	ready   <-chan struct{}
	// begun is closed once the service has begun or never will, and
	// begins says which.
	begun  chan struct{}
	begins bool
	cancel context.CancelFunc
	// ended is the end, which comes once.
	ended sync.Once
}

func newOnceReady(ready <-chan struct{}, service beginner) *onceReady {
	return &onceReady{service: service, ready: ready}
}

// ServiceStartup implements application.ServiceStartup.
func (o *onceReady) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	ctx, o.cancel = context.WithCancel(ctx)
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

// ServiceShutdown implements application.ServiceShutdown.
func (o *onceReady) ServiceShutdown() error { return o.end(false) }

func (o *onceReady) end(follows bool) (err error) {
	if o.begun == nil {
		return nil
	}
	o.ended.Do(func() {
		o.cancel()
		<-o.begun
		if !o.begins {
			return
		}
		if s, ok := o.service.(handsOver); ok && follows {
			s.HandOver()
		} else if s, ok := o.service.(application.ServiceShutdown); ok {
			err = s.ServiceShutdown()
		}
	})
	return err
}
