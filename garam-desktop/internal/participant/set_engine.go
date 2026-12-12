package participant

import (
	"context"
	"errors"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/engine"
	"github.com/garamsh/garam/lib/errorx"
)

// SetEngine has the daemon run the Bot on the engine first and keeps
// the choice after, so the hub never names an engine its Bot was not
// given. Where the keeping fails, asking again repeats the daemon's
// change, which changes nothing, and keeps it.
func (s *service) SetEngine(ctx context.Context, id, harness string) (_ Participant, err error) {
	runsOn, err := engine.Lookup(harness)
	if err != nil {
		return Participant{}, err
	}
	unlock, err := s.repository.Lock(ctx)
	if err != nil {
		return Participant{}, err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	p, err := s.repository.Get(ctx, id)
	if err != nil {
		return Participant{}, err
	}
	if p.Kind != KindBot {
		return Participant{}, ErrNotBot
	}
	if p.Harness == harness {
		return p, nil
	}
	if err := s.bots.SetHarness(ctx, id, harness, runsOn.Hosts); err != nil {
		return Participant{}, err
	}
	if err := s.repository.SetHarness(ctx, id, harness); err != nil {
		return Participant{}, err
	}
	p.Harness = harness
	return p, nil
}

// SetModel has the daemon run the Bot on model, which its engine must
// offer. The model lives in the Bot's declaration alone, so there is
// nothing for the hub to keep after.
func (s *service) SetModel(ctx context.Context, id, model string) (_ Participant, err error) {
	unlock, err := s.repository.Lock(ctx)
	if err != nil {
		return Participant{}, err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	p, err := s.repository.Get(ctx, id)
	if err != nil {
		return Participant{}, err
	}
	if p.Kind != KindBot {
		return Participant{}, ErrNotBot
	}
	runsOn, err := engine.Lookup(p.Harness)
	if err != nil {
		return Participant{}, err
	}
	if !runsOn.HasModel(model) {
		return Participant{}, errorx.Wrap(engine.ErrUnknownModel,
			fmt.Sprintf("engine %q, model %q", p.Harness, model))
	}
	if err := s.bots.SetModel(ctx, id, model); err != nil {
		return Participant{}, err
	}
	return p, nil
}
