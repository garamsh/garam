package daemon

import (
	"context"
	"errors"
	"testing"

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
}

func (f *forgetting) ForgetRuns(_ context.Context, name workspace.Name, runs []string) error {
	f.names, f.runs = append(f.names, name), runs
	return f.err
}

func TestRunRecords_ForgetsAtBothProvidersTheBotsWorkspaceMayHaveHad(t *testing.T) {
	networked, isolated := &forgetting{}, &forgetting{}
	records := NewRunRecords(&oneBot{harness: "claude-code"}, []WorkspaceProvider{{Name: "host", Provider: networked, Isolated: isolated}})

	kept, err := records.Forget(t.Context(), "ada", []string{"m1"})

	require.NoError(t, err)
	assert.Empty(t, kept)
	assert.Equal(t, []workspace.Name{workspaceName("place", "ada", "u1", "main", false)}, networked.names)
	assert.Equal(t, []workspace.Name{workspaceName("place", "ada", "u1", "main", true)}, isolated.names)
	assert.Equal(t, []string{"m1"}, isolated.runs)
}

func TestRunRecords_NamesTheEngineThatKeepsItsOwnRecords(t *testing.T) {
	records := NewRunRecords(&oneBot{harness: "opencode"}, []WorkspaceProvider{{Name: "host", Provider: &forgetting{}}})

	kept, err := records.Forget(t.Context(), "ada", []string{"m1"})

	require.NoError(t, err)
	assert.Equal(t, "opencode", kept)
}

func TestRunRecords_ARemovalThatFailsForgetsNothing(t *testing.T) {
	records := NewRunRecords(&oneBot{harness: "claude-code"}, []WorkspaceProvider{{Name: "host", Provider: &forgetting{err: errors.New("no")}}})

	_, err := records.Forget(t.Context(), "ada", []string{"m1"})

	assert.ErrorIs(t, err, ErrNotKept)
}
