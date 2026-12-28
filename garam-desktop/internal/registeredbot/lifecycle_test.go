package registeredbot_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

func (k *kept) Get(_ context.Context, id string) (registeredbot.Registration, error) {
	r, ok := k.all[id]
	if !ok {
		return registeredbot.Registration{}, registeredbot.ErrUnknown
	}
	return r, nil
}

func (k *kept) ByBot(_ context.Context, bot string) (registeredbot.Registration, bool, error) {
	for _, r := range k.all {
		if r.Bot == bot {
			return r, true, nil
		}
	}
	return registeredbot.Registration{}, false, nil
}

// failing is a Repository whose Save can be made to fail.
type failing struct {
	*kept
	saveFails bool
}

func (f *failing) Save(ctx context.Context, r registeredbot.Registration) error {
	if f.saveFails {
		return errors.New("the database is locked")
	}
	return f.kept.Save(ctx, r)
}

// organization answers a registration as it stands there.
type organization struct {
	registeredbot.Platform
	state registeredbot.State
	ai    registeredbot.AI
	told  time.Time
}

func (o organization) Get(context.Context, string, string) (registeredbot.Remote, error) {
	return registeredbot.Remote{Slug: "reg-1", Name: "Scout", State: o.state, SoulVersion: 1, SOUL: "You help.", AI: o.ai, AIToldAt: o.told}, nil
}

func (o organization) End(context.Context, string, string) error { return nil }

func (o organization) SetIsolation(context.Context, string, string, string) error { return nil }

func (o organization) SetAI(context.Context, string, string, registeredbot.AI) (time.Time, error) {
	return time.Time{}, nil
}

func (o organization) SetLook(context.Context, string, string, participant.Drawn) error { return nil }

// steps is a Hub that notes each step and fails the ones named.
type steps struct {
	registeredbot.Hub
	fail map[string]bool
	done []string
}

func (s *steps) Look(context.Context, string) (participant.Drawn, error) {
	return participant.Drawn{}, nil
}

func (s *steps) do(step string) error {
	s.done = append(s.done, step)
	if s.fail[step] {
		return errors.New(step + " failed")
	}
	return nil
}

func (s *steps) count(step string) int {
	n := 0
	for _, d := range s.done {
		if d == step {
			n++
		}
	}
	return n
}

func (s *steps) CreateBot(context.Context, string, string, string) (string, error) {
	return "b1", s.do("create")
}
func (s *steps) Contain(context.Context, string) error             { return s.do("contain") }
func (s *steps) Tag(context.Context, string, string) error         { return s.do("tag") }
func (s *steps) Untag(context.Context, string, string) error       { return s.do("untag") }
func (s *steps) Halt(context.Context, string) error                { return s.do("halt") }
func (s *steps) RequireSandbox(context.Context, string) error      { return nil }
func (s *steps) DeveloperMode(context.Context) (bool, bool)        { return false, true }
func (s *steps) Release(context.Context, string) error             { return s.do("release") }
func (s *steps) Remove(context.Context, string) error              { return s.do("remove") }
func (s *steps) Ended(context.Context, string, string)             { s.done = append(s.done, "ended") }
func (s *steps) Isolation(context.Context, string) (string, error) { return "isolated", nil }
func (s *steps) AI(context.Context, string) (registeredbot.AI, error) {
	return registeredbot.AI{}, nil
}

func accepted() *kept {
	return &kept{all: map[string]registeredbot.Registration{
		"r1": {ID: "r1", Organization: "acme", Slug: "reg-1", Name: "Scout", State: registeredbot.StateRequested, Isolation: "isolated"},
	}}
}

func TestSync_KeepsTheBotAtOnceAndContainsItOnTheNextSyncWhereItCouldNotBe(t *testing.T) {
	repository := accepted()
	h := &steps{fail: map[string]bool{"contain": true}}
	service := registeredbot.NewService(repository, organization{state: registeredbot.StateActive}, h, noOrganizations{}, time.Now, registeredbot.PC{})

	require.Error(t, service.Sync(t.Context()))
	held := repository.all["r1"]
	assert.Equal(t, "b1", held.Bot, "the bot is kept, so a stop here leaves a record of it")
	assert.NotEqual(t, registeredbot.StateActive, held.State, "and it is not active before it is contained")
	_, ok, err := service.Active(t.Context(), "b1")
	require.NoError(t, err)
	assert.False(t, ok, "so nothing is carried to it and nothing is done as it")
	assert.Zero(t, h.count("remove"), "and it is not removed to hide the failure")
	assert.Zero(t, h.count("tag"))

	h.fail["contain"] = false
	require.NoError(t, service.Sync(t.Context()))

	assert.Equal(t, registeredbot.StateActive, repository.all["r1"].State)
	assert.Equal(t, 1, h.count("create"), "the bot is not made twice")
	assert.Equal(t, 2, h.count("contain"))
	assert.Equal(t, 1, h.count("tag"))
}

func TestSync_RemovesABotItCouldNotKeep(t *testing.T) {
	repository := &failing{kept: accepted(), saveFails: true}
	h := &steps{}
	service := registeredbot.NewService(repository, organization{state: registeredbot.StateActive}, h, noOrganizations{}, time.Now, registeredbot.PC{})

	require.Error(t, service.Sync(t.Context()))

	assert.Equal(t, 1, h.count("remove"), "a bot no record names would be found by nobody")
	assert.Zero(t, h.count("contain"))
}

func TestEnd_IsFinishedByTheNextSyncWhicheverStepFailedAndTheOwnerIsToldOnce(t *testing.T) {
	for _, step := range []string{"halt", "untag", "release"} {
		t.Run(step, func(t *testing.T) {
			repository := &kept{all: map[string]registeredbot.Registration{
				"r1": {ID: "r1", Organization: "acme", Slug: "reg-1", Name: "Scout", State: registeredbot.StateActive, Bot: "b1"},
			}}
			h := &steps{fail: map[string]bool{step: true}}
			service := registeredbot.NewService(repository, organization{state: registeredbot.StateActive}, h, noOrganizations{}, time.Now, registeredbot.PC{})

			require.Error(t, service.End(t.Context(), "r1"), "the clean-up could not finish")
			assert.Equal(t, registeredbot.StateEnded, repository.all["r1"].State, "the bot has no standing meanwhile")
			assert.False(t, repository.all["r1"].Disconnected)
			assert.Zero(t, h.count("ended"), "the bot is not cut off yet, so nothing is told")

			h.fail[step] = false
			require.NoError(t, service.Sync(t.Context()))
			require.NoError(t, service.Sync(t.Context()), "finished once")

			assert.True(t, repository.all["r1"].Disconnected)
			assert.Equal(t, 2, h.count(step), "the step that failed ran again, and no more")
			assert.Equal(t, 1, h.count("ended"), "the owner is told once")
			assert.Zero(t, h.count("remove"), "and the bot stays")
		})
	}
}

func TestSync_StopsAnEndedBotOnceHoweverOftenTheRestOfTheEndFails(t *testing.T) {
	repository := &kept{all: map[string]registeredbot.Registration{
		"r1": {ID: "r1", Organization: "acme", Slug: "reg-1", Name: "Scout", State: registeredbot.StateActive, Bot: "b1"},
	}}
	h := &steps{fail: map[string]bool{"release": true}}
	service := registeredbot.NewService(repository, organization{state: registeredbot.StateEnded}, h, noOrganizations{}, time.Now, registeredbot.PC{})

	for range 3 {
		require.Error(t, service.Sync(t.Context()))
	}

	assert.Equal(t, 3, h.count("release"), "the step that fails is repeated")
	assert.Equal(t, 1, h.count("halt"), "and the bot, which its owner may have started again, is not stopped again")
}

// leaving is an organization that answers a read only after the person
// tried to leave it.
type leaving struct {
	organization
	leave func()
}

func (l leaving) Get(ctx context.Context, org, slug string) (registeredbot.Remote, error) {
	l.leave()
	return l.organization.Get(ctx, org, slug)
}

func TestLeave_BesideASyncThatReadTheRegistrationAsActiveStillEndsIt(t *testing.T) {
	repository := &kept{all: map[string]registeredbot.Registration{
		"r1": {ID: "r1", Organization: "acme", Slug: "reg-1", Name: "Scout", State: registeredbot.StateActive, Bot: "b1", Isolation: "isolated"},
	}}
	h := &steps{}
	var service registeredbot.Service
	left := make(chan error, 1)
	platform := leaving{organization: organization{state: registeredbot.StateActive}, leave: func() {
		done := make(chan struct{})
		go func() {
			left <- service.Leave(context.Background(), "acme")
			close(done)
		}()
		// Leave either runs through here, beside the sync, or waits for it.
		select {
		case <-done:
		case <-time.After(50 * time.Millisecond):
		}
	}}
	service = registeredbot.NewService(repository, platform, h, noOrganizations{}, time.Now, registeredbot.PC{})

	require.NoError(t, service.Sync(t.Context()))
	require.NoError(t, <-left)

	assert.Equal(t, registeredbot.StateEnded, repository.all["r1"].State, "the sync does not write the registration back as active")
	assert.True(t, repository.all["r1"].Disconnected)
}

var opus = registeredbot.AI{Engine: "claude-code", Company: "Anthropic", Model: "claude-opus-5-5"}

// running is a Hub whose bot runs on ai.
type running struct {
	*steps
	ai  registeredbot.AI
	err error
}

func (r *running) AI(context.Context, string) (registeredbot.AI, error) { return r.ai, r.err }

// listening is an organization that notes each AI it was told.
type listening struct {
	organization
	told      []registeredbot.AI
	at        time.Time
	err       error
	isolation error
}

func (l *listening) SetAI(_ context.Context, _, _ string, ai registeredbot.AI) (time.Time, error) {
	l.told = append(l.told, ai)
	return l.at, l.err
}

func (l *listening) SetIsolation(context.Context, string, string, string) error { return l.isolation }

func active() *kept {
	repository := accepted()
	r := repository.all["r1"]
	r.State, r.Bot = registeredbot.StateActive, "b1"
	repository.all["r1"] = r
	return repository
}

func listen() *listening {
	return &listening{
		organization: organization{state: registeredbot.StateActive},
		at:           time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC),
	}
}

func TestSync_AServerThatTakesNoAIIsToldOnceItDoes(t *testing.T) {
	repository, org := active(), listen()
	org.err = registeredbot.ErrUntold
	service := registeredbot.NewService(repository, org, &running{steps: &steps{}, ai: opus}, noOrganizations{}, time.Now, registeredbot.PC{})

	require.NoError(t, service.Sync(t.Context()), "an older server is no failure of the bot's")
	assert.Zero(t, repository.all["r1"].AI, "and nothing is kept as told")
	assert.Zero(t, repository.all["r1"].AIToldAt)

	org.err = nil
	require.NoError(t, service.Sync(t.Context()))
	assert.Equal(t, opus, repository.all["r1"].AI)
	assert.Equal(t, org.at, repository.all["r1"].AIToldAt)
}

func TestSync_AFailedTellingOfTheAIIsReportedAndRepeated(t *testing.T) {
	repository, org := active(), listen()
	org.err = errors.New("the server is away")
	service := registeredbot.NewService(repository, org, &running{steps: &steps{}, ai: opus}, noOrganizations{}, time.Now, registeredbot.PC{})

	require.ErrorIs(t, service.Sync(t.Context()), org.err)
	assert.Zero(t, repository.all["r1"].AI)

	org.err = nil
	require.NoError(t, service.Sync(t.Context()))
	assert.Equal(t, []registeredbot.AI{opus, opus}, org.told)
}

func TestSync_AnIsolationThatCannotBeToldDoesNotKeepTheAIBack(t *testing.T) {
	repository, org := active(), listen()
	r := repository.all["r1"]
	r.Isolation = "on_this_pc"
	repository.all["r1"] = r
	org.isolation = errors.New("the server is away")
	service := registeredbot.NewService(repository, org, &running{steps: &steps{}, ai: opus}, noOrganizations{}, time.Now, registeredbot.PC{})

	require.ErrorIs(t, service.Sync(t.Context()), org.isolation)

	assert.Equal(t, opus, repository.all["r1"].AI)
	assert.Equal(t, "on_this_pc", repository.all["r1"].Isolation, "and the isolation is told on the next Sync")
}

func TestSync_ABotWhoseAIThisPCDoesNotKnowIsNotToldOf(t *testing.T) {
	repository, org := active(), listen()
	r := repository.all["r1"]
	r.AI = opus
	repository.all["r1"] = r
	service := registeredbot.NewService(repository, org, &running{steps: &steps{}}, noOrganizations{}, time.Now, registeredbot.PC{})

	require.NoError(t, service.Sync(t.Context()))

	assert.Empty(t, org.told)
}

func TestSync_ABotThatIsNotOnThisPCIsKeptWithTheAIItsOrganizationAnswers(t *testing.T) {
	repository, org := active(), listen()
	org.organization.ai, org.organization.told = opus, org.at
	hub := &running{steps: &steps{}}
	service := registeredbot.NewService(repository, org, hub, noOrganizations{}, time.Now, registeredbot.PC{})

	require.NoError(t, service.Sync(t.Context()))
	assert.Equal(t, opus, repository.all["r1"].AI)
	assert.Equal(t, org.at, repository.all["r1"].AIToldAt)

	org.organization.ai = registeredbot.AI{}
	require.NoError(t, service.Sync(t.Context()))
	assert.Equal(t, opus, repository.all["r1"].AI, "an answer without one takes nothing away")
	assert.Empty(t, org.told)

	hub.ai = registeredbot.AI{Engine: "codex", Company: "OpenAI"}
	org.organization.ai = opus
	require.NoError(t, service.Sync(t.Context()))
	assert.Equal(t, hub.ai, repository.all["r1"].AI, "what this PC runs goes before the answer")
	assert.Equal(t, []registeredbot.AI{hub.ai}, org.told)
}

// drawn is a Hub that draws each bot it holds with a look of its own.
type drawn struct {
	*steps
	looks map[string]participant.Drawn
}

func (d drawn) Look(_ context.Context, bot string) (participant.Drawn, error) {
	return d.looks[bot], nil
}

// seen is an organization that notes each look it was told.
type seen struct {
	organization
	told []participant.Drawn
	err  error
}

func (s *seen) SetLook(_ context.Context, _, _ string, look participant.Drawn) error {
	s.told = append(s.told, look)
	return s.err
}

func TestSync_TellsHowTheBotIsDrawnOnceAndAgainWhenItChanges(t *testing.T) {
	repository := active()
	org := &seen{organization: organization{state: registeredbot.StateActive}}
	amber := participant.Drawn{Color: "amber", Face: "glasses"}
	hub := drawn{steps: &steps{}, looks: map[string]participant.Drawn{"b1": amber}}
	service := registeredbot.NewService(repository, org, &quiet{hub}, noOrganizations{}, time.Now, registeredbot.PC{})

	require.NoError(t, service.Sync(t.Context()))
	require.NoError(t, service.Sync(t.Context()))
	assert.Equal(t, []participant.Drawn{amber}, org.told)

	teal := participant.Drawn{Color: "teal"}
	hub.looks["b1"] = teal
	require.NoError(t, service.Sync(t.Context()))
	assert.Equal(t, []participant.Drawn{amber, teal}, org.told)
}

func TestSync_ABotShownAsOneWithThePersonalOneIsToldWithThatLook(t *testing.T) {
	repository := active()
	r := repository.all["r1"]
	r.Personal = "mira"
	repository.all["r1"] = r
	org := &seen{organization: organization{state: registeredbot.StateActive}}
	own, personal := participant.Drawn{Color: "lime"}, participant.Drawn{Color: "rose"}
	hub := drawn{steps: &steps{}, looks: map[string]participant.Drawn{"b1": own, "mira": personal}}
	service := registeredbot.NewService(repository, org, &quiet{hub}, noOrganizations{}, time.Now, registeredbot.PC{})

	require.NoError(t, service.Sync(t.Context()))

	assert.Equal(t, []participant.Drawn{personal}, org.told)
}

func TestSync_AServerThatTakesNoLookIsToldOnceItDoes(t *testing.T) {
	repository := active()
	org := &seen{organization: organization{state: registeredbot.StateActive}, err: registeredbot.ErrUntold}
	look := participant.Drawn{Color: "amber"}
	hub := drawn{steps: &steps{}, looks: map[string]participant.Drawn{"b1": look}}
	service := registeredbot.NewService(repository, org, &quiet{hub}, noOrganizations{}, time.Now, registeredbot.PC{})

	require.NoError(t, service.Sync(t.Context()), "an older server is no failure of the bot's")
	assert.Zero(t, repository.all["r1"].Look, "and nothing is kept as told")

	org.err = nil
	require.NoError(t, service.Sync(t.Context()))
	assert.Equal(t, look, repository.all["r1"].Look)
}

// quiet is a drawn Hub whose bot runs on nothing this PC knows.
type quiet struct{ drawn }

func (quiet) AI(context.Context, string) (registeredbot.AI, error) { return registeredbot.AI{}, nil }

// noOrganizations is a PC that joined none, which follows no seat.
type noOrganizations struct{}

func (noOrganizations) IDs(context.Context) ([]string, error) { return nil, nil }

func (s *steps) Given(context.Context, string) ([]registeredbot.Given, error) { return nil, nil }

func (s *steps) Hold(context.Context, string) (func(context.Context) error, error) {
	return func(context.Context) error { return nil }, nil
}

func (s *steps) KeepsMemory() bool { return false }
