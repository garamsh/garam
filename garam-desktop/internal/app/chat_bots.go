package app

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// chatPlace is where the side Bots of further chats are held.
// place.Client is it.
type chatPlace interface {
	ThroughGateway(ctx context.Context, name string) (bool, error)
	DeclareChat(ctx context.Context, name, of string) error
	Start(ctx context.Context, name string) (place.Bot, error)
	SidesOf(ctx context.Context, bot string) ([]place.Side, error)
	DeleteSide(ctx context.Context, name string) error
	RestSide(ctx context.Context, name string) (bool, error)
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
	// bots are the bots of this PC, and rows the side Bots the hub holds
	// a chat for, by bot.
	bots func(ctx context.Context) ([]string, error)
	rows func(ctx context.Context) (map[string][]string, error)
}

// apart implements message.ChatBots.
func (c *chatBots) apart(ctx context.Context, side, bot string) (bool, error) {
	if c.place == nil || c.follow == nil {
		return false, nil
	}
	sandboxed, err := c.runsApart(ctx, bot)
	if err == nil && sandboxed {
		err = c.place.DeclareChat(ctx, side, bot)
	}
	switch {
	case errors.Is(err, place.ErrUnsupported), errors.Is(err, place.ErrNotFound):
		return false, nil
	case err != nil:
		return false, fromDaemon(fmt.Errorf("declare a chat of %s: %w", bot, err))
	case !sandboxed:
		return false, nil
	}
	err = c.follow(ctx)
	if errors.Is(err, secret.ErrKeyringLocked) {
		return false, fmt.Errorf("%w: %w", message.ErrKeysUnread, err)
	}
	if err != nil {
		return false, fmt.Errorf("give a chat of %s its secrets: %w", bot, err)
	}
	// A new side Bot has no list of tools from before, so a turn waits
	// for one that was put.
	if err := c.ready(ctx, side, bot); err != nil {
		return false, fromDaemon(fmt.Errorf("put the hub's tools on a chat of %s: %w", bot, err))
	}
	// Only the app stops a side Bot, as it writes one anew, and a stop of
	// the bot itself holds its side Bots whatever is asked of them
	// (STOP-12).
	if _, err := c.place.Start(ctx, side); err != nil {
		return false, fromDaemon(fmt.Errorf("start a chat of %s: %w", bot, err))
	}
	return true, nil
}

// fromDaemon is err, said as the hub's where the daemon was not reached.
func fromDaemon(err error) error {
	if errors.Is(err, place.ErrUnreachable) || errors.Is(err, place.ErrNotAdmitted) {
		return fmt.Errorf("%w: %w", message.ErrUnreachable, err)
	}
	return err
}

// runsApart reports whether bot's further chats run apart.
func (c *chatBots) runsApart(ctx context.Context, bot string) (bool, error) {
	standing, err := c.standing(ctx, bot)
	if err != nil || standing != permission.StandingNone {
		return false, err
	}
	return c.place.ThroughGateway(ctx, bot)
}

// sides answers the side Bots that are given what their bots hold: those
// of the bots whose chats run apart. Where the daemon cannot say, a bot's
// stay.
func (c *chatBots) sides(ctx context.Context) (map[string][]string, error) {
	all, err := c.rows(ctx)
	if err != nil || c.place == nil {
		return all, err
	}
	for bot := range all {
		standing, err := c.standing(ctx, bot)
		if err != nil {
			return nil, err
		}
		apart, err := c.place.ThroughGateway(ctx, bot)
		if standing != permission.StandingNone || errors.Is(err, place.ErrNotFound) || err == nil && !apart {
			delete(all, bot)
		}
	}
	return all, nil
}

// rest stops the side Bot of a chat that rests. It implements
// message.ChatRest.
func (c *chatBots) rest(ctx context.Context, side string) (bool, error) {
	if c.place == nil {
		return true, nil
	}
	rested, err := c.place.RestSide(ctx, side)
	return rested, fromDaemon(err)
}

// gone removes the side Bot of a deleted chat, and takes back what it was
// given. It implements message.ChatGone.
func (c *chatBots) gone(ctx context.Context, side string) error {
	if c.place == nil || c.follow == nil {
		return nil
	}
	return errors.Join(c.place.DeleteSide(ctx, side), c.follow(ctx))
}

// sweep removes the side Bots of chats the hub no longer holds, which an
// app that ended while it deleted one left. It implements
// message.ChatSweep.
func (c *chatBots) sweep(ctx context.Context) error {
	if c.place == nil || c.rows == nil {
		return nil
	}
	bots, err := c.bots(ctx)
	if err != nil {
		return err
	}
	var held []place.Side
	for _, bot := range bots {
		sides, err := c.place.SidesOf(ctx, bot)
		if errors.Is(err, place.ErrUnsupported) {
			return nil
		}
		if err != nil {
			return fromDaemon(err)
		}
		held = append(held, sides...)
	}
	// Read after the daemon's, so that a chat begun meanwhile has its row.
	rows, err := c.rows(ctx)
	if err != nil {
		return err
	}
	for _, side := range held {
		if side.Kind == place.SideChat && !slices.Contains(rows[side.Of], side.Name) {
			if err := c.gone(ctx, side.Name); err != nil {
				return fromDaemon(err)
			}
		}
	}
	return nil
}
