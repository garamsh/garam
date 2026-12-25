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
)

type oneBot struct {
	Service
	harness string
}

func (b *oneBot) AccessBot(string) (AccessBot, bool, error) {
	return AccessBot{UID: "u1", Harness: b.harness, Attachments: []declaration.WorkspaceAttachment{
		{Name: "main", Template: &declaration.WorkspaceTemplate{Class: "standard", Lifetime: declaration.LifetimeBot}},
	}}, true, nil
}

func (b *oneBot) WorkspaceClass(string) (declaration.WorkspaceClassSpec, bool) {
	return declaration.WorkspaceClassSpec{Provider: "host"}, true
}

func (b *oneBot) Place() v1alpha1.Place { return v1alpha1.Place{ID: "place"} }

type forgetting struct {
	workspace.Provider
	names []workspace.Name
	runs  []string
	err   error
	// phase is what the workspace is seen in once stopped, and calls what was asked of it in order.
	phase workspace.Phase
	calls []string
}

func (f *forgetting) Stop(context.Context, workspace.Name, time.Duration) (workspace.Workspace, error) {
	f.calls = append(f.calls, "stop")
	return workspace.Workspace{}, nil
}

func (f *forgetting) Get(context.Context, workspace.Name) (workspace.Workspace, error) {
	f.calls = append(f.calls, "get")
	return workspace.Workspace{Status: workspace.Status{Phase: f.phase}}, nil
}

func (f *forgetting) ForgetRuns(_ context.Context, name workspace.Name, runs []string) error {
	f.names, f.runs = append(f.names, name), runs
	f.calls = append(f.calls, "forget")
	return f.err
}

func TestRunRecords_ForgetsAtBothProvidersTheBotsWorkspaceMayHaveHad(t *testing.T) {
	networked, isolated := &forgetting{}, &forgetting{}
	records := NewRunRecords(&oneBot{harness: "claude-code"}, []WorkspaceProvider{{Name: "host", Provider: networked, Isolated: isolated}})

	kept, err := records.Forget(t.Context(), "ada", []string{"m1"}, false)

	require.NoError(t, err)
	assert.Empty(t, kept)
	assert.Equal(t, []workspace.Name{workspaceName("place", "ada", "u1", "main", false)}, networked.names)
	assert.Equal(t, []workspace.Name{workspaceName("place", "ada", "u1", "main", true)}, isolated.names)
	assert.Equal(t, []string{"m1"}, isolated.runs)
}

func TestRunRecords_NamesTheEngineThatKeepsItsOwnRecords(t *testing.T) {
	for _, harness := range []string{"codex", "opencode"} {
		records := NewRunRecords(&oneBot{harness: harness}, []WorkspaceProvider{{Name: "host", Provider: &forgetting{}}})

		kept, err := records.Forget(t.Context(), "ada", []string{"m1"}, false)

		require.NoError(t, err)
		assert.Equal(t, harness, kept)
	}
}

func TestRunRecords_ARemovalThatFailsForgetsNothing(t *testing.T) {
	records := NewRunRecords(&oneBot{harness: "claude-code"}, []WorkspaceProvider{{Name: "host", Provider: &forgetting{err: errors.New("no")}}})

	_, err := records.Forget(t.Context(), "ada", []string{"m1"}, false)

	assert.ErrorIs(t, err, ErrNotKept)
}

func TestRunRecords_StopsTheWorkspaceBeforeItRemovesWhereARunMayBeInIt(t *testing.T) {
	provider := &forgetting{phase: workspace.PhaseStopped}
	records := NewRunRecords(&oneBot{harness: "claude-code"}, []WorkspaceProvider{{Name: "host", Provider: provider}})

	_, err := records.Forget(t.Context(), "ada", []string{"m1"}, true)

	require.NoError(t, err)
	assert.Equal(t, []string{"stop", "get", "forget"}, provider.calls)
}

func TestRunRecords_RemovesNothingWhereTheWorkspaceIsNotSeenToStop(t *testing.T) {
	provider := &forgetting{phase: workspace.PhaseStopping}
	records := NewRunRecords(&oneBot{harness: "claude-code"}, []WorkspaceProvider{{Name: "host", Provider: provider}})
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()

	_, err := records.Forget(ctx, "ada", []string{"m1"}, true)

	assert.ErrorIs(t, err, ErrNotKept)
	assert.Empty(t, provider.runs)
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

	_, err := records.Forget(t.Context(), "ada", []string{"m1"}, false)

	require.NoError(t, err)
	assert.Equal(t, []workspace.Name{workspaceName("place", "ada", "u1", "main", false)}, provider.names)
}
