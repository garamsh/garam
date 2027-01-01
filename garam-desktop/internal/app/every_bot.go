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
	// Bots are the names of the person's bots that are still here.
	Bots []string
	err  error
}

func (e *BotsLeft) Error() string {
	return fmt.Sprintf("bots are left (%s): %v", strings.Join(e.Bots, ", "), e.err)
}

func (e *BotsLeft) Unwrap() error { return e.err }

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

// RemoveAll deletes the person's bots, as the page deletes one, and takes
// an organization's off this PC (ADR-0477). A chat stays, archived, as a
// deleted bot's does. Where the daemon is not reached, what garam and the
// hub hold of the bots is removed, and the bots go with their disk.
func (e EveryBot) RemoveAll(ctx context.Context) error {
	reached := e.places.client.Check(ctx) == nil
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
		failed = e.registered.TakeDown(ctx, reached)
	}
	if failed != nil {
		return &BotsLeft{Bots: left, err: failed}
	}
	return nil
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

func (e EveryBot) remove(ctx context.Context, name string, reached bool) error {
	end := func(ctx context.Context) error {
		if e.places.chats != nil {
			archived := true
			if err := e.places.chats.SetChat(ctx, name, message.ChatChange{Archived: &archived}); err != nil {
				return err
			}
		}
		if e.places.secrets == nil {
			return nil
		}
		// The grant is taken back before the gateway is asked to drop its
		// copy, and a gateway that is not reached goes with the disk.
		err := e.places.secrets.TakeAllBack(ctx, name)
		if !reached && errors.Is(err, place.ErrUnreachable) {
			return nil
		}
		return err
	}
	if reached {
		if err := e.places.client.DeleteWithChat(ctx, name, end); err != nil {
			return err
		}
	} else if err := end(ctx); err != nil {
		return err
	}
	e.personal.deleted(context.WithoutCancel(ctx), name)
	return nil
}
