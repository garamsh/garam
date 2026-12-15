package app

import (
	"context"
	"errors"
	"os"

	"github.com/garamsh/garam/garam-desktop/internal/hostedbot"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/lib/errorx"
)

// hostedHub is the hostedbot.Hub: the registered bots' hub, whose bots
// are made, tagged, contained and removed alike, and the place, which
// stops a hosted bot and starts it again with its memory.
type hostedHub struct {
	registeredHub
	daemon *place.Client
}

var _ hostedbot.Hub = hostedHub{}

var errNoDaemon = errorx.New(errorx.KindUnavailable, "the place's daemon is not running on this PC")

// Halt implements hostedbot.Hub.
func (h hostedHub) Halt(ctx context.Context, bot string) error {
	if h.daemon == nil {
		return errNoDaemon
	}
	_, err := h.daemon.Stop(ctx, bot, place.StopNow)
	return err
}

// Release implements hostedbot.Hub: the bot declares again the hosts it
// was made with, which Contain withheld.
func (h hostedHub) Release(ctx context.Context, bot string) error {
	if h.egress == nil {
		return nil
	}
	return h.egress.NarrowEgress(ctx, bot, nil)
}

// Run implements hostedbot.Hub.
func (h hostedHub) Run(ctx context.Context, bot string) error {
	if h.daemon == nil {
		return errNoDaemon
	}
	_, err := h.daemon.Start(ctx, bot)
	return err
}

// hostedCredentials is the hostedbot.Credentials in the keyring.
type hostedCredentials struct {
	values secret.Keyring
}

var _ hostedbot.Credentials = hostedCredentials{}

func (k hostedCredentials) keyring() (secret.Keyring, error) {
	if k.values == nil {
		return nil, errorx.New(errorx.KindUnavailable, "no keyring holds the hosted bot's credential")
	}
	return k.values, nil
}

// Set implements hostedbot.Credentials.
func (k hostedCredentials) Set(ctx context.Context, name, value string) error {
	ring, err := k.keyring()
	if err != nil {
		return err
	}
	return ring.Set(ctx, name, secret.Value(value))
}

// Get implements hostedbot.Credentials.
func (k hostedCredentials) Get(ctx context.Context, name string) (string, error) {
	ring, err := k.keyring()
	if err != nil {
		return "", err
	}
	v, err := ring.Get(ctx, name)
	if errors.Is(err, secret.ErrValueGone) {
		return "", errorx.Wrap(err, "the keyring lost the hosted bot's secret", errorx.KindNotFound)
	}
	return string(v), err
}

// Delete implements hostedbot.Credentials.
func (k hostedCredentials) Delete(ctx context.Context, name string) error {
	ring, err := k.keyring()
	if err != nil {
		return err
	}
	return ring.Delete(ctx, name)
}

// signedOutHosting is the hostedbot.Platform of a PC with no account:
// every call says to sign in.
type signedOutHosting struct{}

var _ hostedbot.Platform = signedOutHosting{}

func (signedOutHosting) Requests(context.Context) ([]hostedbot.Request, error) {
	return nil, errSignedOut
}
func (signedOutHosting) Approve(context.Context, string, hostedbot.Approval) (hostedbot.Approved, error) {
	return hostedbot.Approved{}, errSignedOut
}
func (signedOutHosting) Enroll(context.Context, string, string, string) (string, error) {
	return "", errSignedOut
}
func (signedOutHosting) SetIsolation(context.Context, string, string) error { return errSignedOut }
func (signedOutHosting) GiveBack(context.Context, string) error             { return errSignedOut }

// HostName is what the organization calls this PC: its host name, or a
// plain word where the system names none.
func HostName() string {
	name, err := os.Hostname()
	if err != nil || name == "" {
		return "PC"
	}
	return name
}

// orgBots answers whether a bot of this PC is an organization's: one
// registered with it, or one hosted for it (ADR-0315). A hosted bot
// stands as a registered one does, so every rule that keeps an
// organization's bot from the owner's own mail, workspace and bots
// holds for it unchanged.
type orgBots struct {
	registered registeredbot.Service
	hosted     hostedbot.Service
}

// Standing answers the organization bot belongs to and where it stands,
// in the registered bots' words: active while it is hosted or stopped,
// ended once given back.
func (o orgBots) Standing(ctx context.Context, bot string) (string, registeredbot.State, bool, error) {
	org, state, found, err := o.registered.Standing(ctx, bot)
	if err != nil || found || o.hosted == nil {
		return org, state, found, err
	}
	org, hosting, found, err := o.hosted.Standing(ctx, bot)
	if err != nil || !found {
		return "", "", false, err
	}
	if hosting == hostedbot.StateReturned {
		return org, registeredbot.StateEnded, true, nil
	}
	return org, registeredbot.StateActive, true, nil
}

// leaving ends, when this PC leaves an organization, its registered
// bots' registrations and gives back the bots it hosts for it.
type leaving struct {
	registered registeredbot.Service
	hosted     hostedbot.Service
}

// Leaving is the Registrations that ends both.
func Leaving(registered registeredbot.Service, hosted hostedbot.Service) Registrations {
	return leaving{registered: registered, hosted: hosted}
}

// Leave implements Registrations.
func (l leaving) Leave(ctx context.Context, organization string) error {
	return errors.Join(l.registered.Leave(ctx, organization), l.hosted.Leave(ctx, organization))
}

// HostedBotService is what the page does with the bots this PC hosts
// for organizations that asked the person to create them (ADR-0315).
type HostedBotService struct {
	hosted hostedbot.Service
}

// NewHostedBotService returns the service over hosted.
func NewHostedBotService(hosted hostedbot.Service) *HostedBotService {
	return &HostedBotService{hosted: hosted}
}

// List answers this PC's hosted bots, the ones given back included.
func (s *HostedBotService) List(ctx context.Context) ([]hostedbot.Hosting, error) {
	return s.hosted.List(ctx)
}

// Host hosts the bot of the accepted request on this PC.
func (s *HostedBotService) Host(ctx context.Context, request string) (hostedbot.Hosting, error) {
	return s.hosted.Host(ctx, request)
}

// Stop stops the hosted bot on this PC; the organization still sees
// this PC as its host.
func (s *HostedBotService) Stop(ctx context.Context, id string) (hostedbot.Hosting, error) {
	return s.hosted.Stop(ctx, id)
}

// Start runs a stopped hosted bot again.
func (s *HostedBotService) Start(ctx context.Context, id string) (hostedbot.Hosting, error) {
	return s.hosted.Start(ctx, id)
}

// Return gives the bot back to the organization, which keeps it with
// no host, and removes it from this PC.
func (s *HostedBotService) Return(ctx context.Context, id string) (hostedbot.Hosting, error) {
	return s.hosted.Return(ctx, id)
}
