package daemon

import (
	"context"
	"errors"
	"maps"
	"slices"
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
	// unidentified is that the Bot was given no identity.
	unidentified bool
	// withheld is that the place holds the Bot's declaration back, and so no object of it.
	withheld bool
	// worker is the name of a Bot that works for "ada", of identity "side", empty for none.
	worker string
	// holds are the Bots whose tasks were held.
	holds []string
	// held is called with the name of each, where it is not nil.
	held func(name string)
}

func (p *folderPlace) Objects(string) ([]v1alpha1.Entry, error) {
	return []v1alpha1.Entry{{Object: []byte(`{"metadata":{"name":"ada"}}`)}}, nil
}

func (p *folderPlace) Object(_, name string) (v1alpha1.Entry, error) {
	if name != "ada" && (name == "" || name != p.worker) || p.withheld {
		return v1alpha1.Entry{}, ErrNotFound
	}
	return v1alpha1.Entry{Stopped: p.stopped}, nil
}

// AccessBot answers none for a stopped Bot, which still holds its identity.
func (p *folderPlace) AccessBot(string) (AccessBot, bool, error) {
	if p.stopped {
		return AccessBot{}, false, nil
	}
	return AccessBot{UID: "now"}, true, nil
}

func (p *folderPlace) BotUID(name string) (string, bool) {
	if name != "ada" && name == p.worker {
		return "side", true
	}
	if p.unidentified {
		return "", false
	}
	return "now", true
}

func (p *folderPlace) HoldTasks(name string) func() {
	p.holds = append(p.holds, name)
	if p.held != nil {
		p.held(name)
	}
	return func() {}
}

func (p *folderPlace) WorkingFor(string) map[string]string {
	if p.worker == "" {
		return nil
	}
	return map[string]string{p.worker: "side"}
}

type folderKeeper struct {
	workspace.Provider
	folders []hostworkspace.Folder
	// noTrash names the workspace whose folder has none.
	noTrash workspace.Name
	// mounted names the workspace with something mounted in its folder.
	mounted workspace.Name
	removed map[workspace.Name]hostworkspace.Removal
	sizes   map[workspace.Name]int64
	// did is each stop and removal, in order.
	did []string
	// runs names the workspace that cannot be seen to stop.
	runs workspace.Name
	// shares names, for each workspace that shares a data volume, the one it shares it of.
	shares map[workspace.Name]workspace.Name
}

func (k *folderKeeper) List(context.Context) ([]workspace.Workspace, error) {
	var held []workspace.Workspace
	for _, name := range slices.Sorted(maps.Keys(k.shares)) {
		held = append(held, workspace.Workspace{Name: name, Spec: workspace.Spec{HomeOf: k.shares[name]}})
	}
	return held, nil
}

func (k *folderKeeper) Folders(context.Context) ([]hostworkspace.Folder, error) {
	return k.folders, nil
}

func (k *folderKeeper) Stop(_ context.Context, name workspace.Name, _ time.Duration) (workspace.Workspace, error) {
	if name == k.runs {
		return workspace.Workspace{}, errors.New("it runs on")
	}
	k.did = append(k.did, "stop "+string(name))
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

func (k *folderKeeper) Holds(name workspace.Name) error {
	if name == k.mounted {
		return hostworkspace.ErrMounted
	}
	return nil
}

func (k *folderKeeper) Size(_ context.Context, name workspace.Name) (int64, error) {
	return k.sizes[name], nil
}

func (k *folderKeeper) RemoveFolder(_ context.Context, name workspace.Name, r hostworkspace.Removal) error {
	k.removed[name] = r
	k.did = append(k.did, "remove "+string(name))
	return nil
}

func folderFixture() (*folderPlace, *folderKeeper, Folders) {
	place := &folderPlace{stopped: true}
	keeper := &folderKeeper{removed: map[workspace.Name]hostworkspace.Removal{},
		sizes: map[workspace.Name]int64{"gone-1": 3, "gone-2": 4}, folders: []hostworkspace.Folder{
			{Name: "a-main", Bot: "ada", UID: "now", Path: "/a"},
			{Name: "a-before", Bot: "ada", UID: "before", Path: "/b"},
			{Name: "gone-1", Bot: "gone", UID: "g", Path: "/c"},
			{Name: "gone-2", Bot: "gone", UID: "g", Path: "/d"},
		}}
	return place, keeper, NewFolders(place, []WorkspaceProvider{{Name: "host", Provider: keeper}}, nil, nil)
}

func TestFolders_RemoveTakesTheBotsOwnAlone(t *testing.T) {
	_, keeper, folders := folderFixture()

	require.NoError(t, folders.Remove(t.Context(), "ada", v1alpha1.FolderRemoval{Conversations: true}))

	assert.Equal(t, map[workspace.Name]hostworkspace.Removal{"a-main": {Conversations: true}}, keeper.removed)
}

// The folders of a Bot are not touched while a workspace of one that works for it may run.
func TestFolders_RemoveStopsThoseThatWorkForTheBotFirst(t *testing.T) {
	place, keeper, folders := folderFixture()
	place.worker = "fix"
	keeper.folders = append(keeper.folders, hostworkspace.Folder{Name: "fix-main", Bot: "fix", UID: "side", Path: "/f"})

	keeper.runs = "fix-main"
	require.ErrorIs(t, folders.Remove(t.Context(), "ada", v1alpha1.FolderRemoval{}), ErrNotKept)
	require.Empty(t, keeper.removed)

	keeper.runs = ""
	require.NoError(t, folders.Remove(t.Context(), "ada", v1alpha1.FolderRemoval{}))

	assert.Equal(t, []string{"stop fix-main", "stop a-main", "remove a-main"}, keeper.did)
	assert.Subset(t, place.holds, []string{"ada", "fix"})
}

// One that works for the Bot and is deleted meanwhile keeps no folder of the Bot from going, and its workspace is
// seen stopped all the same: an answer that there is no such Bot would be read as the Bot's own.
func TestFolders_RemoveGoesOnWhereOneThatWorksForTheBotIsDeletedMeanwhile(t *testing.T) {
	place, keeper, folders := folderFixture()
	place.worker = "fix"
	keeper.folders = append(keeper.folders, hostworkspace.Folder{Name: "fix-main", Bot: "fix", UID: "side", Path: "/f"})
	place.held = func(name string) {
		if name == "fix" {
			place.worker = ""
		}
	}

	require.NoError(t, folders.Remove(t.Context(), "ada", v1alpha1.FolderRemoval{}))

	assert.Equal(t, []string{"stop fix-main", "stop a-main", "remove a-main"}, keeper.did)
}

// A workspace that shares a data volume runs on it, so none of the volume's folders is removed before each is
// seen stopped, whoever's it is.
func TestFolders_RemovingAFolderStopsWhatSharesItFirst(t *testing.T) {
	for name, remove := range map[string]func(Folders) error{
		"of a bot": func(f Folders) error { return f.Remove(t.Context(), "ada", v1alpha1.FolderRemoval{}) },
		"left":     func(f Folders) error { return f.RemoveLeft(t.Context(), v1alpha1.LeftFolderRemoval{UID: "before"}) },
	} {
		t.Run(name, func(t *testing.T) {
			_, keeper, folders := folderFixture()
			keeper.shares = map[workspace.Name]workspace.Name{"chat": "a-main", "old-chat": "a-before"}
			sharer, home := workspace.Name("chat"), "a-main"
			if name == "left" {
				sharer, home = "old-chat", "a-before"
			}

			keeper.runs = sharer
			require.ErrorIs(t, remove(folders), ErrNotKept)
			require.Empty(t, keeper.removed)

			keeper.runs = ""
			require.NoError(t, remove(folders))
			assert.Equal(t, []string{"stop " + string(sharer), "stop " + home, "remove " + home}, keeper.did)
		})
	}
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
		{Bot: "ada", UID: "before", Path: "/b"},
		{Bot: "gone", UID: "g", Path: "/c"},
	}, left)
	size, err := folders.LeftSize(t.Context(), "g")
	require.NoError(t, err)
	assert.Equal(t, int64(7), size)
}

func TestFolders_CheckChangesNothingOfARunningBot(t *testing.T) {
	place, keeper, folders := folderFixture()
	place.stopped = false
	require.NoError(t, folders.Check(t.Context(), "ada"))
	keeper.noTrash = "a-main"

	err := folders.Check(t.Context(), "ada")

	assert.ErrorIs(t, err, ErrTrashUnavailable)
	assert.Empty(t, keeper.removed)
}

func TestFolders_ABotWithNoIdentityHoldsNoFolderOfItsName(t *testing.T) {
	place, keeper, folders := folderFixture()
	place.unidentified = true

	require.NoError(t, folders.Remove(t.Context(), "ada", v1alpha1.FolderRemoval{}))

	assert.Empty(t, keeper.removed)
	left, err := folders.Left(t.Context())
	require.NoError(t, err)
	assert.Len(t, left, 3)
}

func TestFolders_ABotHeldBackIsNotLeft(t *testing.T) {
	place, _, folders := folderFixture()
	place.withheld = true

	left, err := folders.Left(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []v1alpha1.LeftFolder{
		{Bot: "ada", UID: "before", Path: "/b"},
		{Bot: "gone", UID: "g", Path: "/c"},
	}, left)
}

func TestFolders_WithSomethingMountedInOneNoneIsRemoved(t *testing.T) {
	_, keeper, folders := folderFixture()
	keeper.mounted = "gone-2"

	for _, permanent := range []bool{false, true} {
		err := folders.RemoveLeft(t.Context(), v1alpha1.LeftFolderRemoval{UID: "g", Permanent: permanent})

		require.ErrorIs(t, err, ErrFolderMounted)
		assert.Empty(t, keeper.removed)
	}
}

// A Bot with a folder of both names one workspace has is named once; one folder of a name, the folders
// of an earlier Bot and those of two workspaces are not two of one.
func TestFolders_KeptNamesTheBotsWithASecondFolderOfAWorkspace(t *testing.T) {
	_, keeper, folders := folderFixture()
	kept, err := folders.Kept(t.Context())
	require.NoError(t, err)
	require.Empty(t, kept)

	keeper.folders = []hostworkspace.Folder{
		{Name: "gb-main", Bot: "ada", UID: "now", Path: "/a"},
		{Name: "gi-other", Bot: "ada", UID: "now", Path: "/b"},
		{Name: "gb-gone", Bot: "gone", UID: "g", Path: "/c"},
		{Name: "gi-gone", Bot: "gone", UID: "g", Path: "/d"},
	}
	kept, err = folders.Kept(t.Context())
	require.NoError(t, err)
	assert.Empty(t, kept)

	keeper.folders = append(keeper.folders, hostworkspace.Folder{Name: "gi-main", Bot: "ada", UID: "now", Path: "/e"},
		hostworkspace.Folder{Name: "gb-other", Bot: "ada", UID: "now", Path: "/f"})
	kept, err = folders.Kept(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []v1alpha1.KeptFolder{{Bot: "ada"}}, kept)
}
