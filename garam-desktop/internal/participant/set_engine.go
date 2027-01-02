package participant

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/garamsh/garam/garam-desktop/internal/engine"
	"github.com/garamsh/garam/lib/errorx"
)

// held runs f with the repository lock and releases it after.
func (s *service) held(ctx context.Context, f func() error) (err error) {
	unlock, err := s.repository.Lock(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	return f()
}

// bot answers the participant id, which must be a Bot.
func (s *service) bot(ctx context.Context, id string) (Participant, error) {
	p, err := s.repository.Get(ctx, id)
	if err != nil {
		return Participant{}, err
	}
	if p.Kind != KindBot {
		return Participant{}, ErrNotBot
	}
	return p, nil
}

// Rename implements Service.
func (s *service) Rename(ctx context.Context, id, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return ErrNoName
	}
	return s.held(ctx, func() error {
		if _, err := s.bot(ctx, id); err != nil {
			return err
		}
		return s.repository.SetName(ctx, id, name)
	})
}

// SetEngine has the daemon run the Bot on the engine first and keeps
// the choice after, so the hub never names an engine its Bot was not
// given. Where the keeping fails, asking again repeats the daemon's
// change, which changes nothing, and keeps it.
//
// The daemon's change waits for the Bot's current task, which can take
// minutes, so the repository lock is not held while it runs: a creation
// or a repair goes on meanwhile. The lock is taken to read the Bot and
// again to keep the choice, which reads the Bot once more. The Bot's
// turn is held throughout, so another change of the Bot reads it after
// this one has ended, and the hub and the daemon see changes in one
// order.
func (s *service) SetEngine(ctx context.Context, id, harness string) (Participant, error) {
	runsOn, err := engine.Lookup(harness)
	if err != nil {
		return Participant{}, err
	}
	end, err := s.turns.take(ctx, id)
	if err != nil {
		return Participant{}, err
	}
	defer end()
	var p Participant
	if err := s.held(ctx, func() (err error) {
		p, err = s.bot(ctx, id)
		return err
	}); err != nil {
		return Participant{}, err
	}
	if p.Harness == harness {
		return p, nil
	}
	was := p.Harness
	if err := s.bots.SetHarness(ctx, id, harness, runsOn.Hosts); err != nil {
		return Participant{}, err
	}
	if err := s.held(ctx, func() error {
		var err error
		if p, err = s.bot(ctx, id); err != nil {
			return err
		}
		if p.Harness != was && p.Harness != harness {
			return errorx.Wrap(ErrChanged, fmt.Sprintf("%s: engine %q, not %q", id, p.Harness, was))
		}
		if p.Harness == harness {
			return nil
		}
		if err := s.repository.SetHarness(ctx, id, harness); err != nil {
			return err
		}
		p.Harness = harness
		return nil
	}); err != nil {
		return Participant{}, err
	}
	return p, nil
}

// OffersModel implements Service.
func (s *service) OffersModel(ctx context.Context, id, model string) error {
	_, err := s.offering(ctx, id, model)
	return err
}

// offering answers the bot id where its engine offers model.
func (s *service) offering(ctx context.Context, id, model string) (Participant, error) {
	var p Participant
	err := s.held(ctx, func() error {
		var err error
		if p, err = s.bot(ctx, id); err != nil {
			return err
		}
		runsOn, err := engine.Lookup(p.Harness)
		if err != nil {
			return err
		}
		offered, err := s.offers(ctx, runsOn, model)
		if err != nil {
			return err
		}
		if !offered {
			return errorx.Wrap(engine.ErrUnknownModel,
				fmt.Sprintf("engine %q, model %q", p.Harness, model))
		}
		return nil
	})
	return p, err
}

// SetModel has the daemon run the Bot on model, which its engine must
// offer. The model lives in the Bot's declaration alone, so there is
// nothing for the hub to keep after. The repository lock is held to
// read the Bot and not while the daemon waits for its current task, and
// the daemon leaves a Bot already on model alone. The Bot's turn is
// held, so the engine model was checked against is the Bot's own once
// the change after it, a change of engine among them, has ended; the
// Bot is read again after the wait, and a change that no longer applies
// is ErrChanged.
func (s *service) SetModel(ctx context.Context, id, model string) (Participant, error) {
	end, err := s.turns.take(ctx, id)
	if err != nil {
		return Participant{}, err
	}
	defer end()
	p, err := s.offering(ctx, id, model)
	if err != nil {
		return Participant{}, err
	}
	if err := s.bots.SetModel(ctx, id, model); err != nil {
		return Participant{}, err
	}
	was := p.Harness
	if err := s.held(ctx, func() error {
		var err error
		if p, err = s.bot(ctx, id); err != nil {
			return err
		}
		if p.Harness != was {
			return errorx.Wrap(ErrChanged, fmt.Sprintf("%s: engine %q, not %q", id, p.Harness, was))
		}
		return nil
	}); err != nil {
		return Participant{}, err
	}
	return p, nil
}
