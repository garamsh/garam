package remote

import "context"

// errand is a step of the person's that asks them something first, and
// which they may take back until what they confirmed is being done.
type errand struct {
	stop context.CancelFunc
	// doing says that it can no longer be taken back.
	doing bool
}

// errand begins a step that takeBack can take back. done ends it.
func (s *service) errand(ctx context.Context) (context.Context, *errand, func()) {
	ctx, stop := context.WithCancel(ctx)
	e := &errand{stop: stop}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.errands == nil {
		s.errands = map[*errand]struct{}{}
	}
	s.errands[e] = struct{}{}
	return ctx, e, func() {
		stop()
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.errands, e)
	}
}

// commit is the point from which e is carried through: it answers a
// context the person's leaving no longer ends, or an error where they
// took the step back first.
func (s *service) commit(ctx context.Context, e *errand) (context.Context, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return ctx, err
	}
	e.doing = true
	return context.WithoutCancel(ctx), nil
}

// takeBack takes back every step under way, or answers ErrSigning where
// one is past taking back.
func (s *service) takeBack() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for e := range s.errands {
		if e.doing {
			return ErrSigning
		}
	}
	for e := range s.errands {
		e.stop()
	}
	return nil
}
