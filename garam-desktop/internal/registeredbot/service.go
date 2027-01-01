package registeredbot

import (
	"context"
	"crypto/rand"
	"strings"
	"sync"
	"sync/atomic"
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
	// TakeDown takes every registered bot off this PC, before all that
	// its bots have is removed. The organization is told nothing, so what
	// it records stays. The bot is deleted only where the daemon is
	// reached.
	TakeDown(ctx context.Context, reached bool, ended func(ctx context.Context, bot string) error) (left []string, err error)
	// List answers this PC's registrations, oldest first.
	List(ctx context.Context) ([]Registration, error)
	// Sync reads where each open registration stands. An accepted one
	// gets its local bot and its tag; one the organization says ended is
	// unlinked, and no other answer unlinks one.
	Sync(ctx context.Context) error
	// End ends the registration id with the organization and unlinks
	// its bot, which stays on this PC, paused, with its memory.
	End(ctx context.Context, id string) error
	// Seats answers the seats that wait on the owner or hold their bot,
	// with what this PC holds of each.
	Seats(ctx context.Context) ([]SeatView, error)
	// Accept fills the seat of the organization's request, read at
	// version, with c on this PC.
	Accept(ctx context.Context, org, request string, version int, c Choice) error
	// Decline declines the request.
	Decline(ctx context.Context, org, request string, version int) error
	// Apply applies for a seat.
	Apply(ctx context.Context, org string, a Application) error
	// Withdraw takes an application back.
	Withdraw(ctx context.Context, org, request string, version int) error
	// AcceptTerms accepts a filled seat's later instructions, which the
	// bot is told from then on.
	AcceptTerms(ctx context.Context, org, seat string, version int) error
	// DeclineTerms declines them.
	DeclineTerms(ctx context.Context, org, seat string, version int) error
	// Bring has the bot of a filled seat run on this PC. c is read
	// where this PC holds no bot of the seat.
	Bring(ctx context.Context, org, seat string, c Choice) error
	// Started is told that the owner started bot, which connects one cut
	// off when they took its organization off this PC (ADR-0434).
	Started(ctx context.Context, bot string) error
	// Seated says bot fills a seat.
	Seated(ctx context.Context, bot string) (bool, error)
	// MayStart refuses, with ErrDeveloperMode, to start or wake a seat's
	// bot on a PC that cannot vouch for its sandbox.
	MayStart(ctx context.Context, bot string) error
	// Remove takes the bot out of its seat. The bot stays on this PC.
	Remove(ctx context.Context, org, seat string) error
	// Leave ends, on this PC alone, every registration with the
	// organization this PC left, through the same unlink as an end the
	// organization made (ADR-0251): the bot has no standing at once, its
	// tag and what the organization gave it go, and the owner is told.
	// The bot stays on this PC. The organization is not asked, for this
	// PC has left it. A registration already ended stays so. One with no
	// seat connects again by a Sync that garam answers it active to
	// (ADR-0434).
	Leave(ctx context.Context, organization string) error
	// Deliver is the carrier: the organization's mail to each active
	// registered bot's inbox, and the bot's replies back, as the bot. A registration that fails does not stop the others.
	Deliver(ctx context.Context) error
	// Remote answers the id the organization knows message by, mail that
	// was brought to bot. It is ErrUnknown of any other.
	Remote(ctx context.Context, bot, message string) (string, error)
	// Answer sends the organization what bot answered to its mail. It
	// does nothing for a bot this PC does not carry for.
	Answer(ctx context.Context, bot string) error
	// Present is the heartbeat: it says to each organization that each
	// active registered bot is online while this PC runs it, so the organization's People shows the bot's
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
	// and its slug there, which the platform checks the bot's own
	// permissions against by the delegated token the session asks for
	// (ADR-0275, garam-server ADR-0374). A bot with no active
	// registration is ErrNotRegistered.
	Acting(ctx context.Context, bot string) (Acting, error)
	// SeenWithheld forgets, of what was taken from the bot of the
	// registration id, what the owner was shown.
	SeenWithheld(ctx context.Context, id string, shown []Given) error
	// Trace tells the organization of e, as the bot.
	botaccess.Tracer
	// HoldSeats has every registered bot require a sandbox, and stops
	// and pauses the seats' bots. Until release is called, once, none of
	// them starts, as on a PC that runs bots with none: the owner is
	// about to turn a bot's isolation off (ADR-0451 decision 21). Where
	// resume says that did not happen, release takes the pause back and
	// the caller starts what was running. An error holds nothing.
	HoldSeats(ctx context.Context) (release func(resume bool) error, err error)
	// LeftAtGaram says garam still keeps memory of bot that this PC was
	// not brought.
	LeftAtGaram(bot string) bool
	// Memories reads the memory garam still keeps of the owner's bots,
	// from page, empty for the first.
	Memories(ctx context.Context, page string) (LeftMemories, error)
	// DeleteMemory deletes a page of it for good, with what is under it.
	DeleteMemory(ctx context.Context, id string) error
	// BotDeleted gives up what the deleted bot filled: its seat at once,
	// or at a later Sync where garam is not reached.
	BotDeleted(ctx context.Context, bot string) error
}

type service struct {
	repository    Repository
	platform      Platform
	hub           Hub
	organizations Organizations
	now           func() time.Time
	// pc is this PC, which a seat names its bot's by.
	pc PC
	// holds counts the switches of isolation under way, during which the
	// PC is taken to run bots with no sandbox.
	holds atomic.Int32
	// turn holds one value while a Sync, an End or a Leave runs.
	turn chan struct{}
	// brought holds the registrations whose memory there is no more to
	// bring over of until the app starts again. The turn guards it.
	brought map[string]bool
	// unwritten holds, by registration and page, the version of a page
	// of memory that could not be written. The turn guards it.
	unwritten map[string]int
	// atGaram holds each bot some of whose memory garam still keeps, as
	// the last walk of it found.
	atGaram sync.Map
	// replying is held while answers go to the organization, as each is
	// kept as told only after it went.
	replying sync.Mutex
	runs     Runs
}

// Runs names the runs of this PC's bots to what is asked of garam as
// one (ADR-0481). botrun.Service is it.
type Runs interface {
	// In is ctx naming the run of bot's turn, and ctx itself where the
	// turn has none that stands.
	In(ctx context.Context, bot, turn string) (context.Context, error)
	// Apart has f done as bot in a run of its own, which f's ctx names.
	Apart(ctx context.Context, bot string, outside bool, f func(ctx context.Context) error) error
}

// noRuns are those of a PC whose garam is told of none.
type noRuns struct{}

func (noRuns) In(ctx context.Context, _, _ string) (context.Context, error) { return ctx, nil }

func (noRuns) Apart(ctx context.Context, _ string, _ bool, f func(ctx context.Context) error) error {
	return f(ctx)
}

// Option sets what a service is given beyond NewService's arguments.
type Option func(*service)

// WithRuns has what is asked of garam as a bot name a run of runs.
func WithRuns(runs Runs) Option { return func(s *service) { s.runs = runs } }

// NewService returns the Service over its parts, which tells the time
// by now.
func NewService(
	repository Repository, platform Platform, hub Hub, organizations Organizations,
	now func() time.Time, pc PC, opts ...Option,
) Service {
	s := &service{
		repository: repository, platform: platform, hub: hub,
		organizations: organizations, now: now, pc: pc,
		turn: make(chan struct{}, 1), brought: map[string]bool{}, unwritten: map[string]int{},
		runs: noRuns{},
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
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
	// A bot this PC does not carry for acts as nobody from it.
	if !ok || r.Paused != "" {
		return Acting{}, ErrNotRegistered
	}
	return Acting{Organization: r.Organization, Slug: r.Slug}, nil
}

// kept makes the registration of remote, which this PC keeps under
// org.
func (s *service) kept(org string, remote Remote, soul string) Registration {
	return Registration{
		ID: rand.Text(), Organization: org, Slug: remote.Slug, Name: remote.Name, State: remote.State,
		SoulVersion: remote.SoulVersion, SOUL: soul, CreatedAt: s.now().UTC(),
	}
}
