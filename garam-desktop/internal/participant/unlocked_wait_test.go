package participant_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/engine"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// within fails the test where f does not return in time.
func within(t *testing.T, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); f() }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s was blocked while the Bot's task ran", what)
	}
}

func TestSetEngine_DoesNotHoldTheRepositoryWhileTheDaemonWaits(t *testing.T) {
	daemon := &bots{held: map[string]bool{}}
	s := serviceOver(t, daemon)
	mira, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira"})
	require.NoError(t, err)
	daemon.waiting, daemon.release = make(chan struct{}, 1), make(chan struct{})

	result := make(chan error, 1)
	go func() {
		_, err := s.SetEngine(context.Background(), mira.ID, "pi")
		result <- err
	}()
	<-daemon.waiting

	within(t, "creating a Bot", func() {
		_, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Ola"})
		assert.NoError(t, err)
	})
	within(t, "repairing", func() { assert.NoError(t, s.Repair(t.Context())) })

	close(daemon.release)
	require.NoError(t, <-result)
	got, err := s.List(t.Context())
	require.NoError(t, err)
	harness := map[string]string{}
	for _, p := range got {
		harness[p.ID] = p.Harness
	}
	assert.Equal(t, "pi", harness[mira.ID], "the choice is kept after the daemon took it")
}

func TestSetModel_DoesNotHoldTheRepositoryWhileTheDaemonWaits(t *testing.T) {
	daemon := &bots{held: map[string]bool{}}
	s := serviceOver(t, daemon)
	mira, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira"})
	require.NoError(t, err)
	daemon.waiting, daemon.release = make(chan struct{}, 1), make(chan struct{})

	result := make(chan error, 1)
	go func() {
		_, err := s.SetModel(context.Background(), mira.ID, "claude-sonnet-5-5")
		result <- err
	}()
	<-daemon.waiting

	within(t, "creating a Bot", func() {
		_, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Ola"})
		assert.NoError(t, err)
	})

	close(daemon.release)
	require.NoError(t, <-result)
	assert.Equal(t, []string{"mira:claude-sonnet-5-5"}, daemon.models)
}

// changing starts f, which changes a Bot, and answers what it returns.
func changing[T any](f func() (T, error)) <-chan error {
	done := make(chan error, 1)
	go func() {
		_, err := f()
		done <- err
	}()
	return done
}

// queued is long enough for a change started now to have reached its
// turn; a change that has not still ends in the order the test asserts.
const queued = 50 * time.Millisecond

func TestSetModel_QueuedBehindASetEngineIsCheckedAgainstTheNewEngine(t *testing.T) {
	daemon := &bots{held: map[string]bool{}}
	s := serviceOver(t, daemon)
	mira, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira"})
	require.NoError(t, err)
	daemon.waiting, daemon.release = make(chan struct{}, 1), make(chan struct{})

	engineDone := changing(func() (participant.Participant, error) {
		return s.SetEngine(context.Background(), mira.ID, "pi")
	})
	<-daemon.waiting
	// The model is one of the engine the Bot runs on now, not of pi.
	modelDone := changing(func() (participant.Participant, error) {
		return s.SetModel(context.Background(), mira.ID, "claude-sonnet-5-5")
	})
	time.Sleep(queued)
	close(daemon.release)

	require.NoError(t, <-engineDone)
	assert.ErrorIs(t, <-modelDone, engine.ErrUnknownModel)
	assert.Empty(t, daemon.models, "the old engine's model was not written onto the new engine")
}

func TestSetEngine_TwoToDifferentEnginesLeaveTheHubAsTheDaemonWas(t *testing.T) {
	daemon := &bots{held: map[string]bool{}}
	s := serviceOver(t, daemon)
	mira, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira"})
	require.NoError(t, err)
	daemon.waiting, daemon.release = make(chan struct{}, 1), make(chan struct{})

	first := changing(func() (participant.Participant, error) {
		return s.SetEngine(context.Background(), mira.ID, "pi")
	})
	<-daemon.waiting
	second := changing(func() (participant.Participant, error) {
		return s.SetEngine(context.Background(), mira.ID, "codex")
	})
	time.Sleep(queued)
	close(daemon.release)

	require.NoError(t, <-first)
	require.NoError(t, <-second)
	require.Len(t, daemon.set, 2)
	last := daemon.set[1].harness
	assert.Equal(t, "codex", last, "the daemon took them in the order they were asked")
	got, err := s.List(t.Context())
	require.NoError(t, err)
	for _, p := range got {
		if p.ID == mira.ID {
			assert.Equal(t, last, p.Harness, "the hub names the engine the daemon ended on")
		}
	}
}

func TestSetModel_ATurnThatEndsBeforeItsTurnChangesNothing(t *testing.T) {
	daemon := &bots{held: map[string]bool{}}
	s := serviceOver(t, daemon)
	mira, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira"})
	require.NoError(t, err)
	daemon.waiting, daemon.release = make(chan struct{}, 1), make(chan struct{})
	first := changing(func() (participant.Participant, error) {
		return s.SetModel(context.Background(), mira.ID, "claude-sonnet-5-5")
	})
	<-daemon.waiting
	ctx, cancel := context.WithCancel(context.Background())
	second := changing(func() (participant.Participant, error) { return s.SetModel(ctx, mira.ID, "claude-opus-5-5") })
	time.Sleep(queued)
	cancel()

	assert.ErrorIs(t, <-second, context.Canceled)
	close(daemon.release)
	require.NoError(t, <-first)
	assert.Equal(t, []string{"mira:claude-sonnet-5-5"}, daemon.models)
}

func TestSetWorkspaceKind_DoesNotHoldTheRepositoryWhileTheDaemonWaits(t *testing.T) {
	daemon := &bots{held: map[string]bool{}}
	s := serviceOver(t, daemon)
	mira, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira"})
	require.NoError(t, err)
	daemon.waiting, daemon.release = make(chan struct{}, 1), make(chan struct{})

	result := make(chan error, 1)
	go func() {
		_, err := s.SetWorkspaceKind(context.Background(), mira.ID, participant.WorkspaceKinds[0])
		result <- err
	}()
	<-daemon.waiting

	within(t, "creating a Bot", func() {
		_, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Ola"})
		assert.NoError(t, err)
	})

	close(daemon.release)
	require.NoError(t, <-result)
}

// kindOf answers the workspace kind the hub keeps for the bot id.
func kindOf(t *testing.T, s participant.Service, id string) participant.WorkspaceKind {
	t.Helper()
	all, err := s.List(t.Context())
	require.NoError(t, err)
	for _, p := range all {
		if p.ID == id {
			return p.WorkspaceKind
		}
	}
	t.Fatalf("no participant %q", id)
	return ""
}

func TestSetWorkspaceKind_TwoOnOneBotReachTheDaemonAndTheHubInOneOrder(t *testing.T) {
	daemon := &bots{held: map[string]bool{}}
	s := serviceOver(t, daemon)
	mira, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira"})
	require.NoError(t, err)
	daemon.waiting, daemon.release = make(chan struct{}, 1), make(chan struct{})

	first := changing(func() (participant.Participant, error) {
		return s.SetWorkspaceKind(context.Background(), mira.ID, participant.KindContainer)
	})
	<-daemon.waiting
	second := changing(func() (participant.Participant, error) {
		return s.SetWorkspaceKind(context.Background(), mira.ID, participant.KindHostSandbox)
	})
	time.Sleep(queued)
	close(daemon.release)

	require.NoError(t, <-first)
	require.NoError(t, <-second)
	assert.Equal(t, []kindSet{{"mira", participant.KindContainer}, {"mira", participant.KindHostSandbox}}, daemon.moved)
	assert.Equal(t, participant.KindHostSandbox, kindOf(t, s, mira.ID), "the hub names the kind the daemon ended on")
}

func TestSetWorkspaceKind_AFollowingBotIsMovedAgainWhereTheDefaultMovedWhileItWaited(t *testing.T) {
	daemon := &bots{held: map[string]bool{}}
	s := serviceOver(t, daemon)
	mira, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira", WorkspaceKind: participant.KindHostSandbox})
	require.NoError(t, err)
	daemon.waiting, daemon.release = make(chan struct{}, 1), make(chan struct{})

	// Mira follows the default, which is the host sandbox, from now on.
	follows := changing(func() (participant.Participant, error) {
		return s.SetWorkspaceKind(context.Background(), mira.ID, "")
	})
	<-daemon.waiting
	moves := changing(func() (participant.DefaultChange, error) {
		return s.SetWorkspaceDefault(context.Background(), participant.KindContainer)
	})
	time.Sleep(queued)
	close(daemon.release)

	require.NoError(t, <-follows)
	require.NoError(t, <-moves)
	require.NotEmpty(t, daemon.moved)
	assert.Equal(t, participant.KindContainer, daemon.moved[len(daemon.moved)-1].kind,
		"the daemon ended on the default that was kept meanwhile")
	assert.Equal(t, participant.WorkspaceKind(""), kindOf(t, s, mira.ID), "the hub has it follow the default")
}

func TestSetWorkspaceDefault_LeavesABotThatChoseAKindWhileItWaitedForItsTurn(t *testing.T) {
	daemon := &bots{held: map[string]bool{}}
	s := serviceOver(t, daemon)
	mira, err := s.CreateBot(t.Context(), participant.NewBot{Name: "Mira"})
	require.NoError(t, err)
	daemon.waiting, daemon.release = make(chan struct{}, 1), make(chan struct{})

	chooses := changing(func() (participant.Participant, error) {
		return s.SetWorkspaceKind(context.Background(), mira.ID, participant.KindHostSandbox)
	})
	<-daemon.waiting
	moves := changing(func() (participant.DefaultChange, error) {
		return s.SetWorkspaceDefault(context.Background(), participant.KindContainer)
	})
	time.Sleep(queued)
	close(daemon.release)

	require.NoError(t, <-chooses)
	require.NoError(t, <-moves)
	assert.Equal(t, []kindSet{{"mira", participant.KindHostSandbox}}, daemon.moved,
		"the default did not move a bot that has a kind of its own")
	assert.Equal(t, participant.KindHostSandbox, kindOf(t, s, mira.ID))
}
