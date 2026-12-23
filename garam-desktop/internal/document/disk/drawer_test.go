package disk_test

import (
	"path/filepath"
	"testing"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/cowork"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateDrawer_MarksATopPageWithAListFirst(t *testing.T) {
	s, root := open(t)

	d, err := s.CreateDrawer(t.Context(), "owner", "")
	require.NoError(t, err)

	assert.True(t, d.Sheet.Marked())
	assert.Equal(t, cowork.LayoutList, d.Sheet.Views[0].Layout)
	again := reopen(t, root)
	kept, err := again.Page(t.Context(), d.ID)
	require.NoError(t, err)
	assert.True(t, kept.Sheet.Marked())
}

func TestSetPageSheet_KeepsTheDrawerMarkAWriteLeavesOut(t *testing.T) {
	s, _ := open(t)
	d, err := s.CreateDrawer(t.Context(), "owner", "")
	require.NoError(t, err)

	got, err := s.SetPageSheet(t.Context(), "owner", d.ID, cowork.NewSheet(), d.Version)
	require.NoError(t, err)

	assert.True(t, got.Sheet.Marked())
}

func TestSetPageSheet_RefusesToMarkAPageUnderAnother(t *testing.T) {
	s, _ := open(t)
	top := createPage(t, s, "", "", "top")
	child := createPage(t, s, top.ID, "", "child")
	now, err := s.Page(t.Context(), child.ID)
	require.NoError(t, err)

	_, err = s.SetPageSheet(t.Context(), "owner", child.ID, cowork.NewDrawer(), now.Version)

	assert.ErrorIs(t, err, cowork.ErrDrawer)
}

func TestQueryPageView_OrdersByAFactOfEachPage(t *testing.T) {
	s, _ := open(t)
	d, err := s.CreateDrawer(t.Context(), "owner", "")
	require.NoError(t, err)
	b := createPage(t, s, d.ID, "", "b")
	createPage(t, s, d.ID, b.ID, "a")

	rows, err := s.QueryPageView(t.Context(), d.ID, cowork.LayoutList,
		&cowork.SortKey{Property: cowork.PropertyTitle, Direction: cowork.Ascending})
	require.NoError(t, err)

	require.Len(t, rows, 2)
	assert.Equal(t, []string{"a", "b"}, []string{rows[0].Title, rows[1].Title})
}

// What a person does with a drawer holds over a restart and a bot's write
// by path, and its files say neither its title nor what it is.
func TestDrawer_IsStillOneAfterAWriteByPathAndARestartWithNothingInPlaintext(t *testing.T) {
	s, root := open(t)
	d, err := s.CreateDrawer(t.Context(), "owner", "")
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
	for _, word := range []string{"Quokka", "drawer"} {
		for _, dir := range []string{root, filepath.Dir(root)} {
			assert.Empty(t, plaintextIn(t, dir, word), "a file holds %q", word)
		}
	}
}
