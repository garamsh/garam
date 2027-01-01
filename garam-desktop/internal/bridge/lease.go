package bridge

import (
	"context"
	"log/slog"
	"net"
	"sync"
	"time"
)

// LeaseTime is how long what the PC gave this Linux stays with no app
// there, as long as on a Linux PC (ADR-0444): the one that ended may have
// been replaced, or have failed.
const LeaseTime = 2 * time.Minute

// Lease ends what holds what an app gave once no connection to it was
// there for as long as the lease. It ends it once: only a connection that
// came and went starts the time again, so that a PC which stays away, or
// one that just woke, ends nothing over and over. A new Lease runs at
// once, since the bridge before it may have ended with the app gone.
type Lease struct {
	ctx   context.Context
	after time.Duration
	end   func(context.Context) error
	log   *slog.Logger

	mu    sync.Mutex
	open  int
	timer *time.Timer
	// armed numbers the times, so that one that ran out as a connection
	// came ends nothing.
	armed int
}

// NewLease returns a Lease that has end called. It ends with ctx.
func NewLease(ctx context.Context, after time.Duration, end func(context.Context) error, log *slog.Logger) *Lease {
	l := &Lease{ctx: ctx, after: after, end: end, log: log}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.arm()
	context.AfterFunc(ctx, l.stop)
	return l
}

// Hold is target, whose connections hold the lease.
func (l *Lease) Hold(target Target) Target {
	return func(ctx context.Context, conn net.Conn) error {
		l.mu.Lock()
		l.open++
		l.armed++
		l.timer.Stop()
		l.mu.Unlock()
		defer func() {
			l.mu.Lock()
			defer l.mu.Unlock()
			if l.open--; l.open == 0 {
				l.arm()
			}
		}()
		return target(ctx, conn)
	}
}

// arm starts the time. mu is held.
func (l *Lease) arm() {
	l.armed++
	armed := l.armed
	l.timer = time.AfterFunc(l.after, func() { l.ran(armed) })
}

func (l *Lease) stop() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.armed++
	l.timer.Stop()
}

// ran ends what is held, where no connection came since the time was
// started. An end that failed is tried again: what was given is still
// there.
func (l *Lease) ran(armed int) {
	l.mu.Lock()
	current := armed == l.armed && l.ctx.Err() == nil
	l.mu.Unlock()
	if !current {
		return
	}
	l.log.Info("no app is there any more")
	err := l.end(l.ctx)
	if err == nil {
		return
	}
	l.log.Error("what the app gave is not ended", "error", err)
	l.mu.Lock()
	defer l.mu.Unlock()
	if armed == l.armed {
		l.arm()
	}
}
