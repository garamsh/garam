package registeredbot_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
)

var thisPC = registeredbot.PC{ID: "pc-1", Name: "desk"}

// seated is a Repository that also keeps the choices for seats.
type seated struct {
	*kept
	choices map[string]registeredbot.Kept
}

func (s *seated) Add(_ context.Context, r registeredbot.Registration) error {
	s.all[r.ID] = r
	return nil
}

func (s *seated) Choose(_ context.Context, k registeredbot.Kept) error {
	s.choices[k.Organization+"/"+k.Seat] = k
	return nil
}

func (s *seated) Choice(_ context.Context, org, seat string) (registeredbot.Kept, bool, error) {
	k, ok := s.choices[org+"/"+seat]
	return k, ok, nil
}

func (s *seated) Unhold(_ context.Context, id string) error {
	r := s.all[id]
	r.Held = false
	s.all[id] = r
	return nil
}

func (s *seated) Forget(_ context.Context, org, seat string) error {
	delete(s.choices, org+"/"+seat)
	return nil
}

func keeping(all ...registeredbot.Registration) *seated {
	s := &seated{kept: &kept{all: map[string]registeredbot.Registration{}}, choices: map[string]registeredbot.Kept{}}
	for _, r := range all {
		s.all[r.ID] = r
	}
	return s
}

type joinedAcme struct{}

func (joinedAcme) IDs(context.Context) ([]string, error) { return []string{"acme"}, nil }

// server answers the seats it holds and notes what it is told.
type server struct {
	registeredbot.Platform
	seats []registeredbot.Seat
	err   error
	// answer is the seat an accept or a move is answered with.
	answer    registeredbot.Seat
	acceptErr error
	accepted  []string
	moved     []registeredbot.PC
	// atAccept runs as the server takes an acceptance.
	atAccept func()
	// removed holds the bots taken out, and removeErr refuses it.
	removed   []string
	removeErr error
	moveLost  error
}

func (s *server) Remove(_ context.Context, _, _, slug string) error {
	if s.removeErr != nil {
		return s.removeErr
	}
	s.removed = append(s.removed, slug)
	for i := range s.seats {
		if s.seats[i].Slug == slug {
			s.seats[i].State = registeredbot.SeatRemoved
		}
	}
	return nil
}

func (s *server) Seats(context.Context) ([]registeredbot.Seat, error) {
	return slices.Clone(s.seats), s.err
}

func (s *server) Accept(_ context.Context, _, request string, _ registeredbot.Acceptance) (registeredbot.Seat, error) {
	if s.atAccept != nil {
		s.atAccept()
	}
	s.accepted = append(s.accepted, request)
	return s.answer, s.acceptErr
}

func (s *server) Move(_ context.Context, _, _, _, _ string, pc registeredbot.PC) (registeredbot.Seat, error) {
	s.moved = append(s.moved, pc)
	if s.moveLost != nil {
		// Applied, and the answer lost.
		s.seats = []registeredbot.Seat{s.answer}
	}
	return s.answer, s.moveLost
}

// The routes of before are not read for a seat's bot.
func (s *server) Get(context.Context, string, string) (registeredbot.Remote, error) {
	return registeredbot.Remote{}, errors.New("read a seat's bot by the routes of before")
}

func (s *server) SetIsolation(context.Context, string, string, string) error { return nil }

func (s *server) SetAI(context.Context, string, string, registeredbot.AI) (time.Time, error) {
	return time.Time{}, nil
}

type pc struct {
	steps
	developer, unknown bool
	made               []registeredbot.SeatBot
	soul               []string
	named              []string
	// gone answers that the bot made under a key is no more.
	gone bool
	// old says the daemon is too old to say what it runs bots in.
	old bool
	// sandboxed holds the bots made to require a sandbox, and
	// sandboxErr answers that.
	sandboxed  []string
	sandboxErr error
	// startedOwed holds the bots asked to be started again, which
	// startErr answers.
	startedOwed []string
	startErr    error
}

func (p *pc) OldDaemon(context.Context) bool { return p.old }

func (p *pc) RequireSandbox(_ context.Context, bot string) error {
	p.sandboxed = append(p.sandboxed, bot)
	return p.sandboxErr
}

func (p *pc) StartOwed(_ context.Context, bot string) error {
	p.startedOwed = append(p.startedOwed, bot)
	return p.startErr
}

func (p *pc) CreateSeatBot(_ context.Context, b registeredbot.SeatBot) (string, error) {
	p.made = append(p.made, b)
	if p.gone {
		return "", registeredbot.ErrBotGone
	}
	return "b1", p.do("create")
}

func (p *pc) Settle(_ context.Context, c registeredbot.Choice) (registeredbot.Choice, error) {
	return c, nil
}

func (p *pc) Chosen(context.Context, registeredbot.Choice) (registeredbot.AI, string, error) {
	return registeredbot.AI{Engine: "claude-code"}, "isolated", nil
}

func (p *pc) DeveloperMode(context.Context) (bool, bool) { return p.developer, !p.unknown }

func (p *pc) SetSOUL(_ context.Context, _, soul string) error {
	p.soul = append(p.soul, soul)
	return nil
}

func (p *pc) Rename(_ context.Context, _, name string) error {
	p.named = append(p.named, name)
	return nil
}

func terms(version int, instructions string) registeredbot.Terms {
	return registeredbot.Terms{Version: version, Name: "Reviewer", Job: "reviews", Instructions: instructions}
}

func asked() registeredbot.Seat {
	return registeredbot.Seat{
		Organization: "acme", ID: "s1", State: registeredbot.SeatAsked, Terms: terms(1, "You review."),
		Request: &registeredbot.SeatRequest{ID: "q1", ByOrganization: true, Version: 1},
	}
}

func filled(on *registeredbot.PC) registeredbot.Seat {
	return registeredbot.Seat{
		Organization: "acme", ID: "s1", State: registeredbot.SeatFilled, Terms: terms(1, "You review."),
		Slug: "bot-s1", PC: on,
	}
}

func inSeat() registeredbot.Registration {
	return registeredbot.Registration{
		ID: "r1", Organization: "acme", Slug: "bot-s1", Seat: "s1", Bot: "b1", Name: "Reviewer",
		State: registeredbot.StateActive, SoulVersion: 1, Isolation: "isolated",
	}
}

func seats(repository registeredbot.Repository, s *server, h *pc) registeredbot.Service {
	return registeredbot.NewService(repository, s, h, joinedAcme{}, time.Now, thisPC)
}

func TestSync_ChangesNothingOnAnAnswerThatDoesNotSayTheBotWasTakenOut(t *testing.T) {
	for name, s := range map[string]*server{
		"the list cannot be read": {err: errors.New("unreachable")},
		"the list is empty":       {},
		"the list holds other seats only": {seats: []registeredbot.Seat{
			{Organization: "acme", ID: "s2", State: registeredbot.SeatApplied},
		}},
		"the seat is asked again": {seats: []registeredbot.Seat{asked()}},
	} {
		t.Run(name, func(t *testing.T) {
			repository, h := keeping(inSeat()), &pc{}
			err := seats(repository, s, h).Sync(t.Context())
			assert.Equal(t, s.err != nil, err != nil)
			assert.Equal(t, inSeat(), repository.all["r1"])
			assert.Zero(t, h.count("remove"))
			assert.Zero(t, h.count("halt"))
			assert.Zero(t, h.count("untag"))
		})
	}
}

func TestSync_CutsOffATakenOutBotAndConnectsTheSameOneAgain(t *testing.T) {
	out := filled(&thisPC)
	out.State = registeredbot.SeatRemoved
	repository, h := keeping(inSeat()), &pc{}
	s := &server{seats: []registeredbot.Seat{out}}
	service := seats(repository, s, h)

	require.NoError(t, service.Sync(t.Context()))
	assert.Equal(t, registeredbot.StateEnded, repository.all["r1"].State)
	assert.True(t, repository.all["r1"].Disconnected)
	assert.Equal(t, 1, h.count("halt"))
	assert.Zero(t, h.count("remove"), "the bot and its memory stay")

	s.seats = []registeredbot.Seat{filled(&thisPC)}
	require.NoError(t, service.Sync(t.Context()))

	assert.Equal(t, registeredbot.StateActive, repository.all["r1"].State)
	assert.Equal(t, "b1", repository.all["r1"].Bot)
	assert.Empty(t, h.made, "no other bot is made")
}

func TestSync_KeepsASeatItIsNotInFromAnEarlierTakingOut(t *testing.T) {
	out := filled(&thisPC)
	out.State = registeredbot.SeatRemoved
	repository, h := keeping(inSeat()), &pc{}

	require.NoError(t, seats(repository, &server{seats: []registeredbot.Seat{out, filled(&thisPC)}}, h).Sync(t.Context()))

	assert.Equal(t, registeredbot.StateActive, repository.all["r1"].State)
}

func TestAccept_KeepsTheChoiceBeforeItAnswersAndMakesTheBotAfter(t *testing.T) {
	repository, h := keeping(), &pc{}
	s := &server{seats: []registeredbot.Seat{asked()}, answer: filled(&thisPC)}
	s.atAccept = func() {
		assert.Equal(t, "q1", repository.choices["acme/s1"].Request)
		assert.Empty(t, h.made)
	}

	require.NoError(t, seats(repository, s, h).Accept(t.Context(), "acme", "q1", 1,
		registeredbot.Choice{Engine: "claude-code", Account: "work", Personal: "mine"}))

	require.Len(t, h.made, 1)
	assert.Equal(t, "You review.", h.made[0].SOUL)
	assert.Equal(t, "work", h.made[0].Account)
	held, ok, err := repository.ByBot(t.Context(), "b1")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "mine", held.Personal)
	assert.Equal(t, "s1", held.Seat)
	assert.Equal(t, registeredbot.StateActive, held.State)
	assert.Empty(t, repository.choices)
}

func TestSync_FinishesAnAcceptanceCutShortByTheSameRequestAlone(t *testing.T) {
	repository, h := keeping(), &pc{}
	s := &server{seats: []registeredbot.Seat{asked()}, acceptErr: errors.New("the line dropped")}
	service := seats(repository, s, h)
	require.Error(t, service.Accept(t.Context(), "acme", "q1", 1, registeredbot.Choice{Engine: "claude-code"}))
	require.Contains(t, repository.choices, "acme/s1")

	later := asked()
	later.Request = &registeredbot.SeatRequest{ID: "q2", ByOrganization: true, Version: 1}
	s.seats, s.acceptErr = []registeredbot.Seat{later}, nil
	require.NoError(t, service.Sync(t.Context()))
	assert.Equal(t, []string{"q1"}, s.accepted, "a choice answers no request but its own")

	s.seats, s.answer = []registeredbot.Seat{asked()}, filled(&thisPC)
	require.NoError(t, service.Sync(t.Context()))
	assert.Equal(t, []string{"q1", "q1"}, s.accepted)
	assert.Len(t, h.made, 1)
}

func TestAccept_ForgetsTheChoiceOnlyWhereTheRefusalIsForGood(t *testing.T) {
	for kind, kept := range map[errorx.Kind]bool{
		errorx.KindAborted:            true,
		errorx.KindFailedPrecondition: false,
	} {
		repository := keeping()
		s := &server{seats: []registeredbot.Seat{asked()}, acceptErr: errorx.New(kind, "refused")}
		require.Error(t, seats(repository, s, &pc{}).Accept(t.Context(), "acme", "q1", 1,
			registeredbot.Choice{Engine: "claude-code"}))
		_, held := repository.choices["acme/s1"]
		assert.Equal(t, kept, held, kind.String())
	}
}

func TestSync_MakesNoBotOnAPCTheSeatDoesNotNameOrThatKeptNoChoice(t *testing.T) {
	other := registeredbot.PC{ID: "pc-2", Name: "laptop"}
	for name, on := range map[string]*registeredbot.PC{"another PC": &other, "no choice kept": &thisPC} {
		t.Run(name, func(t *testing.T) {
			repository, h := keeping(), &pc{}
			require.NoError(t, seats(repository, &server{seats: []registeredbot.Seat{filled(on)}}, h).Sync(t.Context()))
			assert.Empty(t, h.made)
			assert.Empty(t, repository.all)
		})
	}
}

func TestSync_StopsCarryingForABotTheSeatRunsElsewhere(t *testing.T) {
	other := registeredbot.PC{ID: "pc-2", Name: "laptop"}
	repository, h := keeping(inSeat()), &pc{}
	service := seats(repository, &server{seats: []registeredbot.Seat{filled(&other)}}, h)

	require.NoError(t, service.Sync(t.Context()))

	assert.Equal(t, registeredbot.PausedElsewhere, repository.all["r1"].Paused)
	assert.Zero(t, h.count("halt"), "the bot is left as it is")
	_, err := service.Acting(t.Context(), "b1")
	assert.ErrorIs(t, err, registeredbot.ErrNotRegistered)
}

func TestSync_DoesNotRunASeatBotWithNoSandbox(t *testing.T) {
	repository, h := keeping(inSeat()), &pc{developer: true}
	s := &server{seats: []registeredbot.Seat{filled(&thisPC)}}

	require.NoError(t, seats(repository, s, h).Sync(t.Context()))

	assert.Equal(t, registeredbot.PausedDeveloperMode, repository.all["r1"].Paused)
	assert.Equal(t, 1, h.count("halt"))
}

func TestAccept_IsRefusedWhereThePCCannotVouchForItsSandbox(t *testing.T) {
	for name, h := range map[string]*pc{"developer mode": {developer: true}, "unknown": {unknown: true}} {
		t.Run(name, func(t *testing.T) {
			repository := keeping()
			s := &server{seats: []registeredbot.Seat{asked()}}
			err := seats(repository, s, h).Accept(t.Context(), "acme", "q1", 1, registeredbot.Choice{})
			assert.ErrorIs(t, err, registeredbot.ErrDeveloperMode)
			assert.Empty(t, s.accepted)
			assert.Empty(t, repository.choices)
		})
	}
}

func TestBring_MovesNothingWhereThePCCannotVouchForItsSandbox(t *testing.T) {
	elsewhere := registeredbot.PC{ID: "pc-2", Name: "laptop"}
	for name, h := range map[string]*pc{"developer mode": {developer: true}, "unknown": {unknown: true}} {
		t.Run(name, func(t *testing.T) {
			// It keeps the bot, so no choice is checked on the way.
			r := inSeat()
			r.Paused = registeredbot.PausedElsewhere
			s := &server{seats: []registeredbot.Seat{filled(&elsewhere)}, answer: filled(&thisPC)}

			err := seats(keeping(r), s, h).Bring(t.Context(), "acme", "s1", registeredbot.Choice{})

			assert.ErrorIs(t, err, registeredbot.ErrDeveloperMode)
			assert.Empty(t, s.moved)
		})
	}
}

func TestSync_SaysThisPCRunsABotRegisteredBeforeSeats(t *testing.T) {
	old := inSeat()
	old.Seat, old.Slug = "", "reg-s1"
	before := filled(nil)
	before.Slug = "reg-s1"
	after := before
	after.PC = &thisPC
	repository, s := keeping(old), &server{seats: []registeredbot.Seat{before}, answer: after}

	require.NoError(t, seats(repository, s, &pc{}).Sync(t.Context()))

	assert.Equal(t, []registeredbot.PC{thisPC}, s.moved)
	assert.Equal(t, "s1", repository.all["r1"].Seat)
	assert.Equal(t, "b1", repository.all["r1"].Bot)
}

func TestSync_GivesABotOnlyTheInstructionsItsOwnerAccepted(t *testing.T) {
	seat := filled(&thisPC)
	accepted := terms(1, "You review.")
	seat.Terms, seat.Accepted = terms(2, "You also deploy."), &accepted
	repository, h := keeping(inSeat()), &pc{}
	s := &server{seats: []registeredbot.Seat{seat}}
	service := seats(repository, s, h)

	require.NoError(t, service.Sync(t.Context()))
	assert.Empty(t, h.soul)

	seat.Accepted = nil
	s.seats = []registeredbot.Seat{seat}
	require.NoError(t, service.Sync(t.Context()))

	assert.Equal(t, []string{"You also deploy."}, h.soul)
	assert.Equal(t, []string{"Reviewer"}, h.named, "the bot takes the accepted version's name")
	assert.Equal(t, 2, repository.all["r1"].SoulVersion)
}

func TestSync_ReadsAnApplicationMadeBeforeSeatsByItsOwnRoutesUntilItHasABot(t *testing.T) {
	repository := keeping(registeredbot.Registration{
		ID: "r1", Organization: "acme", Slug: "reg-s1", State: registeredbot.StateRequested,
	})
	waiting := asked()
	waiting.State, waiting.Request = registeredbot.SeatApplied, &registeredbot.SeatRequest{ID: "q1", Version: 1}

	err := seats(repository, &server{seats: []registeredbot.Seat{waiting}}, &pc{}).Sync(t.Context())

	assert.ErrorContains(t, err, "read a seat's bot by the routes of before")
	assert.Empty(t, repository.all["r1"].Seat)
}

func TestSync_KeepsTheNewChoiceBesideAnEarlierTakingOut(t *testing.T) {
	out := filled(&thisPC)
	out.State, out.Slug = registeredbot.SeatRemoved, "bot-earlier"
	repository, h := keeping(), &pc{}
	repository.choices["acme/s1"] = registeredbot.Kept{Organization: "acme", Seat: "s1", Version: 1}
	s := &server{seats: []registeredbot.Seat{out, filled(&thisPC)}}
	h.fail = map[string]bool{"create": true}
	service := seats(repository, s, h)

	require.Error(t, service.Sync(t.Context()))
	require.Contains(t, repository.choices, "acme/s1")
	h.fail = nil
	require.NoError(t, service.Sync(t.Context()))

	held, ok, err := repository.ByBot(t.Context(), "b1")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, registeredbot.StateActive, held.State)
}

func TestSync_StopsASeatBotWithNoSandboxWhileGaramCannotBeRead(t *testing.T) {
	repository, h := keeping(inSeat()), &pc{developer: true}

	require.Error(t, seats(repository, &server{err: errors.New("unreachable")}, h).Sync(t.Context()))

	assert.Equal(t, 1, h.count("halt"))
	assert.Equal(t, registeredbot.PausedDeveloperMode, repository.all["r1"].Paused)
}

func TestMayStart_RefusesASeatBotWhereThePCCannotVouchForItsSandbox(t *testing.T) {
	for name, h := range map[string]*pc{"developer mode": {developer: true}, "unknown": {unknown: true}} {
		t.Run(name, func(t *testing.T) {
			service := seats(keeping(inSeat()), &server{}, h)
			assert.ErrorIs(t, service.MayStart(t.Context(), "b1"), registeredbot.ErrDeveloperMode)
			assert.NoError(t, service.MayStart(t.Context(), "a bot of no seat"))
		})
	}
	assert.NoError(t, seats(keeping(inSeat()), &server{}, &pc{}).MayStart(t.Context(), "b1"))
}

func TestMayStart_SaysADaemonTooOldToAnswerIsToBeUpdated(t *testing.T) {
	old := seats(keeping(inSeat()), &server{}, &pc{unknown: true, old: true})
	silent := seats(keeping(inSeat()), &server{}, &pc{unknown: true})

	assert.ErrorIs(t, old.MayStart(t.Context(), "b1"), registeredbot.ErrDaemonOld)
	// One that says it runs in a sandbox and keeps none to it.
	keeps := seats(keeping(inSeat()), &server{}, &pc{old: true})
	assert.ErrorIs(t, keeps.MayStart(t.Context(), "b1"), registeredbot.ErrDaemonOld)
	assert.ErrorIs(t, silent.MayStart(t.Context(), "b1"), registeredbot.ErrDeveloperMode)
}

func TestSync_StartsAgainAtTheNextSyncABotThatCouldNotBeStarted(t *testing.T) {
	h := &pc{startErr: registeredbot.ErrDeveloperMode}
	service := seats(keeping(inSeat()), &server{seats: []registeredbot.Seat{filled(&thisPC)}}, h)

	require.ErrorIs(t, service.Sync(t.Context()), registeredbot.ErrDeveloperMode)
	h.startErr = nil
	require.NoError(t, service.Sync(t.Context()))

	assert.Equal(t, []string{"b1", "b1"}, h.startedOwed)
}

func TestSeats_SaysABotIsToBeBroughtAgainWhereTheChoiceIsOfOtherInstructions(t *testing.T) {
	for name, step := range map[string]struct {
		version int
		want    bool
	}{"changed since": {2, true}, "the same": {1, false}} {
		t.Run(name, func(t *testing.T) {
			repository := keeping()
			repository.choices["acme/s1"] = registeredbot.Kept{Organization: "acme", Seat: "s1", Version: step.version}
			service := seats(repository, &server{seats: []registeredbot.Seat{filled(&thisPC)}}, &pc{})

			views, err := service.Seats(t.Context())

			require.NoError(t, err)
			require.Len(t, views, 1)
			assert.Equal(t, step.want, views[0].BringAgain)
		})
	}
}

func TestSync_MakesNoBotOfInstructionsTheOwnerDidNotRead(t *testing.T) {
	repository, h := keeping(), &pc{}
	repository.choices["acme/s1"] = registeredbot.Kept{Organization: "acme", Seat: "s1", Version: 2}

	err := seats(repository, &server{seats: []registeredbot.Seat{filled(&thisPC)}}, h).Sync(t.Context())

	assert.ErrorIs(t, err, registeredbot.ErrSeatChanged)
	assert.Empty(t, h.made)
}

func TestAccept_TakesNoAnswerOfAnotherSeat(t *testing.T) {
	other := filled(&thisPC)
	other.ID = "s2"
	repository, h := keeping(), &pc{}
	s := &server{seats: []registeredbot.Seat{asked()}, answer: other}

	require.Error(t, seats(repository, s, h).Accept(t.Context(), "acme", "q1", 1,
		registeredbot.Choice{Engine: "claude-code"}))

	assert.Empty(t, h.made)
}

func TestSync_MakesTheBotOfOneChoiceUnderOneKeyUntilItIsGone(t *testing.T) {
	repository, h := keeping(), &pc{}
	repository.choices["acme/s1"] = registeredbot.Kept{Organization: "acme", Seat: "s1", Version: 1}
	service := seats(repository, &server{seats: []registeredbot.Seat{filled(&thisPC)}}, h)
	h.fail = map[string]bool{"create": true}

	require.Error(t, service.Sync(t.Context()))
	require.Error(t, service.Sync(t.Context()))
	h.fail, h.gone = nil, true
	require.ErrorIs(t, service.Sync(t.Context()), registeredbot.ErrBotGone)
	h.gone = false
	require.NoError(t, service.Sync(t.Context()))

	require.Len(t, h.made, 4)
	assert.NotEmpty(t, h.made[0].Key)
	assert.Equal(t, h.made[0].Key, h.made[1].Key)
	assert.Equal(t, h.made[0].Key, h.made[2].Key)
	assert.NotEqual(t, h.made[0].Key, h.made[3].Key)
}

// holds is a pc whose bot holds what the owner gave it until taken back.
type holds struct {
	pc
	given    []registeredbot.Given
	takeBack error
}

func (h *holds) Given(context.Context, string) ([]registeredbot.Given, error) {
	return slices.Clone(h.given), nil
}

func (h *holds) TakeBack(_ context.Context, _ string, g registeredbot.Given) error {
	if h.takeBack == nil {
		h.given = slices.DeleteFunc(h.given, func(other registeredbot.Given) bool { return other == g })
	}
	return h.takeBack
}

func TestSync_TakesTheOwnersConnectorsFromABotAndKeepsTellingThemUntilSeen(t *testing.T) {
	mail := registeredbot.Given{Kind: registeredbot.GivenConnector, ID: "c1", Name: "GitHub"}
	repository := keeping(inSeat())
	h := &holds{given: []registeredbot.Given{mail}, takeBack: errors.New("the gateway is away")}
	service := registeredbot.NewService(repository, &server{err: errors.New("signed out")}, h, joinedAcme{},
		time.Now, thisPC)

	require.Error(t, service.Sync(t.Context()))
	assert.Equal(t, []registeredbot.Given{mail}, repository.all["r1"].Withheld, "recorded before it is taken")

	h.takeBack = nil
	require.Error(t, service.Sync(t.Context()), "the seats still cannot be read")
	assert.Empty(t, h.given)
	require.Error(t, service.Sync(t.Context()))
	assert.Equal(t, []registeredbot.Given{mail}, repository.all["r1"].Withheld)

	later := registeredbot.Given{Kind: registeredbot.GivenSecret, ID: "k1", Name: "Key"}
	require.NoError(t, service.SeenWithheld(t.Context(), "r1", []registeredbot.Given{later}))
	assert.Equal(t, []registeredbot.Given{mail}, repository.all["r1"].Withheld, "it was not on the screen")
	require.NoError(t, service.SeenWithheld(t.Context(), "r1", []registeredbot.Given{mail}))
	assert.Empty(t, repository.all["r1"].Withheld)
}

func TestBotDeleted_TakesTheBotOutOfItsSeatOrTheNextSyncDoes(t *testing.T) {
	for name, down := range map[string]error{"at once": nil, "once garam is reached": errors.New("unreachable")} {
		t.Run(name, func(t *testing.T) {
			repository, h := keeping(inSeat()), &pc{}
			s := &server{seats: []registeredbot.Seat{filled(&thisPC)}, removeErr: down}
			service := seats(repository, s, h)

			err := service.BotDeleted(t.Context(), "b1")
			assert.Equal(t, down != nil, err != nil)
			assert.True(t, repository.all["r1"].Gone)
			if down != nil {
				require.Error(t, service.Sync(t.Context()))
				assert.Equal(t, registeredbot.StateActive, repository.all["r1"].State)
				assert.Empty(t, h.named, "nothing is done for a bot that is gone")
				s.removeErr = nil
			}

			// The first may give the seat up, and the next reads it so.
			require.NoError(t, service.Sync(t.Context()))
			require.NoError(t, service.Sync(t.Context()))
			assert.Equal(t, []string{"bot-s1"}, s.removed)
			assert.Equal(t, registeredbot.StateEnded, repository.all["r1"].State)
		})
	}
}

func TestBotDeleted_LeavesTheSeatsOfOtherBots(t *testing.T) {
	repository := keeping(inSeat())
	s := &server{seats: []registeredbot.Seat{filled(&thisPC)}}

	require.NoError(t, seats(repository, s, &pc{}).BotDeleted(t.Context(), "another"))

	assert.Empty(t, s.removed)
	assert.False(t, repository.all["r1"].Gone)
}

func TestBotDeleted_LeavesASeatThatRunsOnAnotherPC(t *testing.T) {
	elsewhere := registeredbot.PC{ID: "pc-2", Name: "laptop"}
	for name, paused := range map[string]registeredbot.Paused{"known": registeredbot.PausedElsewhere, "not yet read": ""} {
		t.Run(name, func(t *testing.T) {
			r := inSeat()
			r.Paused = paused
			repository := keeping(r)
			s := &server{seats: []registeredbot.Seat{filled(&elsewhere)}}
			service := seats(repository, s, &pc{})
			require.NoError(t, service.BotDeleted(t.Context(), "b1"))

			require.NoError(t, service.Sync(t.Context()))

			assert.Empty(t, s.removed)
		})
	}
}

func TestBotDeleted_TakesNothingOutOfASeatItCannotRead(t *testing.T) {
	repository := keeping(inSeat())
	s := &server{seats: []registeredbot.Seat{filled(&thisPC)}, err: errors.New("unreachable")}
	service := seats(repository, s, &pc{})

	require.Error(t, service.BotDeleted(t.Context(), "b1"))
	assert.Empty(t, s.removed)

	s.err = nil
	require.NoError(t, service.Sync(t.Context()))
	assert.Equal(t, []string{"bot-s1"}, s.removed)
}

func TestBring_MakesANewBotForASeatWhoseBotWasDeletedHere(t *testing.T) {
	elsewhere := registeredbot.PC{ID: "pc-2", Name: "laptop"}
	r := inSeat()
	r.Bot, r.Gone, r.Paused = "old", true, registeredbot.PausedElsewhere
	repository, h := keeping(r), &pc{}
	s := &server{seats: []registeredbot.Seat{filled(&elsewhere)}, answer: filled(&thisPC)}

	require.NoError(t, seats(repository, s, h).Bring(t.Context(), "acme", "s1", registeredbot.Choice{Engine: "claude-code"}))

	assert.Empty(t, s.removed)
	require.Len(t, h.made, 1)
	assert.False(t, repository.all["r1"].Gone)
	assert.Equal(t, "b1", repository.all["r1"].Bot, "the one made now, not the deleted one")
}

func TestSync_KeepsASeatWhoseMoveHereLostItsAnswer(t *testing.T) {
	elsewhere := registeredbot.PC{ID: "pc-2", Name: "laptop"}
	r := inSeat()
	r.Bot, r.Gone, r.Paused = "old", true, registeredbot.PausedElsewhere
	repository, h := keeping(r), &pc{}
	s := &server{seats: []registeredbot.Seat{filled(&elsewhere)}, answer: filled(&thisPC),
		moveLost: errors.New("the line dropped")}
	service := seats(repository, s, h)
	require.Error(t, service.Bring(t.Context(), "acme", "s1", registeredbot.Choice{Engine: "claude-code"}))

	require.NoError(t, service.Sync(t.Context()))

	assert.Empty(t, s.removed)
	require.Len(t, h.made, 1)
	assert.Equal(t, "b1", repository.all["r1"].Bot)
}

func TestHoldSeats_KeepsEachRegisteredBotSandboxedOrRefuses(t *testing.T) {
	second := inSeat()
	second.ID, second.Seat, second.Slug, second.Bot = "r2", "s2", "bot-s2", "b2"
	unseated := inSeat()
	unseated.ID, unseated.Seat, unseated.Slug, unseated.Bot = "r3", "", "reg-3", "b3"
	for name, c := range map[string]struct {
		h         pc
		sandboxed []string
		err       error
	}{
		"each":             {sandboxed: []string{"b1", "b2", "b3", "b1", "b2", "b3"}},
		"a daemon too old": {h: pc{old: true}, err: registeredbot.ErrDaemonOld},
	} {
		t.Run(name, func(t *testing.T) {
			h := c.h
			service := seats(keeping(inSeat(), second, unseated), &server{}, &h)

			_, err := service.HoldSeats(t.Context())

			assert.ErrorIs(t, err, c.err)
			assert.ElementsMatch(t, c.sandboxed, h.sandboxed)
		})
	}
}

func TestSync_KeepsASeatsBotSandboxedWhereGaramCannotBeRead(t *testing.T) {
	h := &pc{}
	service := seats(keeping(inSeat()), &server{err: errors.New("no route")}, h)

	require.Error(t, service.Sync(t.Context()))

	assert.Equal(t, []string{"b1"}, h.sandboxed)
}

// A bot a change is under way for is asked again at the next sync, and
// the rest of this one goes on. Holding the seats is refused.
func TestSync_LeavesABusySeatBotToTheNextSync(t *testing.T) {
	h := &pc{sandboxErr: registeredbot.ErrBotBusy}
	service := seats(keeping(inSeat()), &server{seats: []registeredbot.Seat{filled(&thisPC)}}, h)

	require.NoError(t, service.Sync(t.Context()))
	_, err := service.HoldSeats(t.Context())
	assert.ErrorIs(t, err, registeredbot.ErrBotBusy)
	assert.NoError(t, service.Remove(t.Context(), "acme", "s1"))
	assert.Equal(t, []string{"b1", "b1"}, h.sandboxed)
}

// cutOff is the registration of a bot whose owner took the organization
// off this PC.
func cutOff() registeredbot.Registration {
	r := inSeat()
	r.State, r.Disconnected, r.Halted, r.Held = registeredbot.StateEnded, true, true, true
	return r
}

func TestSync_TellsNothingOfAHeldBotAndLeavesItCutOff(t *testing.T) {
	for name, seat := range map[string]registeredbot.Seat{
		"the seat names this PC": filled(&thisPC),
		"the seat names none":    filled(nil),
	} {
		t.Run(name, func(t *testing.T) {
			repository, h := keeping(cutOff()), &pc{}
			s := &server{seats: []registeredbot.Seat{seat}}

			require.NoError(t, seats(repository, s, h).Sync(t.Context()))

			assert.Equal(t, cutOff(), repository.all["r1"])
			assert.Empty(t, s.moved)
			assert.Empty(t, h.startedOwed)
			assert.Zero(t, h.count("tag"))
		})
	}
}

func TestStarted_ConnectsAHeldBotAtTheNextSync(t *testing.T) {
	repository, h := keeping(cutOff()), &pc{}
	service := seats(repository, &server{seats: []registeredbot.Seat{filled(&thisPC)}}, h)

	require.NoError(t, service.Started(t.Context(), "b1"))
	require.NoError(t, service.Sync(t.Context()))

	assert.Equal(t, registeredbot.StateActive, repository.all["r1"].State)
	assert.False(t, repository.all["r1"].Held)
	assert.Empty(t, h.made)
}

func TestSync_ConnectsAHeldBotToASeatFilledSince(t *testing.T) {
	later := filled(&thisPC)
	later.ID = "s2"
	repository, h := keeping(cutOff()), &pc{}

	require.NoError(t, seats(repository, &server{seats: []registeredbot.Seat{later}}, h).Sync(t.Context()))

	assert.Equal(t, registeredbot.StateActive, repository.all["r1"].State)
	assert.False(t, repository.all["r1"].Held)
}

func TestBring_ConnectsAHeldBot(t *testing.T) {
	repository, h := keeping(cutOff()), &pc{}
	s := &server{seats: []registeredbot.Seat{filled(&thisPC)}}

	require.NoError(t, seats(repository, s, h).Bring(t.Context(), "acme", "s1", registeredbot.Choice{}))

	assert.Equal(t, registeredbot.StateActive, repository.all["r1"].State)
}

func TestAccept_ConnectsAHeldBot(t *testing.T) {
	repository, h := keeping(cutOff()), &pc{}
	s := &server{seats: []registeredbot.Seat{asked()}, answer: filled(&thisPC)}

	require.NoError(t, seats(repository, s, h).Accept(t.Context(), "acme", "q1", 1,
		registeredbot.Choice{Engine: "claude-code"}))

	assert.Equal(t, registeredbot.StateActive, repository.all["r1"].State)
}

func TestSync_KeepsARegisteredBotWithNoSeatSandboxedAndLeftRunningByTheSeatsRule(t *testing.T) {
	r := inSeat()
	r.Seat, r.Slug = "", "reg-1"
	ended := r
	ended.ID, ended.Slug, ended.Bot, ended.State, ended.Disconnected = "r2", "reg-2", "b2", registeredbot.StateEnded, true
	h := &pc{developer: true}
	service := seats(keeping(r, ended), &server{err: errors.New("no route")}, h)

	_ = service.Sync(t.Context())

	assert.Equal(t, []string{"b1"}, h.sandboxed)
	assert.NotContains(t, h.done, "halt")
}

func TestHoldSeats_KeepsTheSeatsBotsStoppedUntilItIsReleased(t *testing.T) {
	for name, resume := range map[string]bool{"the switch did not happen": true, "it did": false} {
		t.Run(name, func(t *testing.T) {
			h := &pc{}
			repository := keeping(inSeat())
			service := seats(repository, &server{seats: []registeredbot.Seat{filled(&thisPC)}}, h)

			release, err := service.HoldSeats(t.Context())
			require.NoError(t, err)

			assert.Equal(t, registeredbot.PausedDeveloperMode, repository.all["r1"].Paused)
			assert.Contains(t, h.sandboxed, "b1")
			require.ErrorIs(t, service.MayStart(t.Context(), "b1"), registeredbot.ErrDeveloperMode)
			require.NoError(t, service.Sync(t.Context()))
			assert.Equal(t, registeredbot.PausedDeveloperMode, repository.all["r1"].Paused, "a Sync during the hold")

			require.NoError(t, release(resume))

			assert.Equal(t, resume, repository.all["r1"].Paused == "")
			assert.NoError(t, service.MayStart(t.Context(), "b1"), "the daemon's own word holds from here")
		})
	}
}

func TestHoldSeats_HoldsNothingWhereABotCannotBeKeptInASandbox(t *testing.T) {
	h := &pc{sandboxErr: errors.New("no daemon")}
	repository := keeping(inSeat())
	service := seats(repository, &server{}, h)

	release, err := service.HoldSeats(t.Context())

	require.Error(t, err)
	assert.Nil(t, release)
	assert.Empty(t, repository.all["r1"].Paused)
	assert.NoError(t, service.MayStart(t.Context(), "b1"))
}

// An application for a new seat says which of its two texts is missing,
// and nothing is sent.
func TestApply_NamesWhatANewSeatLacks(t *testing.T) {
	service := seats(keeping(), &server{}, &pc{})

	err := service.Apply(t.Context(), "acme", registeredbot.Application{Instructions: "You review."})
	assert.ErrorIs(t, err, registeredbot.ErrName)
	err = service.Apply(t.Context(), "acme", registeredbot.Application{Name: "Reviewer", Instructions: "  "})
	assert.ErrorIs(t, err, registeredbot.ErrInstructions)
}
