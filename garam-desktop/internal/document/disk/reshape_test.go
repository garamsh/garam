package disk_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
)

// kv is one line of an earlier release's node file head.
type kv struct {
	key string
	val any
}

// legacy writes a node file of the earlier release (ADR-0290): the head
// between "---" lines, one "key: value" a line with the value in JSON,
// then the body. A folder is made for the file's drawers.
func legacy(t *testing.T, root, path, id, nodeType, body string, more ...kv) {
	t.Helper()
	lines := []kv{{"id", id}, {"type", nodeType}, {"author", "owner"}, {"editor", "owner"}, {"version", 1},
		{"created", "2026-12-01T09:00:00Z"}, {"changed", "2026-12-01T09:00:00Z"}}
	lines = append(lines, more...)
	var b strings.Builder
	b.WriteString("---\n")
	for _, l := range lines {
		v, err := json.Marshal(l.val)
		require.NoError(t, err)
		b.WriteString(l.key + ": " + string(v) + "\n")
	}
	b.WriteString("---\n" + body)
	file := filepath.Join(root, filepath.FromSlash(path)+".md")
	require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o700))
	require.NoError(t, os.WriteFile(file, []byte(b.String()), 0o600))
}

// legacyDrawer writes a drawer and its folder.
func legacyDrawer(t *testing.T, root, path, id string, d document.Drawer, more ...kv) {
	t.Helper()
	legacy(t, root, path, id, "drawer", "", append([]kv{{"properties", map[string]any{}}, {"drawer", d}}, more...)...)
	require.NoError(t, os.MkdirAll(filepath.Join(root, filepath.FromSlash(path)), 0o700))
}

// legacyVersion writes version v of the node id into its history.
func legacyVersion(t *testing.T, root, id string, v int, kind, path, body string) {
	t.Helper()
	dir := filepath.Join(root, ".history", id)
	require.NoError(t, os.MkdirAll(dir, 0o700))
	text := "---\nid: \"" + id + "\"\ntype: \"page\"\neditor: \"owner\"\nversion: " + string(rune('0'+v)) + "\nkind: \"" + kind +
		"\"\npath: \"" + path + "\"\nat: \"2026-12-01T09:0" + string(rune('0'+v)) + ":00Z\"\nproperties: {}\n---\n" + body
	require.NoError(t, os.WriteFile(filepath.Join(dir, string(rune('0'+v))+".md"), []byte(text), 0o600))
}

// openLegacy opens the Cowork at root, which holds an earlier release's
// tree, with a keychain that answers.
func openLegacy(t *testing.T, root string) (*disk.Store, *pagetest.Keyring) {
	t.Helper()
	ring := &pagetest.Keyring{}
	s, err := disk.Open(t.Context(), root, ring, func() time.Time { return time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC) })
	require.NoError(t, err)
	require.NoError(t, s.Locked())
	return s, ring
}

func newRoot(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "cowork")
	require.NoError(t, os.MkdirAll(root, 0o700))
	return root
}

// plaintextLeft lists the files under dir that hold needle.
func plaintextLeft(t *testing.T, dir, needle string) []string {
	t.Helper()
	var found []string
	require.NoError(t, filepath.WalkDir(dir, func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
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

func TestReshape_APlainPageKeepsItsIDBodyAuthorAndTimes(t *testing.T) {
	root := newRoot(t)
	legacy(t, root, "Plan", "11111111-1111-4111-8111-111111111111", "page", "the secret plan\n",
		kv{"properties", map[string]any{}}, kv{"version", 4})
	s, _ := openLegacy(t, root)

	n, err := s.Node(t.Context(), "11111111-1111-4111-8111-111111111111")
	require.NoError(t, err)
	assert.Equal(t, "Plan", n.Path)
	assert.Equal(t, document.NodePage, n.Type)
	assert.Equal(t, "the secret plan\n", n.Body)
	assert.Equal(t, "owner", n.Author)
	assert.Equal(t, 4, n.Version)
	assert.Equal(t, time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC), n.CreatedAt)
	assert.NoFileExists(t, filepath.Join(root, "Plan.md"), "the plaintext file goes once it is sealed")
	assert.Empty(t, plaintextLeft(t, root, "secret plan"))
	assert.Empty(t, plaintextLeft(t, root, "Plan"), "not even its title")
}

func TestReshape_ADrawerBecomesAPageWhoseSheetIsItsFieldsAndChildrenKeepEveryValue(t *testing.T) {
	root := newRoot(t)
	legacyDrawer(t, root, "Projects", "22222222-2222-4222-8222-222222222222", document.Drawer{
		Fields: []document.Field{
			{Name: "Note", Kind: document.FieldText}, {Name: "Cost", Kind: document.FieldNumber},
			{Name: "Day", Kind: document.FieldDate}, {Name: "Lead", Kind: document.FieldPerson},
			{Name: "Stage", Kind: document.FieldSelect, Options: []string{"idea", "build"}},
			{Name: "Done", Kind: document.FieldCheckbox},
		},
		DefaultType: document.NodeTodo, Template: "- [ ] ", View: document.ViewBoard,
	})
	legacy(t, root, "Projects/Alpha", "33333333-3333-4333-8333-333333333333", "page", "",
		kv{"properties", map[string]any{
			"Note": "first", "Cost": 12.5, "Day": "2026-12-14", "Lead": "owner", "Stage": "build", "Done": true,
		}})
	s, _ := openLegacy(t, root)

	drawer, err := s.Node(t.Context(), "22222222-2222-4222-8222-222222222222")
	require.NoError(t, err)
	assert.Equal(t, document.NodeDrawer, drawer.Type)
	assert.Equal(t, document.ViewBoard, drawer.Drawer.View)
	assert.Equal(t, document.NodeTodo, drawer.Drawer.DefaultType)
	assert.Equal(t, "- [ ] ", drawer.Drawer.Template)
	assert.Equal(t, []document.Field{
		{Name: "Note", Kind: document.FieldText}, {Name: "Cost", Kind: document.FieldNumber},
		{Name: "Day", Kind: document.FieldDate}, {Name: "Lead", Kind: document.FieldPerson},
		{Name: "Stage", Kind: document.FieldSelect, Options: []string{"idea", "build"}},
		{Name: "Done", Kind: document.FieldCheckbox},
	}, drawer.Drawer.Fields)

	child, err := s.Node(t.Context(), "33333333-3333-4333-8333-333333333333")
	require.NoError(t, err)
	assert.Equal(t, "Projects/Alpha", child.Path)
	assert.Equal(t, document.Properties{
		"Note": "first", "Cost": 12.5, "Day": "2026-12-14", "Lead": "owner", "Stage": "build", "Done": true,
	}, child.Properties, "each value is read back by its field's name")
	assert.Empty(t, plaintextLeft(t, root, "first"))
}

func TestReshape_AValueNoFieldHoldsAndAKeyOfTheHeadNoFieldHoldsAreKept(t *testing.T) {
	root := newRoot(t)
	legacyDrawer(t, root, "Box", "44444444-4444-4444-8444-444444444444", document.Drawer{
		Fields: []document.Field{{Name: "Note", Kind: document.FieldText}}, DefaultType: document.NodePage, View: document.ViewList,
	})
	legacy(t, root, "Box/Odd", "55555555-5555-4555-8555-555555555555", "page", "",
		kv{"properties", map[string]any{"Note": "ok", "Gone": "a field the drawer lost", "Bad": map[string]any{"x": 1}}},
		kv{"colour", "red"})
	legacy(t, root, "Loose", "66666666-6666-4666-8666-666666666666", "page", "",
		kv{"properties", map[string]any{"Stray": 7}})
	s, ring := openLegacy(t, root)

	odd, err := s.Node(t.Context(), "55555555-5555-4555-8555-555555555555")
	require.NoError(t, err)
	assert.Equal(t, document.Properties{"Note": "ok"}, odd.Properties)

	vault, err := page.Open(t.Context(), root, ring)
	require.NoError(t, err)
	kept, err := vault.Get("55555555-5555-4555-8555-555555555555")
	require.NoError(t, err)
	assert.JSONEq(t, `"a field the drawer lost"`, string(kept.Extra["value:Gone"]))
	assert.JSONEq(t, `{"x":1}`, string(kept.Extra["value:Bad"]))
	assert.JSONEq(t, `"red"`, string(kept.Extra["head:colour"]))
	loose, err := vault.Get("66666666-6666-4666-8666-666666666666")
	require.NoError(t, err)
	assert.JSONEq(t, `7`, string(loose.Extra["value:Stray"]), "a value at the top, which has no fields, is kept too")
}

func TestReshape_AScheduleAndATodoBecomeBuiltInValuesAndTheTodosRunsStay(t *testing.T) {
	root := newRoot(t)
	legacy(t, root, "Standup", "77777777-7777-4777-8777-777777777777", "chat_room", "", kv{"properties", map[string]any{}})
	legacy(t, root, "Weekly", "88888888-8888-4888-8888-888888888888", "schedule", "agenda\n",
		kv{"properties", map[string]any{}},
		kv{"schedule", document.Schedule{
			Start: time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC), End: ptr(time.Date(2026, 12, 23, 11, 0, 0, 0, time.UTC)),
			Attendees: []string{"owner", "loa"}, Room: "77777777-7777-4777-8777-777777777777",
		}})
	legacy(t, root, "Ship it", "99999999-9999-4999-8999-999999999999", "todo", "",
		kv{"properties", map[string]any{}},
		kv{"todo", document.Todo{
			Assignee: "loa", Accountable: "owner", Status: document.TodoDoing, Due: "2026-12-30",
			Runs: []document.TodoRun{{Bot: "loa", At: time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC), Outcome: document.RunDone, Note: "shipped"}},
		}})
	s, _ := openLegacy(t, root)

	sc, err := s.Node(t.Context(), "88888888-8888-4888-8888-888888888888")
	require.NoError(t, err)
	assert.Equal(t, document.NodeSchedule, sc.Type)
	assert.Equal(t, &document.Schedule{
		Start: time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC), End: ptr(time.Date(2026, 12, 23, 11, 0, 0, 0, time.UTC)),
		Attendees: []string{"owner", "loa"}, Room: "77777777-7777-4777-8777-777777777777",
	}, sc.Schedule)

	td, err := s.Node(t.Context(), "99999999-9999-4999-8999-999999999999")
	require.NoError(t, err)
	assert.Equal(t, document.NodeTodo, td.Type)
	assert.Equal(t, &document.Todo{
		Assignee: "loa", Accountable: "owner", Status: document.TodoDoing, Due: "2026-12-30",
		Runs: []document.TodoRun{{Bot: "loa", At: time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC), Outcome: document.RunDone, Note: "shipped"}},
	}, td.Todo)
}

func TestReshape_AChatRoomKeepsItsLogAndAFileNodeKeepsItsFile(t *testing.T) {
	root := newRoot(t)
	legacy(t, root, "Ops", "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "chat_room", "", kv{"properties", map[string]any{}})
	log := `{"kind":"members","members":["owner","mira"],"at":"2026-12-01T09:00:00Z"}` + "\n" +
		`{"kind":"message","id":"m1","sender":"mira","body":"rollback at noon","at":"2026-12-01T09:01:00Z"}` + "\n"
	require.NoError(t, os.WriteFile(filepath.Join(root, "Ops"), []byte(log), 0o600))
	legacy(t, root, "report.pdf", "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", "file", "",
		kv{"properties", map[string]any{}}, kv{"file", document.FileInfo{MediaType: "application/pdf", Bytes: 4}})
	require.NoError(t, os.WriteFile(filepath.Join(root, "report.pdf"), []byte("%PDF"), 0o600))
	s, _ := openLegacy(t, root)

	room, err := s.Room(t.Context(), "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	require.NoError(t, err)
	assert.Equal(t, []document.RoomMember{{ID: "owner"}, {ID: "mira"}}, room.Members)
	msgs, err := s.RoomMessages(t.Context(), "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "")
	require.NoError(t, err)
	require.Len(t, msgs.Messages, 1)
	assert.Equal(t, "rollback at noon", msgs.Messages[0].Body)

	f, data, err := s.File(t.Context(), "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb")
	require.NoError(t, err)
	assert.Equal(t, "%PDF", string(data))
	assert.Equal(t, document.FileInfo{MediaType: "application/pdf", Bytes: 4}, *f.File)
	assert.NoFileExists(t, filepath.Join(root, "report.pdf"))
	assert.NoFileExists(t, filepath.Join(root, "Ops"))
	assert.Empty(t, plaintextLeft(t, root, "rollback"))
}

func TestReshape_ACanvasKeepsItsContent(t *testing.T) {
	root := newRoot(t)
	legacy(t, root, "Board", "cccccccc-cccc-4ccc-8ccc-cccccccccccc", "canvas", `{"shapes":[{"t":"note"}]}`,
		kv{"properties", map[string]any{}})
	s, _ := openLegacy(t, root)
	n, err := s.Node(t.Context(), "cccccccc-cccc-4ccc-8ccc-cccccccccccc")
	require.NoError(t, err)
	assert.Equal(t, document.NodeCanvas, n.Type)
	assert.Equal(t, `{"shapes":[{"t":"note"}]}`, n.Body)
}

func TestReshape_ANodeInTheTrashReturnsToTheDrawerItLeftAndWhatItHeldGoesWithIt(t *testing.T) {
	root := newRoot(t)
	legacyDrawer(t, root, ".trash", "dddddddd-dddd-4ddd-8ddd-dddddddddddd", document.DefaultDrawer())
	legacyDrawer(t, root, ".memory", "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee", document.DefaultDrawer())
	legacyDrawer(t, root, "Box", "f0f0f0f0-f0f0-40f0-80f0-f0f0f0f0f0f0", document.DefaultDrawer())
	legacy(t, root, ".trash/Note", "f1f1f1f1-f1f1-41f1-81f1-f1f1f1f1f1f1", "page", "left behind",
		kv{"properties", map[string]any{}}, kv{"trashedFrom", "Box"})
	legacyDrawer(t, root, ".trash/Old", "f2f2f2f2-f2f2-42f2-82f2-f2f2f2f2f2f2", document.DefaultDrawer(), kv{"trashedFrom", ""})
	legacy(t, root, ".trash/Old/Inside", "f3f3f3f3-f3f3-43f3-83f3-f3f3f3f3f3f3", "page", "", kv{"properties", map[string]any{}})
	s, _ := openLegacy(t, root)

	note, err := s.Node(t.Context(), "f1f1f1f1-f1f1-41f1-81f1-f1f1f1f1f1f1")
	require.NoError(t, err)
	assert.Equal(t, ".trash/Note", note.Path)
	require.NotNil(t, note.TrashedFrom)
	assert.Equal(t, "Box", *note.TrashedFrom)
	inside, err := s.Node(t.Context(), "f3f3f3f3-f3f3-43f3-83f3-f3f3f3f3f3f3")
	require.NoError(t, err)
	assert.Equal(t, ".trash/Old/Inside", inside.Path)

	restored, err := s.RestoreNode(t.Context(), "owner", note.ID)
	require.NoError(t, err)
	assert.Equal(t, "Box/Note", restored.Path)
	top, err := s.Children(t.Context(), "")
	require.NoError(t, err)
	var reserved []document.Reserved
	for _, n := range top {
		reserved = append(reserved, n.Reserved)
	}
	assert.ElementsMatch(t, []document.Reserved{document.ReservedMemory, document.ReservedTrash, ""}, reserved,
		"the reserved drawers keep their IDs and make no second pair")
}

func TestReshape_EveryVersionOfANodeIsKept(t *testing.T) {
	root := newRoot(t)
	id := "12121212-1212-4121-8121-121212121212"
	legacy(t, root, "Plan", id, "page", "third", kv{"properties", map[string]any{}}, kv{"version", 3})
	legacyVersion(t, root, id, 1, "create", "Plan", "first")
	legacyVersion(t, root, id, 2, "edit", "Plan", "second")
	legacyVersion(t, root, id, 3, "edit", "Plan", "third")
	s, _ := openLegacy(t, root)

	versions, err := s.Versions(t.Context(), id)
	require.NoError(t, err)
	require.Len(t, versions, 3)
	assert.Equal(t, "create", versions[0].Kind)
	v2, err := s.Version(t.Context(), id, 2)
	require.NoError(t, err)
	assert.Equal(t, "second", v2.Body)
	assert.NoDirExists(t, filepath.Join(root, ".history"))
	assert.Empty(t, plaintextLeft(t, root, "second"))
}

func TestReshape_ABotsMemoryKeepsItsDrawerAndItsNodes(t *testing.T) {
	root := newRoot(t)
	legacyDrawer(t, root, ".memory", "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee", document.DefaultDrawer())
	legacyDrawer(t, root, ".trash", "dddddddd-dddd-4ddd-8ddd-dddddddddddd", document.DefaultDrawer())
	legacyDrawer(t, root, ".memory/loa", "13131313-1313-4131-8131-131313131313", document.DefaultDrawer())
	legacy(t, root, ".memory/loa/Habit", "14141414-1414-4141-8141-141414141414", "page", "prefers short answers",
		kv{"properties", map[string]any{}})
	s, _ := openLegacy(t, root)

	got, err := s.Memory(t.Context(), "loa", "", "")
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, ".memory/loa/Habit", got[0].Path)
	n, err := s.MemoryNode(t.Context(), "loa", got[0].ID)
	require.NoError(t, err)
	assert.Equal(t, "prefers short answers", n.Body)
}

func TestReshape_TheSharedPagesFileIsSealedToo(t *testing.T) {
	root := newRoot(t)
	legacy(t, root, "Plan", "15151515-1515-4151-8151-151515151515", "page", "", kv{"properties", map[string]any{}})
	shares := filepath.Join(filepath.Dir(root), "cowork-shares.json")
	require.NoError(t, os.WriteFile(shares, []byte(`{"15151515-1515-4151-8151-151515151515":{"version":2,"name":"Quarterly plan","body":"shared words"}}`), 0o600))
	s, _ := openLegacy(t, root)

	got, err := s.Shares().Shared(t.Context())
	require.NoError(t, err)
	assert.Equal(t, document.ShareState{Version: 2, Name: "Quarterly plan", Body: "shared words"}, got["15151515-1515-4151-8151-151515151515"])
	assert.NoFileExists(t, shares)
	assert.Empty(t, plaintextLeft(t, filepath.Dir(root), "shared words"))
}

func TestReshape_ALeftoverMarkdownFileOfTheirsIsNotTouchedAndASecondOpenChangesNothing(t *testing.T) {
	root := newRoot(t)
	legacy(t, root, "Plan", "16161616-1616-4161-8161-161616161616", "page", "x", kv{"properties", map[string]any{}})
	require.NoError(t, os.WriteFile(filepath.Join(root, "README.md"), []byte("# my own notes"), 0o600))
	s, ring := openLegacy(t, root)
	assert.FileExists(t, filepath.Join(root, "README.md"), "a markdown file that is no node file stays as it is")

	before, err := s.Tree(t.Context())
	require.NoError(t, err)
	again, err := disk.Open(t.Context(), root, ring, time.Now)
	require.NoError(t, err)
	after, err := again.Tree(t.Context())
	require.NoError(t, err)
	assert.Equal(t, before, after)
}

func TestReshape_ASecondNodeWithTheSameIDIsGivenAnIDOfItsOwnAndNotDropped(t *testing.T) {
	root := newRoot(t)
	legacy(t, root, "Same", "17171717-1717-4171-8171-171717171717", "page", "one", kv{"properties", map[string]any{}})
	// A copy of the file by hand, left under another name with the same ID.
	legacy(t, root, "Same copy", "17171717-1717-4171-8171-171717171717", "page", "two", kv{"properties", map[string]any{}})
	ring := &pagetest.Keyring{}
	first, err := disk.Open(t.Context(), root, ring, time.Now)
	require.NoError(t, err)
	top, err := first.Children(t.Context(), "")
	require.NoError(t, err)
	var names []string
	for _, n := range top {
		if n.Reserved == "" {
			names = append(names, n.Name)
		}
	}
	assert.ElementsMatch(t, []string{"Same", "Same copy"}, names, "a second node with the same ID is given an ID of its own and not dropped")
}

func TestOpen_WithNoKeychainTheOldTreeIsLeftAloneUntilTheCoworkIsUnlocked(t *testing.T) {
	root := newRoot(t)
	const id = "18181818-1818-4181-8181-181818181818"
	legacy(t, root, "Plan", id, "page", "kept on disk", kv{"properties", map[string]any{}})
	ring := &pagetest.Keyring{Down: true}
	s, err := disk.Open(t.Context(), root, ring, time.Now)
	require.NoError(t, err)
	assert.ErrorIs(t, s.Locked(), page.ErrLocked)

	_, err = s.Node(t.Context(), id)
	assert.ErrorIs(t, err, page.ErrLocked, "it is not answered as a node that is not there")
	_, err = s.CreateNode(t.Context(), "owner", document.NodeDraft{Name: "Today", Body: ptr("refused")})
	assert.ErrorIs(t, err, page.ErrLocked)
	assert.ErrorIs(t, s.Unlock(t.Context()), page.ErrLocked)

	assert.FileExists(t, filepath.Join(root, "Plan.md"), "nothing was sealed or removed")
	entries, err := os.ReadDir(root)
	require.NoError(t, err)
	for _, e := range entries {
		assert.NotContains(t, e.Name(), ".cw")
	}

	ring.Down = false
	require.NoError(t, s.Unlock(t.Context()))
	n, err := s.Node(t.Context(), id)
	require.NoError(t, err)
	assert.Equal(t, "kept on disk", n.Body)
	assert.NoFileExists(t, filepath.Join(root, "Plan.md"), "the old tree is reshaped once the key is had")
}

func TestOpen_WhereTheKeychainHoldsNoKeyOfFilesThatExistNoNewKeyIsMadeOverThem(t *testing.T) {
	root := newRoot(t)
	first, err := disk.Open(t.Context(), root, &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	_, err = first.CreateNode(t.Context(), "owner", document.NodeDraft{Name: "Mine"})
	require.NoError(t, err)

	lost, err := disk.Open(t.Context(), root, &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	assert.ErrorIs(t, lost.Locked(), page.ErrKeyLost)
	files, err := filepath.Glob(filepath.Join(root, "*.cw"))
	require.NoError(t, err)
	assert.NotEmpty(t, files, "the sealed files are left where they are")
}
