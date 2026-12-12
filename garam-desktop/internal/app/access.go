package app

import (
	"context"
	"errors"

	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// NoticeEvent is the event the page shows a notice on: a personal bot
// opened a bot of an organization that is none of its own.
const NoticeEvent = "botaccess:notice"

// EndedEvent is the event the page shows that a registration ended on.
const EndedEvent = "registeredbot:ended"

// EndedNotice is what the page says of an ended registration: the bot is
// gone from this PC and what it built belongs to the organization.
type EndedNotice struct {
	Organization string `json:"organization"`
	Name         string `json:"name"`
}

// Notice is what the page says of such an open.
type Notice struct {
	// Actor is the personal bot, Bot the registered bot it opened and
	// Organization the organization that bot is registered with.
	Actor        string `json:"actor"`
	Bot          string `json:"bot"`
	Organization string `json:"organization"`
}

// Opens is what the app asks of the rule table before a chat or mail
// reaches another bot.
type Opens struct {
	Access botaccess.Service
	// Participants resolves a recipient, which may be a group.
	Participants participant.Service
	// Notify shows a notice on the screen; nil shows none.
	Notify func(Notice)
}

// open decides that actor opens target of recipient, where recipient is
// a bot other than actor. A person or the actor's own is not a bot's to
// open.
func (o Opens) open(ctx context.Context, actor, recipient string, target botaccess.Target) error {
	to, err := o.Participants.Resolve(ctx, recipient)
	switch {
	case errors.Is(err, participant.ErrUnknown):
		// A recipient that is none is the message service's to refuse.
		return nil
	case err != nil:
		// A lookup that failed is no answer: the open is refused rather
		// than let past the table.
		return err
	case to.Kind != participant.KindBot || to.ID == actor:
		return nil
	}
	opened, err := o.Access.Open(ctx, botaccess.Request{Actor: actor, Bot: to.ID, Target: target})
	if err != nil {
		return err
	}
	if opened.Notice != "" && o.Notify != nil {
		o.Notify(Notice{Actor: actor, Bot: to.ID, Organization: opened.Notice})
	}
	return nil
}

// Gated is the hub's messages with the rule table in front of every
// chat and mail that reaches another bot, from the owner, a personal bot
// or a registered bot, and of every hand-off wake (ADR-0258).
type Gated struct {
	message.Service
	Opens Opens
}

// Send implements message.Service. Mail is an open of the recipient's
// mailbox and a chat an open of its chat.
func (g Gated) Send(ctx context.Context, d message.Draft) (message.Message, error) {
	target := botaccess.TargetChat
	if d.Kind == message.KindMail {
		target = botaccess.TargetMailbox
	}
	if err := g.Opens.open(ctx, d.Sender, d.Recipient, target); err != nil {
		return message.Message{}, err
	}
	return g.Service.Send(ctx, d)
}

// Wake implements message.Service: a wake is a chat to the next owner.
func (g Gated) Wake(ctx context.Context, w message.Wake) (message.Woken, error) {
	actor := w.Actor
	if actor == "" {
		actor = participant.OwnerID
	}
	if err := g.Opens.open(ctx, actor, w.To, botaccess.TargetChat); err != nil {
		return "", err
	}
	return g.Service.Wake(ctx, w)
}
