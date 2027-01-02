package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// chatPlace is where the side Bots of further chats are held.
// place.Client is it.
type chatPlace interface {
	ThroughGateway(ctx context.Context, name string) (bool, error)
	DeclareChat(ctx context.Context, name, of string) error
}

// chatBots has a further chat of a bot run apart, in a side Bot of its
// own (ADR-0505). Only a bot of this PC that no organization registered
// and that runs in the host sandbox has one: every other bot's chats
// take turns as the bot.
type chatBots struct {
	standing func(ctx context.Context, bot string) (permission.Standing, error)
	// place is nil where the app has no daemon.
	place chatPlace
	// follow gives the side Bot what it holds of its bot's secrets, and
	// ready its tools. Both are made after the messages, which this is
	// given to, and before anything is delivered.
	follow func(ctx context.Context) error
	ready  func(ctx context.Context, side, bot string) error
}

// apart implements message.ChatBots.
func (c *chatBots) apart(ctx context.Context, side, bot string) (bool, error) {
	if c.place == nil || c.follow == nil {
		return false, nil
	}
	standing, err := c.standing(ctx, bot)
	if err != nil || standing != permission.StandingNone {
		return false, err
	}
	sandboxed, err := c.place.ThroughGateway(ctx, bot)
	if err == nil && sandboxed {
		err = c.place.DeclareChat(ctx, side, bot)
	}
	switch {
	case errors.Is(err, place.ErrUnsupported), errors.Is(err, place.ErrNotFound):
		return false, nil
	case errors.Is(err, place.ErrUnreachable), errors.Is(err, place.ErrNotAdmitted):
		return false, fmt.Errorf("%w: %w", message.ErrUnreachable, err)
	case err != nil:
		return false, fmt.Errorf("declare a chat of %s: %w", bot, err)
	case !sandboxed:
		return false, nil
	}
	if err := c.follow(ctx); err != nil {
		return false, fmt.Errorf("give a chat of %s its secrets: %w", bot, err)
	}
	// A list that cannot be put leaves the turn without the tools it
	// does not hold, as a bot's own turn is.
	if err := c.ready(ctx, side, bot); err != nil {
		slog.WarnContext(ctx, "the hub's tools were not put on a chat", "bot", bot, "error", err)
	}
	return true, nil
}
