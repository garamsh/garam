package automation

import (
	"context"
	"time"
)

// Request is a request from outside that waits at garam for an
// automation.
type Request struct {
	ID         string
	Automation string
	// ReceivedAt is when garam received it, on this PC's clock, which
	// is the one an automation's own times are of.
	ReceivedAt time.Time
	// Event is the event's name the sender gave, which nobody signed;
	// empty for none.
	Event string
	Body  string
	// Cut says more was sent than Body holds.
	Cut bool
}

// Hook is a webhook as garam holds it: where its requests are sent,
// and the GRN of the bot whose record it is.
type Hook struct {
	Address string
	Bot     string
}

// Webhooks is garam.sh as the webhooks of the person's automations use
// it, as the signed-in person. A garam without them is ErrUnserved.
type Webhooks interface {
	// SignedIn is an error where no one is signed in.
	SignedIn(ctx context.Context) error
	// Hooks answers the webhooks of the bots whose record at garam is
	// this PC's, by their automation's ID.
	Hooks(ctx context.Context) (map[string]Hook, error)
	// Put makes the webhook of the automation, or names another bot for
	// it; bot is the personal bot's GRN. secret is what a new one is
	// signed with, empty for one that was there.
	Put(ctx context.Context, automation, bot string) (address, secret string, err error)
	// ReplaceSecret answers a new secret, which drops what waits.
	ReplaceSecret(ctx context.Context, automation string) (string, error)
	// Delete removes the webhook; none is done.
	Delete(ctx context.Context, automation string) error
	// Requests answers the oldest request waiting at each webhook.
	Requests(ctx context.Context) ([]Request, error)
	// Take has garam drop the request's body.
	Take(ctx context.Context, id string) error
}
