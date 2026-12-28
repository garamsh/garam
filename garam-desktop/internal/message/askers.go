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

// Started is a request of an asker's that was started: the message, or
// the page of the task, by its ID.
type Started struct {
	Ref, Asker string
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
	// Under the lock a request is held under, so that none of the asker's is
	// held after it is taken off.
	s.deciding.Lock()
	defer s.deciding.Unlock()
	return s.repository.RemoveAsker(ctx, bot, asker)
}

// AskersOf implements Service.
func (s *service) AskersOf(ctx context.Context, bot, ref string) ([]string, error) {
	started, err := s.repository.StartedBy(ctx, bot, ref)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, id := range started {
		// One an organization has registered since asks no more.
		may, err := s.wakesItself(ctx, id)
		if err != nil {
			return nil, err
		}
		if may {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// start keeps what the events of a wake that goes to bot now asked for as
// started by their senders, where bot runs with no sandbox. The store
// keeps it only of a sender whose requests start by themselves now.
func (s *service) start(ctx context.Context, bot string, events []WakeEvent) error {
	open, err := s.unsandboxed(ctx, bot)
	if err != nil || !open {
		return err
	}
	var starts []Started
	for _, e := range events {
		// A pressed request is read in the turn it started and no other.
		if e.Due.IsZero() && !e.Pressed {
			starts = append(starts, Started{Ref: e.Ref, Asker: e.Sender})
		}
	}
	return s.repository.StartRequests(ctx, bot, starts)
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

// chosen says whether the owner lets e start its bot: its sender is on
// the list, and starts by itself where the owner did not press.
func (s *service) chosen(ctx context.Context, e WakeEvent) (bool, error) {
	askers, err := s.repository.Askers(ctx, e.Bot)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(askers, func(a Asker) bool {
		return a.Bot == e.Sender && (a.ByItself || e.Pressed)
	}), nil
}
