package daemon

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/agenthome"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

type oneBot struct {
	Service
	harness string
	busy    bool
}

func (b *oneBot) Busy(string) bool { return b.busy }

func (b *oneBot) HoldTasks(string) func() { return func() {} }

func (b *oneBot) AccessBot(string) (AccessBot, bool, error) {
	return AccessBot{UID: "u1", Harness: b.harness, Attachments: []declaration.WorkspaceAttachment{
		{Name: "main", Template: &declaration.WorkspaceTemplate{Lifetime: declaration.LifetimeBot}},
	}}, true, nil
}

func (b *oneBot) Home(string, string) (Home, bool) {
	return Home{Provider: "host"}, true
}

func (b *oneBot) Place() v1alpha1.Place { return v1alpha1.Place{ID: "place"} }

type forgetting struct {
	workspace.Provider
	names []workspace.Name
	runs  []string
	err   error
	// phase is what the workspace is seen in once stopped, and calls what was asked of it in order.
	conversations []string
	phase         workspace.Phase
	calls         []string
}

func (f *forgetting) Stop(context.Context, workspace.Name, time.Duration) (workspace.Workspace, error) {
	f.calls = append(f.calls, "stop")
	return workspace.Workspace{}, nil
}

func (f *forgetting) Get(context.Context, workspace.Name) (workspace.Workspace, error) {
	f.calls = append(f.calls, "get")
	return workspace.Workspace{Status: workspace.Status{Phase: f.phase}}, nil
}

func (f *forgetting) ForgetRuns(_ context.Context, name workspace.Name, runs, conversations []string) error {
	f.names, f.runs, f.conversations = append(f.names, name), runs, conversations
	f.calls = append(f.calls, "forget")
	return f.err
}

func TestRunRecords_ForgetsAtBothProvidersTheBotsWorkspaceMayHaveHad(t *testing.T) {
	networked, isolated := &forgetting{}, &forgetting{}
	records := NewRunRecords(&oneBot{harness: "claude-code"}, []WorkspaceProvider{{Name: "host", Provider: networked, Isolated: isolated}})

	kept, err := records.Forget(t.Context(), "ada", Forgotten{Runs: []string{"m1"}, Conversations: []string{"0123456789abcdef"}})

	require.NoError(t, err)
	assert.Empty(t, kept)
	assert.Equal(t, []workspace.Name{workspaceName("place", "ada", "u1", "main", false)}, networked.names)
	assert.Equal(t, []workspace.Name{workspaceName("place", "ada", "u1", "main", true)}, isolated.names)
	assert.Equal(t, []string{"m1"}, isolated.runs)
	assert.Equal(t, []string{agenthome.NewConversation("", "0123456789abcdef").Folder()}, isolated.conversations)
}

func TestRunRecords_NamesTheEngineThatKeepsItsOwnRecords(t *testing.T) {
	for _, harness := range []string{"codex", "opencode"} {
		records := NewRunRecords(&oneBot{harness: harness}, []WorkspaceProvider{{Name: "host", Provider: &forgetting{}}})

		kept, err := records.Forget(t.Context(), "ada", Forgotten{Runs: []string{"m1"}})

		require.NoError(t, err)
		assert.Equal(t, Kept{By: harness}, kept)
	}
}

func TestRunRecords_ARemovalThatFailsForgetsNothing(t *testing.T) {
	records := NewRunRecords(&oneBot{harness: "claude-code"}, []WorkspaceProvider{{Name: "host", Provider: &forgetting{err: errors.New("no")}}})

	_, err := records.Forget(t.Context(), "ada", Forgotten{Runs: []string{"m1"}})

	assert.ErrorIs(t, err, ErrNotKept)
}

func TestRunRecords_StopsTheWorkspaceBeforeItRemovesWhereARunMayBeInIt(t *testing.T) {
	provider := &forgetting{phase: workspace.PhaseStopped}
	records := NewRunRecords(&oneBot{harness: "claude-code"}, []WorkspaceProvider{{Name: "host", Provider: provider}})

	_, err := records.Forget(t.Context(), "ada", Forgotten{Runs: []string{"m1"}, MayRun: true})

	require.NoError(t, err)
	assert.Equal(t, []string{"stop", "get", "forget"}, provider.calls)
}

func TestRunRecords_RemovesNothingWhereTheWorkspaceIsNotSeenToStop(t *testing.T) {
	provider := &forgetting{phase: workspace.PhaseStopping}
	records := NewRunRecords(&oneBot{harness: "claude-code"}, []WorkspaceProvider{{Name: "host", Provider: provider}})
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()

	_, err := records.Forget(ctx, "ada", Forgotten{Runs: []string{"m1"}, MayRun: true})

	assert.ErrorIs(t, err, ErrNotKept)
	assert.Empty(t, provider.runs)
}

// sessions is a forgetting provider that removes opencode's sessions too.
type sessions struct {
	forgetting
	recorded []string
	fails    error
}

func (s *sessions) QueueSessions(_ context.Context, _ workspace.Name, _ string, _, _ []string) ([]string, error) {
	s.calls = append(s.calls, "queue")
	return s.recorded, nil
}

func (s *sessions) ForgetQueued(context.Context, workspace.Name) error {
	s.calls = append(s.calls, "remove")
	return s.fails
}

func (s *sessions) QueuedSessions() (map[workspace.Name]string, error) {
	return map[workspace.Name]string{"w": "ada"}, nil
}

func TestRunRecords_RemovesOpenCodesSessionsOnceTheTasksRecordsAreGone(t *testing.T) {
	for name, c := range map[string]struct {
		bot      oneBot
		recorded []string
		fails    error
		calls    []string
		kept     Kept
	}{
		"all recorded": {recorded: []string{"m1"}, calls: []string{"queue", "forget", "stop", "get", "remove"}},
		"a run from before sessions were recorded": {calls: []string{"queue", "forget", "stop", "get", "remove"}, kept: Kept{By: "opencode"}},
		"the Bot has a task in hand": {
			bot: oneBot{busy: true}, recorded: []string{"m1"}, calls: []string{"queue", "forget"}, kept: Kept{By: "opencode"},
		},
		"the removal fails": {
			recorded: []string{"m1"}, fails: errors.New("no"), calls: []string{"queue", "forget", "stop", "get", "remove"}, kept: Kept{By: "opencode"},
		},
		"there is no sqlite3": {
			recorded: []string{"m1"}, fails: hostworkspace.ErrNoSQLite, calls: []string{"queue", "forget", "stop", "get", "remove"},
			kept: Kept{By: "opencode", Missing: "sqlite3"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			provider := &sessions{forgetting: forgetting{phase: workspace.PhaseStopped}, recorded: c.recorded, fails: c.fails}
			c.bot.harness = "opencode"
			records := NewRunRecords(&c.bot, []WorkspaceProvider{{Name: "host", Provider: provider}})

			kept, err := records.Forget(t.Context(), "ada", Forgotten{Runs: []string{"m1"}})

			require.NoError(t, err)
			assert.Equal(t, c.kept, kept)
			assert.Equal(t, c.calls, provider.calls)
		})
	}
}

func TestRunRecords_RetryWaitsForTheBotsTask(t *testing.T) {
	for _, busy := range []bool{true, false} {
		provider := &sessions{forgetting: forgetting{phase: workspace.PhaseStopped}}
		records := NewRunRecords(&oneBot{busy: busy}, []WorkspaceProvider{{Name: "host", Provider: provider}})

		require.NoError(t, records.Retry(t.Context()))

		if busy {
			assert.Empty(t, provider.calls)
		} else {
			assert.Equal(t, []string{"stop", "get", "remove"}, provider.calls)
		}
	}
}

// What a run started may go on after it, so a removal waits for its workspace
// to be seen stopped.
func TestRunRecords_RemovesNoSessionWhileTheWorkspaceIsNotSeenStopped(t *testing.T) {
	provider := &sessions{forgetting: forgetting{phase: workspace.PhaseStopping}, recorded: []string{"m1"}}
	records := NewRunRecords(&oneBot{harness: "opencode"}, []WorkspaceProvider{{Name: "host", Provider: provider}})
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()

	kept, err := records.Forget(ctx, "ada", Forgotten{Runs: []string{"m1"}})

	require.NoError(t, err)
	assert.Equal(t, Kept{By: "opencode"}, kept)
	assert.NotContains(t, provider.calls, "remove")
}

type stoppedBot struct{ oneBot }

func (b *stoppedBot) AccessBot(string) (AccessBot, bool, error) { return AccessBot{}, false, nil }

func (b *stoppedBot) StoppedBot(name string) (AccessBot, bool) {
	held, _, _ := b.oneBot.AccessBot(name)
	return held, true
}

func TestRunRecords_ForgetsInTheWorkspacesOfAStoppedBot(t *testing.T) {
	provider := &forgetting{}
	records := NewRunRecords(&stoppedBot{oneBot{harness: "claude-code"}}, []WorkspaceProvider{{Name: "host", Provider: provider}})

	_, err := records.Forget(t.Context(), "ada", Forgotten{Runs: []string{"m1"}})

	require.NoError(t, err)
	assert.Equal(t, []workspace.Name{workspaceName("place", "ada", "u1", "main", false)}, provider.names)
}
