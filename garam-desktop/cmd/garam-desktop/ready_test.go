package main

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// works is a service that runs until its context ends.
type works struct{ began, ended atomic.Bool }

func (w *works) ServiceStartup(context.Context, application.ServiceOptions) error {
	w.began.Store(true)
	return nil
}

func (w *works) ServiceShutdown() error {
	w.ended.Store(true)
	return nil
}

func TestOnceReady_BeginsOnceTheAppIsReadyAndNotBefore(t *testing.T) {
	ready := make(chan struct{})
	w := &works{}
	o := newOnceReady(ready, w)
	if err := o.ServiceStartup(t.Context(), application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	if w.began.Load() {
		t.Fatal("it works before the app is ready")
	}
	close(ready)
	if err := o.ServiceShutdown(); err != nil {
		t.Fatal(err)
	}
	if !w.began.Load() || !w.ended.Load() {
		t.Fatal("it did not begin, or was not ended")
	}
}

func TestOnceReady_AnAppReadyFromTheStartBeginsWithIt(t *testing.T) {
	ready := make(chan struct{})
	close(ready)
	w := &works{}
	if err := newOnceReady(ready, w).ServiceStartup(t.Context(), application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	if !w.began.Load() {
		t.Fatal("it is not started by the app's start")
	}
}

func TestOnceReady_AnAppThatEndsBeforeItWasReadyEndsNothing(t *testing.T) {
	w := &works{}
	o := newOnceReady(make(chan struct{}), w)
	ctx, cancel := context.WithCancel(t.Context())
	if err := o.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	cancel()
	if err := o.ServiceShutdown(); err != nil {
		t.Fatal(err)
	}
	if w.began.Load() || w.ended.Load() {
		t.Fatal("it began, or was ended without")
	}
}
