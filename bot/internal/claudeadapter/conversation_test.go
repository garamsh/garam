package claudeadapter_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	daemonv1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/claudeadapter"
	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
)

// The conversations garam names for two people's chats with one bot.
const (
	oneChat   = "0b6f3f0e-5c1c-4a53-9d2e-1f7f6a0c1a11"
	otherChat = "7d1b7f52-2a0e-4c0b-8a77-62d1f0b9e222"
)

// chatRig is a rig whose adapter works in a home at root. Each call is an adapter process of its own.
func chatRig(t *testing.T, root string) *rig {
	t.Helper()
	r := newRig(t)
	adapter := claudeadapter.New(claudeadapter.Config{
		Command: os.Args[0], DefaultDir: root, StateDir: r.state, Env: []string{fakeEnv + "=1"},
		Token: func() ([]byte, error) { return os.ReadFile(filepath.Join(r.files, "adapter")) },
	})
	srv := httptest.NewServer(adapter)
	t.Cleanup(srv.Close)
	r.url = srv.URL
	r.spec.WorkingDir = ""
	r.spec.Home = &v1alpha1.Home{Soul: "I am Mira."}
	r.start("s")

	return r
}

func (r *rig) turn(conversation, task, input string) []v1alpha1.Event {
	return r.runWith("s", v1alpha1.TaskRequest{ID: task, Conversation: conversation, Input: []v1alpha1.Input{{Text: input}}})
}

func started(events []v1alpha1.Event) bool {
	return slices.ContainsFunc(events, func(e v1alpha1.Event) bool { return e.Type == v1alpha1.EventConversationStarted })
}

func TestAdapter_AConversationsNextTurnKnowsTheOneBefore(t *testing.T) {
	r := chatRig(t, t.TempDir())

	first := r.turn(oneChat, "one", "the word is plum")
	second := r.turn(oneChat, "two", askSaid)

	assert.True(t, started(first))
	assert.Equal(t, v1alpha1.EventConversationStarted, first[0].Type, "it comes before what the harness says")
	assert.False(t, started(second))
	assert.Equal(t, "before: the word is plum|", said(t, second))
}

func TestAdapter_AConversationOutlivesTheAdaptersProcessAndSession(t *testing.T) {
	root := t.TempDir()
	chatRig(t, root).turn(oneChat, "one", "the word is plum")

	second := chatRig(t, root).turn(oneChat, "two", askSaid)

	assert.False(t, started(second))
	assert.Equal(t, "before: the word is plum|", said(t, second))
}

func TestAdapter_AConversationIsNotKnownToAnotherOrToATaskOfNone(t *testing.T) {
	r := chatRig(t, t.TempDir())
	r.turn(oneChat, "one", "the word is plum")

	other := r.turn(otherChat, "two", askSaid)
	none := r.turn("", "three", askSaid)
	again := r.turn(oneChat, "four", askSaid)

	assert.True(t, started(other))
	assert.Equal(t, "before: ", said(t, other))
	assert.False(t, started(none), "a task of no conversation reports none")
	assert.Equal(t, "before: ", said(t, none))
	assert.Equal(t, "before: the word is plum|", said(t, again), "nor does it see theirs")
}

func TestAdapter_AConversationWithNoRecordOrTranscriptStartsAnewAndSaysSo(t *testing.T) {
	root := t.TempDir()
	r := chatRig(t, root)
	for name, remove := range map[string]string{
		"record":     filepath.Join(root, "conversations", "*.json"),
		"transcript": filepath.Join(root, ".claude", "projects", "*conversations*"),
	} {
		t.Run(name, func(t *testing.T) {
			r.turn(oneChat, "one-"+name, "the word is plum")
			found, err := filepath.Glob(remove)
			require.NoError(t, err)
			require.Len(t, found, 1)
			require.NoError(t, os.RemoveAll(found[0]))

			second := r.turn(oneChat, "two-"+name, askSaid)

			assert.True(t, started(second))
			assert.Equal(t, "before: ", said(t, second))
			assert.Equal(t, v1alpha1.OutcomeCompleted, done(t, second).Outcome)
			assert.False(t, started(r.turn(oneChat, "three-"+name, askSaid)), "the new one is continued")
		})
	}
}

func TestAdapter_AConversationTooLongForTheModelStartsAnewWithTheSameTurn(t *testing.T) {
	r := chatRig(t, t.TempDir())
	r.turn(oneChat, "one", "the word is plum")

	second := r.turn(oneChat, "two", askTooLong)

	assert.True(t, started(second))
	assert.Equal(t, "echo: "+askTooLong, said(t, second), "the harness's notice of the run before is not the answer")
	assert.Equal(t, "before: "+askTooLong+"|", said(t, r.turn(oneChat, "three", askSaid)))
}

func TestAdapter_AConversationThatOutgrewTheModelAfterAToolCallIsNotRunAgainAndTheNextTurnStartsAnew(t *testing.T) {
	r := chatRig(t, t.TempDir())
	r.turn(oneChat, "one", "the word is plum")

	second := r.turn(oneChat, "two", askOutgrow)
	third := r.turn(oneChat, "three", askSaid)

	assert.False(t, started(second))
	assert.Equal(t, v1alpha1.OutcomeFailed, done(t, second).Outcome)
	assert.True(t, started(third))
	assert.Equal(t, "before: ", said(t, third))
}

func TestAdapter_AConversationIsKeptThroughAFailureThatIsNotItsOwn(t *testing.T) {
	r := chatRig(t, t.TempDir())
	r.turn(oneChat, "one", "the word is plum")

	second := r.turn(oneChat, "two", askCredit)

	assert.Equal(t, v1alpha1.OutcomeFailed, done(t, second).Outcome)
	assert.False(t, started(second))
	assert.Equal(t, "Credit balance is too low", said(t, second), "the person is told what the harness said")
	assert.Equal(t, "before: the word is plum|", said(t, r.turn(oneChat, "three", askSaid)))
}

func TestAdapter_AConversationIsKeptThroughARefusalThatSaysNothingOfIt(t *testing.T) {
	for name, ask := range map[string]string{
		"an account's limit answered 400":  askLimit,
		"a refusal of no known words":      askMalformed + "max_tokens: 64000 > 32000",
		"killed twice":                     askKilled,
		"the words of a refused signature": askNotice + "The log says: Invalid `signature` in `thinking` block",
		"a refusal quoted, not made":       askNotice + "It said API Error: 400 messages.1.content.0: Invalid `signature` in `thinking` block",
		"no credit in the new one either":  askTooLongCredit,
	} {
		t.Run(name, func(t *testing.T) {
			r := chatRig(t, t.TempDir())
			r.turn(oneChat, "one", "the word is plum")

			second := r.turn(oneChat, "two", ask)

			assert.Equal(t, v1alpha1.OutcomeFailed, done(t, second).Outcome)
			assert.False(t, started(second))
			assert.Equal(t, "before: the word is plum|", said(t, r.turn(oneChat, "three", askSaid)))
		})
	}
}

func TestAdapter_AConversationMalformedInItsHistoryStartsAnew(t *testing.T) {
	for _, says := range []string{
		"due to tool use concurrency issues.", "orphaned tool_result in conversation history.", "duplicate tool_use ID in conversation history.",
		"messages.1.content.0: Invalid `signature` in `thinking` block",
	} {
		t.Run(says, func(t *testing.T) {
			r := chatRig(t, t.TempDir())
			r.turn(oneChat, "one", "the word is plum")

			second := r.turn(oneChat, "two", askMalformed+says)

			assert.True(t, started(second))
			assert.Equal(t, v1alpha1.OutcomeCompleted, done(t, second).Outcome)
		})
	}
}

func TestAdapter_AConversationTheHarnessDiedOnWithNoWordIsContinuedOnceMore(t *testing.T) {
	for _, ask := range []string{askMuteOnce, askKilledOnce} {
		t.Run(ask, func(t *testing.T) {
			r := chatRig(t, t.TempDir())
			r.turn(oneChat, "one", "the word is plum")

			second := r.turn(oneChat, "two", ask)

			assert.False(t, started(second))
			assert.Equal(t, v1alpha1.OutcomeCompleted, done(t, second).Outcome)
			assert.Equal(t, "before: the word is plum|"+ask+"|", said(t, r.turn(oneChat, "three", askSaid)))
		})
	}
}

func TestAdapter_ATurnThatMayHaveDoneSomethingBeforeTheHarnessDiedIsNotRunAgain(t *testing.T) {
	for name, ask := range map[string]string{"a tool call": askToolMute, "a line that cannot be read": askUnreadMute} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			r := chatRig(t, root)
			r.turn(oneChat, "one", "the word is plum")

			second := r.turn(oneChat, "two", ask)

			assert.Equal(t, v1alpha1.OutcomeFailed, done(t, second).Outcome)
			assert.False(t, started(second))
			runs, _ := filepath.Glob(filepath.Join(root, "conversations", "*", "runs"))
			require.Len(t, runs, 1)
			raw, err := os.ReadFile(runs[0])
			require.NoError(t, err)
			assert.Equal(t, "run\n", string(raw))
			third := r.turn(oneChat, "three", askSaid)
			assert.False(t, started(third))
			assert.Equal(t, "before: the word is plum|", said(t, third), "the conversation is kept")
		})
	}
}

func TestAdapter_AConversationTheHarnessTwiceDiesOnByItselfStartsAnew(t *testing.T) {
	r := chatRig(t, t.TempDir())
	r.turn(oneChat, "one", "the word is plum")

	second := r.turn(oneChat, "two", askMute)

	assert.True(t, started(second))
	assert.Equal(t, v1alpha1.OutcomeCompleted, done(t, second).Outcome)
}

func TestAdapter_AStoppedTurnsCommandDoesNotWriteBesideTheNextTurn(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("a command in a session of its own is found through /proc")
	}
	root := t.TempDir()
	r := chatRig(t, root)
	status, body := r.do(http.MethodPost, "sessions/s/tasks", v1alpha1.TaskRequest{ID: "one", Conversation: oneChat, Input: []v1alpha1.Input{{Text: askChild}}})
	require.Equal(t, http.StatusAccepted, status, string(body))
	late := func() []string {
		found, _ := filepath.Glob(filepath.Join(root, "conversations", "*", "late"))
		return found
	}
	require.Eventually(t, func() bool { return len(late()) == 1 }, 10*time.Second, 10*time.Millisecond)
	path := late()[0]

	status, _ = r.do(http.MethodPost, "sessions/s/tasks/one/stop", nil)
	require.Equal(t, http.StatusAccepted, status)
	r.turn(oneChat, "two", "hello")

	require.NoError(t, os.Remove(path))
	assert.Never(t, func() bool { return len(late()) > 0 }, 300*time.Millisecond, 20*time.Millisecond)
}

func TestAdapter_AProcessThatHoldsAStoppedTurnsOutputDoesNotHoldTheNextTurn(t *testing.T) {
	root := t.TempDir()
	r := chatRig(t, root)
	status, body := r.do(http.MethodPost, "sessions/s/tasks", v1alpha1.TaskRequest{ID: "one", Conversation: oneChat, Input: []v1alpha1.Input{{Text: askHold}}})
	require.Equal(t, http.StatusAccepted, status, string(body))
	var holder int
	require.Eventually(t, func() bool {
		found, _ := filepath.Glob(filepath.Join(root, "conversations", "*", "holder"))
		if len(found) == 0 {
			return false
		}
		raw, _ := os.ReadFile(found[0])
		holder, _ = strconv.Atoi(strings.TrimSpace(string(raw)))
		return holder > 0
	}, 10*time.Second, 10*time.Millisecond)
	t.Cleanup(func() { _ = syscall.Kill(holder, syscall.SIGKILL) })

	status, _ = r.do(http.MethodPost, "sessions/s/tasks/one/stop", nil)
	require.Equal(t, http.StatusAccepted, status)
	second := r.turn(oneChat, "two", "hello")

	assert.Equal(t, v1alpha1.OutcomeCompleted, done(t, second).Outcome)
	assert.NoError(t, syscall.Kill(holder, 0), "it holds the output still")
}

func TestAdapter_AConversationsRecordCopiedFromAnotherIsNoRecord(t *testing.T) {
	root := t.TempDir()
	r := chatRig(t, root)
	r.turn(oneChat, "one", "the word is plum")
	records, _ := filepath.Glob(filepath.Join(root, "conversations", "*.json"))
	require.Len(t, records, 1)
	theirs, err := os.ReadFile(records[0])
	require.NoError(t, err)
	r.turn(otherChat, "two", "hello")
	both, _ := filepath.Glob(filepath.Join(root, "conversations", "*.json"))
	require.Len(t, both, 2)
	for _, path := range both {
		require.NoError(t, os.WriteFile(path, theirs, 0o600))
	}

	third := r.turn(otherChat, "three", askSaid)

	assert.True(t, started(third))
	assert.Equal(t, "before: ", said(t, third))
}

func TestAdapter_AConversationsNameIsNotGivenToTheHarnessOrWrittenInTheHome(t *testing.T) {
	root := t.TempDir()
	r := chatRig(t, root)

	seen := said(t, r.turn(oneChat, "one", askEnv))

	assert.NotContains(t, seen, oneChat)
	require.NoError(t, filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		require.NoError(t, err)
		assert.NotContains(t, path, oneChat)
		if d.Type().IsRegular() {
			raw, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.NotContains(t, string(raw), oneChat, path)
		}
		return nil
	}))
}

func TestAdapter_ForgettingAConversationRemovesItsRecordsAndWorktreeAndNoOthers(t *testing.T) {
	root := t.TempDir()
	r := chatRig(t, root)
	r.turn(oneChat, "one", "the word is plum")
	r.turn(otherChat, "two", "the word is fig")
	todos := filepath.Join(root, ".claude", "todos")
	require.NoError(t, os.MkdirAll(todos, 0o700))
	transcripts, err := filepath.Glob(filepath.Join(root, ".claude", "projects", "*conversations*", "*.jsonl"))
	require.NoError(t, err)
	require.Len(t, transcripts, 2)
	for _, transcript := range transcripts {
		session := strings.TrimSuffix(filepath.Base(transcript), ".jsonl")
		require.NoError(t, os.WriteFile(filepath.Join(todos, session+"-agent-"+session+".json"), []byte("[]"), 0o600))
	}

	for range 2 {
		status, body := r.do(http.MethodPost, "sessions/s/conversations/"+oneChat+"/forget", nil)
		require.Equal(t, http.StatusNoContent, status, string(body))
	}

	left, _ := filepath.Glob(filepath.Join(root, "conversations", "*"))
	assert.Len(t, left, 2, "the other's worktree and record")
	kept, _ := filepath.Glob(filepath.Join(root, ".claude", "projects", "*conversations*"))
	assert.Len(t, kept, 1, "the other's transcripts")
	lists, _ := filepath.Glob(filepath.Join(todos, "*"))
	others, _ := filepath.Glob(filepath.Join(kept[0], "*.jsonl"))
	require.Len(t, lists, 1, "the other's todo list")
	require.Len(t, others, 1)
	assert.True(t, strings.HasPrefix(filepath.Base(lists[0]), strings.TrimSuffix(filepath.Base(others[0]), ".jsonl")+"-"))
	assert.Equal(t, "before: the word is fig|", said(t, r.turn(otherChat, "three", askSaid)))
	again := r.turn(oneChat, "four", askSaid)
	assert.True(t, started(again))
	assert.Equal(t, "before: ", said(t, again))
}

// switched is the account the daemon last had the Bot's workspaces go on with.
type switched struct{ account string }

func (s *switched) SwitchAccount(_ context.Context, _, id string) (int, error) {
	s.account = id
	return 1, nil
}

// The daemon moves a Bot to another account by starting its workspace on that account's login folder
// (bot ADR 0109): the adapter is another process with the same home.
func TestAdapter_AConversationGoesOnAfterTheDaemonChangedTheAccount_ACCT10(t *testing.T) {
	const harness = "claude-code"
	dir, root := t.TempDir(), t.TempDir()
	logins := filepath.Join(dir, "logins")
	store := accounts.Open(time.Now).WithLogins(filepath.Join(dir, "accounts"), logins)
	second, err := store.Create("Second")
	require.NoError(t, err)
	opts := daemon.Options{
		StateDir: filepath.Join(dir, "state"), DeclarationsDir: filepath.Join(dir, "declarations"),
		BindingsDir: filepath.Join(dir, "bindings"), Now: time.Now, Accounts: store, LoginOwners: []int{1000},
	}
	require.NoError(t, os.MkdirAll(opts.DeclarationsDir, 0o700))
	require.NoError(t, os.MkdirAll(opts.BindingsDir, 0o700))
	place, err := daemon.NewService(opts)
	require.NoError(t, err)
	workspaces := &switched{}
	place.SetAccountSwitchers([]daemon.AccountSwitcher{workspaces})
	_, _, err = place.PutObject(daemonv1.KindBot, "mira", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot",`+
		`"metadata":{"name":"mira"},"spec":{"persona":{"role":"Game Lead"},"agent":{"harness":"claude-code"}}}`), daemon.Precondition{})
	require.NoError(t, err)
	// workspace is a workspace of the Bot's on the login folder of account.
	workspace := func(account string) *rig {
		t.Setenv("CLAUDE_SECURESTORAGE_CONFIG_DIR", filepath.Join(logins, account))
		return chatRig(t, root)
	}
	require.NoError(t, os.WriteFile(filepath.Join(root, "MEMORY.md"), []byte("- likes tea\n"), 0o600))

	first, err := place.EngineAccount("mira")
	require.NoError(t, err)
	workspace(first.ID).turn(oneChat, "one", "the word is plum")
	require.NoError(t, place.UseAccount(harness, second.ID))
	require.Equal(t, second.ID, workspaces.account)
	after := workspace(workspaces.account).turn(oneChat, "two", askSaid)

	assert.False(t, started(after))
	assert.Equal(t, "before: the word is plum|", said(t, after))
	memory, err := os.ReadFile(filepath.Join(root, "MEMORY.md"))
	require.NoError(t, err)
	assert.Equal(t, "- likes tea\n", string(memory))
}

// turnAfter is a turn of oneChat that carries what was said earlier (CONV-4).
func (r *rig) turnAfter(earlier, task, input string) []v1alpha1.Event {
	return r.runWith("s", v1alpha1.TaskRequest{ID: task, Conversation: oneChat, Earlier: earlier, Input: []v1alpha1.Input{{Text: input}}})
}

func TestAdapter_WhatWasSaidEarlierIsGivenOnlyWhereTheConversationBegins_CONV4(t *testing.T) {
	root := t.TempDir()
	r := chatRig(t, root)

	first := r.turnAfter("earlier: plum", "one", "hello")
	second := r.turnAfter("earlier: pear", "two", "again")

	assert.True(t, started(first))
	assert.Equal(t, "echo: earlier: plum\n\nhello", said(t, first))
	assert.False(t, started(second))
	assert.Equal(t, "echo: again", said(t, second), "a conversation that goes on holds it already")
	assert.Equal(t, "before: earlier: plum\n\nhello|again|", said(t, r.turnAfter("earlier: fig", "three", askSaid)))
}

func TestAdapter_AConversationThatCannotBeContinuedBeginsWithWhatWasSaidEarlier_CONV4(t *testing.T) {
	for name, break_ := range map[string]func(t *testing.T, root string){
		"its record is gone": func(t *testing.T, root string) { removeAll(t, filepath.Join(root, "conversations", "*.json")) },
		"its record is broken": func(t *testing.T, root string) {
			found, _ := filepath.Glob(filepath.Join(root, "conversations", "*.json"))
			require.Len(t, found, 1)
			require.NoError(t, os.WriteFile(found[0], []byte("{"), 0o600))
		},
		"its transcript is gone": func(t *testing.T, root string) {
			removeAll(t, filepath.Join(root, ".claude", "projects", "*conversations*"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			r := chatRig(t, root)
			r.turnAfter("", "one", "the word is plum")
			break_(t, root)

			second := r.turnAfter("earlier: plum", "two", "hello")

			assert.True(t, started(second))
			assert.Equal(t, "echo: earlier: plum\n\nhello", said(t, second))
		})
	}
	t.Run("the harness cannot read it", func(t *testing.T) {
		r := chatRig(t, t.TempDir())
		r.turnAfter("", "one", "the word is plum")

		second := r.turnAfter("earlier: plum", "two", askMute)

		assert.True(t, started(second))
		assert.Contains(t, said(t, second), "earlier: plum")
	})
}

func removeAll(t *testing.T, pattern string) {
	t.Helper()
	found, err := filepath.Glob(pattern)
	require.NoError(t, err)
	require.Len(t, found, 1)
	require.NoError(t, os.RemoveAll(found[0]))
}
