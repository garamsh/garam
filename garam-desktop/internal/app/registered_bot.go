package app

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/engine"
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
	// egress is the place the bot's declared egress is narrowed and the
	// bot released in; nil does neither.
	egress EgressPlace
	// offered holds the automations a received message is offered to,
	// made after the hub; nil offers it to none.
	offered *receivedOffer
	// memory is where the memory of bots is written on this PC; nil keeps
	// none.
	memory document.MemoryAdopter
	// owners is what the owner gives bots, made after this hub.
	owners *ownerGrants
	// seats is the place a seat's bot is made in; nil makes none.
	seats SeatPlace
	// writing holds the bots whose instructions are being written.
	writing *sync.Map
}

// receivedOffer is where a message a bot received is offered to the
// owner's automations (ADR-0320, ADR-0321).
type receivedOffer struct {
	automations automation.Service
}

// ownerGrants is the connectors and secrets the owner gives bots.
type ownerGrants struct {
	connectors connectors.Service
	secrets    secret.Service
}

var _ registeredbot.Hub = registeredHub{}

// Given implements registeredbot.Hub.
func (h registeredHub) Given(ctx context.Context, bot string) ([]registeredbot.Given, error) {
	if h.owners == nil || h.owners.connectors == nil || h.owners.secrets == nil {
		return nil, nil
	}
	connected, err := h.owners.connectors.List(ctx)
	if err != nil {
		return nil, err
	}
	var given []registeredbot.Given
	for _, c := range connected {
		if slices.Contains(c.Bots, bot) {
			given = append(given, registeredbot.Given{Kind: registeredbot.GivenConnector, ID: c.ID, Name: c.Name})
		}
	}
	secrets, err := h.owners.secrets.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, k := range secrets {
		if k.Kind != secret.KindModel && slices.ContainsFunc(k.Uses, func(u secret.Use) bool { return u.Bot == bot }) {
			given = append(given, registeredbot.Given{Kind: registeredbot.GivenSecret, ID: k.ID, Name: k.Name})
		}
	}
	return given, nil
}

// TakeBack implements registeredbot.Hub. A bot the hub no longer knows
// holds nothing it can use.
func (h registeredHub) TakeBack(ctx context.Context, bot string, g registeredbot.Given) error {
	if h.owners == nil {
		return nil
	}
	var err error
	switch g.Kind {
	case registeredbot.GivenConnector:
		err = h.owners.connectors.TakeBack(ctx, g.ID, bot)
	case registeredbot.GivenSecret:
		err = h.owners.secrets.TakeBack(ctx, g.ID, bot)
	}
	if errors.Is(err, participant.ErrUnknown) {
		return nil
	}
	return err
}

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

// Halt implements registeredbot.Hub. A bot the place no longer holds
// has nothing to stop.
func (h registeredHub) Halt(ctx context.Context, bot string) error {
	if h.egress == nil {
		return nil
	}
	if err := h.egress.Halt(ctx, bot); !errors.Is(err, place.ErrNotFound) {
		return err
	}
	return nil
}

// Release implements registeredbot.Hub.
func (h registeredHub) Release(ctx context.Context, bot string) error {
	if h.egress == nil {
		return nil
	}
	return releaseEgress(ctx, h.egress, bot)
}

// Remove implements registeredbot.Hub.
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

// AI implements registeredbot.Hub: what the bot declares to the place.
// An engine the catalog does not hold is told with no company.
func (h registeredHub) AI(ctx context.Context, bot string) (registeredbot.AI, error) {
	if h.egress == nil {
		return registeredbot.AI{}, nil
	}
	held, err := h.egress.Describe(ctx, bot)
	if errors.Is(err, place.ErrNotFound) {
		return registeredbot.AI{}, nil
	}
	if err != nil {
		return registeredbot.AI{}, err
	}
	ai := registeredbot.AI{Engine: held.Settings.Definition.Harness, Model: held.Settings.Definition.Model}
	runsOn, err := engine.Lookup(ai.Engine)
	if err != nil && !errors.Is(err, engine.ErrUnknown) {
		return registeredbot.AI{}, err
	}
	ai.Company = runsOn.Company
	return ai, nil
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

// forgetLegacyCredentials deletes from the keyring the credential an
// earlier release kept for each registered bot, which acts by a
// delegated token now and holds none. A registration that kept none has
// nothing there, and a ref holding nothing is no error, so it runs at
// every start and a failure is tried again at the next. No keyring is
// nothing to delete.
func forgetLegacyCredentials(ctx context.Context, registered registeredbot.Service, ring secret.Keyring) error {
	if ring == nil {
		return nil
	}
	all, err := registered.List(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, r := range all {
		if err := ring.Delete(ctx, "registered-bot/"+r.ID); err != nil {
			failed = append(failed, errorx.Wrap(err, "forget the registered bot's credential"))
		}
	}
	return errors.Join(failed...)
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
func (signedOutPlatform) End(context.Context, string, string) error { return errSignedOut }
func (signedOutPlatform) SetAI(context.Context, string, string, registeredbot.AI) (time.Time, error) {
	return time.Time{}, errSignedOut
}
func (signedOutPlatform) SetIsolation(context.Context, string, string, string) error {
	return errSignedOut
}
func (signedOutPlatform) Mail(context.Context, string, string) ([]registeredbot.Mail, error) {
	return nil, errSignedOut
}
func (signedOutPlatform) Take(context.Context, string, string, string) error {
	return errSignedOut
}
func (signedOutPlatform) Reply(context.Context, string, string, string, string) error {
	return errSignedOut
}
func (signedOutPlatform) Present(context.Context, string, string, string) error {
	return errSignedOut
}
func (signedOutPlatform) Seats(context.Context) ([]registeredbot.Seat, error) {
	return nil, errSignedOut
}
func (signedOutPlatform) Accept(context.Context, string, string, registeredbot.Acceptance) (registeredbot.Seat, error) {
	return registeredbot.Seat{}, errSignedOut
}
func (signedOutPlatform) Decline(context.Context, string, string, int) error { return errSignedOut }
func (signedOutPlatform) Apply(context.Context, string, registeredbot.Application) (registeredbot.Seat, error) {
	return registeredbot.Seat{}, errSignedOut
}
func (signedOutPlatform) Withdraw(context.Context, string, string, int) error { return errSignedOut }
func (signedOutPlatform) AcceptTerms(context.Context, string, string, int) (registeredbot.Seat, error) {
	return registeredbot.Seat{}, errSignedOut
}
func (signedOutPlatform) DeclineTerms(context.Context, string, string, int) (registeredbot.Seat, error) {
	return registeredbot.Seat{}, errSignedOut
}
func (signedOutPlatform) Move(context.Context, string, string, string, string, registeredbot.PC) (registeredbot.Seat, error) {
	return registeredbot.Seat{}, errSignedOut
}
func (signedOutPlatform) Remove(context.Context, string, string, string) error { return errSignedOut }
func (signedOutPlatform) Access(context.Context, string, string, botaccess.Entry) error {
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
	// A registration whose bot is made and not yet contained opens
	// nothing until it is. A registration still waiting has no bot, so
	// it is never found here.
	return org, botaccess.Ended, nil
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
// bind a registered bot by its registration, and standing tells where
// it stands.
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

// channel is the bottool.Channels of the registered bots: the
// participant for the organization an active one belongs to.
func (l *lateRegistrations) channel(ctx context.Context, bot string) (string, error) {
	standing, channel, err := l.Standing(ctx, bot)
	if err != nil {
		return "", err
	}
	if standing != permission.StandingActive {
		return "", registeredbot.ErrNotRegistered
	}
	return channel, nil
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
		return permission.StandingLeft, "", nil
	}
	// A bot made and not yet contained sends and is sent nothing until
	// it is. A registration still waiting has no bot, so it is never
	// found here.
	return permission.StandingEnded, "", nil
}

// RegisteredBotService is what the page does with the bots this PC runs
// for organizations: it offers one by its SOUL, reads the record of who opened one, and ends one (ADR-0258).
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

// End ends the registration with the organization. The bot stays on
// this PC, paused.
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

// Registered says whether bot is one registered with an organization,
// in whatever state. The tools of the owner's
// documents, products, orders, connectors and secrets are not served it.
func (r registeredBots) Registered(ctx context.Context, bot string) (bool, error) {
	_, _, found, err := r.registered.Standing(ctx, bot)
	return found, err
}

// KeepsMemory implements registeredbot.Hub.
func (h registeredHub) KeepsMemory() bool { return h.memory != nil }

// KeepMemory implements registeredbot.Hub.
func (h registeredHub) KeepMemory(ctx context.Context, bot string, p registeredbot.KeptPage) error {
	// What is written for a bot that is gone is lost, so garam keeps it.
	if h.seats != nil {
		if _, err := h.seats.Describe(ctx, bot); errors.Is(err, place.ErrNotFound) {
			return registeredbot.ErrBotGone
		} else if err != nil {
			return err
		}
	}
	a := document.Adopted{ID: p.ID, Under: p.Under, Name: p.Name, Type: document.NodePage, Body: p.Body, Moved: p.Moved}
	switch {
	case p.Drawer:
		a.Type = document.NodeDrawer
	case p.Canvas && document.BodyOf(document.NodeCanvas, p.Body) == nil:
		a.Type = document.NodeCanvas
	}
	err := h.memory.AdoptMemory(ctx, bot, a)
	switch {
	case errors.Is(err, document.ErrForgotten):
		return registeredbot.ErrForgotten
	case errors.Is(err, document.ErrMissing):
		slog.WarnContext(ctx, "a page of memory brought over before is not on this PC, and stays at the organization",
			"bot", bot, "page", p.ID)
	case errorx.IsKind(err, errorx.KindInvalidArgument):
		// The store read the page and will not take what it holds.
		return errors.Join(registeredbot.ErrPageRefused, err)
	}
	return err
}

// MemoryAtGaram answers the pages of memory garam still keeps of the
// owner's bots, those of an organization they left among them, from
// page, empty for the first.
func (s *RegisteredBotService) MemoryAtGaram(ctx context.Context, page string) (registeredbot.LeftMemories, error) {
	return s.registered.Memories(ctx, page)
}

// DeleteMemoryAtGaram deletes one of those pages for good, with what is
// under it.
func (s *RegisteredBotService) DeleteMemoryAtGaram(ctx context.Context, id string) error {
	return s.registered.DeleteMemory(ctx, id)
}

func (signedOutPlatform) MemoryPages(context.Context, string, string, string) ([]registeredbot.MemoryPage, error) {
	return nil, errSignedOut
}
func (signedOutPlatform) MemoryPage(context.Context, string, string, string) (registeredbot.MemoryPage, error) {
	return registeredbot.MemoryPage{}, errSignedOut
}
func (signedOutPlatform) ForgetMoved(context.Context, string, string, []registeredbot.MovedPage) ([]string, error) {
	return nil, errSignedOut
}
func (signedOutPlatform) Memories(context.Context, string) (registeredbot.LeftMemories, error) {
	return registeredbot.LeftMemories{}, errSignedOut
}
func (signedOutPlatform) DeleteMemory(context.Context, string) error { return errSignedOut }
