package participant_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
