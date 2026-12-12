package daemon_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	botpkg "github.com/garamsh/garam/bot/internal/bot"
	"github.com/garamsh/garam/bot/internal/daemon"
)

func TestAGivenMessageReachesTheInboxAndTakingItLeavesNothingToRunAndItsIdentifierHeld(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "mira", "", "Game Lead")
	inbox := filepath.Join(daemon.InboxDir(f.opts.StateDir), "mira", "task-1")

	_, err := svc.GiveMessage("mira", "task-1", "hello", nil)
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
	_, err = svc.GiveMessage("mira", "task-1", "again", nil)
	assert.ErrorIs(t, err, daemon.ErrMessageHeld)
	assert.NoFileExists(t, inbox)
}

func TestAStartDropsARecordWhoseMessageNeverReachedTheInbox(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "mira", "", "Game Lead")
	_, err := svc.GiveMessage("mira", "kept", "hello", nil)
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

// envValue stands for a secret a Bot's owner granted, which no file or log of the daemon may hold.
const envValue = "granted-secret-value-7f3a"

func TestMessageEnvironment_IsTheGivenMessagesAloneAndForgottenWhenItsTaskIsDone(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "mira", "", "Game Lead")
	putBot(t, svc, "noa", "", "Game Lead")

	_, err := svc.GiveMessage("mira", "task-1", "hello", map[string]string{"API_KEY": envValue})
	require.NoError(t, err)
	_, err = svc.GiveMessage("mira", "task-2", "hello", nil)
	require.NoError(t, err)
	_, err = svc.GiveMessage("noa", "task-1", "hello", nil)
	require.NoError(t, err)

	assert.Equal(t, map[string]string{"API_KEY": envValue}, svc.MessageEnvironment("mira", "task-1"))
	assert.Equal(t, map[string]string{"API_KEY": envValue}, svc.MessageEnvironment("mira", "task-1"),
		"a task given again after a restart of its workspace is given the variables again")
	assert.Empty(t, svc.MessageEnvironment("mira", "task-2"), "a message given without them has none")
	assert.Empty(t, svc.MessageEnvironment("noa", "task-1"), "another Bot's message of the same identifier has none")
	assert.Empty(t, svc.MessageEnvironment("mira", "task-9"), "a message never given has none")

	records := botpkg.NewMessageRecords(filepath.Join(daemon.MessagesDir(f.opts.StateDir), "mira"))
	require.NoError(t, records.Finish("task-1", agent.OutcomeCompleted, "hi", time.Now()))
	assert.Empty(t, svc.MessageEnvironment("mira", "task-1"), "a task done is never given again")
}

func TestMessageEnvironment_IsForgottenWhenTheMessageIsTakenOrTheBotDeleted(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "mira", "", "Game Lead")
	env := map[string]string{"API_KEY": envValue}

	_, err := svc.GiveMessage("mira", "task-1", "hello", env)
	require.NoError(t, err)
	records := botpkg.NewMessageRecords(filepath.Join(daemon.MessagesDir(f.opts.StateDir), "mira"))
	require.NoError(t, records.Finish("task-1", agent.OutcomeCompleted, "hi", time.Now()))
	require.NoError(t, svc.TakeMessage("mira", "task-1"))
	_, err = svc.GiveMessage("mira", "task-1", "again", nil)
	require.ErrorIs(t, err, daemon.ErrMessageHeld)
	assert.Empty(t, svc.MessageEnvironment("mira", "task-1"), "a taken message runs no more")

	_, err = svc.GiveMessage("mira", "task-2", "hello", env)
	require.NoError(t, err)
	require.NoError(t, svc.DeleteObject(v1alpha1.KindBot, "mira", "", daemon.Precondition{}))
	putBot(t, svc, "mira", "", "Game Lead")
	assert.Empty(t, svc.MessageEnvironment("mira", "task-2"), "a deleted Bot's messages are dropped with it")
}

func TestMessageEnvironment_IsHeldInMemoryAloneAndARestartLosesIt(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "mira", "", "Game Lead")

	_, err := svc.GiveMessage("mira", "task-1", "hello", map[string]string{"API_KEY": envValue})
	require.NoError(t, err)
	_, err = svc.Message("mira", "task-1")
	require.NoError(t, err)
	require.Equal(t, envValue, svc.MessageEnvironment("mira", "task-1")["API_KEY"])

	for _, dir := range []string{f.opts.StateDir, f.opts.DeclarationsDir, f.opts.BindingsDir} {
		require.NoError(t, filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			assert.NotContains(t, string(content), envValue, "%s holds no value", path)
			return nil
		}))
	}
	assert.NotContains(t, f.logs.String(), envValue, "no log holds a value")

	svc = f.start(t)
	assert.Empty(t, svc.MessageEnvironment("mira", "task-1"), "a restarted daemon holds none")
}

func TestGiveMessage_RefusesAnEnvironmentBreakingItsRulesNamingNoValue(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "mira", "", "Game Lead")

	for label, env := range map[string]map[string]string{
		"a name with a dash":     {"API-KEY": envValue},
		"a value holding a NUL":  {"API_KEY": envValue + "\x00"},
		"a value past the bound": {"API_KEY": envValue + strings.Repeat("x", agent.MaxEnvironmentBytes)},
	} {
		_, err := svc.GiveMessage("mira", "task-1", "hello", env)
		require.ErrorIs(t, err, daemon.ErrInvalidRequest, label)
		assert.NotContains(t, err.Error(), envValue, label)
		_, err = svc.Message("mira", "task-1")
		assert.ErrorIs(t, err, daemon.ErrNotFound, "%s: a refused message is not given", label)
	}
	assert.NotContains(t, f.logs.String(), envValue)
}
