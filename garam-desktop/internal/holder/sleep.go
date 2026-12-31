package holder

import (
	"context"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

// sleepLimit is how long the PC waits for the Linux before it sleeps. macOS
// waits 30 seconds for a program and sleeps then.
const sleepLimit = 5 * time.Second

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
	defer s.mu.Unlock()
	s.b = b
	if !s.asleep {
		return nil
	}
	return pause(ctx, b)
}

// sleeps returns once the Linux holds none, or did not say so in time.
func (s *sleeper) sleeps(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asleep = true
	if s.b == nil {
		return nil
	}
	return pause(ctx, s.b)
}

func (s *sleeper) woke() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asleep = false
	if s.b != nil {
		s.b.Resume()
	}
}

func pause(ctx context.Context, b *bridge.Bridge) error {
	ctx, cancel := context.WithTimeout(ctx, sleepLimit)
	defer cancel()
	return b.Pause(ctx)
}
