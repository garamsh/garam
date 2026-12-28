package disk_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

func ptr[T any](v T) *T { return &v }

// open opens a Cowork in a new folder, on a clock that moves a second
// at each read.
func open(t *testing.T) (*disk.Store, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "cowork")
	at := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	ring := &pagetest.Keyring{}
	rings.Store(root, ring)
	s, err := disk.Open(t.Context(), root, ring, func() time.Time { at = at.Add(time.Second); return at })
	require.NoError(t, err)
	return s, root
}

// rings are the keychains of the Cowork folders open made, so a test
// opens one again with its key.
var rings sync.Map

// reopen opens the Cowork in root again, with the keychain it was made
// with.
func reopen(t *testing.T, root string) *disk.Store {
	t.Helper()
	ring, ok := rings.Load(root)
	require.True(t, ok)
	s, err := disk.Open(t.Context(), root, ring.(*pagetest.Keyring), time.Now)
	require.NoError(t, err)
	return s
}

func create(t *testing.T, s *disk.Store, d document.NodeDraft) document.Node {
	t.Helper()
	n, err := s.CreateNode(t.Context(), "owner", d)
	require.NoError(t, err)
	return n
}

// assertMode holds a file closed to others by its mode. Windows keeps
// no such mode: what closes the files there is the account's own
// %LocalAppData%, where the app's folders lie (package folders).
func assertMode(t *testing.T, want os.FileMode, info os.FileInfo) {
	t.Helper()
	if runtime.GOOS != "windows" {
		assert.Equal(t, want, info.Mode().Perm(), info.Name())
	}
}

func TestRoot_IsCoworkBesideTheHubsDatabase(t *testing.T) {
	assert.Equal(t, filepath.FromSlash("/d/garam/desktop/cowork"), disk.Root(filepath.FromSlash("/d/garam/desktop/hub.db")))
}

func TestOpen_KeepsThePrivateFolderAndTheReservedDrawers(t *testing.T) {
	s, root := open(t)
	info, err := os.Stat(root)
	require.NoError(t, err)
	assertMode(t, 0o700, info)

	top, err := s.Children(t.Context(), "")
	require.NoError(t, err)
	require.Len(t, top, 2)
	assert.Equal(t, ".memory", top[0].Path)
	assert.Equal(t, document.ReservedMemory, top[0].Reserved)
	assert.Equal(t, document.ReservedTrash, top[1].Reserved)

	again := reopen(t, root)
	top2, err := again.Children(t.Context(), "")
	require.NoError(t, err)
	assert.Equal(t, top[0].ID, top2[0].ID, "opening again keeps the reserved drawers")
}

func TestCreateNode_SealsItsFileUnderItsIDAndProjectsTheNodeBack(t *testing.T) {
	s, root := open(t)
	drawer := create(t, s, document.NodeDraft{Name: "Meetings", Type: document.NodeDrawer, Drawer: &document.Drawer{
		Fields: []document.Field{{Name: "Date", Kind: document.FieldDate}}, DefaultType: document.NodeTodo, Template: "- [ ] ",
		View: document.ViewTable,
	}})
	page := create(t, s, document.NodeDraft{Parent: "Meetings", Name: "Kickoff", Properties: document.Properties{"Date": "2026-12-14"}})
	assert.Equal(t, "Meetings/Kickoff", page.Path)
	assert.Equal(t, document.NodeTodo, page.Type, "the drawer's default type")
	assert.Equal(t, "- [ ] ", page.Body, "the drawer's template")

	assert.FileExists(t, filepath.Join(root, page.ID+".cw"), "a page's file is named by its ID")
	assert.NoFileExists(t, filepath.Join(root, "Meetings", "Kickoff.md"))
	assert.NoDirExists(t, filepath.Join(root, "Meetings"), "a drawer is no folder")
	info, err := os.Stat(filepath.Join(root, page.ID+".cw"))
	require.NoError(t, err)
	assertMode(t, 0o600, info)

	got, err := s.Node(t.Context(), page.ID)
	require.NoError(t, err)
	assert.Equal(t, page, got)
	assert.Equal(t, document.Properties{"Date": "2026-12-14"}, got.Properties)

	kids, err := s.Children(t.Context(), "Meetings")
	require.NoError(t, err)
	require.Len(t, kids, 1)
	assert.Empty(t, kids[0].Body, "a list carries no body")
	assert.Equal(t, drawer.ID, mustNode(t, s, drawer.ID).ID)

	again := reopen(t, root)
	read, err := again.Node(t.Context(), page.ID)
	require.NoError(t, err)
	assert.Equal(t, page, read, "the sealed file reads back as it was written")
}

func mustNode(t *testing.T, s *disk.Store, id string) document.Node {
	t.Helper()
	n, err := s.Node(t.Context(), id)
	require.NoError(t, err)
	return n
}

func TestCreateNode_RefusesWhatTheTreeDoesNotHold(t *testing.T) {
	s, _ := open(t)
	create(t, s, document.NodeDraft{Name: "a", Type: document.NodeDrawer})
	create(t, s, document.NodeDraft{Parent: "a", Name: "b", Type: document.NodeDrawer})
	create(t, s, document.NodeDraft{Parent: "a/b", Name: "c", Type: document.NodeDrawer})
	create(t, s, document.NodeDraft{Name: "note"})

	tests := []struct {
		name  string
		draft document.NodeDraft
		want  error
	}{
		{"a fourth drawer", document.NodeDraft{Parent: "a/b/c", Name: "d", Type: document.NodeDrawer}, document.ErrDepth},
		{"a taken name", document.NodeDraft{Name: "a", Type: document.NodeDrawer}, document.ErrTaken},
		{"a child of a page", document.NodeDraft{Parent: "note", Name: "x"}, document.ErrNotDrawer},
		{"a missing drawer", document.NodeDraft{Parent: "none", Name: "x"}, document.ErrUnknownPath},
		{"the trash", document.NodeDraft{Parent: ".trash", Name: "x"}, document.ErrReserved},
		{"the bots' memory", document.NodeDraft{Parent: ".memory", Name: "x"}, document.ErrReserved},
		{"a property at the top", document.NodeDraft{Name: "p", Properties: document.Properties{"x": "y"}}, document.ErrProperty},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := s.CreateNode(t.Context(), "owner", tt.draft)
			assert.ErrorIs(t, err, tt.want)
		})
	}
}

func TestChangeNode_MergesAnEarlierVersionAndKeepsEachVersion(t *testing.T) {
	s, _ := open(t)
	n := create(t, s, document.NodeDraft{Name: "Plan", Body: ptr("a\nb\n")})
	n, err := s.ChangeNode(t.Context(), "bot-1", n.ID, document.NodeChange{Body: ptr("a\nb\nc\n")})
	require.NoError(t, err)
	n, err = s.ChangeNode(t.Context(), "owner", n.ID, document.NodeChange{Body: ptr("z\na\nb\n"), Version: 1})
	require.NoError(t, err)
	assert.Equal(t, "z\na\nb\nc\n", n.Body)
	assert.Equal(t, 3, n.Version)

	_, err = s.ChangeNode(t.Context(), "owner", n.ID, document.NodeChange{Body: ptr(n.Body)})
	assert.ErrorIs(t, err, document.ErrNoChange)

	versions, err := s.Versions(t.Context(), n.ID)
	require.NoError(t, err)
	require.Len(t, versions, 3)
	assert.Equal(t, []string{"create", "edit", "edit"}, []string{versions[0].Kind, versions[1].Kind, versions[2].Kind})
	assert.Equal(t, "bot-1", versions[1].Editor)
	assert.Empty(t, versions[1].Body)
	v2, err := s.Version(t.Context(), n.ID, 2)
	require.NoError(t, err)
	assert.Equal(t, "a\nb\nc\n", v2.Body)
	_, err = s.Version(t.Context(), n.ID, 9)
	assert.ErrorIs(t, err, document.ErrUnknownVersion)
}

func TestChangeNode_ADrawersNewFieldsDropWhatTheyNoLongerHold(t *testing.T) {
	s, _ := open(t)
	d := create(t, s, document.NodeDraft{Name: "Tasks", Type: document.NodeDrawer, Drawer: &document.Drawer{
		Fields: []document.Field{{Name: "Due", Kind: document.FieldDate}, {Name: "Done", Kind: document.FieldCheckbox}},
	}})
	child := create(t, s, document.NodeDraft{Parent: "Tasks", Name: "One", Properties: document.Properties{"Due": "2026-12-20", "Done": true}})
	_, err := s.ChangeNode(t.Context(), "owner", d.ID, document.NodeChange{Drawer: &document.Drawer{
		Fields: []document.Field{{Name: "Due", Kind: document.FieldDate}},
	}})
	require.NoError(t, err)
	assert.Equal(t, document.Properties{"Due": "2026-12-20"}, mustNode(t, s, child.ID).Properties)
}

func TestMoveNode_RenamesItAndKeepsItsID(t *testing.T) {
	s, root := open(t)
	create(t, s, document.NodeDraft{Name: "Archive", Type: document.NodeDrawer})
	box := create(t, s, document.NodeDraft{Name: "Box", Type: document.NodeDrawer})
	inner := create(t, s, document.NodeDraft{Parent: "Box", Name: "Inner"})

	moved, err := s.MoveNode(t.Context(), "owner", box.ID, document.NodeMove{Parent: "Archive", Name: "Old box"})
	require.NoError(t, err)
	assert.Equal(t, "Archive/Old box", moved.Path)
	assert.Equal(t, 2, moved.Version)
	assert.FileExists(t, filepath.Join(root, box.ID+".cw"), "a move renames no file: the name is the ID")
	assert.Equal(t, "Archive/Old box/Inner", mustNode(t, s, inner.ID).Path, "what it holds moves with it")

	_, err = s.MoveNode(t.Context(), "owner", moved.ID, document.NodeMove{Parent: "Archive/Old box"})
	assert.ErrorIs(t, err, document.ErrIntoItself)
	_, err = s.MoveNode(t.Context(), "owner", moved.ID, document.NodeMove{Parent: "Archive"})
	assert.ErrorIs(t, err, document.ErrNoChange)
	_, err = s.MoveNode(t.Context(), "owner", moved.ID, document.NodeMove{Parent: ".trash"})
	assert.ErrorIs(t, err, document.ErrReserved)
}

func TestMoveNode_KeepsDrawersThreeDeep(t *testing.T) {
	s, _ := open(t)
	create(t, s, document.NodeDraft{Name: "a", Type: document.NodeDrawer})
	create(t, s, document.NodeDraft{Parent: "a", Name: "b", Type: document.NodeDrawer})
	two := create(t, s, document.NodeDraft{Name: "x", Type: document.NodeDrawer})
	create(t, s, document.NodeDraft{Parent: "x", Name: "y", Type: document.NodeDrawer})
	_, err := s.MoveNode(t.Context(), "owner", two.ID, document.NodeMove{Parent: "a/b"})
	assert.ErrorIs(t, err, document.ErrDepth)
}

func TestTrashRestoreAndPurge(t *testing.T) {
	s, root := open(t)
	create(t, s, document.NodeDraft{Name: "Box", Type: document.NodeDrawer})
	page := create(t, s, document.NodeDraft{Parent: "Box", Name: "Note"})
	create(t, s, document.NodeDraft{Name: "Note"})

	trashed, err := s.TrashNode(t.Context(), "owner", page.ID)
	require.NoError(t, err)
	assert.Equal(t, ".trash/Note", trashed.Path)
	require.NotNil(t, trashed.TrashedFrom)
	assert.Equal(t, "Box", *trashed.TrashedFrom)
	_, err = s.ChangeNode(t.Context(), "owner", page.ID, document.NodeChange{Body: ptr("x")})
	assert.ErrorIs(t, err, document.ErrReserved, "what is in the trash is restored before it is changed")

	restored, err := s.RestoreNode(t.Context(), "owner", page.ID)
	require.NoError(t, err)
	assert.Equal(t, "Box/Note", restored.Path)
	assert.Nil(t, restored.TrashedFrom)

	top := create(t, s, document.NodeDraft{Name: "Other"})
	_, err = s.TrashNode(t.Context(), "owner", top.ID)
	require.NoError(t, err)
	again, err := s.TrashNode(t.Context(), "owner", page.ID)
	require.NoError(t, err)
	assert.Equal(t, ".trash/Note", again.Path)

	note := create(t, s, document.NodeDraft{Name: "Note (2)"})
	_, err = s.TrashNode(t.Context(), "owner", note.ID)
	require.NoError(t, err)
	assert.Equal(t, ".trash/Note (2)", mustNode(t, s, note.ID).Path)

	require.NoError(t, s.PurgeNode(t.Context(), page.ID))
	_, err = s.Node(t.Context(), page.ID)
	assert.ErrorIs(t, err, document.ErrUnknownNode)
	left, err := filepath.Glob(filepath.Join(root, page.ID+"*"))
	require.NoError(t, err)
	assert.Empty(t, left, "its page, its versions and its file go with it")

	box, err := s.Children(t.Context(), "")
	require.NoError(t, err)
	assert.ErrorIs(t, s.PurgeNode(t.Context(), box[0].ID), document.ErrNotTrashed)
}

func TestRestoreNode_ComesBackAtTheTopWhereItsDrawerIsGone(t *testing.T) {
	s, _ := open(t)
	box := create(t, s, document.NodeDraft{Name: "Box", Type: document.NodeDrawer})
	page := create(t, s, document.NodeDraft{Parent: "Box", Name: "Note"})
	_, err := s.TrashNode(t.Context(), "owner", page.ID)
	require.NoError(t, err)
	_, err = s.TrashNode(t.Context(), "owner", box.ID)
	require.NoError(t, err)
	restored, err := s.RestoreNode(t.Context(), "owner", page.ID)
	require.NoError(t, err)
	assert.Equal(t, "Note", restored.Path)
}

func TestSearch_IsScopedAndSparesTheTrashAndTheMemory(t *testing.T) {
	s, _ := open(t)
	create(t, s, document.NodeDraft{Name: "Work", Type: document.NodeDrawer})
	inWork := create(t, s, document.NodeDraft{Parent: "Work", Name: "Budget", Body: ptr("numbers")})
	top := create(t, s, document.NodeDraft{Name: "Notes", Body: ptr("the BUDGET for next year")})
	gone := create(t, s, document.NodeDraft{Name: "Old budget"})
	_, err := s.TrashNode(t.Context(), "owner", gone.ID)
	require.NoError(t, err)

	all, err := s.Search(t.Context(), "", "budget")
	require.NoError(t, err)
	require.Len(t, all, 2)
	assert.Equal(t, top.ID, all[0].ID, "the latest change first")
	assert.Empty(t, all[0].Body)

	scoped, err := s.Search(t.Context(), "Work", "budget")
	require.NoError(t, err)
	require.Len(t, scoped, 1)
	assert.Equal(t, inWork.ID, scoped[0].ID)

	trash, err := s.Search(t.Context(), ".trash", "budget")
	require.NoError(t, err)
	require.Len(t, trash, 1)
	assert.Equal(t, gone.ID, trash[0].ID)

	_, err = s.Search(t.Context(), "", " ")
	assert.ErrorIs(t, err, document.ErrQuery)
}

func TestPutFile_SealsTheFileUnderItsNodesID(t *testing.T) {
	s, root := open(t)
	f := create(t, s, document.NodeDraft{Name: "report.pdf", Type: document.NodeFile})
	_, _, err := s.File(t.Context(), f.ID)
	assert.ErrorIs(t, err, document.ErrNoFile)

	f, err = s.PutFile(t.Context(), "owner", f.ID, []byte("%PDF"))
	require.NoError(t, err)
	require.NotNil(t, f.File)
	assert.Equal(t, document.FileInfo{MediaType: "application/pdf", Bytes: 4}, *f.File)
	raw, err := os.ReadFile(filepath.Join(root, f.ID+".file.cw"))
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "%PDF", "the file's bytes are sealed")

	_, got, err := s.File(t.Context(), f.ID)
	require.NoError(t, err)
	assert.Equal(t, "%PDF", string(got))

	page := create(t, s, document.NodeDraft{Name: "p"})
	_, err = s.PutFile(t.Context(), "owner", page.ID, []byte("x"))
	assert.ErrorIs(t, err, document.ErrNotFile)
}

func TestTree_ListsWhatIsOutsideTheTrashAndTheMemory(t *testing.T) {
	s, _ := open(t)
	create(t, s, document.NodeDraft{Name: "Box", Type: document.NodeDrawer})
	create(t, s, document.NodeDraft{Parent: "Box", Name: "In", Body: ptr("text")})
	gone := create(t, s, document.NodeDraft{Name: "Gone"})
	_, err := s.TrashNode(t.Context(), "owner", gone.ID)
	require.NoError(t, err)

	tree, err := s.Tree(t.Context())
	require.NoError(t, err)
	paths := []string{}
	for _, n := range tree {
		assert.Empty(t, n.Body)
		paths = append(paths, n.Path)
	}
	assert.Equal(t, []string{"Box", "Box/In"}, paths)
}

func TestPins_KeepEachSpacesPinsInOrder(t *testing.T) {
	p := disk.OpenPins(disk.PinsPath(filepath.Join(t.TempDir(), "hub.db")))
	none, err := p.Pinned(t.Context(), "")
	require.NoError(t, err)
	assert.Empty(t, none)

	require.NoError(t, p.Pin(t.Context(), "", "a"))
	require.NoError(t, p.Pin(t.Context(), "", "b"))
	require.NoError(t, p.Pin(t.Context(), "", "a"))
	require.NoError(t, p.Pin(t.Context(), "org-1", "c"))
	mine, err := p.Pinned(t.Context(), "")
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, mine)

	require.NoError(t, p.Unpin(t.Context(), "", "a"))
	mine, err = p.Pinned(t.Context(), "")
	require.NoError(t, err)
	assert.Equal(t, []string{"b"}, mine)
	org, err := p.Pinned(t.Context(), "org-1")
	require.NoError(t, err)
	assert.Equal(t, []string{"c"}, org)
}

func TestSealing_NoFileOfTheCoworkHoldsAWordThePersonWrote(t *testing.T) {
	s, root := open(t)
	create(t, s, document.NodeDraft{Name: "Zebra projects", Type: document.NodeDrawer, Drawer: &document.Drawer{
		Fields: []document.Field{
			{Name: "Quokka field", Kind: document.FieldSelect, Options: []string{"wombat option"}},
			{Name: "Platypus note", Kind: document.FieldText},
		},
		Template: "narwhal template", View: document.ViewList, DefaultType: document.NodePage,
	}})
	target := create(t, s, document.NodeDraft{Parent: "Zebra projects", Name: "Target page"})
	n := create(t, s, document.NodeDraft{
		Parent: "Zebra projects", Name: "Ibex title", Body: ptr("capybara body, linking " + document.LinkTarget(target.ID)),
		Properties: document.Properties{"Quokka field": "wombat option", "Platypus note": "axolotl value"},
	})
	_, err := s.ChangeNode(t.Context(), "owner", n.ID, document.NodeChange{Body: ptr("okapi body, second version")})
	require.NoError(t, err)
	room := create(t, s, document.NodeDraft{Name: "Lemur room", Type: document.NodeChatRoom})
	_, err = s.PostRoomMessage(t.Context(), room.ID, "owner", "meerkat message")
	require.NoError(t, err)
	file := create(t, s, document.NodeDraft{Name: "tapir.txt", Type: document.NodeFile})
	_, err = s.PutFile(t.Context(), "owner", file.ID, []byte("pangolin file bytes"))
	require.NoError(t, err)
	require.NoError(t, s.Shares().Keep(t.Context(), n.ID, document.ShareState{Version: 1, Name: "gecko name", Body: "heron shared body"}))

	words := []string{
		"Zebra", "Quokka", "wombat", "Platypus", "narwhal", "Target", "Ibex", "capybara", "axolotl", "okapi", "Lemur",
		"meerkat", "tapir", "pangolin", "gecko", "heron",
	}
	for _, w := range words {
		for _, dir := range []string{root, filepath.Dir(root)} {
			assert.Empty(t, plaintextIn(t, dir, w), "a file holds %q", w)
		}
	}
	entries, err := os.ReadDir(root)
	require.NoError(t, err)
	for _, e := range entries {
		assert.Regexp(t, `^[0-9a-f-]{36}(\.(v\d+|file|log))?\.cw$|^shares\.blob\.cw$`, e.Name(), "a file is named by an ID alone")
	}
}

// plaintextIn lists the files in dir (not below it, but the Cowork's
// folder) whose content holds needle.
func plaintextIn(t *testing.T, dir, needle string) []string {
	t.Helper()
	var found []string
	require.NoError(t, filepath.WalkDir(dir, func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		if filepath.Dir(p) != dir && filepath.Dir(p) != filepath.Join(dir, "cowork") {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if strings.Contains(string(data), needle) {
			found = append(found, p)
		}
		return nil
	}))
	return found
}

func TestSealing_AFileMovedToAnotherPagesNameDoesNotOpen(t *testing.T) {
	s, root := open(t)
	a := create(t, s, document.NodeDraft{Name: "A", Body: ptr("alpha")})
	b := create(t, s, document.NodeDraft{Name: "B", Body: ptr("beta")})
	data, err := os.ReadFile(filepath.Join(root, a.ID+".cw"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(root, b.ID+".cw"), data, 0o600))

	again, err := disk.Open(t.Context(), root, ringOf(t, root), time.Now)
	require.NoError(t, err, "one file that does not open does not stop the Cowork")
	assert.ErrorIs(t, again.Damaged(), page.ErrSealed, "a value moved to another page's file does not open")
	_, err = again.Node(t.Context(), a.ID)
	assert.NoError(t, err, "the page whose file is whole still opens")
	_, err = again.Node(t.Context(), b.ID)
	assert.Error(t, err, "the page whose file was swapped is left out")
}

func TestSealing_AnotherKeyOpensNothing(t *testing.T) {
	s, root := open(t)
	create(t, s, document.NodeDraft{Name: "A", Body: ptr("alpha")})
	other := &pagetest.Keyring{}
	require.NoError(t, other.Set(t.Context(), page.KeyRef, secret.Value(strings.Repeat("ab", 32))))
	_, err := disk.Open(t.Context(), root, other, time.Now)
	assert.ErrorIs(t, err, page.ErrSealed)
}

func ringOf(t *testing.T, root string) *pagetest.Keyring {
	t.Helper()
	ring, ok := rings.Load(root)
	require.True(t, ok)
	return ring.(*pagetest.Keyring)
}
