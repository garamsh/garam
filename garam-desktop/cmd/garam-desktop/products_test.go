package main

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/internal/product"
)

// slowResume is products whose pass outlasts the app's context.
type slowResume struct {
	product.Service
	started  chan struct{}
	once     sync.Once
	finished atomic.Bool
}

func (r *slowResume) Resume(ctx context.Context) error {
	r.once.Do(func() { close(r.started) })
	<-ctx.Done()
	// A wake's outcome still being kept as the app quits.
	time.Sleep(50 * time.Millisecond)
	r.finished.Store(true)
	return ctx.Err()
}

func TestResumeShutdownWaitsForAPass(t *testing.T) {
	products := &slowResume{started: make(chan struct{})}
	r := &resume{products: products}
	ctx, quit := context.WithCancel(t.Context())
	if err := r.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	<-products.started
	quit()
	if err := r.ServiceShutdown(); err != nil {
		t.Fatal(err)
	}
	if !products.finished.Load() {
		t.Fatal("the shutdown returned while a pass still ran")
	}
}
