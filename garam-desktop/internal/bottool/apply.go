package bottool

import (
	"context"
	"encoding/json"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

// ApplyToRegister is the tool that asks the owner to send an
// application registering one of their bots with an organization
// (ADR-0335).
const ApplyToRegister = "apply_to_register"

var applyTool = Tool{
	Name: ApplyToRegister,
	Description: "Ask the owner to apply to register one of their bots, you or another, with an organization they joined. " +
		"Nothing is sent now: the owner reads the bot's SOUL in their inbox and sends the application or lets it be, " +
		"and an administrator of the organization then accepts or declines it. Only the SOUL crosses.",
	Schema: json.RawMessage(`{"type":"object","properties":{` +
		`"organization":{"type":"string","description":"The organization's id, one the owner joined"},` +
		`"bot":{"type":"string","description":"The owner's bot to register; you if none"},` +
		`"name":{"type":"string","description":"What the organization would list it by; the bot's name if none"}},` +
		`"required":["organization"],"additionalProperties":false}`),
}

// Applications makes the owner's ask to send an application: it reads
// the bot's SOUL, and refuses an organization the owner did not join or
// a bot that is not the owner's own.
type Applications interface {
	Ask(ctx context.Context, caller, organization, bot, name string) (message.Ask, error)
}

// WithApplications serves apply_to_register through a.
func WithApplications(a Applications) Option {
	return func(s *service) { s.applications = a }
}

type applicationArguments struct {
	Organization string `json:"organization"`
	Bot          string `json:"bot"`
	Name         string `json:"name"`
}

var errNoApplications = errorx.New(errorx.KindUnavailable, "this PC sends no application now")

// applyToRegister keeps the calling bot's ask that the owner send an application.
func (s *service) applyToRegister(ctx context.Context, c Call) (any, error) {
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
	asked, err := s.applications.Ask(ctx, c.Bot, a.Organization, a.Bot, a.Name)
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": asked.ID, "note": "the owner has been asked; nothing is sent until they send it"}, nil
}
