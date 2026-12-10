package daemon_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	botpkg "github.com/garamsh/garam/bot/internal/bot"
	"github.com/garamsh/garam/bot/internal/daemon"
)

func TestAGivenMessageReachesTheInboxAndTakingItLeavesNothingToRunAndItsIdentifierHeld(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "mira", "", "Game Lead")
	inbox := filepath.Join(daemon.InboxDir(f.opts.StateDir), "mira", "task-1")

	_, err := svc.GiveMessage("mira", "task-1", "hello")
	require.NoError(t, err)
	content, err := os.ReadFile(inbox)
	require.NoError(t, err)
	assert.Equal(t, "hello", string(content))

	// The host child ends the task, and the client takes it before the child acknowledged it.
	records := botpkg.NewMessageRecords(filepath.Join(daemon.MessagesDir(f.opts.StateDir), "mira"))
	require.NoError(t, records.Finish("task-1", agent.OutcomeCompleted, "hi", time.Now()))
	require.NoError(t, svc.TakeMessage("mira", "task-1"))
	assert.NoFileExists(t, inbox, "a taken message is not left to run")

	// The identifier ran a task, so a start keeps it held.
	svc = f.start(t)
	_, err = svc.Message("mira", "task-1")
	assert.ErrorIs(t, err, daemon.ErrNotFound)
	_, err = svc.GiveMessage("mira", "task-1", "again")
	assert.ErrorIs(t, err, daemon.ErrMessageHeld)
	assert.NoFileExists(t, inbox)
}

func TestAStartDropsARecordWhoseMessageNeverReachedTheInbox(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "mira", "", "Game Lead")
	_, err := svc.GiveMessage("mira", "kept", "hello")
	require.NoError(t, err)
	records := botpkg.NewMessageRecords(filepath.Join(daemon.MessagesDir(f.opts.StateDir), "mira"))
	require.NoError(t, records.Create("lost", time.Now()))

	svc = f.start(t)

	_, err = svc.Message("mira", "lost")
	assert.ErrorIs(t, err, daemon.ErrNotFound)
	// Control: the one whose message waits in the inbox is kept.
	_, err = svc.Message("mira", "kept")
	assert.NoError(t, err)
}
