package message

import (
	"context"
	"fmt"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

// Asker is a bot that the owner lets ask a bot that runs with no sandbox
// (ADR-0451 decision 13).
type Asker struct {
	Bot string `json:"bot"`
	// ByItself has its requests start with no press of the owner's.
	ByItself bool `json:"byItself"`
}

// ErrAsker is an asker that is not another of the owner's bots.
var ErrAsker = errorx.New(errorx.KindInvalidArgument, "choose another of your bots")

// Askers implements Service.
func (s *service) Askers(ctx context.Context, bot string) ([]Asker, error) {
	return s.repository.Askers(ctx, bot)
}

// SetAsker implements Service.
func (s *service) SetAsker(ctx context.Context, bot string, asker Asker) error {
	if bot == asker.Bot {
		return ErrAsker
	}
	for _, id := range []string{bot, asker.Bot} {
		p, err := s.participants.Resolve(ctx, id)
		if err != nil {
			return errorx.Wrap(err, fmt.Sprintf("find the bot %q", id))
		}
		// A group's ID resolves to its lead, which is not who was named.
		if p.ID != id || p.Kind != participant.KindBot {
			return ErrAsker
		}
	}
	return s.repository.SetAsker(ctx, bot, asker)
}

// RemoveAsker implements Service.
func (s *service) RemoveAsker(ctx context.Context, bot, asker string) error {
	return s.repository.RemoveAsker(ctx, bot, asker)
}

// AskersOf implements Service.
func (s *service) AskersOf(ctx context.Context, bot, ref string) ([]string, error) {
	started, err := s.repository.RequestStarted(ctx, bot, ref)
	if err != nil || !started {
		return nil, err
	}
	askers, err := s.repository.Askers(ctx, bot)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(askers))
	for i, a := range askers {
		ids[i] = a.Bot
	}
	return ids, nil
}

// unsandboxed says whether bot is one of the owner's that runs with no
// sandbox: what the owner and itself set going wakes it, and of the other
// bots none but those chosen for it.
func (s *service) unsandboxed(ctx context.Context, bot string) (bool, error) {
	isolated, err := s.waking(ctx, bot)
	if err != nil || isolated {
		return false, err
	}
	return s.wakesItself(ctx, bot)
}

// startsByItself says whether the owner lets what asker sends start bot
// with no press.
func (s *service) startsByItself(ctx context.Context, bot, asker string) (bool, error) {
	askers, err := s.repository.Askers(ctx, bot)
	if err != nil {
		return false, err
	}
	return slices.Contains(askers, Asker{Bot: asker, ByItself: true}), nil
}
