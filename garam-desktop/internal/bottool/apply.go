package bottool

import (
	"context"
	"encoding/json"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

// ApplyForSeat is the tool that asks the owner to send an application
// for a new seat in an organization (ADR-0394 decision 5).
const ApplyForSeat = "apply_for_seat"

var applyTool = Tool{
	Name: ApplyForSeat,
	Description: "Ask the owner to apply for a seat in an organization they joined: a place there that a bot of theirs fills. " +
		"Nothing is sent now: the owner reads the instructions in their inbox and sends the application or lets it be, " +
		"and an administrator of the organization then decides it. Only the seat's name and instructions cross.",
	Schema: json.RawMessage(`{"type":"object","properties":{` +
		`"organization":{"type":"string","description":"The organization's id, one the owner joined"},` +
		`"instructions":{"type":"string","description":"What the seat's bot would be told; the SOUL of bot if none"},` +
		`"bot":{"type":"string","description":"The owner's bot the application is prepared from; you if none"},` +
		`"name":{"type":"string","description":"The seat's name; the bot's name if none"}},` +
		`"required":["organization"],"additionalProperties":false}`),
}

// Applications makes the owner's ask to send an application: it reads
// the bot's SOUL, and refuses an organization the owner did not join or
// a bot that is not the owner's own.
type Applications interface {
	Ask(ctx context.Context, caller, organization, bot, name, instructions string) (message.Ask, error)
}

// WithApplications serves apply_for_seat through a.
func WithApplications(a Applications) Option {
	return func(s *service) { s.applications = a }
}

type applicationArguments struct {
	Organization string `json:"organization"`
	Bot          string `json:"bot"`
	Name         string `json:"name"`
	Instructions string `json:"instructions"`
}

var errNoApplications = errorx.New(errorx.KindUnavailable, "this PC sends no application now")

// applyForSeat keeps the calling bot's ask that the owner send an application.
func (s *service) applyForSeat(ctx context.Context, c Call) (any, error) {
	var a applicationArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	if s.applications == nil {
		return nil, errNoApplications
	}
	if a.Bot == "" {
		a.Bot = c.Bot
	}
	if a.Name == "" {
		a.Name = a.Bot
	}
	asked, err := s.applications.Ask(ctx, c.Bot, a.Organization, a.Bot, a.Name, a.Instructions)
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": asked.ID, "note": "the owner has been asked; nothing is sent until they send it"}, nil
}
