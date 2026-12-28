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
}

// ErrRequestChanged is a press for another text than the request's.
var ErrRequestChanged = errorx.New(errorx.KindFailedPrecondition, "the request changed: read it again")

func digest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// holdForOwner keeps e for the owner where their press alone would start its bot.
// A task's change and a wait are not held.
func (s *service) holdForOwner(ctx context.Context, e WakeEvent) error {
	if e.Task || !e.Due.IsZero() || e.Pressed {
		return nil
	}
	e.Pressed = true
	_, may, err := s.mayWake(ctx, e)
	if err != nil || !may {
		return err
	}
	return s.repository.HoldRequest(ctx, e.Bot, e.Ref, e.Sender)
}

// HeldRequests implements Service.
func (s *service) HeldRequests(ctx context.Context, bot string) ([]HeldRequest, error) {
	held, err := s.repository.HeldRequests(ctx, bot)
	if err != nil {
		return nil, err
	}
	var out []HeldRequest
	for _, e := range held {
		m, may, err := s.mayWake(ctx, e)
		if err != nil {
			return nil, err
		}
		if may {
			out = append(out, HeldRequest{Ref: e.Ref, Sender: e.Sender, Text: m.Body, Marked: m.Marks.Outside(), Digest: digest(m.Body)})
		}
	}
	return out, nil
}

// Start implements Service.
func (s *service) Start(ctx context.Context, bot, ref, seen string) error {
	s.deciding.Lock()
	defer s.deciding.Unlock()

	requests, err := s.HeldRequests(ctx, bot)
	if err != nil {
		return err
	}
	for _, r := range requests {
		if r.Ref != ref {
			continue
		}
		if r.Digest != seen {
			return ErrRequestChanged
		}
		return s.repository.PressRequest(ctx, bot, ref, seen, s.now())
	}
	return ErrUnknown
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
		m, may, err := s.mayWake(ctx, e)
		if err != nil || !may {
			return false, err
		}
		seen, err := s.repository.PressedDigest(ctx, bot, ref)
		return seen == digest(m.Body), err
	}
	return false, nil
}
