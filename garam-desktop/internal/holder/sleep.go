package holder

import (
	"context"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

// sleepLimit is how long the PC waits for the Linux before it sleeps. macOS
// waits 30 seconds for a program and sleeps then. It is a variable for the
// tests.
var sleepLimit = 5 * time.Second

// sleeper has the Linux hold no addresses of a PC that sleeps, over
// whichever bridge there is.
type sleeper struct {
	mu     sync.Mutex
	asleep bool
	b      *bridge.Bridge
}

// joined takes b for the one before it, before b tells anything.
func (s *sleeper) joined(ctx context.Context, b *bridge.Bridge) error {
	s.mu.Lock()
	s.b = b
	asleep := s.asleep
	s.mu.Unlock()
	if !asleep {
		return nil
	}
	return s.pause(ctx, b)
}

// sleeps returns once the Linux holds none, or did not say so in time.
func (s *sleeper) sleeps(ctx context.Context) error {
	s.mu.Lock()
	s.asleep = true
	b := s.b
	s.mu.Unlock()
	if b == nil {
		return nil
	}
	return s.pause(ctx, b)
}

func (s *sleeper) woke() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asleep = false
	if s.b != nil {
		s.b.Resume()
	}
}

// pause returns at the limit also where the Linux reads nothing, which holds
// a write of the bridge for longer.
func (s *sleeper) pause(ctx context.Context, b *bridge.Bridge) error {
	ctx, cancel := context.WithTimeout(ctx, sleepLimit)
	paused := make(chan error, 1)
	go func() {
		defer cancel()
		err := b.Pause(ctx)
		s.mu.Lock()
		defer s.mu.Unlock()
		if !s.asleep { // the PC woke before it was paused
			b.Resume()
		}
		paused <- err
	}()
	select {
	case err := <-paused:
		return err
	case <-ctx.Done():
	}
	select {
	case err := <-paused:
		return err
	default:
		return ctx.Err()
	}
}
