package daemon_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	botpkg "github.com/garamsh/garam/bot/internal/bot"
	"github.com/garamsh/garam/bot/internal/daemon"
)

func TestAGivenMessageReachesTheInboxAndTakingItLeavesNothingToRunAndItsIdentifierHeld(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "mira", "", "Game Lead")
	inbox := filepath.Join(daemon.InboxDir(f.opts.StateDir), "mira", "task-1")

	_, err := svc.GiveMessage("mira", "task-1", v1alpha1.NewMessage{Content: "hello"})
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
	_, err = svc.GiveMessage("mira", "task-1", v1alpha1.NewMessage{Content: "again"})
	assert.ErrorIs(t, err, daemon.ErrMessageHeld)
	assert.NoFileExists(t, inbox)
}

func TestAStartDropsARecordWhoseMessageNeverReachedTheInbox(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "mira", "", "Game Lead")
	_, err := svc.GiveMessage("mira", "kept", v1alpha1.NewMessage{Content: "hello"})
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

	_, err := svc.GiveMessage("mira", "task-1", v1alpha1.NewMessage{Content: "hello", Environment: map[string]string{"API_KEY": envValue}})
	require.NoError(t, err)
	_, err = svc.GiveMessage("mira", "task-2", v1alpha1.NewMessage{Content: "hello"})
	require.NoError(t, err)
	_, err = svc.GiveMessage("noa", "task-1", v1alpha1.NewMessage{Content: "hello"})
	require.NoError(t, err)

	assert.Equal(t, map[string]string{"API_KEY": envValue}, environment(t, svc, "mira", "task-1"))
	assert.Equal(t, map[string]string{"API_KEY": envValue}, environment(t, svc, "mira", "task-1"),
		"a task given again after a restart of its workspace is given the variables again")
	assert.Empty(t, environment(t, svc, "mira", "task-2"), "a message given without them has none")
	assert.Empty(t, environment(t, svc, "noa", "task-1"), "another Bot's message of the same identifier has none")
	assert.Empty(t, environment(t, svc, "mira", "task-9"), "a message never given has none")

	records := botpkg.NewMessageRecords(filepath.Join(daemon.MessagesDir(f.opts.StateDir), "mira"))
	require.NoError(t, records.Finish("task-1", agent.OutcomeCompleted, "hi", time.Now()))
	_, err = svc.MessageEnvironment("mira", "task-1")
	assert.ErrorIs(t, err, daemon.ErrMessageDone, "a task done is never given again")
}

func TestMessageEnvironment_IsForgottenWhenTheMessageIsTakenOrTheBotDeleted(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "mira", "", "Game Lead")
	env := map[string]string{"API_KEY": envValue}

	_, err := svc.GiveMessage("mira", "task-1", v1alpha1.NewMessage{Content: "hello", Environment: env})
	require.NoError(t, err)
	records := botpkg.NewMessageRecords(filepath.Join(daemon.MessagesDir(f.opts.StateDir), "mira"))
	require.NoError(t, records.Finish("task-1", agent.OutcomeCompleted, "hi", time.Now()))
	require.NoError(t, svc.TakeMessage("mira", "task-1"))
	_, err = svc.GiveMessage("mira", "task-1", v1alpha1.NewMessage{Content: "again"})
	require.ErrorIs(t, err, daemon.ErrMessageHeld)
	_, err = svc.MessageEnvironment("mira", "task-1")
	assert.ErrorIs(t, err, daemon.ErrMessageDone, "a taken message runs no more")

	_, err = svc.GiveMessage("mira", "task-2", v1alpha1.NewMessage{Content: "hello", Environment: env})
	require.NoError(t, err)
	require.NoError(t, svc.DeleteObject(v1alpha1.KindBot, "mira", "", daemon.Precondition{}))
	putBot(t, svc, "mira", "", "Game Lead")
	assert.Empty(t, environment(t, svc, "mira", "task-2"), "a deleted Bot's messages are dropped with it")
}

func TestMessageEnvironment_IsHeldInMemoryAloneAndARestartLosesIt(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "mira", "", "Game Lead")

	_, err := svc.GiveMessage("mira", "task-1", v1alpha1.NewMessage{Content: "hello", Environment: map[string]string{"API_KEY": envValue}})
	require.NoError(t, err)
	_, err = svc.Message("mira", "task-1")
	require.NoError(t, err)
	require.Equal(t, envValue, environment(t, svc, "mira", "task-1")["API_KEY"])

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
	assert.Empty(t, environment(t, svc, "mira", "task-1"), "a restarted daemon holds none")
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
		_, err := svc.GiveMessage("mira", "task-1", v1alpha1.NewMessage{Content: "hello", Environment: env})
		require.ErrorIs(t, err, daemon.ErrInvalidRequest, label)
		assert.NotContains(t, err.Error(), envValue, label)
		_, err = svc.Message("mira", "task-1")
		assert.ErrorIs(t, err, daemon.ErrNotFound, "%s: a refused message is not given", label)
	}
	assert.NotContains(t, f.logs.String(), envValue)
}

func TestMessageFiles_AreKeptInTheStateDirectoryAcrossARestartAndDroppedWithTheMessage(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "mira", "", "Game Lead")
	files := []v1alpha1.MessageFile{
		{Name: "notes.txt", Type: "text/plain", Data: []byte("first")},
		{Name: "data.bin", Data: []byte{0, 1, 2}},
	}

	_, err := svc.GiveMessage("mira", "task-1", v1alpha1.NewMessage{Content: "hello", Files: files})
	require.NoError(t, err)
	dir := filepath.Join(daemon.AttachmentsDir(f.opts.StateDir), "mira", "task-1")
	info, err := os.Stat(filepath.Join(dir, "0"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(), "a file is the daemon's account's alone")
	info, err = os.Stat(dir)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	for _, e := range entries {
		assert.NotContains(t, e.Name(), "notes", "no name a client gave is a path of the state directory")
	}

	svc = f.start(t)
	got, err := svc.MessageFiles("mira", "task-1")
	require.NoError(t, err)
	assert.Equal(t, files, got, "a restart keeps the files, in order")
	none, err := svc.MessageFiles("mira", "task-2")
	require.NoError(t, err)
	assert.Empty(t, none)

	records := botpkg.NewMessageRecords(filepath.Join(daemon.MessagesDir(f.opts.StateDir), "mira"))
	require.NoError(t, records.Finish("task-1", agent.OutcomeCompleted, "hi", time.Now()))
	got, err = svc.MessageFiles("mira", "task-1")
	require.NoError(t, err)
	assert.Empty(t, got, "a message whose task is done has no files")
	assert.NoDirExists(t, dir)
}

func TestMessageFiles_TakingTheMessageOrDeletingTheBotDropsThem(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "mira", "", "Game Lead")
	files := []v1alpha1.MessageFile{{Name: "a.txt", Data: []byte("a")}}
	for _, id := range []string{"task-1", "task-2"} {
		_, err := svc.GiveMessage("mira", id, v1alpha1.NewMessage{Content: "hello", Files: files})
		require.NoError(t, err)
	}
	records := botpkg.NewMessageRecords(filepath.Join(daemon.MessagesDir(f.opts.StateDir), "mira"))
	require.NoError(t, records.Finish("task-1", agent.OutcomeCompleted, "hi", time.Now()))
	require.NoError(t, svc.TakeMessage("mira", "task-1"))
	assert.NoDirExists(t, filepath.Join(daemon.AttachmentsDir(f.opts.StateDir), "mira", "task-1"))
	assert.DirExists(t, filepath.Join(daemon.AttachmentsDir(f.opts.StateDir), "mira", "task-2"))

	require.NoError(t, svc.DeleteObject(v1alpha1.KindBot, "mira", "", daemon.Precondition{}))
	assert.NoDirExists(t, filepath.Join(daemon.AttachmentsDir(f.opts.StateDir), "mira"))
}

func TestMessageFiles_AStartDropsFilesNoMessageHolds(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "mira", "", "Game Lead")
	_, err := svc.GiveMessage("mira", "task-1", v1alpha1.NewMessage{Content: "hello", Files: []v1alpha1.MessageFile{{Name: "a.txt", Data: []byte("a")}}})
	require.NoError(t, err)
	orphan := filepath.Join(daemon.AttachmentsDir(f.opts.StateDir), "mira", "task-9")
	require.NoError(t, os.MkdirAll(orphan, 0o700))
	half := filepath.Join(daemon.AttachmentsDir(f.opts.StateDir), "mira", "task-1.tmp")
	require.NoError(t, os.MkdirAll(half, 0o700))

	svc = f.start(t)
	assert.NoDirExists(t, orphan, "files of no message are dropped")
	assert.NoDirExists(t, half, "a write cut short leaves nothing")
	got, err := svc.MessageFiles("mira", "task-1")
	require.NoError(t, err)
	assert.Len(t, got, 1)
}

func TestGiveMessage_RefusesFilesBreakingMSG10NamingNoNameOrContent(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "mira", "", "Game Lead")
	const marker = "file-marker-3c9a"
	for label, files := range map[string][]v1alpha1.MessageFile{
		"a traversal":     {{Name: "..", Data: []byte(marker)}},
		"a separator":     {{Name: "../" + marker, Data: []byte(marker)}},
		"a backslash":     {{Name: `a\` + marker, Data: []byte(marker)}},
		"a control byte":  {{Name: marker + "\x00", Data: []byte(marker)}},
		"a repeated name": {{Name: marker, Data: []byte("a")}, {Name: marker, Data: []byte("b")}},
		"a file too big":  {{Name: marker, Data: make([]byte, v1alpha1.MaxFileBytes+1)}},
	} {
		_, err := svc.GiveMessage("mira", "task-1", v1alpha1.NewMessage{Content: "hello", Files: files})
		require.ErrorIs(t, err, daemon.ErrInvalidRequest, label)
		assert.NotContains(t, err.Error(), marker, "%s: the refusal names neither name nor content", label)
	}
	assert.NoDirExists(t, filepath.Join(daemon.AttachmentsDir(f.opts.StateDir), "mira"), "a refused message keeps nothing")
	_, err := svc.Message("mira", "task-1")
	assert.ErrorIs(t, err, daemon.ErrNotFound, "a refused message is not held")
}

func TestEndForgottenMessages_EndsAWaitingMessageAndAnswersItsRuns(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "mira", "", "Game Lead")
	_, err := svc.GiveMessage("mira", "task-1", v1alpha1.NewMessage{Content: "hello"})
	require.NoError(t, err)

	forgotten, err := svc.EndForgottenMessages("mira", []string{"task-1"})

	require.NoError(t, err)
	assert.False(t, forgotten.MayRun, "a task never given runs nowhere")
	assert.Contains(t, forgotten.Runs, "task-1")
	ended, err := svc.Message("mira", "task-1")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.MessageDone, ended.State, "no task of it begins while its records go")
	never, err := svc.EndForgottenMessages("mira", []string{"task-2"})
	require.NoError(t, err)
	assert.Empty(t, never.Runs)
}

func environment(t *testing.T, svc daemon.Service, bot, id string) map[string]string {
	t.Helper()
	env, err := svc.MessageEnvironment(bot, id)
	require.NoError(t, err)
	return env
}

func TestEndForgottenMessages_AStoppedTaskMayRunUntilALaterOneHasRunToItsEnd(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "mira", "", "Game Lead")
	records := botpkg.NewMessageRecords(filepath.Join(daemon.MessagesDir(f.opts.StateDir), "mira"))
	for _, id := range []string{"stopped", "later"} {
		_, err := svc.GiveMessage("mira", id, v1alpha1.NewMessage{Content: "hello"})
		require.NoError(t, err)
	}
	environment(t, svc, "mira", "stopped")
	require.NoError(t, records.Finish("stopped", agent.OutcomeStopped, "", time.Unix(0, 0)))

	forgotten, err := svc.EndForgottenMessages("mira", []string{"stopped"})
	require.NoError(t, err)
	assert.True(t, forgotten.MayRun, "a stop is no proof that the run returned")

	environment(t, svc, "mira", "later")
	require.NoError(t, records.Finish("later", agent.OutcomeCompleted, "hi", time.Now()))

	forgotten, err = svc.EndForgottenMessages("mira", []string{"stopped"})
	require.NoError(t, err)
	assert.False(t, forgotten.MayRun)
}

func TestEndForgottenMessages_EndsATaskInHandAndAPendingStopThenCompletes(t *testing.T) {
	svc := newFixture(t).start(t)
	putBot(t, svc, "mira", "", "Game Lead")
	_, err := svc.GiveMessage("mira", "task-1", v1alpha1.NewMessage{Content: "hello"})
	require.NoError(t, err)
	svc.SetHost(v1alpha1.HostRunning, "child-1", "")
	environment(t, svc, "mira", "task-1")
	require.NoError(t, svc.ReportTask("child-1", "mira", "t-1", hosting.Task{Summary: "hello", Message: "task-1"}))
	stopping, err := svc.StopAfterCurrent("mira")
	require.NoError(t, err)
	require.True(t, stopping.Stopping)

	forgotten, err := svc.EndForgottenMessages("mira", []string{"task-1"})

	require.NoError(t, err)
	assert.True(t, forgotten.MayRun, "the adapter may run it still")
	ended, err := svc.Message("mira", "task-1")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.MessageDone, ended.State)
	held, err := svc.Object(v1alpha1.KindBot, "mira")
	require.NoError(t, err)
	assert.True(t, held.Stopped, "the person's stop stays theirs")
	assert.False(t, held.Stopping)
}

func TestHoldTasks_NoMessageOfTheBotBeginsATaskWhileHeld(t *testing.T) {
	svc := newFixture(t).start(t)
	for _, name := range []string{"mira", "noor"} {
		putBot(t, svc, name, "", "Game Lead")
		_, err := svc.GiveMessage(name, "task-1", v1alpha1.NewMessage{Content: "hello"})
		require.NoError(t, err)
	}

	release := svc.HoldTasks("mira")

	_, err := svc.MessageEnvironment("mira", "task-1")
	require.ErrorIs(t, err, daemon.ErrNotKept)
	environment(t, svc, "noor", "task-1")
	release()
	environment(t, svc, "mira", "task-1")
}

// said is a suggestion, which no file of the daemon may hold.
const said = "suggested-words-3c1d"

func TestTakeSuggestion_AnswersItWithTheDoneMessageThatAskedAndKeepsItInMemoryAlone(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "mira", "", "Game Lead")
	svc.SetHost(v1alpha1.HostRunning, "instance-1", "")
	instance := "instance-1"
	_, err := svc.GiveMessage("mira", "asked", v1alpha1.NewMessage{Content: "hello", Suggest: true})
	require.NoError(t, err)
	_, err = svc.GiveMessage("mira", "unasked", v1alpha1.NewMessage{Content: "hello"})
	require.NoError(t, err)

	for _, id := range []string{"asked", "unasked", "never-given"} {
		require.NoError(t, svc.TakeSuggestion(instance, "mira", id, hosting.Suggestion{Text: said}))
	}
	waiting, err := svc.Message("mira", "asked")
	require.NoError(t, err)
	assert.Empty(t, waiting.Suggestion, "a message not done answers none")

	records := botpkg.NewMessageRecords(filepath.Join(daemon.MessagesDir(f.opts.StateDir), "mira"))
	for _, id := range []string{"asked", "unasked"} {
		require.NoError(t, records.Finish(id, agent.OutcomeCompleted, "hi", time.Now()))
	}
	done, err := svc.Message("mira", "asked")
	require.NoError(t, err)
	assert.Equal(t, said, done.Suggestion)
	other, err := svc.Message("mira", "unasked")
	require.NoError(t, err)
	assert.Empty(t, other.Suggestion)
	require.NoError(t, filepath.WalkDir(f.opts.StateDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		content, err := os.ReadFile(path)
		assert.NotContains(t, string(content), said, path)
		return err
	}))

	svc = f.start(t)
	after, err := svc.Message("mira", "asked")
	require.NoError(t, err)
	assert.Empty(t, after.Suggestion, "a restart forgets it")
}

func TestTakeSuggestion_IsDroppedWithItsMessageAndItsBot(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "mira", "", "Game Lead")
	svc.SetHost(v1alpha1.HostRunning, "instance-1", "")
	held := func(id string) string {
		t.Helper()
		m, err := svc.Message("mira", id)
		require.NoError(t, err)
		return m.Suggestion
	}
	give := func(id string) {
		t.Helper()
		_, err := svc.GiveMessage("mira", id, v1alpha1.NewMessage{Content: "hello", Suggest: true})
		require.NoError(t, err)
		require.NoError(t, svc.TakeSuggestion("instance-1", "mira", id, hosting.Suggestion{Text: said}))
	}

	give("forgotten")
	_, err := svc.EndForgottenMessages("mira", []string{"forgotten"})
	require.NoError(t, err)
	assert.Empty(t, daemon.HeldSuggestion(svc, "mira", "forgotten"), "an ended message keeps it")

	give("deleted")
	require.NoError(t, svc.DeleteObject(v1alpha1.KindBot, "mira", "", daemon.Precondition{}))
	putBot(t, svc, "mira", "", "Game Lead")
	_, err = svc.GiveMessage("mira", "deleted", v1alpha1.NewMessage{Content: "hello", Suggest: true})
	require.NoError(t, err)
	records := botpkg.NewMessageRecords(filepath.Join(daemon.MessagesDir(f.opts.StateDir), "mira"))
	require.NoError(t, records.Finish("deleted", agent.OutcomeCompleted, "hi", time.Now()))
	assert.Empty(t, held("deleted"), "a deleted Bot's is kept")
}

// conversation is a chat's name as a client makes one.
const conversation = "KRUGKIDROVUWG2ZAMJZG653OEB"

func TestGiveMessage_AMessagesConversationIsKeptAndWhatWasSaidEarlierGoesWithItsEnd_MSG16(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "mira", "", "Game Lead")
	records := botpkg.NewMessageRecords(filepath.Join(daemon.MessagesDir(f.opts.StateDir), "mira"))
	_, err := svc.GiveMessage("mira", "one", v1alpha1.NewMessage{Content: "hello", Conversation: conversation, Earlier: "the word is plum"})
	require.NoError(t, err)

	record, err := records.Get("one")
	require.NoError(t, err)
	assert.Equal(t, conversation, record.Conversation)
	assert.Equal(t, "the word is plum", record.Earlier)
	require.NoError(t, records.StartedConversation("one"))
	waiting, err := svc.Message("mira", "one")
	require.NoError(t, err)
	assert.True(t, waiting.ConversationStarted)

	require.NoError(t, records.Finish("one", agent.OutcomeCompleted, "hi", time.Now()))
	require.NoError(t, svc.TakeMessage("mira", "one"))

	record, err = records.Get("one")
	require.NoError(t, err)
	assert.Empty(t, record.Earlier, "the words go once nothing needs them")
	assert.Equal(t, conversation, record.Conversation, "forgetting the message must still find it")
}

func TestGiveMessage_RefusesAConversationThatIsNone_MSG16(t *testing.T) {
	svc := newFixture(t).start(t)
	putBot(t, svc, "mira", "", "Game Lead")
	for label, given := range map[string]v1alpha1.NewMessage{
		"a short name":                 {Content: "a", Conversation: "short"},
		"a path":                       {Content: "a", Conversation: "../../../../../etc/passwd"},
		"earlier and no conversation":  {Content: "a", Earlier: "the word is plum"},
		"more than may be said before": {Content: "a", Conversation: conversation, Earlier: strings.Repeat("a", agent.MaxEarlierBytes+1)},
	} {
		_, err := svc.GiveMessage("mira", "one", given)
		assert.ErrorIs(t, err, daemon.ErrInvalidRequest, label)
	}
	_, err := svc.Message("mira", "one")
	assert.ErrorIs(t, err, daemon.ErrNotFound)
}

func TestEndForgottenMessages_AMessagesConversationGoesWhole_MSG16(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "mira", "", "Game Lead")
	records := botpkg.NewMessageRecords(filepath.Join(daemon.MessagesDir(f.opts.StateDir), "mira"))
	give := func(id, conversation, earlier string) {
		_, err := svc.GiveMessage("mira", id, v1alpha1.NewMessage{Content: "hello", Conversation: conversation, Earlier: earlier})
		require.NoError(t, err)
	}
	give("taken", conversation, "")
	require.NoError(t, records.Finish("taken", agent.OutcomeCompleted, "hi", time.Now()))
	require.NoError(t, svc.TakeMessage("mira", "taken"))
	give("waits", conversation, "the word is plum")
	give("another", "another-"+conversation, "the word is pear")
	give("alone", "", "")

	forgotten, err := svc.EndForgottenMessages("mira", []string{"taken", "alone"})

	require.NoError(t, err)
	assert.Equal(t, []string{conversation}, forgotten.Conversations, "a message taken before still names it")
	assert.False(t, forgotten.MayRun)
	waits, err := records.Get("waits")
	require.NoError(t, err)
	assert.Empty(t, waits.Outcome, "the turn itself is not forgotten")
	assert.Empty(t, waits.Earlier, "what it carries may be the words that go")
	other, err := records.Get("another")
	require.NoError(t, err)
	assert.Equal(t, "the word is pear", other.Earlier)
}

func TestEndForgottenMessages_AnotherTurnThatMayRunIsSeenToEndFirst_MSG16(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "mira", "", "Game Lead")
	records := botpkg.NewMessageRecords(filepath.Join(daemon.MessagesDir(f.opts.StateDir), "mira"))
	for _, id := range []string{"done", "running"} {
		_, err := svc.GiveMessage("mira", id, v1alpha1.NewMessage{Content: "hello", Conversation: conversation})
		require.NoError(t, err)
		environment(t, svc, "mira", id)
		if id == "done" {
			require.NoError(t, records.Finish("done", agent.OutcomeCompleted, "hi", time.Now()))
		}
	}

	forgotten, err := svc.EndForgottenMessages("mira", []string{"done"})
	require.NoError(t, err)
	assert.True(t, forgotten.MayRun, "a turn that writes the record is stopped before the record goes")

	svc.SetHost(v1alpha1.HostRunning, "child-1", "")
	require.NoError(t, svc.ReportTask("child-1", "mira", "t-1", hosting.Task{Summary: "hello", Message: "running"}))
	_, err = svc.EndForgottenMessages("mira", []string{"done"})
	assert.ErrorIs(t, err, daemon.ErrNotKept, "one in hand is not cut")
}

// RunsOf names runs that may never have been made, so what a harness holds words of is told apart.
func TestEndForgottenMessages_AnswersTheRunsThatWereMade(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "mira", "", "Game Lead")
	for _, id := range []string{"started", "waiting"} {
		_, err := svc.GiveMessage("mira", id, v1alpha1.NewMessage{Content: "hello"})
		require.NoError(t, err)
	}
	environment(t, svc, "mira", "started")
	records := botpkg.NewMessageRecords(filepath.Join(daemon.MessagesDir(f.opts.StateDir), "mira"))
	require.NoError(t, records.Start("started", time.Now()))

	forgotten, err := svc.EndForgottenMessages("mira", []string{"started", "waiting"})

	require.NoError(t, err)
	assert.Equal(t, []string{"started"}, forgotten.Began)
	assert.Contains(t, forgotten.Runs, "retry1.started", "what may have run is still removed")
}
