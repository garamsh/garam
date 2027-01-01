package daemon

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/screen"
)

// messageInHand puts the task of the message id in hand of ada, as her host reports one.
func messageInHand(t *testing.T, svc Service, id string) {
	t.Helper()
	taskInHand(t, svc, "task-of-"+id)
	s := svc.(*service)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.activity["ada"].currentMessage = id
}

// TestScreenSocket_OnlyTheTaskOfAMessageThatConfirmsTheScreenHasItsCallsAnswered holds MSG-19: the
// confirmation is of the message it was given with, so a task of another message, one of no message,
// and one of a message already done are refused, whatever ran before them.
func TestScreenSocket_OnlyTheTaskOfAMessageThatConfirmsTheScreenHasItsCallsAnswered(t *testing.T) {
	s, place, provider, svc := socketAccess(t, v1alpha1.PlacePC, screenBot("true"))
	s.tools.screens = hubOf(t, &screenLauncher{target: &screenTarget{}}, time.Hour)
	socket := screenSocketOf(t, s, place, provider)
	for id, confirms := range map[string]bool{"asked": true, "other": false} {
		_, err := svc.GiveMessage("ada", id, v1alpha1.NewMessage{Content: "hello", ScreenConfirmed: confirms})
		require.NoError(t, err)
	}
	open := map[string]any{"target": "browser", "url": "https://allowed.test/"}
	answered := func(what string) {
		t.Helper()
		text, isErr := screenCall(t, socket, "screen_open", open)
		assert.False(t, isErr, "%s: %s", what, text)
	}
	refused := func(what string) {
		t.Helper()
		text, isErr := screenCall(t, socket, "screen_open", open)
		assert.True(t, isErr, what)
		assert.Contains(t, text, screen.CodeNotConfirmed, what)
	}

	messageInHand(t, svc, "asked")
	answered("the task of a message that confirms")
	messageInHand(t, svc, "other")
	refused("the task of the next message, which does not")
	messageInHand(t, svc, "")
	refused("a task of no message")
	messageInHand(t, svc, "never-given")
	refused("a task of a message the daemon holds no record of")

	_, err := svc.StopMessage("ada", "asked")
	require.NoError(t, err)
	messageInHand(t, svc, "asked")
	refused("a message already done confirms no task")
}

// TestService_AMessagesConfirmationOfTheScreenLastsOverARestartForThatMessageAlone holds MSG-19 over a
// restart of the daemon.
func TestService_AMessagesConfirmationOfTheScreenLastsOverARestartForThatMessageAlone(t *testing.T) {
	dir := t.TempDir()
	start := func() *service {
		svc, err := NewService(Options{
			StateDir: filepath.Join(dir, "state"), DeclarationsDir: filepath.Join(dir, "declarations"),
			BindingsDir: filepath.Join(dir, "bindings"),
		})
		require.NoError(t, err)
		return svc.(*service)
	}
	first := start()
	putAdaWith(t, first, screenBot("true"))
	for id, confirms := range map[string]bool{"asked": true, "other": false} {
		_, err := first.GiveMessage("ada", id, v1alpha1.NewMessage{Content: "hello", ScreenConfirmed: confirms})
		require.NoError(t, err)
	}

	again := start()

	again.mu.Lock()
	defer again.mu.Unlock()
	assert.True(t, again.screenConfirmedLocked("ada", "asked"))
	assert.False(t, again.screenConfirmedLocked("ada", "other"))
}
