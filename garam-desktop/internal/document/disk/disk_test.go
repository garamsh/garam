package disk_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
)

func ptr[T any](v T) *T { return &v }

// open opens a Cowork in a new folder, on a clock that moves a second
// at each read.
func open(t *testing.T) (*disk.Store, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "cowork")
	at := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	s, err := disk.Open(root, func() time.Time { at = at.Add(time.Second); return at })
	require.NoError(t, err)
	return s, root
}

func create(t *testing.T, s *disk.Store, d document.NodeDraft) document.Node {
	t.Helper()
	n, err := s.CreateNode(t.Context(), "owner", d)
	require.NoError(t, err)
	return n
}

func TestRoot_IsCoworkBesideTheHubsDatabase(t *testing.T) {
	assert.Equal(t, "/d/garam/desktop/cowork", disk.Root("/d/garam/desktop/hub.db"))
}

func TestOpen_KeepsThePrivateFolderAndTheReservedDrawers(t *testing.T) {
	s, root := open(t)
	info, err := os.Stat(root)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())

	top, err := s.Children(t.Context(), "")
	require.NoError(t, err)
	require.Len(t, top, 2)
	assert.Equal(t, ".memory", top[0].Path)
	assert.Equal(t, document.ReservedMemory, top[0].Reserved)
	assert.Equal(t, document.ReservedTrash, top[1].Reserved)

	again, err := disk.Open(root, time.Now)
	require.NoError(t, err)
	top2, err := again.Children(t.Context(), "")
	require.NoError(t, err)
	assert.Equal(t, top[0].ID, top2[0].ID, "opening again keeps the reserved drawers")
}

func TestCreateNode_WritesAMarkdownFileWithItsPropertiesOnTop(t *testing.T) {
	s, root := open(t)
	drawer := create(t, s, document.NodeDraft{Name: "Meetings", Type: document.NodeDrawer, Drawer: &document.Drawer{
		Fields: []document.Field{{Name: "Date", Kind: document.FieldDate}}, DefaultType: document.NodeTodo, Template: "- [ ] ",
		View: document.ViewTable,
	}})
	page := create(t, s, document.NodeDraft{Parent: "Meetings", Name: "Kickoff", Properties: document.Properties{"Date": "2026-12-14"}})
	assert.Equal(t, "Meetings/Kickoff", page.Path)
	assert.Equal(t, document.NodeTodo, page.Type, "the drawer's default type")
	assert.Equal(t, "- [ ] ", page.Body, "the drawer's template")

	data, err := os.ReadFile(filepath.Join(root, "Meetings", "Kickoff.md"))
	require.NoError(t, err)
	assert.Equal(t, "---\nid: \""+page.ID+"\"\ntype: \"todo\"\nauthor: \"owner\"\neditor: \"owner\"\nversion: 1\n"+
		"created: \"2026-12-13T09:00:04Z\"\nchanged: \"2026-12-13T09:00:04Z\"\nproperties: {\"Date\":\"2026-12-14\"}\n"+
		"todo: {\"accountable\":\"owner\",\"status\":\"planned\",\"runs\":[]}\n---\n- [ ] ",
		string(data))
	info, err := os.Stat(filepath.Join(root, "Meetings"))
	require.NoError(t, err)
	assert.True(t, info.IsDir(), "a drawer's children are in its folder")

	got, err := s.Node(t.Context(), page.ID)
	require.NoError(t, err)
	assert.Equal(t, page, got)

	kids, err := s.Children(t.Context(), "Meetings")
	require.NoError(t, err)
	require.Len(t, kids, 1)
	assert.Empty(t, kids[0].Body, "a list carries no body")
	assert.Equal(t, drawer.ID, mustNode(t, s, drawer.ID).ID)
}

func mustNode(t *testing.T, s *disk.Store, id string) document.Node {
	t.Helper()
	n, err := s.Node(t.Context(), id)
	require.NoError(t, err)
	return n
}

func TestCreateNode_RefusesWhatTheTreeDoesNotHold(t *testing.T) {
	s, root := open(t)
	create(t, s, document.NodeDraft{Name: "a", Type: document.NodeDrawer})
	create(t, s, document.NodeDraft{Parent: "a", Name: "b", Type: document.NodeDrawer})
	create(t, s, document.NodeDraft{Parent: "a/b", Name: "c", Type: document.NodeDrawer})
	create(t, s, document.NodeDraft{Name: "note"})
	require.NoError(t, os.WriteFile(filepath.Join(root, "stray.txt"), []byte("mine"), 0o600))

	tests := []struct {
		name  string
		draft document.NodeDraft
		want  error
	}{
		{"a fourth drawer", document.NodeDraft{Parent: "a/b/c", Name: "d", Type: document.NodeDrawer}, document.ErrDepth},
		{"a taken name", document.NodeDraft{Name: "a", Type: document.NodeDrawer}, document.ErrTaken},
		{"a name whose file another holds", document.NodeDraft{Name: "note.md"}, document.ErrTaken},
		{"a name a stray file holds", document.NodeDraft{Name: "stray.txt"}, document.ErrTaken},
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

func TestMoveNode_RenamesItsFilesAndKeepsItsID(t *testing.T) {
	s, root := open(t)
	create(t, s, document.NodeDraft{Name: "Archive", Type: document.NodeDrawer})
	box := create(t, s, document.NodeDraft{Name: "Box", Type: document.NodeDrawer})
	inner := create(t, s, document.NodeDraft{Parent: "Box", Name: "Inner"})

	moved, err := s.MoveNode(t.Context(), "owner", box.ID, document.NodeMove{Parent: "Archive", Name: "Old box"})
	require.NoError(t, err)
	assert.Equal(t, "Archive/Old box", moved.Path)
	assert.Equal(t, 2, moved.Version)
	assert.FileExists(t, filepath.Join(root, "Archive", "Old box", "Inner.md"))
	assert.NoFileExists(t, filepath.Join(root, "Box.md"))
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
	assert.NoDirExists(t, filepath.Join(root, ".history", page.ID), "its history goes with it")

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

func TestPutFile_KeepsTheFileBesideItsNode(t *testing.T) {
	s, root := open(t)
	f := create(t, s, document.NodeDraft{Name: "report.pdf", Type: document.NodeFile})
	_, _, err := s.File(t.Context(), f.ID)
	assert.ErrorIs(t, err, document.ErrNoFile)

	f, err = s.PutFile(t.Context(), "owner", f.ID, []byte("%PDF"))
	require.NoError(t, err)
	require.NotNil(t, f.File)
	assert.Equal(t, document.FileInfo{MediaType: "application/pdf", Bytes: 4}, *f.File)
	data, err := os.ReadFile(filepath.Join(root, "report.pdf"))
	require.NoError(t, err)
	assert.Equal(t, "%PDF", string(data), "a bot reads the file where it lies")

	_, got, err := s.File(t.Context(), f.ID)
	require.NoError(t, err)
	assert.Equal(t, "%PDF", string(got))

	page := create(t, s, document.NodeDraft{Name: "p"})
	_, err = s.PutFile(t.Context(), "owner", page.ID, []byte("x"))
	assert.ErrorIs(t, err, document.ErrNotFile)
}

func TestNode_FindsANodeMovedOutsideTheStore(t *testing.T) {
	s, root := open(t)
	create(t, s, document.NodeDraft{Name: "Box", Type: document.NodeDrawer})
	page := create(t, s, document.NodeDraft{Name: "Note"})
	require.NoError(t, os.Rename(filepath.Join(root, "Note.md"), filepath.Join(root, "Box", "Note.md")))
	assert.Equal(t, "Box/Note", mustNode(t, s, page.ID).Path)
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
