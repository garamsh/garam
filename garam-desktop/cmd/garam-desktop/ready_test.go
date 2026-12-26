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

// carries is a service that another app goes on with.
type carries struct {
	works
	handed atomic.Bool
	hangs  chan struct{}
}

func (c *carries) HandOver() {
	c.handed.Store(true)
	if c.hangs != nil {
		<-c.hangs
	}
}

func TestBackground_HandsOverEachPartOnceAndWaitsForNoneTooLong(t *testing.T) {
	ready := make(chan struct{})
	close(ready)
	b := newBackground(ready)
	w, c, stuck := &works{}, &carries{}, &carries{hangs: make(chan struct{})}
	for _, s := range []beginner{w, c, stuck} {
		b.of(s)
	}
	for _, part := range b.parts {
		if err := part.ServiceStartup(t.Context(), application.ServiceOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	b.handOver(100 * time.Millisecond)
	if !w.ended.Load() || !c.handed.Load() || c.ended.Load() {
		t.Fatal("a part was not ended in its way")
	}
	close(stuck.hangs)
	w.ended.Store(false)
	for _, part := range b.parts {
		if err := part.ServiceShutdown(); err != nil {
			t.Fatal(err)
		}
	}
	if w.ended.Load() || c.ended.Load() {
		t.Fatal("a part was ended twice")
	}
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
