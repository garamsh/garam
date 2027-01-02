package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/garam-desktop/internal/stopped"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
)

// switching is a PC with the bot "ada", which has its own login, a
// seat's bot "seat" that runs, and a program that writes at once. did is
// what was done, in order.
type switching struct {
	did        []string
	facts      map[string]place.SwitchFacts
	accounts   []place.EngineAccount
	unisolated []string
	registered bool
	// deaf is a daemon that reads no entry.
	deaf      bool
	password  error
	removeErr error
	held      bool
	// turns are the hub's tasks that have not ended. stuck is a daemon
	// that ends none, and turnsHeld whether none is given now.
	turns     map[string][]string
	stuck     bool
	turnsHeld bool
	// heldAtOff is turnsHeld when the password was asked.
	heldAtOff bool
	// kept are the bots kept as stopped.
	kept []stopped.Bot
	// seatRuns is the registration of "seat" as it is after it stopped.
	seatNow *registeredbot.Registration
	// onCtx is the context's error when isolation-on was run.
	onCtx error
	// left is called once the program has written, as a caller leaving.
	left func()
	// changed is the daemon's record of changes, newest first.
	changed    []place.BotChange
	changedErr error
	// working are the leads with a worker not yet finished, and
	// workersHeld whether none begins now. stopFails fails their stop.
	working                       map[string]bool
	workersHeld, heldWorkersAtOff bool
	stopFails                     error
	// unkept is a repository that keeps nothing.
	unkept error
}

func (s *switching) Keep(_ context.Context, bots []stopped.Bot) error {
	if s.unkept != nil {
		return s.unkept
	}
	for _, one := range bots {
		s.kept = append(slices.DeleteFunc(s.kept, func(k stopped.Bot) bool { return k.Name == one.Name }), one)
	}
	return nil
}

func (s *switching) Forget(_ context.Context, name string) error {
	s.kept = slices.DeleteFunc(s.kept, func(k stopped.Bot) bool { return k.Name == name })
	return nil
}

// stops is the fake's side as the repository, whose List is not the
// registrations'.
type stops struct{ *switching }

func (s stops) List(context.Context) ([]stopped.Bot, error) { return slices.Clone(s.kept), nil }

func (s *switching) HoldTurns([]string) func() {
	s.turnsHeld = true
	return func() { s.turnsHeld = false }
}

func (s *switching) Turns(_ context.Context, bot string) ([]string, error) {
	return slices.Clone(s.turns[bot]), nil
}

func (s *switching) StopWork(_ context.Context, id string) error {
	s.did = append(s.did, "end "+id)
	for bot := range s.turns {
		if !s.stuck {
			s.turns[bot] = slices.DeleteFunc(s.turns[bot], func(turn string) bool { return turn == id })
		}
	}
	return nil
}

type exitCode int

func (e exitCode) Error() string { return "exit" }
func (e exitCode) ExitCode() int { return int(e) }

func (s *switching) Run(ctx context.Context, _ string, args ...string) ([]byte, error) {
	verb := args[1]
	if verb == "isolation-on" {
		s.onCtx = ctx.Err()
	}
	if verb == "isolation-off" {
		s.heldAtOff, s.heldWorkersAtOff = s.turnsHeld, s.workersHeld
		if s.left != nil {
			s.left()
		}
	}
	if verb == "isolation-off" && s.password != nil {
		return nil, s.password
	}
	s.did = append(s.did, verb)
	switch {
	case s.deaf:
	case verb == "isolation-off":
		s.unisolated = []string{"ada"}
	default:
		s.unisolated = nil
		for bot, facts := range s.facts {
			if slices.ContainsFunc(args, func(a string) bool { return strings.HasSuffix(a, "="+facts.Identity) }) {
				facts.KeptOff = false
				s.facts[bot] = facts
			}
		}
	}
	return nil, nil
}

func (s *switching) SwitchFacts(_ context.Context, bot string) (place.SwitchFacts, error) {
	return s.facts[bot], nil
}

func (s *switching) Daemon(context.Context) (place.DaemonStatus, error) {
	return place.DaemonStatus{Unisolated: s.unisolated}, nil
}

func (s *switching) KeptWithoutEffect(context.Context) ([]string, error) {
	var bots []string
	for bot, facts := range s.facts {
		if facts.KeptOff && !facts.Unisolatable {
			bots = append(bots, bot)
		}
	}
	slices.Sort(bots)
	return bots, nil
}

func (s *switching) BotChanges(context.Context, string) ([]place.BotChange, error) {
	return slices.Clone(s.changed), s.changedErr
}

func (s *switching) Stop(_ context.Context, bot string, _ place.StopMode) (place.Bot, error) {
	s.did = append(s.did, "stop "+bot)
	return place.Bot{}, nil
}

func (s *switching) Start(_ context.Context, bot string) (place.Bot, error) {
	s.did = append(s.did, "start "+bot)
	return place.Bot{}, nil
}

func (s *switching) OwnAccounts(_ context.Context, harness string) ([]place.EngineAccount, error) {
	if harness != "claude-code" {
		return nil, place.ErrNoAccounts
	}
	return slices.Clone(s.accounts), nil
}

func (s *switching) RemoveEngineAccount(_ context.Context, _, id string) ([]place.EngineAccount, error) {
	s.did = append(s.did, "remove "+id)
	return nil, s.removeErr
}

func (s *switching) Standing(context.Context, string) (string, registeredbot.State, bool, error) {
	return "", registeredbot.StateActive, s.registered, nil
}

func (s *switching) List(context.Context) ([]registeredbot.Registration, error) {
	if s.seatNow != nil {
		return []registeredbot.Registration{*s.seatNow}, nil
	}
	return []registeredbot.Registration{{Seat: "s1", Bot: "seat", State: registeredbot.StateActive}}, nil
}

func (s *switching) HoldSeats(context.Context) (func(bool) error, error) {
	s.did, s.held = append(s.did, "hold"), true
	return func(resume bool) error {
		s.held = false
		if resume {
			s.did = append(s.did, "resume")
		} else {
			s.did = append(s.did, "release")
		}
		return nil
	}, nil
}

func aSwitch() (*switching, *IsolationSwitchService) {
	pc := &switching{
		facts: map[string]place.SwitchFacts{
			"ada":  {Identity: "id-ada", Harness: "claude-code", Unisolatable: true},
			"seat": {Identity: "id-seat"},
		},
		accounts: []place.EngineAccount{{ID: "other", BotIdentity: "id-ben"}, {ID: "own", BotIdentity: "id-ada"}},
	}
	return pc, &IsolationSwitchService{
		stops: stops{pc}, runner: pc, place: pc, seats: pc, turns: pc, workers: pc, wait: 20 * time.Millisecond, look: time.Millisecond,
		name:  func(context.Context, string) (string, error) { return "Ada\nLovelace", nil },
		purge: func() { pc.did = append(pc.did, "purge") },
	}
}

func TestIsolationSwitch_OffKeepsTheOrder(t *testing.T) {
	pc, service := aSwitch()
	ada := pc.facts["ada"]
	ada.Busy = true
	pc.facts["ada"] = ada

	got := service.Off(t.Context(), []string{"ada"}, true)

	assert.Equal(t, IsolationSwitch{Outcome: Switched}, got)
	assert.Equal(t, []string{"stop ada", "hold", "isolation-off", "purge", "release", "start ada"}, pc.did)
}

func TestIsolationSwitch_OffEndsTheGivenAndWaitingTurnsFirst(t *testing.T) {
	pc, service := aSwitch()
	pc.turns = map[string][]string{"ada": {"given", "waiting"}}

	got := service.Off(t.Context(), []string{"ada"}, true)

	assert.Equal(t, IsolationSwitch{Outcome: Switched}, got)
	assert.Equal(t, []string{"end given", "end waiting", "hold", "isolation-off", "purge", "release"}, pc.did)
	assert.True(t, pc.heldAtOff, "no turn is given while the password is asked")
	assert.False(t, pc.turnsHeld)
}

func TestIsolationSwitch_OffAsksForNoPasswordWhileATurnHasNotEnded(t *testing.T) {
	for name, c := range map[string]struct {
		stop bool
		want SwitchOutcome
		did  []string
	}{
		"the owner did not choose to stop it": {false, SwitchBusy, nil},
		"the daemon does not end it":          {true, SwitchFailed, []string{"end waiting"}},
	} {
		t.Run(name, func(t *testing.T) {
			pc, service := aSwitch()
			pc.turns, pc.stuck = map[string][]string{"ada": {"waiting"}}, true

			got := service.Off(t.Context(), []string{"ada"}, c.stop)

			assert.Equal(t, c.want, got.Outcome)
			assert.Equal(t, c.did, pc.did)
			assert.False(t, pc.turnsHeld)
		})
	}
}

func TestIsolationSwitch_OffGivesTheProgramTheNameAndTheIdentity(t *testing.T) {
	_, service := aSwitch()
	runner := &ranArgs{}
	service.runner = runner

	service.Off(t.Context(), []string{"ada"}, false)

	require.NotEmpty(t, runner.all)
	assert.Equal(t, []string{"pkexec", "garam-bot", "isolation-off", "--", "AdaLovelace=id-ada"}, runner.all[0])
}

type ranArgs struct{ all [][]string }

func (r *ranArgs) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	r.all = append(r.all, append([]string{name}, args...))
	return nil, nil
}

func TestIsolationSwitch_OffAsksForNoPasswordWhereItMayNotSwitch(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*switching)
		want   SwitchOutcome
	}{
		"a registered bot": {func(s *switching) { s.registered = true }, SwitchNotAllowed},
		"a confined bot": {func(s *switching) {
			s.facts["ada"] = place.SwitchFacts{Identity: "id-ada", APIKey: true}
		}, SwitchNotAllowed},
		"no login of its own": {func(s *switching) { s.accounts = s.accounts[:1] }, SwitchNeedsSignIn},
		"a task in hand": {func(s *switching) {
			s.facts["ada"] = place.SwitchFacts{Identity: "id-ada", Busy: true, APIKey: true, Unisolatable: true}
		}, SwitchBusy},
		"a daemon with no identity": {func(s *switching) { s.facts["ada"] = place.SwitchFacts{APIKey: true} }, SwitchFailed},
		"a bot the daemon cannot unisolate": {func(s *switching) {
			s.facts["ada"] = place.SwitchFacts{Identity: "id-ada", APIKey: true, Busy: true}
		}, SwitchNotAllowed},
		"a list that cannot be kept": {func(s *switching) { s.unkept = errors.New("no disk") }, SwitchFailed},
	} {
		t.Run(name, func(t *testing.T) {
			pc, service := aSwitch()
			c.change(pc)

			got := service.Off(t.Context(), []string{"ada"}, false)

			assert.Equal(t, c.want, got.Outcome)
			assert.Empty(t, pc.did)
		})
	}
}

func TestIsolationSwitch_OffGoesOnAsItWasWhereAStepFails(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*switching)
		want   SwitchOutcome
		did    []string
	}{
		"the password is not given": {
			func(s *switching) { s.password = exitCode(pkexecDismissed) },
			SwitchRefused,
			[]string{"hold", "resume", "start seat"},
		},
		"the daemon reads no entry": {
			func(s *switching) { s.deaf = true },
			SwitchFailed,
			[]string{"hold", "isolation-off", "isolation-on", "resume", "start seat"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			pc, service := aSwitch()
			c.change(pc)

			got := service.Off(t.Context(), []string{"ada"}, false)

			assert.Equal(t, c.want, got.Outcome)
			assert.Equal(t, c.did, pc.did)
		})
	}
}

func TestIsolationSwitch_OnRemovesTheBotsOwnLoginAlone(t *testing.T) {
	pc, service := aSwitch()
	pc.unisolated = []string{"ada"}

	got := service.On(t.Context(), []string{"ada"})

	assert.Equal(t, IsolationSwitch{Outcome: Switched}, got)
	assert.Equal(t, []string{"isolation-on", "remove own"}, pc.did)
}

func TestIsolationSwitch_OnSaysWhichLoginItLeft(t *testing.T) {
	pc, service := aSwitch()
	pc.removeErr = errors.New("no daemon")

	got := service.On(t.Context(), []string{"ada"})

	assert.Equal(t, IsolationSwitch{Outcome: Switched, LoginLeft: []string{"ada"}}, got)
}

func TestIsolationSwitch_PreviewSaysWhatHoldsItAndDoesNothing(t *testing.T) {
	for name, c := range map[string]struct {
		harness string
		change  func(*switching)
		want    SwitchOutcome
	}{
		"nothing":         {"claude-code", func(*switching) {}, SwitchReady},
		"a login to make": {"claude-code", func(s *switching) { s.accounts = nil }, SwitchNeedsSignIn},
		"a bot the daemon cannot unisolate": {"opencode", func(s *switching) {
			s.facts["ada"] = place.SwitchFacts{Identity: "id-ada", APIKey: true}
		}, SwitchNotAllowed},
		"a turn that waits": {"claude-code", func(s *switching) { s.turns = map[string][]string{"ada": {"waiting"}} }, SwitchBusy},
	} {
		t.Run(name, func(t *testing.T) {
			pc, service := aSwitch()
			pc.facts["ada"] = place.SwitchFacts{Identity: "id-ada", Harness: c.harness, Unisolatable: true}
			c.change(pc)

			got := service.Preview(t.Context(), "ada")

			assert.Equal(t, c.want, got.Outcome)
			assert.Empty(t, pc.did)
		})
	}
}

func TestIsolationSwitch_PreviewSaysTheLatestChangesWithTheBotsNames(t *testing.T) {
	pc, service := aSwitch()
	for i := range changesShown + 1 {
		pc.changed = append(pc.changed, place.BotChange{Bot: "ada", Count: i + 1})
	}
	pc.changed[0].ByBot = "ben"

	got := service.Preview(t.Context(), "ada")

	require.Len(t, got.Changes, changesShown)
	assert.Equal(t, 1, got.Changes[0].Count)
	assert.Equal(t, "Ada\nLovelace", got.Changes[0].ByBot)
	assert.Empty(t, got.Changes[1].ByBot)
}

func TestIsolationSwitch_PreviewSaysWhetherTheRecordWasRead(t *testing.T) {
	for want, err := range map[RecordState]error{
		RecordRead:        nil,
		RecordUnsupported: place.ErrUnsupported,
		RecordFailed:      errors.New("the record is a folder"),
	} {
		pc, service := aSwitch()
		pc.changedErr = err

		got := service.Preview(t.Context(), "ada")

		assert.Equal(t, want, got.Record)
		assert.Empty(t, got.Changes)
	}
}

func TestIsolationSwitch_PreviewNamesTheSeatsBotsItStops(t *testing.T) {
	pc, service := aSwitch()

	got := service.Preview(t.Context(), "ada")

	assert.Equal(t, []string{"Ada\nLovelace"}, got.Stops)
	assert.Empty(t, pc.did)
}

func TestEarlierMode_SaysWhetherTheOldSettingIsStillThere(t *testing.T) {
	file := filepath.Join(t.TempDir(), "developer-mode")
	s := &IsolationSwitchService{earlierFile: file}

	kept, err := s.EarlierMode()
	require.NoError(t, err)
	assert.False(t, kept)

	require.NoError(t, os.WriteFile(file, nil, 0o600))
	kept, err = s.EarlierMode()
	require.NoError(t, err)
	assert.True(t, kept)
}

func TestIsolationSwitch_OffTakesBackASettingItCannotSayWasNotWritten(t *testing.T) {
	for name, c := range map[string]struct {
		password error
		leaves   bool
		want     []string
	}{
		"the program fails":   {errors.New("broke"), false, []string{"hold", "isolation-on", "resume", "start seat"}},
		"the caller leaves":   {errors.New("killed"), true, []string{"hold", "isolation-on", "resume", "start seat"}},
		"there is no pkexec":  {exec.ErrNotFound, false, []string{"hold", "resume", "start seat"}},
		"the password is not": {exitCode(pkexecNotAuthorized), false, []string{"hold", "resume", "start seat"}},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			pc, service := aSwitch()
			pc.password = c.password
			if c.leaves {
				pc.left = cancel
			}

			got := service.Off(ctx, []string{"ada"}, false)

			assert.NotEqual(t, Switched, got.Outcome)
			assert.Equal(t, c.want, pc.did)
			assert.NoError(t, pc.onCtx, "taken back though the caller left")
		})
	}
}

func TestIsolationSwitch_ASeatsBotWaitsForEveryBotToBeIsolated(t *testing.T) {
	pc, service := aSwitch()

	got := service.Off(t.Context(), []string{"ada"}, false)

	require.Equal(t, IsolationSwitch{Outcome: Switched}, got)
	assert.Equal(t, []stopped.Bot{{Name: "seat", Seat: "s1"}}, pc.kept)
	assert.NotContains(t, pc.did, "start seat")

	got = service.On(t.Context(), []string{"ada"})

	require.Equal(t, IsolationSwitch{Outcome: Switched}, got)
	assert.Equal(t, "start seat", pc.did[len(pc.did)-1])
	assert.Empty(t, pc.kept)
}

func TestIsolationSwitch_ASeatsBotMovedOrCutOffSinceIsNotStarted(t *testing.T) {
	for name, now := range map[string]registeredbot.Registration{
		"ended":             {Seat: "s1", Bot: "seat", State: registeredbot.StateEnded},
		"disconnected":      {Seat: "s1", Bot: "seat", State: registeredbot.StateActive, Disconnected: true},
		"halted":            {Seat: "s1", Bot: "seat", State: registeredbot.StateActive, Halted: true},
		"put aside":         {Seat: "s1", Bot: "seat", State: registeredbot.StateActive, Aside: true},
		"seat moved away":   {Seat: "s1", Bot: "seat", State: registeredbot.StateActive, Paused: registeredbot.PausedElsewhere},
		"fills another one": {Seat: "s2", Bot: "seat", State: registeredbot.StateActive},
	} {
		t.Run(name, func(t *testing.T) {
			pc, service := aSwitch()
			pc.kept, pc.seatNow = []stopped.Bot{{Name: "seat", Seat: "s1"}}, &now

			service.On(t.Context(), nil)

			assert.NotContains(t, pc.did, "start seat")
			assert.Empty(t, pc.kept)
		})
	}
}

func TestResumeStopped_StartsWhatAnEarlierRunLeftStopped(t *testing.T) {
	pc, service := aSwitch()
	pc.kept = []stopped.Bot{{Name: "ada"}, {Name: "seat", Seat: "s1"}}

	ResumeStopped(t.Context(), service)

	assert.Equal(t, []string{"start ada", "start seat"}, pc.did)
	assert.Empty(t, pc.kept)
}

func TestIsolationSwitch_OffAsksNothingOfABotAlreadyWithout(t *testing.T) {
	pc, service := aSwitch()
	pc.unisolated = []string{"ada"}

	got := service.Off(t.Context(), []string{"ada"}, true)

	assert.Equal(t, IsolationSwitch{Outcome: Switched}, got)
	assert.Empty(t, pc.did)
}

// arriving has a task arrive for the bot once its first are read.
type arriving struct{ *switching }

func (a arriving) Turns(ctx context.Context, bot string) ([]string, error) {
	ids, err := a.switching.Turns(ctx, bot)
	if !slices.Contains(a.turns[bot], "later") {
		a.turns[bot] = append(a.turns[bot], "later")
	}
	return ids, err
}

func TestIsolationSwitch_OffWaitsForTheTurnsItEndedAlone(t *testing.T) {
	pc, service := aSwitch()
	pc.turns = map[string][]string{"ada": {"given"}}
	service.turns = arriving{pc}

	got := service.Off(t.Context(), []string{"ada"}, true)

	assert.Equal(t, IsolationSwitch{Outcome: Switched}, got)
}

func TestIsolationSwitch_OnGoesOnThoughTheNameCannotBeRead(t *testing.T) {
	pc, service := aSwitch()
	pc.unisolated = []string{"ada"}
	service.name = func(context.Context, string) (string, error) { return "", errors.New("gone") }

	got := service.On(t.Context(), []string{"ada"})

	assert.Equal(t, IsolationSwitch{Outcome: Switched}, got)
}

func TestIsolationSwitch_OnSaysSoWhereTheDaemonHasNotTakenIt(t *testing.T) {
	pc, service := aSwitch()
	pc.unisolated, pc.deaf = []string{"ada"}, true

	got := service.On(t.Context(), []string{"ada"})

	assert.Equal(t, SwitchFailed, got.Outcome)
}

// window is a password window left open until answered.
type window struct {
	*switching
	open, answered chan struct{}
	mu             sync.Mutex
	ran            []string
}

func (w *window) Run(_ context.Context, _ string, args ...string) ([]byte, error) {
	w.mu.Lock()
	w.ran = append(w.ran, args[1]+" "+args[len(args)-1])
	w.mu.Unlock()
	if args[1] == "isolation-off" {
		close(w.open)
		<-w.answered
		return nil, exitCode(pkexecDismissed)
	}
	return nil, nil
}

func (w *window) did() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.ran)
}

func TestIsolationSwitch_APasswordWindowHoldsItsOwnBotAlone(t *testing.T) {
	pc, service := aSwitch()
	pc.facts["ben"] = place.SwitchFacts{Identity: "id-ben"}
	asked := &window{switching: pc, open: make(chan struct{}), answered: make(chan struct{})}
	service.runner = asked
	var switches sync.WaitGroup
	switches.Go(func() { service.Off(context.Background(), []string{"ada"}, false) })
	<-asked.open

	other := service.On(t.Context(), []string{"ben"})

	assert.Equal(t, Switched, other.Outcome, "another bot is not kept waiting")
	switches.Go(func() { service.On(context.Background(), []string{"ada"}) })
	assert.Never(t, func() bool { return slices.Contains(asked.did(), "isolation-on AdaLovelace=id-ada") },
		50*time.Millisecond, 5*time.Millisecond, "the same bot waits for its own switch")
	close(asked.answered)
	switches.Wait()
	assert.Contains(t, asked.did(), "isolation-on AdaLovelace=id-ada")
}

// A kept choice comes back into effect when its bot changes back, so it is
// taken back while it takes none.
func TestIsolationSwitch_TakesBackAChoiceThatTakesNoEffect(t *testing.T) {
	pc, service := aSwitch()
	pc.facts["ada"] = place.SwitchFacts{Identity: "id-ada", Harness: "codex", KeptOff: true}

	refused, err := service.takeBackKept(t.Context(), nil)

	require.NoError(t, err)
	assert.Empty(t, refused)
	assert.Contains(t, pc.did, "isolation-on")
	assert.False(t, pc.facts["ada"].KeptOff)
}

func TestIsolationSwitch_LeavesAChoiceThatTakesEffect(t *testing.T) {
	pc, service := aSwitch()
	pc.facts["ada"] = place.SwitchFacts{Identity: "id-ada", Harness: "claude-code", Unisolatable: true, KeptOff: true}

	_, err := service.takeBackKept(t.Context(), nil)

	require.NoError(t, err)
	assert.NotContains(t, pc.did, "isolation-on")
}

func TestIsolationSwitch_DoesNotAskAgainOfARefusedWindow(t *testing.T) {
	pc, service := aSwitch()
	pc.facts["ada"] = place.SwitchFacts{Identity: "id-ada", KeptOff: true}
	service.runner = closedWindow{}

	refused, err := service.takeBackKept(t.Context(), nil)
	require.NoError(t, err)
	require.Equal(t, []string{"ada"}, refused)

	service.runner = pc
	_, err = service.takeBackKept(t.Context(), map[string]bool{"ada": true})
	require.NoError(t, err)
	assert.NotContains(t, pc.did, "isolation-on")
}

// closedWindow is a window the person closed.
type closedWindow struct{}

func (closedWindow) Run(context.Context, string, ...string) ([]byte, error) {
	return nil, exitCode(126)
}

func TestIsolationSwitch_OnSaysSoWhileTheDaemonStillKeepsTheChoice(t *testing.T) {
	pc, service := aSwitch()
	pc.facts["ada"] = place.SwitchFacts{Identity: "id-ada", KeptOff: true}
	pc.deaf = true

	assert.Equal(t, SwitchFailed, service.On(t.Context(), []string{"ada"}).Outcome)
}

func TestIsolationSwitch_OnNamingNoBotWaitsForNoDaemon(t *testing.T) {
	pc, service := aSwitch()
	pc.deaf, pc.unisolated = true, []string{"ada"}

	assert.Equal(t, Switched, service.On(t.Context(), nil).Outcome)
}

func TestIsolationSwitch_DropOwnLoginRemovesTheCurrentEnginesAlone(t *testing.T) {
	pc, service := aSwitch()

	require.NoError(t, service.DropOwnLogin(t.Context(), "ada"))
	assert.Equal(t, []string{"remove own"}, pc.did)

	pc.did, pc.unisolated = nil, []string{"ada"}
	require.NoError(t, service.DropOwnLogin(t.Context(), "ada"))
	assert.Empty(t, pc.did, "a bot without isolation runs on it")
}

func (s *switching) HoldBots([]string) (release func()) {
	s.workersHeld = true
	return func() { s.workersHeld = false }
}

func (s *switching) Unfinished(_ context.Context, bot string) (bool, error) {
	return s.working[bot], nil
}

func (s *switching) StopBot(_ context.Context, bot string, _ worker.Why) error {
	if s.stopFails != nil {
		return s.stopFails
	}
	if !s.working[bot] {
		return nil
	}
	delete(s.working, bot)
	s.did = append(s.did, "stop workers "+bot)
	return nil
}

// A worker keeps a bot from being switched unasked, and is stopped
// before the password where the owner chose so (ADR-0505 decision 12).
func TestIsolationSwitch_StopsABotsWorkersBeforeItSwitches(t *testing.T) {
	pc, service := aSwitch()
	pc.working = map[string]bool{"ada": true}

	assert.Equal(t, SwitchBusy, service.Preview(t.Context(), "ada").Outcome)
	assert.Equal(t, IsolationSwitch{Outcome: SwitchBusy, Bot: "ada"}, service.Off(t.Context(), []string{"ada"}, false))
	assert.True(t, pc.working["ada"])
	assert.Empty(t, pc.did)

	pc.stopFails = errors.New("the daemon is off")
	assert.Equal(t, SwitchFailed, service.Off(t.Context(), []string{"ada"}, true).Outcome)
	assert.NotContains(t, pc.did, "isolation-off")
	pc.stopFails = nil

	require.Equal(t, Switched, service.Off(t.Context(), []string{"ada"}, true).Outcome)
	require.NotEmpty(t, pc.did)
	assert.Equal(t, "stop workers ada", pc.did[0])
	assert.True(t, pc.heldWorkersAtOff)
	assert.False(t, pc.workersHeld)

	pc.working, pc.did = map[string]bool{"ada": true}, nil
	require.Equal(t, Switched, service.On(t.Context(), []string{"ada"}).Outcome)
	require.NotEmpty(t, pc.did)
	assert.Equal(t, "stop workers ada", pc.did[0])
	assert.False(t, pc.workersHeld)
}

// A worker that would not stop holds no switch on, since it runs
// isolated as every worker does, and the answer names its bot.
func TestIsolationSwitch_OnSaysWhichWorkersWouldNotStop(t *testing.T) {
	pc, service := aSwitch()
	pc.unisolated, pc.stopFails = []string{"ada"}, errors.New("the daemon is off")

	got := service.On(t.Context(), []string{"ada"})

	assert.Equal(t, IsolationSwitch{Outcome: Switched, WorkersLeft: []string{"ada"}}, got)
}
