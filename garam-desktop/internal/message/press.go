package message

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"github.com/garamsh/garam/lib/errorx"
)

// HeldRequest is a message that waits for the owner's press to start a bot
// that runs with no sandbox (ADR-0451 decisions 13 and 15).
type HeldRequest struct {
	Ref    string `json:"ref"`
	Sender string `json:"sender"`
	// Text is the whole of what the bot is read out on the press.
	Text string `json:"text"`
	// Marked says that it began outside.
	Marked bool `json:"marked"`
	// Digest names Text, and the press gives it back.
	Digest string `json:"digest"`
	// Unfinished says that a press was spent on it and its turn did not end.
	Unfinished bool `json:"unfinished"`
}

// ErrRequestChanged is a press for another text than the request's.
var ErrRequestChanged = errorx.New(errorx.KindFailedPrecondition, "the request changed: read it again")

func digest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// holdForOwner keeps e for the owner where their press alone would start its
// bot, and says whether it did. A task's change and a wait are not held.
func (s *service) holdForOwner(ctx context.Context, e WakeEvent) (bool, error) {
	if e.Task || !e.Due.IsZero() || e.Pressed {
		return false, nil
	}
	e.Pressed = true
	_, may, err := s.mayWake(ctx, e, s.isolationOf)
	if err != nil || !may {
		return false, err
	}
	return true, s.repository.HoldRequest(ctx, e.Bot, e.Ref, e.Sender)
}

// holdWhatWaits keeps for the owner every letter that only their press
// would start, before anything wakes: also while its bot is busy, the stop
// switch is on or its wakes failed, as the bot reads that it waits.
func (s *service) holdWhatWaits(ctx context.Context) error {
	letters, err := s.repository.UnannouncedLetters(ctx)
	if err != nil {
		return err
	}
	var dropped []int64
	for _, e := range letters {
		m, may, err := s.mayWake(ctx, e, s.isolationOf)
		if errors.Is(err, ErrUnreachable) {
			continue
		}
		if err != nil {
			return err
		}
		if may && !e.Quiet && m.Depth <= WakeDepth {
			continue
		}
		held, err := s.holdForOwner(ctx, e)
		if errors.Is(err, ErrUnreachable) {
			continue
		}
		if err != nil {
			return err
		}
		// One beyond the depth that may wake stays, so that the owner is
		// told of the limit.
		if e.Quiet || held && !may {
			dropped = append(dropped, e.ID)
		}
	}
	return s.repository.DropWakeEvents(ctx, dropped)
}

// forgetPresses ends what is held and pressed for a bot that runs without
// isolation no more, so that none of it comes back if it does again.
func (s *service) forgetPresses(ctx context.Context) error {
	bots, err := s.repository.Pressable(ctx)
	if err != nil {
		return err
	}
	for _, bot := range bots {
		open, err := s.unsandboxed(ctx, bot)
		if errors.Is(err, ErrUnreachable) || open && err == nil {
			continue
		}
		if err != nil {
			return err
		}
		if err := s.repository.ForgetPresses(ctx, bot); err != nil {
			return err
		}
	}
	return nil
}

// HeldRequests implements Service.
func (s *service) HeldRequests(ctx context.Context, bot string) ([]HeldRequest, error) {
	held, err := s.repository.HeldRequests(ctx, bot)
	if err != nil {
		return nil, err
	}
	var out []HeldRequest
	for _, e := range held {
		m, may, err := s.mayWake(ctx, e, s.isolationOf)
		if err != nil {
			return nil, err
		}
		if may {
			out = append(out, HeldRequest{Ref: e.Ref, Sender: e.Sender, Text: m.Body, Marked: m.Marks.Outside(), Digest: digest(m.Body), Unfinished: e.Unfinished})
		}
	}
	return out, nil
}

// Start implements Service.
func (s *service) Start(ctx context.Context, bot, ref, seen string) error {
	s.deciding.Lock()
	defer s.deciding.Unlock()

	e, held, err := s.repository.HeldRequest(ctx, bot, ref)
	if err != nil {
		return err
	}
	if !held {
		return ErrUnknown
	}
	m, may, err := s.mayWake(ctx, e, s.isolationOf)
	if err != nil {
		return err
	}
	if !may {
		return ErrUnknown
	}
	if digest(m.Body) != seen {
		return ErrRequestChanged
	}
	return s.repository.PressRequest(ctx, bot, ref, seen, s.now())
}

// PressedFor implements Service.
func (s *service) PressedFor(ctx context.Context, bot, task, ref string) (bool, error) {
	running, err := s.inHand(ctx, bot, task, "read")
	if errors.Is(err, ErrNoTask) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	events, err := s.repository.EventsOf(ctx, running.Message.ID)
	if err != nil {
		return false, err
	}
	for _, e := range events {
		if !e.Pressed || e.Bot != bot || e.Ref != ref {
			continue
		}
		m, may, err := s.mayWake(ctx, e, s.isolationOf)
		if err != nil || !may {
			return false, err
		}
		seen, err := s.repository.PressedDigest(ctx, bot, ref)
		return seen == digest(m.Body), err
	}
	return false, nil
}
