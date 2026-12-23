package daemon

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
	"github.com/garamsh/garam/bot/pkg/trash"
)

// folderPlace holds the Bot "ada", of identity "now", and no other.
type folderPlace struct {
	Service
	stopped bool
}

func (p *folderPlace) Object(_, name string) (v1alpha1.Entry, error) {
	if name != "ada" {
		return v1alpha1.Entry{}, ErrNotFound
	}
	return v1alpha1.Entry{Stopped: p.stopped}, nil
}

func (p *folderPlace) AccessBot(string) (AccessBot, bool, error) {
	return AccessBot{UID: "now"}, true, nil
}

func (p *folderPlace) HoldTasks(string) func() { return func() {} }

type folderKeeper struct {
	workspace.Provider
	folders []hostworkspace.Folder
	// noTrash names the workspace whose folder has none.
	noTrash workspace.Name
	removed map[workspace.Name]hostworkspace.Removal
}

func (k *folderKeeper) Folders(context.Context) ([]hostworkspace.Folder, error) {
	return k.folders, nil
}

func (k *folderKeeper) Stop(context.Context, workspace.Name, time.Duration) (workspace.Workspace, error) {
	return workspace.Workspace{}, nil
}

func (k *folderKeeper) Get(context.Context, workspace.Name) (workspace.Workspace, error) {
	return workspace.Workspace{Status: workspace.Status{Phase: workspace.PhaseStopped}}, nil
}

func (k *folderKeeper) Removable(name workspace.Name) error {
	if name == k.noTrash {
		return trash.ErrUnavailable
	}
	return nil
}

func (k *folderKeeper) RemoveFolder(_ context.Context, name workspace.Name, r hostworkspace.Removal) error {
	k.removed[name] = r
	return nil
}

func folderFixture() (*folderPlace, *folderKeeper, Folders) {
	place := &folderPlace{stopped: true}
	keeper := &folderKeeper{removed: map[workspace.Name]hostworkspace.Removal{}, folders: []hostworkspace.Folder{
		{Name: "a-main", Bot: "ada", UID: "now", Path: "/a", Bytes: 1},
		{Name: "a-before", Bot: "ada", UID: "before", Path: "/b", Bytes: 2},
		{Name: "gone-1", Bot: "gone", UID: "g", Path: "/c", Bytes: 3},
		{Name: "gone-2", Bot: "gone", UID: "g", Path: "/d", Bytes: 4},
	}}
	return place, keeper, NewFolders(place, []WorkspaceProvider{{Name: "host", Provider: keeper}}, nil, nil)
}

func TestFolders_RemoveTakesTheBotsOwnAlone(t *testing.T) {
	_, keeper, folders := folderFixture()

	require.NoError(t, folders.Remove(t.Context(), "ada", v1alpha1.FolderRemoval{Conversations: true}))

	assert.Equal(t, map[workspace.Name]hostworkspace.Removal{"a-main": {Conversations: true}}, keeper.removed)
}

func TestFolders_RemoveRefusesABotThatHasNotStopped(t *testing.T) {
	place, keeper, folders := folderFixture()
	place.stopped = false

	err := folders.Remove(t.Context(), "ada", v1alpha1.FolderRemoval{})

	assert.ErrorIs(t, err, ErrBotBusy)
	assert.Empty(t, keeper.removed)
}

func TestFolders_WithNoTrashNothingIsRemovedUnlessForGood(t *testing.T) {
	_, keeper, folders := folderFixture()
	keeper.noTrash = "gone-2"

	err := folders.RemoveLeft(t.Context(), v1alpha1.LeftFolderRemoval{UID: "g"})

	require.ErrorIs(t, err, ErrTrashUnavailable)
	assert.Empty(t, keeper.removed)
	require.NoError(t, folders.RemoveLeft(t.Context(), v1alpha1.LeftFolderRemoval{UID: "g", Permanent: true}))
	assert.Len(t, keeper.removed, 2)
}

func TestFolders_LeftAreThoseOfBotsNoLongerHeld(t *testing.T) {
	_, _, folders := folderFixture()

	left, err := folders.Left(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []v1alpha1.LeftFolder{
		{Bot: "ada", UID: "before", Path: "/b", Bytes: 2},
		{Bot: "gone", UID: "g", Path: "/c", Bytes: 7},
	}, left)
}
