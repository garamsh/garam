package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// participantList reads the hub's participants, which holds the names of
// the bots where their daemon is not reached. participant.Service is it.
type participantList interface {
	List(ctx context.Context) ([]participant.Participant, error)
}

// BotsLeft is a removal of every bot that left some.
type BotsLeft struct {
	// Bots are the names of the bots that are still here.
	Bots []string
	err  error
}

func (e *BotsLeft) Error() string {
	return fmt.Sprintf("bots are left (%s): %v", strings.Join(e.Bots, ", "), e.err)
}

func (e *BotsLeft) Unwrap() error { return e.err }

// Left are the names of the bots that are still here.
func (e *BotsLeft) Left() []string { return e.Bots }

// EveryBot is the bots of this PC, as removing all that garam's Linux has
// takes them. It is bound to no page.
type EveryBot struct {
	places     *PlaceService
	personal   *PersonalBotService
	registered registeredbot.Service
	known      participantList
}

// EveryBotOf is the bots that places, personal and registered keep.
func EveryBotOf(places *PlaceService, personal *PersonalBotService, registered registeredbot.Service, known participantList) EveryBot {
	return EveryBot{places: places, personal: personal, registered: registered, known: known}
}

// Reached says whether the daemon of the bots answers. It fails of one
// that answers and is of another release: that one runs its bots, and is
// not taken for gone.
func (e EveryBot) Reached(ctx context.Context) (bool, error) {
	err := e.places.client.Check(ctx)
	if errors.Is(err, place.ErrUnsupported) {
		return false, err
	}
	return err == nil, ctx.Err()
}

// RemoveAll deletes the person's bots, as the page deletes one, and takes
// an organization's off this PC (ADR-0477). A chat stays, archived, as a
// deleted bot's does. Where the daemon is not reached, what garam and the
// hub hold of the bots is removed, and the bots go with their disk: the
// caller has ended the Linux.
func (e EveryBot) RemoveAll(ctx context.Context, reached bool) error {
	names, err := e.names(ctx, reached)
	if err != nil {
		return err
	}
	var left []string
	var failed error
	for _, name := range names {
		if err := e.remove(ctx, name, reached); err != nil {
			left = append(left, name)
			failed = errors.Join(failed, err)
		}
	}
	// The organization's go after: a failure above leaves them running.
	if failed == nil {
		left, failed = e.registered.TakeDown(ctx, reached, func(ctx context.Context, bot string) error {
			return e.end(ctx, bot, reached)
		})
	}
	if failed != nil {
		return &BotsLeft{Bots: left, err: failed}
	}
	return nil
}

// theirs are the registrations with a bot that is on this PC.
func (e EveryBot) theirs(ctx context.Context) ([]registeredbot.Registration, error) {
	all, err := e.registered.List(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(slices.Clone(all), func(r registeredbot.Registration) bool { return r.Bot == "" || r.Gone }), nil
}

// Organizations is how many bots of organizations work on this PC, and
// would work no more.
func (e EveryBot) Organizations(ctx context.Context) (int, error) {
	theirs, err := e.theirs(ctx)
	return len(slices.DeleteFunc(theirs, func(r registeredbot.Registration) bool { return r.State == registeredbot.StateEnded })), err
}

// names are the bots that are the person's own.
func (e EveryBot) names(ctx context.Context, reached bool) ([]string, error) {
	if reached {
		return e.personal.personal.names(ctx)
	}
	registrations, err := e.registered.List(ctx)
	if err != nil {
		return nil, err
	}
	known, err := e.known.List(ctx)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, p := range known {
		if p.Kind != participant.KindBot || slices.ContainsFunc(registrations, func(r registeredbot.Registration) bool { return r.Bot == p.ID }) {
			continue
		}
		names = append(names, p.ID)
	}
	return names, nil
}

// end ends what the hub has of the bot name beside the bot itself: its
// chat, which is archived, and the secrets it was given.
func (e EveryBot) end(ctx context.Context, name string, reached bool) error {
	if e.places.chats != nil {
		if _, err := endFurtherChats(ctx, e.places.chats, name, false); err != nil {
			return err
		}
		archived := true
		if err := e.places.chats.SetChat(ctx, name, message.ChatChange{Archived: &archived}); err != nil {
			return err
		}
	}
	if e.places.secrets == nil {
		return nil
	}
	if !reached {
		// The gateway's copies go with the disk.
		return e.places.secrets.ForgetGrants(ctx, name)
	}
	return e.places.secrets.TakeAllBack(ctx, name)
}

func (e EveryBot) remove(ctx context.Context, name string, reached bool) error {
	if !reached {
		if err := e.end(ctx, name, reached); err != nil {
			return err
		}
		e.personal.forsaken(context.WithoutCancel(ctx), name)
		return nil
	}
	end := func(ctx context.Context) error { return e.end(ctx, name, reached) }
	if err := e.places.client.DeleteWithChat(ctx, name, end); err != nil {
		return err
	}
	e.personal.deleted(context.WithoutCancel(ctx), name)
	return nil
}
