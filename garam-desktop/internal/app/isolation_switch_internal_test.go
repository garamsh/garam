package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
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
}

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

func (s *switching) Run(_ context.Context, _ string, args ...string) ([]byte, error) {
	verb := args[1]
	if verb == "isolation-off" {
		s.heldAtOff = s.turnsHeld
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
	}
	return nil, nil
}

func (s *switching) SwitchFacts(_ context.Context, bot string) (place.SwitchFacts, error) {
	return s.facts[bot], nil
}

func (s *switching) Daemon(context.Context) (place.DaemonStatus, error) {
	return place.DaemonStatus{Unisolated: s.unisolated}, nil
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
			"ada":  {Identity: "id-ada", Harness: "claude-code"},
			"seat": {Identity: "id-seat"},
		},
		accounts: []place.EngineAccount{{ID: "other", BotIdentity: "id-ben"}, {ID: "own", BotIdentity: "id-ada"}},
	}
	return pc, &IsolationSwitchService{
		runner: pc, place: pc, seats: pc, turns: pc, wait: 20 * time.Millisecond, look: time.Millisecond,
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
			s.facts["ada"] = place.SwitchFacts{Identity: "id-ada", Confined: true, APIKey: true}
		}, SwitchNotAllowed},
		"no login of its own": {func(s *switching) { s.accounts = s.accounts[:1] }, SwitchNeedsSignIn},
		"a task in hand": {func(s *switching) {
			s.facts["ada"] = place.SwitchFacts{Identity: "id-ada", Busy: true, APIKey: true}
		}, SwitchBusy},
		"a daemon with no identity": {func(s *switching) { s.facts["ada"] = place.SwitchFacts{APIKey: true} }, SwitchFailed},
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
		"nothing":                     {"claude-code", func(*switching) {}, SwitchReady},
		"a login to make":             {"claude-code", func(s *switching) { s.accounts = nil }, SwitchNeedsSignIn},
		"an engine with no own login": {"opencode", func(*switching) {}, SwitchNoOwnSignIn},
		"a turn that waits":           {"claude-code", func(s *switching) { s.turns = map[string][]string{"ada": {"waiting"}} }, SwitchBusy},
	} {
		t.Run(name, func(t *testing.T) {
			pc, service := aSwitch()
			pc.facts["ada"] = place.SwitchFacts{Identity: "id-ada", Harness: c.harness}
			c.change(pc)

			got := service.Preview(t.Context(), "ada")

			assert.Equal(t, c.want, got.Outcome)
			assert.Empty(t, pc.did)
		})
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
