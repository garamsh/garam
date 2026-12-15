package app

import (
	"context"
	"errors"
	"log/slog"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/organization"
	"github.com/garamsh/garam/garam-desktop/internal/orgpolicy"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/lib/errorx"
)

// RegisteredBotRole is the role a registered bot is made with.
const RegisteredBotRole = "registered bot"

// registeredHub is the registeredbot.Hub over the hub's participants,
// organizations and messages.
type registeredHub struct {
	participants  participant.Service
	organizations organization.Service
	messages      message.Service
	// isolation says how a bot working in a kind is isolated; nil says
	// on_this_pc.
	isolation func(ctx context.Context, kind participant.WorkspaceKind) string
	// ended shows the owner that a registration ended; nil shows none.
	ended func(EndedNotice)
	// egress is the place the bot's declared egress is narrowed in; nil
	// narrows none.
	egress EgressPlace
	// offered holds the automations a received message is offered to,
	// made after the hub; nil offers it to none.
	offered *receivedOffer
}

// receivedOffer is where a message a bot received is offered to the
// owner's automations (ADR-0320, ADR-0321).
type receivedOffer struct {
	automations automation.Service
}

var _ registeredbot.Hub = registeredHub{}

// CreateBot implements registeredbot.Hub: a bot of its own, whose only
// seed is the SOUL; it takes the PC's defaults for engine and workspace
// and none of the owner's bot's settings.
func (h registeredHub) CreateBot(ctx context.Context, name, soul, kind string) (string, error) {
	bot, err := h.participants.CreateBot(ctx, participant.NewBot{
		Name: name, Role: RegisteredBotRole, SOUL: soul, WorkspaceKind: participant.WorkspaceKind(kind),
	})
	if err != nil {
		return "", err
	}
	return bot.ID, nil
}

// Remove implements registeredbot.Hub: the bot stops at once and is
// deleted, so an ended bot can run nothing.
func (h registeredHub) Remove(ctx context.Context, bot string) error {
	return h.participants.Retire(ctx, bot)
}

// Isolation implements registeredbot.Hub: where the bot works, which is
// the PC's default where it names none.
func (h registeredHub) Isolation(ctx context.Context, bot string) (string, error) {
	if h.isolation == nil {
		return "on_this_pc", nil
	}
	all, err := h.participants.List(ctx)
	if err != nil {
		return "", err
	}
	for _, p := range all {
		if p.ID != bot {
			continue
		}
		kind := p.WorkspaceKind
		if kind == "" {
			if kind, err = h.participants.WorkspaceDefault(ctx); err != nil {
				return "", err
			}
		}
		return h.isolation(ctx, kind), nil
	}
	return "", participant.ErrUnknown
}

// Ended implements registeredbot.Hub.
func (h registeredHub) Ended(_ context.Context, org, name string) {
	if h.ended != nil {
		h.ended(EndedNotice{Organization: org, Name: name})
	}
}

// Tag implements registeredbot.Hub.
func (h registeredHub) Tag(ctx context.Context, org, bot string) error {
	joined, err := h.joined(ctx, org)
	if err != nil {
		return err
	}
	if slices.Contains(joined.Registered, bot) {
		return nil
	}
	_, err = h.organizations.SetRegistered(ctx, org, append(slices.Clone(joined.Registered), bot))
	return err
}

// Contain implements registeredbot.Hub.
func (h registeredHub) Contain(ctx context.Context, bot string) error {
	if h.egress == nil {
		return nil
	}
	return containEgress(ctx, h.egress, bot)
}

// Untag implements registeredbot.Hub.
func (h registeredHub) Untag(ctx context.Context, org, bot string) error {
	if _, err := h.joined(ctx, org); err != nil {
		if errors.Is(err, organization.ErrUnknown) {
			// This PC left the organization already: nothing is tagged.
			return nil
		}
		return err
	}
	_, err := h.organizations.EndRegistration(ctx, org, bot)
	return err
}

func (h registeredHub) joined(ctx context.Context, org string) (organization.Joined, error) {
	overview, err := h.organizations.Overview(ctx)
	if err != nil {
		return organization.Joined{}, err
	}
	for _, j := range overview.Joined {
		if j.ID == org {
			return j, nil
		}
	}
	return organization.Joined{}, organization.ErrUnknown
}

// correspondentID is the participant standing for an organization's
// members, which a registered bot's mail is from and its replies are
// to.
func correspondentID(org string) string { return "org:" + org }

// Correspondent implements registeredbot.Hub.
func (h registeredHub) Correspondent(ctx context.Context, org string) (string, error) {
	id := correspondentID(org)
	return id, h.participants.EnsureCorrespondent(ctx, id, org)
}

// Receive implements registeredbot.Hub. The message kept is offered to
// the automations of its bot; one that fails to fire records why in its
// own status, and the message stays kept, so the mail is not carried
// twice.
func (h registeredHub) Receive(ctx context.Context, bot, from, body, standing string) (message.Message, error) {
	m, err := h.messages.Receive(ctx, bot, from, body, standing)
	if err != nil || h.offered == nil || h.offered.automations == nil {
		return m, err
	}
	if err := h.offered.automations.Received(ctx, m); err != nil {
		slog.WarnContext(ctx, "an automation did not fire on a message its bot received", "bot", bot, "error", err)
	}
	return m, nil
}

// Replies implements registeredbot.Hub.
func (h registeredHub) Replies(ctx context.Context, from string) ([]message.Message, error) {
	mail, err := h.messages.Inbox(ctx, from)
	if err != nil {
		return nil, err
	}
	all := make([]message.Message, len(mail))
	for i, m := range mail {
		all[i] = m.Message
	}
	return all, nil
}

// keyringCredentials is the registeredbot.Credentials in the keyring.
type keyringCredentials struct {
	values secret.Keyring
}

var _ registeredbot.Credentials = keyringCredentials{}

func (k keyringCredentials) ref(registration string) string { return "registered-bot/" + registration }

func (k keyringCredentials) keyring() (secret.Keyring, error) {
	if k.values == nil {
		return nil, errorx.New(errorx.KindUnavailable, "no keyring holds the registered bot's credential")
	}
	return k.values, nil
}

// Set implements registeredbot.Credentials.
func (k keyringCredentials) Set(ctx context.Context, registration, token string) error {
	ring, err := k.keyring()
	if err != nil {
		return err
	}
	return ring.Set(ctx, k.ref(registration), secret.Value(token))
}

// Get implements registeredbot.Credentials.
func (k keyringCredentials) Get(ctx context.Context, registration string) (string, error) {
	ring, err := k.keyring()
	if err != nil {
		return "", err
	}
	v, err := ring.Get(ctx, k.ref(registration))
	if errors.Is(err, secret.ErrValueGone) {
		return "", registeredbot.ErrNoCredential
	}
	return string(v), err
}

// Delete implements registeredbot.Credentials.
func (k keyringCredentials) Delete(ctx context.Context, registration string) error {
	ring, err := k.keyring()
	if err != nil {
		return err
	}
	return ring.Delete(ctx, k.ref(registration))
}

// signedOutPlatform is the registeredbot.Platform of a PC with no
// account: every call says to sign in.
type signedOutPlatform struct{}

var _ registeredbot.Platform = signedOutPlatform{}

var errSignedOut = errorx.New(errorx.KindUnauthenticated, "sign in to garam.sh to register a bot with an organization")

func (signedOutPlatform) Identity(context.Context) (string, error) { return "", errSignedOut }
func (signedOutPlatform) Request(context.Context, string, registeredbot.Offer) (registeredbot.Remote, error) {
	return registeredbot.Remote{}, errSignedOut
}
func (signedOutPlatform) Registrations(context.Context, string) ([]registeredbot.Remote, error) {
	return nil, errSignedOut
}
func (signedOutPlatform) Get(context.Context, string, string) (registeredbot.Remote, error) {
	return registeredbot.Remote{}, errSignedOut
}
func (signedOutPlatform) Answer(context.Context, string, string, registeredbot.Offer) (registeredbot.Remote, error) {
	return registeredbot.Remote{}, errSignedOut
}
func (signedOutPlatform) End(context.Context, string, string) error { return errSignedOut }
func (signedOutPlatform) SetIsolation(context.Context, string, string, string) error {
	return errSignedOut
}
func (signedOutPlatform) Issue(context.Context, string, string) (string, error) {
	return "", errSignedOut
}
func (signedOutPlatform) Mail(context.Context, string, string, string) ([]registeredbot.Mail, error) {
	return nil, errSignedOut
}
func (signedOutPlatform) Take(context.Context, string, string, string, string) error {
	return errSignedOut
}
func (signedOutPlatform) Reply(context.Context, string, string, string, string, string) error {
	return errSignedOut
}
func (signedOutPlatform) Present(context.Context, string, string, string, string) error {
	return errSignedOut
}
func (signedOutPlatform) Access(context.Context, string, string, string, botaccess.Entry) error {
	return errSignedOut
}

// accessPrincipals is the botaccess.Principals over the registrations
// and the organizations bots are shown to.
type accessPrincipals struct {
	registered    standings
	organizations organization.Service
}

var _ botaccess.Principals = accessPrincipals{}

// Standing implements botaccess.Principals.
func (p accessPrincipals) Standing(ctx context.Context, bot string) (string, botaccess.Standing, error) {
	org, state, found, err := p.registered.Standing(ctx, bot)
	switch {
	case err != nil:
		return "", "", err
	case !found:
		return "", botaccess.NotRegistered, nil
	case state == registeredbot.StateActive:
		return org, botaccess.Registered, nil
	case state == registeredbot.StateEnded:
		return org, botaccess.Ended, nil
	}
	// A registration still waiting is no principal yet: its bot is not
	// made.
	return org, botaccess.NotRegistered, nil
}

// Showing implements botaccess.Principals.
func (p accessPrincipals) Showing(ctx context.Context, bot string) ([]string, error) {
	return p.organizations.Showing(ctx, bot)
}

// standings answers which organization a bot of this PC belongs to and
// where it stands: registeredbot.Service, and orgBots, which adds the
// hosted bots.
type standings interface {
	Standing(ctx context.Context, bot string) (organization string, state registeredbot.State, found bool, err error)
}

// lateRegistrations is orgpolicy.Registered over registrations that are
// made after the service asking for them. An organization's decisions
// bind a registered bot by its registration; the standing of every bot
// of an organization, the hosted ones too, is standing's.
type lateRegistrations struct {
	registered registeredbot.Service
	standing   standings
}

var _ orgpolicy.Registered = (*lateRegistrations)(nil)

// Registration implements orgpolicy.Registered: the organization an
// active registered bot belongs to and the name it holds it by. A
// personal bot is none.
func (l *lateRegistrations) Registration(ctx context.Context, bot string) (string, string, bool, error) {
	if l.registered == nil {
		return "", "", false, errors.New("the registered bots are not ready")
	}
	r, ok, err := l.registered.Active(ctx, bot)
	if err != nil || !ok {
		return "", "", false, err
	}
	return r.Organization, r.Slug, true, nil
}

var _ permission.Registrations = (*lateRegistrations)(nil)

// Standing implements permission.Registrations: whether bot is
// registered, and the participant for its organization's members.
func (l *lateRegistrations) Standing(ctx context.Context, bot string) (permission.Standing, string, error) {
	if l.standing == nil {
		return "", "", errors.New("the registered bots are not ready")
	}
	org, state, found, err := l.standing.Standing(ctx, bot)
	switch {
	case err != nil:
		return "", "", err
	case !found:
		return permission.StandingNone, "", nil
	case state == registeredbot.StateActive:
		return permission.StandingActive, correspondentID(org), nil
	case state == registeredbot.StateEnded:
		return permission.StandingEnded, "", nil
	}
	// A registration still waiting has no bot to send or be sent to.
	return permission.StandingNone, "", nil
}

// RegisteredBotService is what the page does with the bots this PC runs
// for organizations: it offers one by its SOUL, answers an invitation,
// reads the record of who opened one, and ends one (ADR-0258).
type RegisteredBotService struct {
	registered registeredbot.Service
	access     botaccess.Service
	isolation  func(ctx context.Context) string
	// isolationOf says how a bot working in a kind is isolated.
	isolationOf func(ctx context.Context, kind participant.WorkspaceKind) string
}

// NewRegisteredBotService returns the service. isolation says how the
// bot would be isolated on this PC, isolated or on_this_pc, which the
// organization reads with the offer.
func NewRegisteredBotService(
	registered registeredbot.Service, access botaccess.Service, isolation func(ctx context.Context) string,
	isolationOf func(ctx context.Context, kind participant.WorkspaceKind) string,
) *RegisteredBotService {
	return &RegisteredBotService{registered: registered, access: access, isolation: isolation, isolationOf: isolationOf}
}

// Offer is what the owner gives to register a bot: its name and the
// SOUL text, and nothing else of it.
type Offer struct {
	Name string `json:"name"`
	SOUL string `json:"soul"`
	// WorkspaceKind is where the registered bot works, which the person
	// chooses among the kinds this PC can run. Empty follows the PC's
	// default.
	WorkspaceKind string `json:"workspaceKind"`
}

// Request offers a bot to the organization by its SOUL. An
// administrator reads it and accepts or refuses.
func (s *RegisteredBotService) Request(ctx context.Context, org string, o Offer) (registeredbot.Registration, error) {
	return s.registered.Request(ctx, org, s.offer(ctx, o))
}

// Invitations lists the organizations' invitations to the owner.
func (s *RegisteredBotService) Invitations(ctx context.Context) ([]registeredbot.Registration, error) {
	return s.registered.Invitations(ctx)
}

// Answer answers an invitation with the SOUL of a bot.
func (s *RegisteredBotService) Answer(ctx context.Context, id string, o Offer) (registeredbot.Registration, error) {
	return s.registered.Answer(ctx, id, s.offer(ctx, o))
}

// List answers this PC's registrations, with the state the organization
// last answered; Refresh reads it again.
func (s *RegisteredBotService) List(ctx context.Context) ([]registeredbot.Registration, error) {
	return s.registered.List(ctx)
}

// Refresh reads where each registration stands, makes the bot of one
// that was accepted and unlinks one that ended.
func (s *RegisteredBotService) Refresh(ctx context.Context) error {
	return s.registered.Sync(ctx)
}

// End ends the registration with the organization. The bot is removed
// from this PC: what it built belongs to the organization.
func (s *RegisteredBotService) End(ctx context.Context, id string) error {
	return s.registered.End(ctx, id)
}

// AccessRecord answers who opened the bot's mailbox or chat, the newest
// first.
func (s *RegisteredBotService) AccessRecord(ctx context.Context, bot string) ([]botaccess.Entry, error) {
	return s.access.Record(ctx, bot)
}

// AccessStatus answers where telling the bot's organization who opened
// it has got to, so a send failing for long shows on the bot and not
// only in the log.
func (s *RegisteredBotService) AccessStatus(ctx context.Context, bot string) (botaccess.Queue, error) {
	return s.access.Queue(ctx, bot)
}

func (s *RegisteredBotService) offer(ctx context.Context, o Offer) registeredbot.Offer {
	isolation := s.isolation(ctx)
	if o.WorkspaceKind != "" && s.isolationOf != nil {
		isolation = s.isolationOf(ctx, participant.WorkspaceKind(o.WorkspaceKind))
	}
	return registeredbot.Offer{Name: o.Name, SOUL: o.SOUL, Isolation: isolation, WorkspaceKind: o.WorkspaceKind}
}

// DefaultIsolation is how a bot made on this PC would be isolated:
// isolated where the PC's default workspace is a microVM it can run, and
// on_this_pc otherwise. It never refuses (ADR-0251 decision 7).
func DefaultIsolation(client *place.Client, participants participant.Service) func(ctx context.Context) string {
	of := IsolationOf(client)
	return func(ctx context.Context) string {
		kind, err := participants.WorkspaceDefault(ctx)
		if err != nil {
			return "on_this_pc"
		}
		return of(ctx, kind)
	}
}

// IsolationOf is how a bot working in kind is isolated on this PC:
// isolated where kind is a microVM the PC can run, and on_this_pc
// otherwise.
func IsolationOf(client *place.Client) func(ctx context.Context, kind participant.WorkspaceKind) string {
	return func(ctx context.Context, kind participant.WorkspaceKind) string {
		ctx, cancel := context.WithTimeout(ctx, listWait)
		defer cancel()
		daemon, err := client.Daemon(ctx)
		if err != nil {
			daemon = place.DaemonStatus{}
		}
		if place.IsolationOf(place.WorkspaceKind(kind), daemon).Isolated {
			return "isolated"
		}
		return "on_this_pc"
	}
}

// registeredBots answers which bots are an organization's: registered
// with it or hosted for it.
type registeredBots struct {
	registered standings
}

// Registered says whether bot is one registered with an organization or
// hosted for one, in whatever state. The tools of the owner's
// documents, products, orders, connectors and secrets are not served it.
func (r registeredBots) Registered(ctx context.Context, bot string) (bool, error) {
	_, _, found, err := r.registered.Standing(ctx, bot)
	return found, err
}
