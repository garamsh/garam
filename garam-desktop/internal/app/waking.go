package app

import (
	"context"
	"errors"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

// Why the owner's other bots cannot wake a bot (ADR-0450 decisions 6
// and 8), empty for one they can.
const (
	WakeRegistered  = "registered"
	WakeNotIsolated = "notIsolated"
)

// errWakeIsolationUnknown is a bot whose isolation cannot be told now. It
// is no answer, so what waits to wake the bot stays.
var errWakeIsolationUnknown = errorx.Wrap(message.ErrUnreachable, "whether the bot is isolated is not known")

// WakeBarrier answers why bot can neither wake nor be woken.
type WakeBarrier func(ctx context.Context, bot string) (string, error)

// BotWaking is what a bot's settings show of waking by message: why it
// cannot be woken, and where it can, whether the owner's other bots do.
type BotWaking struct {
	Barrier string `json:"barrier"`
	On      bool   `json:"on"`
}

// WakingService is the owner's switch over who wakes a bot, which no
// tool of a bot reaches.
type WakingService struct {
	messages message.Service
	barrier  WakeBarrier
}

// NewWakingService returns the service over messages.
func NewWakingService(messages message.Service, barrier WakeBarrier) *WakingService {
	return &WakingService{messages: messages, barrier: barrier}
}

// Waking answers what bot's settings show.
func (s *WakingService) Waking(ctx context.Context, bot string) (BotWaking, error) {
	barrier, err := s.barrier(ctx, bot)
	// The settings offer no switch over what cannot be told.
	if errors.Is(err, errWakeIsolationUnknown) {
		return BotWaking{Barrier: WakeNotIsolated}, nil
	}
	if err != nil || barrier != "" {
		return BotWaking{Barrier: barrier}, err
	}
	on, err := s.messages.WakesFromBots(ctx, bot)
	return BotWaking{On: on}, err
}

// SetWaking has the owner's other bots wake bot, or not.
func (s *WakingService) SetWaking(ctx context.Context, bot string, on bool) error {
	return s.messages.SetWakesFromBots(ctx, bot, on)
}
