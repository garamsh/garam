package registeredbot

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
)

// Platform is garam.sh as the registered bots use it: the owner's
// session for the handshake and the bot's credential for its mail and
// its access trace.
type Platform interface {
	// Identity answers the signed-in person's GRN.
	Identity(ctx context.Context) (string, error)
	// Request offers a bot to org, which waits for an administrator.
	Request(ctx context.Context, org string, o Offer) (Remote, error)
	// Registrations lists org's registrations the signed-in person may
	// read, in every state.
	Registrations(ctx context.Context, org string) ([]Remote, error)
	// Get reads one registration with its SOUL.
	Get(ctx context.Context, org, slug string) (Remote, error)
	// Answer answers an invitation with an offer.
	Answer(ctx context.Context, org, slug string, o Offer) (Remote, error)
	// End ends the registration.
	End(ctx context.Context, org, slug string) error
	// SetIsolation tells the organization how the bot is isolated on
	// this PC now, isolated or on_this_pc.
	SetIsolation(ctx context.Context, org, slug, isolation string) error
	// Issue collects the bot's credential, which is answered once.
	Issue(ctx context.Context, org, slug string) (string, error)
	// Mail lists the mail waiting for the bot, as the bot.
	Mail(ctx context.Context, org, slug, token string) ([]Mail, error)
	// Take takes the mail so that it is not listed again.
	Take(ctx context.Context, org, slug, token, mail string) error
	// Reply answers the mail.
	Reply(ctx context.Context, org, slug, token, mail, body string) error
	// Present tells the organization that the bot is here, as status,
	// online or away, with the bot's own credential.
	Present(ctx context.Context, org, slug, token, status string) error
	// Access tells the organization of an open of the bot.
	Access(ctx context.Context, org, slug, token string, e botaccess.Entry) error
}
