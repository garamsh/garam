package daemon

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// hand is what the server has in hand, and whether it takes more. The
// app that follows this one at an update takes the calls after it
// (interface 12's CALL-11).
type hand struct {
	// polls is held while the daemon is asked for calls, and calls counts
	// the ones being answered.
	polls sync.Mutex
	calls sync.WaitGroup

	mu sync.Mutex
	// cut ends what the calls in hand still wait for.
	cut    context.Context
	cutAll context.CancelFunc
	// given is set while the tools are handed over, and closed as they
	// are taken back.
	given chan struct{}
}

func (h *hand) over() chan struct{} {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.given
}

// serves waits while the tools are handed over, and is false once ctx
// ends.
func (h *hand) serves(ctx context.Context) bool {
	if given := h.over(); given != nil {
		select {
		case <-given:
		case <-ctx.Done():
		}
	}
	return ctx.Err() == nil
}

// unlessCut answers a call, and as one that is made again later where
// the app could wait for it no longer. One that may have been done is
// not.
func (h *hand) unlessCut(ctx context.Context, call func(context.Context) bottool.Answer) bottool.Answer {
	h.mu.Lock()
	cut := h.cut
	h.mu.Unlock()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(cut, cancel)()
	a := call(ctx)
	if a.Failed && !a.Unknown && cut.Err() != nil {
		return bottool.Answer{Text: "garam is changing to a new version and stopped this call: make it again", Failed: true}
	}
	return a
}

// cutLimit is how long the calls that were cut may take to say so.
const cutLimit = 3 * time.Second

// HandOver takes no more calls, has the daemon keep new ones for the
// app that follows this one, and waits for those in hand. The ones
// still in hand after limit are cut, and answered as failed. A daemon
// that is not there or knows of no handover is told nothing.
func (s *Server) HandOver(ctx context.Context, limit time.Duration) error {
	s.hand.mu.Lock()
	if s.hand.given == nil {
		s.hand.given = make(chan struct{})
	}
	cutAll := s.hand.cutAll
	s.hand.mu.Unlock()
	// The first ends a poll that waits, and the second is for one that was
	// asked for just before it.
	if err := s.tell(ctx); err != nil {
		return err
	}
	s.hand.polls.Lock()
	err := s.tell(ctx)
	s.hand.polls.Unlock()
	if err != nil {
		return err
	}
	done := make(chan struct{})
	go func() {
		s.hand.calls.Wait()
		close(done)
	}()
	for _, wait := range []time.Duration{limit, cutLimit} {
		select {
		case <-done:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
			cutAll()
		}
	}
	return nil
}

func (s *Server) tell(ctx context.Context) error {
	err := s.client.HandOverToolCalls(ctx)
	if errors.Is(err, place.ErrUnsupported) || errors.Is(err, place.ErrUnreachable) || errors.Is(err, place.ErrNotAdmitted) {
		return nil
	}
	return err
}

// TakeBack goes on serving: no app follows this one after all.
func (s *Server) TakeBack() {
	s.hand.mu.Lock()
	defer s.hand.mu.Unlock()
	if s.hand.given != nil {
		close(s.hand.given)
		s.hand.given = nil
		s.hand.cut, s.hand.cutAll = context.WithCancel(context.Background())
	}
}
