package disk_test

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/lib/cowork"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateFolder_MarksAPageWithAListFirst(t *testing.T) {
	s, root := open(t)

	d, err := s.CreateFolder(t.Context(), "owner", "", "")
	require.NoError(t, err)

	assert.True(t, d.Sheet.Marked())
	assert.Equal(t, cowork.LayoutList, d.Sheet.Views[0].Layout)
	again := reopen(t, root)
	kept, err := again.Page(t.Context(), d.ID)
	require.NoError(t, err)
	assert.True(t, kept.Sheet.Marked())
}

func TestSetPageSheet_KeepsTheFolderMarkAWriteLeavesOut(t *testing.T) {
	s, _ := open(t)
	d, err := s.CreateFolder(t.Context(), "owner", "", "")
	require.NoError(t, err)

	got, err := s.SetPageSheet(t.Context(), "owner", d.ID, cowork.NewSheet(), d.Version)
	require.NoError(t, err)

	assert.True(t, got.Sheet.Marked())
}

func TestFolder_StandsUnderAnyPageButNotAFile(t *testing.T) {
	s, _ := open(t)
	top := createPage(t, s, "", "", "top")
	file := create(t, s, document.NodeDraft{Name: "report.pdf", Type: document.NodeFile})

	inner, err := s.CreateFolder(t.Context(), "owner", top.ID, "")
	require.NoError(t, err)
	assert.True(t, inner.Sheet.Marked())
	child := createPage(t, s, inner.ID, "", "child")
	marked, err := mark(t, s, child.ID, true)
	require.NoError(t, err)
	assert.True(t, marked.Sheet.Marked())

	_, err = s.CreateFolder(t.Context(), "owner", file.ID, "")
	assert.ErrorIs(t, err, cowork.ErrFolder)
	_, err = s.MovePage(t.Context(), "owner", inner.ID, file.ID, "")
	assert.ErrorIs(t, err, cowork.ErrFolder)
}

func TestQueryPageView_OrdersByAFactOfEachPage(t *testing.T) {
	s, _ := open(t)
	d, err := s.CreateFolder(t.Context(), "owner", "", "")
	require.NoError(t, err)
	b := createPage(t, s, d.ID, "", "b")
	createPage(t, s, d.ID, b.ID, "a")

	rows, err := s.QueryPageView(t.Context(), d.ID, cowork.LayoutList,
		&cowork.SortKey{Property: cowork.PropertyTitle, Direction: cowork.Ascending})
	require.NoError(t, err)

	require.Len(t, rows, 2)
	assert.Equal(t, []string{"a", "b"}, []string{rows[0].Title, rows[1].Title})
}

// What a person does with a folder holds over a restart and a bot's write
// by path, and its files say neither its title nor what it is.
func TestFolder_IsStillOneAfterAWriteByPathAndARestartWithNothingInPlaintext(t *testing.T) {
	s, root := open(t)
	d, err := s.CreateFolder(t.Context(), "owner", "", "")
	require.NoError(t, err)
	title := "Quokka ledger"
	_, err = s.ChangePage(t.Context(), "owner", d.ID, document.CoworkPageEdit{Title: &title, Version: d.Version})
	require.NoError(t, err)
	n, err := s.PageNode(t.Context(), d.ID)
	require.NoError(t, err)

	body := "written by a bot"
	_, err = s.ChangeNode(t.Context(), "bot", d.ID, document.NodeChange{Body: &body, Version: n.Version})
	require.NoError(t, err)

	kept, err := reopen(t, root).Page(t.Context(), d.ID)
	require.NoError(t, err)
	assert.True(t, kept.Sheet.Marked())
	for _, word := range []string{"Quokka", "drawer", "folder"} {
		for _, dir := range []string{root, filepath.Dir(root)} {
			assert.Empty(t, plaintextIn(t, dir, word), "a file holds %q", word)
		}
	}
}

func nodeType(t *testing.T, s *disk.Store, id string) document.NodeType {
	t.Helper()
	n, err := s.PageNode(t.Context(), id)
	require.NoError(t, err)
	return n.Type
}

func mark(t *testing.T, s *disk.Store, id string, on bool) (document.CoworkPage, error) {
	t.Helper()
	p, err := s.Page(t.Context(), id)
	require.NoError(t, err)
	sheet := p.Sheet
	sheet.SetMark(&on)
	return s.SetPageSheet(t.Context(), "owner", id, sheet, p.Version)
}

func TestSetPageSheet_AFolderTurnedBackIsAPageAgain(t *testing.T) {
	s, _ := open(t)
	p := createPage(t, s, "", "", "Plans")
	require.Equal(t, document.NodePage, nodeType(t, s, p.ID))

	_, err := mark(t, s, p.ID, true)
	require.NoError(t, err)
	require.Equal(t, document.NodeDrawer, nodeType(t, s, p.ID))
	_, err = mark(t, s, p.ID, false)
	require.NoError(t, err)

	assert.Equal(t, document.NodePage, nodeType(t, s, p.ID))
}

func TestSetPageSheet_AToDoStaysOneByItsViewsAndIsNotMarked(t *testing.T) {
	s, _ := open(t)
	p := createPage(t, s, "", "", "Ship it")
	p, err := s.SetPageValues(t.Context(), "owner", p.ID,
		map[string]json.RawMessage{string(cowork.PropertyStatus): json.RawMessage(`"doing"`)})
	require.NoError(t, err)
	createPage(t, s, p.ID, "", "a step")
	require.Equal(t, document.NodeTodo, nodeType(t, s, p.ID))

	sheet := cowork.NewSheet().AddList(nil)
	sheet.Views = []cowork.View{{ID: "list", Name: "list", Layout: cowork.LayoutList}}
	p, err = s.Page(t.Context(), p.ID)
	require.NoError(t, err)
	_, err = s.SetPageSheet(t.Context(), "owner", p.ID, sheet, p.Version)
	require.NoError(t, err)
	assert.Equal(t, document.NodeTodo, nodeType(t, s, p.ID))

	_, err = mark(t, s, p.ID, true)
	assert.ErrorIs(t, err, cowork.ErrFolder)
	assert.Equal(t, document.NodeTodo, nodeType(t, s, p.ID))
}

func TestSetPageSheet_APageInTheTrashIsTurnedNeitherWay(t *testing.T) {
	s, _ := open(t)
	plain := createPage(t, s, "", "", "plain")
	d, err := s.CreateFolder(t.Context(), "owner", "", "")
	require.NoError(t, err)
	require.NoError(t, s.TrashPage(t.Context(), "owner", plain.ID))
	require.NoError(t, s.TrashPage(t.Context(), "owner", d.ID))

	_, err = mark(t, s, plain.ID, true)
	assert.ErrorIs(t, err, cowork.ErrFolder)
	_, err = mark(t, s, d.ID, false)
	assert.ErrorIs(t, err, cowork.ErrFolder)
}

func TestCreateNode_ADrawerWithNoFieldStaysOneAfterItsViewsAreWritten(t *testing.T) {
	s, _ := open(t)
	n := create(t, s, document.NodeDraft{Name: "Box", Type: document.NodeDrawer, Drawer: &document.Drawer{}})
	p, err := s.Page(t.Context(), n.ID)
	require.NoError(t, err)

	_, err = s.SetPageSheet(t.Context(), "owner", n.ID, p.Sheet, p.Version)
	require.NoError(t, err)

	assert.Equal(t, document.NodeDrawer, nodeType(t, s, n.ID))
}

func TestRevertPage_BringsTheFolderMarkBackUnderBothNames(t *testing.T) {
	s, root := open(t)
	d, err := s.CreateFolder(t.Context(), "owner", "", "")
	require.NoError(t, err)
	off, err := mark(t, s, d.ID, false)
	require.NoError(t, err)
	require.False(t, off.Sheet.Marked())

	_, err = s.RevertPage(t.Context(), "owner", d.ID, d.Version, false)
	require.NoError(t, err)

	kept, err := reopen(t, root).Page(t.Context(), d.ID)
	require.NoError(t, err)
	require.True(t, kept.Sheet.Marked())
	b, err := json.Marshal(kept.Sheet)
	require.NoError(t, err)
	assert.Contains(t, string(b), `"folder":true,"drawer":true`)
}
