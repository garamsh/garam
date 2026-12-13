package registeredbot

import (
	"context"
	"crypto/rand"
	"strings"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
)

// Organizations is the organizations this PC joined.
type Organizations interface {
	// IDs answers the identifiers of the joined organizations.
	IDs(ctx context.Context) ([]string, error)
}

// Service is what the app does with registered bots. A registered
// bot's SOUL is the only thing of its owner's bot the organization or
// its local bot ever holds.
type Service interface {
	// Request offers o to org. The registration waits as requested until
	// an administrator accepts the SOUL they read.
	Request(ctx context.Context, org string, o Offer) (Registration, error)
	// Invitations lists the invitations of every joined organization to
	// the signed-in person, keeping each as a registration of this PC.
	Invitations(ctx context.Context) ([]Registration, error)
	// Answer answers the invitation id with o, which becomes requested.
	Answer(ctx context.Context, id string, o Offer) (Registration, error)
	// List answers this PC's registrations, oldest first.
	List(ctx context.Context) ([]Registration, error)
	// Sync reads where each open registration stands. An accepted one
	// gets its local bot, its tag and its credential; an ended one is
	// unlinked.
	Sync(ctx context.Context) error
	// End ends the registration id with the organization and unlinks
	// its bot, which stays on this PC as it is with its memory.
	End(ctx context.Context, id string) error
	// Leave ends, on this PC alone, every registration with the
	// organization this PC left, through the same unlink as an end the
	// organization made (ADR-0251): the bot has no standing at once, its
	// tag and credential go, and the owner is told. The organization is
	// not asked, for this PC has left it. A registration already ended
	// stays so.
	Leave(ctx context.Context, organization string) error
	// Deliver is the carrier: the organization's mail to each active
	// registered bot's inbox, and the bot's replies back, with the bot's
	// own credential. A registration that fails does not stop the others.
	Deliver(ctx context.Context) error
	// Present is the heartbeat: it says to each organization that each
	// active registered bot is online while this PC runs it, with the
	// bot's own credential, so the organization's People shows the bot's
	// dot (ADR-0279). Nothing says offline when the PC closes: a report
	// holds 90 seconds and ages out. A registration that fails does not
	// stop the others.
	Present(ctx context.Context) error
	// Standing answers the organization bot is registered with and the
	// state of that registration, and whether the bot is one at all. An
	// ended registration is a standing: its bot is none of the owner's
	// personal bots.
	Standing(ctx context.Context, bot string) (organization string, state State, found bool, err error)
	// Active answers the active registration of bot, and whether bot
	// has one. An organization's rules bind a bot only through it (bot
	// ADR 0082).
	Active(ctx context.Context, bot string) (Registration, bool, error)
	// Acting answers the organization an active registered bot acts in
	// and the credential it presents there, which the platform checks
	// the bot's own permissions against (ADR-0275). A bot with no
	// active registration is ErrNotRegistered, one whose credential
	// this PC does not hold ErrNoCredential.
	Acting(ctx context.Context, bot string) (Acting, error)
	// Trace tells the organization of e, with the bot's credential.
	botaccess.Tracer
}

type service struct {
	repository    Repository
	platform      Platform
	credentials   Credentials
	hub           Hub
	organizations Organizations
	now           func() time.Time
}

// NewService returns the Service over its parts, which tells the time
// by now.
func NewService(
	repository Repository, platform Platform, credentials Credentials, hub Hub, organizations Organizations,
	now func() time.Time,
) Service {
	return &service{
		repository: repository, platform: platform, credentials: credentials, hub: hub,
		organizations: organizations, now: now,
	}
}

func validOffer(o Offer) (Offer, error) {
	o.Name, o.SOUL = strings.TrimSpace(o.Name), strings.TrimSpace(o.SOUL)
	if o.Name == "" || o.SOUL == "" {
		return Offer{}, ErrSOUL
	}
	return o, nil
}

func (s *service) List(ctx context.Context) ([]Registration, error) {
	return s.repository.List(ctx)
}

func (s *service) Standing(ctx context.Context, bot string) (string, State, bool, error) {
	r, ok, err := s.repository.ByBot(ctx, bot)
	if err != nil || !ok {
		return "", "", false, err
	}
	return r.Organization, r.State, true, nil
}

func (s *service) Active(ctx context.Context, bot string) (Registration, bool, error) {
	r, ok, err := s.repository.ByBot(ctx, bot)
	if err != nil || !ok || r.State != StateActive {
		return Registration{}, false, err
	}
	return r, true, nil
}

func (s *service) Acting(ctx context.Context, bot string) (Acting, error) {
	r, ok, err := s.Active(ctx, bot)
	if err != nil {
		return Acting{}, err
	}
	if !ok {
		return Acting{}, ErrNotRegistered
	}
	if !r.Credentialed {
		return Acting{}, ErrNoCredential
	}
	token, err := s.credentials.Get(ctx, r.ID)
	if err != nil {
		return Acting{}, err
	}
	return Acting{Organization: r.Organization, Slug: r.Slug, Token: token}, nil
}

// kept makes the registration of remote, which this PC keeps under
// org.
func (s *service) kept(org string, remote Remote, soul string) Registration {
	return Registration{
		ID: rand.Text(), Organization: org, Slug: remote.Slug, Name: remote.Name, State: remote.State,
		StartedBy: remote.StartedBy, SoulVersion: remote.SoulVersion, SOUL: soul, CreatedAt: s.now().UTC(),
	}
}
