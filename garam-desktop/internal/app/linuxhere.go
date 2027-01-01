package app

import (
	"context"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// LinuxSeen is what this PC shows of garam's Linux (ADR-0477).
type LinuxSeen interface {
	// There says whether a holder of it runs.
	There() bool
	// Answers says whether its daemon answers, and is asked only while a
	// holder is there.
	Answers(ctx context.Context) bool
	// SetUp says whether one was set up on this PC and not removed.
	SetUp() bool
}

// linuxLook is how often what this PC shows of garam's Linux is looked
// at.
const linuxLook = time.Second

// LinuxHere follows whether this PC's bots are in garam's Linux: from the
// first answer of its daemon until the Linux is removed. One that stops
// or starts again is still here, as a daemon of Linux that is down is.
type LinuxHere struct {
	seen LinuxSeen
	// changed is told of each change, in order.
	changed func(here bool)

	mu   sync.Mutex
	here bool
	// turned is closed at the next change.
	turned chan struct{}
}

// NewLinuxHere returns one that tells changed.
func NewLinuxHere(seen LinuxSeen, changed func(here bool)) *LinuxHere {
	return &LinuxHere{seen: seen, changed: changed, turned: make(chan struct{})}
}

// Here says whether the bots of this PC are in garam's Linux now.
func (l *LinuxHere) Here() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.here
}

// Await returns once Here is here, or ctx ended, which it answers.
func (l *LinuxHere) Await(ctx context.Context, here bool) error {
	for {
		l.mu.Lock()
		is, turned := l.here, l.turned
		l.mu.Unlock()
		if is == here {
			return ctx.Err()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-turned:
		}
	}
}

// Look looks once.
func (l *LinuxHere) Look(ctx context.Context) {
	here := l.Here()
	switch {
	case !here && l.seen.There() && l.seen.Answers(ctx):
		here = true
	case here && !l.seen.There() && !l.seen.SetUp():
		here = false
	default:
		return
	}
	// Told before it is said to Await, so that who waits finds it done.
	l.changed(here)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.here = here
	close(l.turned)
	l.turned = make(chan struct{})
}

// Run looks until ctx ends.
func (l *LinuxHere) Run(ctx context.Context, sleep place.Sleep) {
	for ctx.Err() == nil {
		l.Look(ctx)
		if sleep(ctx, linuxLook) != nil {
			return
		}
	}
}
