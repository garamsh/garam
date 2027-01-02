package daemon

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

// carrier is a provider that carries files, faked.
type carrier struct {
	workspace.Provider
	// did is each call, in order.
	did []string
	// source and target are the homes of the last copy.
	source, target workspace.Name
	labels         map[string]string
	checked        hostworkspace.Generation
	stopFails      error
	removeFails    error
	// looked is called while a folder is looked at or removed.
	looked func()
	// absent are the names it holds no folder of, and only those it does, where either is set.
	only    map[workspace.Name]bool
	findErr error
	// asked is told the home a check or a removal is of.
	asked func(workspace.Name)
	// stopping is how many times Get answers that the workspace is still ending.
	stopping int
}

func (c *carrier) Get(_ context.Context, name workspace.Name) (workspace.Workspace, error) {
	if c.findErr != nil {
		return workspace.Workspace{}, c.findErr
	}
	if c.only != nil && !c.only[name] {
		return workspace.Workspace{}, workspace.ErrNotFound
	}
	phase := workspace.PhaseStopped
	if c.stopping > 0 {
		c.stopping--
		phase = workspace.PhaseStopping
	}
	return workspace.Workspace{Status: workspace.Status{Phase: phase}}, nil
}

func (c *carrier) CloneRepository(_ context.Context, _ workspace.Provider, source, worker workspace.Name, r hostworkspace.Clone) (hostworkspace.Cloned, error) {
	c.source, c.target, c.labels = source, worker, r.Labels
	return hostworkspace.Cloned{Base: "base"}, nil
}

func (c *carrier) BringBack(_ context.Context, _ workspace.Provider, source, worker workspace.Name, _ hostworkspace.Bring) (hostworkspace.Brought, error) {
	c.source, c.target = source, worker
	return hostworkspace.Brought{Base: "base", Commit: "tip"}, nil
}

func (c *carrier) Stop(context.Context, workspace.Name, time.Duration) (workspace.Workspace, error) {
	c.did = append(c.did, "stop")
	return workspace.Workspace{}, c.stopFails
}

func (c *carrier) Unsaved(_ context.Context, name workspace.Name) (guest.UnsavedAnswer, hostworkspace.Generation, error) {
	if c.asked != nil {
		c.asked(name)
	}
	c.did = append(c.did, "check")
	if c.looked != nil {
		c.looked()
	}
	return guest.UnsavedAnswer{Proved: true, Repositories: []guest.UnsavedRepository{{Path: "repo", Reasons: []string{"a stash"}}}}, "seen", nil
}

func (c *carrier) DeleteChecked(_ context.Context, name workspace.Name, checked hostworkspace.Generation) error {
	if c.asked != nil {
		c.asked(name)
	}
	c.did = append(c.did, "remove")
	if c.looked != nil {
		c.looked()
	}
	c.checked = checked
	return c.removeFails
}

// holding counts the holds of tasks that are not yet released.
type holding struct {
	Service
	held *int
}

func (h holding) HoldTasks(name string) func() {
	release := h.Service.HoldTasks(name)
	*h.held++
	return func() {
		*h.held--
		release()
	}
}

// working is a place whose Bot ada has the worker fix, which never ran, and the files of its workers.
func working(t *testing.T) (*stopped, *carrier, WorkFiles) {
	t.Helper()
	p := newStopped(t)
	_, _, err := p.PutObject(v1alpha1.KindWorkspaceClass, "standard", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"WorkspaceClass",`+
		`"metadata":{"name":"standard"},"spec":{"provider":"host","resources":{"cpu":"1","memory":"1Gi","disk":"1Gi"}}}`), Precondition{})
	require.NoError(t, err)
	require.NoError(t, p.puts("fix", workerOf("fix", "ada")))
	home, ok := p.Home("fix", "main")
	require.True(t, ok)
	uid, _ := p.BotUID("fix")
	adas, _ := p.BotUID("ada")
	c := &carrier{only: map[workspace.Name]bool{
		workspaceName(p.Place().ID, "fix", uid, "main", false):  true,
		workspaceName(p.Place().ID, "ada", adas, "main", false): true,
	}}

	return p, c, NewWorkFiles(p.service, []WorkspaceProvider{{Name: home.Provider, Provider: c}})
}

func TestWorkFiles_CopiesBetweenAWorkerAndItsBotAlone_WFIL1(t *testing.T) {
	p, c, files := working(t)
	uid, _ := p.BotUID("ada")
	require.NoError(t, p.puts("other", ordinary("other")))

	made, err := files.Clone(t.Context(), "fix", v1alpha1.CloneRequest{Folder: "repo", Branch: "main", Name: "repo"})
	require.NoError(t, err)

	assert.Equal(t, "base", made.Base)
	fix, _ := p.BotUID("fix")
	assert.Equal(t, fix, c.labels[hostworkspace.LabelBotUID], "a worker that never ran is recorded as itself")
	assert.Equal(t, "fix", c.labels[hostworkspace.LabelBotName])
	assert.NotEqual(t, c.source, c.target)
	assert.Equal(t, workspaceName(p.Place().ID, "ada", uid, "main", false), c.source, "the source is its bot's home")

	for _, name := range []string{"ada", "other"} {
		_, err := files.Clone(t.Context(), name, v1alpha1.CloneRequest{})
		assert.ErrorIs(t, err, ErrNotWorker, name)
		_, err = files.Take(t.Context(), name, v1alpha1.TakeRequest{})
		assert.ErrorIs(t, err, ErrNotWorker, name)
		_, err = files.Unsaved(t.Context(), name)
		assert.ErrorIs(t, err, ErrNotWorker, name)
		assert.ErrorIs(t, files.Remove(t.Context(), name, v1alpha1.CheckedRemoval{Checked: "seen"}), ErrNotWorker, name)
	}
	assert.Empty(t, c.did)
}

func TestWorkFiles_LooksAtAndRemovesAStoppedWorkerAlone_WFIL4(t *testing.T) {
	p, c, files := working(t)

	_, err := files.Unsaved(t.Context(), "fix")
	require.ErrorIs(t, err, ErrBotBusy)
	require.ErrorIs(t, files.Remove(t.Context(), "fix", v1alpha1.CheckedRemoval{Checked: "seen"}), ErrBotBusy)
	assert.Empty(t, c.did, "nothing of a worker that may run is looked at or removed")

	_, err = p.SetStopped("fix", true)
	require.NoError(t, err)

	u, err := files.Unsaved(t.Context(), "fix")
	require.NoError(t, err)
	assert.Equal(t, []string{"stop", "stop", "check"}, c.did, "its workspace has ended before it is looked at")
	assert.Equal(t, v1alpha1.Unsaved{Proved: true, Checked: "seen",
		Repositories: []v1alpha1.UnsavedRepository{{Path: "repo", Reasons: []string{"a stash"}}}}, u)

	require.NoError(t, files.Remove(t.Context(), "fix", v1alpha1.CheckedRemoval{Checked: u.Checked}))
	assert.Equal(t, hostworkspace.Generation("seen"), c.checked)
}

func TestWorkFiles_NoTaskBeginsWhileAFolderIsLookedAt_WFIL4(t *testing.T) {
	p, c, _ := working(t)
	home, ok := p.Home("fix", "main")
	require.True(t, ok)
	held, during := 0, []int{}
	c.looked = func() { during = append(during, held) }
	files := NewWorkFiles(holding{Service: p.service, held: &held}, []WorkspaceProvider{{Name: home.Provider, Provider: c}})
	_, err := p.SetStopped("fix", true)
	require.NoError(t, err)

	_, err = files.Unsaved(t.Context(), "fix")
	require.NoError(t, err)
	require.NoError(t, files.Remove(t.Context(), "fix", v1alpha1.CheckedRemoval{Checked: "seen"}))

	assert.Equal(t, []int{1, 1}, during)
	assert.Zero(t, held, "every hold is released")
}

func TestWorkFiles_AWorkspaceThatCannotBeEndedIsLeft_WFIL4(t *testing.T) {
	p, c, files := working(t)
	_, err := p.SetStopped("fix", true)
	require.NoError(t, err)
	c.stopFails = errors.New("it runs on")

	_, err = files.Unsaved(t.Context(), "fix")
	require.Error(t, err)
	require.Error(t, files.Remove(t.Context(), "fix", v1alpha1.CheckedRemoval{Checked: "seen"}))

	assert.Equal(t, []string{"stop", "stop"}, c.did)
}

func TestWorkFiles_RemovesOnlyWhatACheckNames_WFIL5(t *testing.T) {
	p, c, files := working(t)
	_, err := p.SetStopped("fix", true)
	require.NoError(t, err)

	require.ErrorIs(t, files.Remove(t.Context(), "fix", v1alpha1.CheckedRemoval{}), ErrInvalidRequest)
	assert.Empty(t, c.did)
}

// A Bot that declares no egress has its home at the provider with no network, stopped or not.
func TestWorkFiles_FindsEachHomeAtItsProvider_WFIL1(t *testing.T) {
	p, public, _ := working(t)
	putBotWithEgressHosts(t, p.service, "example.com")
	home, ok := p.Home("fix", "main")
	require.True(t, ok)
	fix, _ := p.BotUID("fix")
	adas, _ := p.BotUID("ada")
	public.only = map[workspace.Name]bool{workspaceName(p.Place().ID, "ada", adas, "main", false): true}
	isolated := &carrier{only: map[workspace.Name]bool{workspaceName(p.Place().ID, "fix", fix, "main", true): true}}
	files := NewWorkFiles(p.service, []WorkspaceProvider{{Name: home.Provider, Provider: public, Isolated: isolated}})
	_, err := p.SetStopped("fix", true)
	require.NoError(t, err)

	_, err = files.Unsaved(t.Context(), "fix")
	require.NoError(t, err)

	assert.Equal(t, []string{"stop", "check"}, isolated.did)
	assert.Equal(t, []string{"stop"}, public.did, "the other name is stopped too, and not looked at")

	// ada declares egress, so a clone's source is at the provider with a network.
	uid, _ := p.BotUID("ada")
	_, err = files.Clone(t.Context(), "fix", v1alpha1.CloneRequest{})
	require.NoError(t, err)
	assert.Equal(t, workspaceName(p.Place().ID, "ada", uid, "main", false), isolated.source)
}

// A workspace that is still ending is not looked at.
func TestWorkFiles_WaitsForAWorkspaceToEnd_WFIL4(t *testing.T) {
	p, c, files := working(t)
	_, err := p.SetStopped("fix", true)
	require.NoError(t, err)
	c.stopping = 3
	ending := -1
	c.looked = func() { ending = c.stopping }

	_, err = files.Unsaved(t.Context(), "fix")

	require.NoError(t, err)
	assert.Zero(t, ending)
}

// A folder that the network the worker had named is found, one under each name is not taken for all
// it has, and one that cannot be looked for is not said to be absent.
func TestWorkFiles_FindsAFolderUnderEitherName_WFIL4(t *testing.T) {
	p, c, files := working(t)
	_, err := p.SetStopped("fix", true)
	require.NoError(t, err)
	uid, _ := p.BotUID("fix")
	now := workspaceName(p.Place().ID, "fix", uid, "main", false)
	other := otherRoute(now)
	var at workspace.Name
	c.asked = func(name workspace.Name) { at = name }

	c.only = map[workspace.Name]bool{other: true}
	u, err := files.Unsaved(t.Context(), "fix")
	require.NoError(t, err)
	assert.Equal(t, other, at)
	require.NoError(t, files.Remove(t.Context(), "fix", v1alpha1.CheckedRemoval{Checked: u.Checked}))
	assert.Equal(t, other, at)

	c.only, c.did = map[workspace.Name]bool{now: true, other: true}, nil
	_, err = files.Unsaved(t.Context(), "fix")
	require.ErrorIs(t, err, hostworkspace.ErrChanged)
	require.ErrorIs(t, files.Remove(t.Context(), "fix", v1alpha1.CheckedRemoval{Checked: "seen"}), hostworkspace.ErrChanged)
	assert.Empty(t, c.did)

	c.findErr = errors.New("the disk failed")
	_, err = files.Unsaved(t.Context(), "fix")
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrNoHome)
	assert.Empty(t, c.did)
}
