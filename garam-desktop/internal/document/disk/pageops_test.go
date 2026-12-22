package disk_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/lib/cowork"
)

func createPage(t *testing.T, s *disk.Store, parent, after, title string) document.CoworkPage {
	t.Helper()
	p, err := s.CreatePage(t.Context(), "owner", parent, after)
	require.NoError(t, err)
	if title != "" {
		p, err = s.ChangePage(t.Context(), "owner", p.ID, document.CoworkPageEdit{Title: &title, Version: p.Version})
		require.NoError(t, err)
	}
	return p
}

// titles are the titles under parent, in order.
func titles(t *testing.T, s *disk.Store, parent string) []string {
	t.Helper()
	pages, err := s.Pages(t.Context(), false)
	require.NoError(t, err)
	out := []string{}
	for _, p := range pages {
		if p.Parent == parent {
			out = append(out, p.Title)
		}
	}
	return out
}

func TestChangePage_RefusesAVersionThatIsNotTheLatest(t *testing.T) {
	s, _ := open(t)
	p := createPage(t, s, "", "", "")

	_, err := s.ChangePage(t.Context(), "owner", p.ID, document.CoworkPageEdit{Body: ptr("one"), Version: p.Version})
	require.NoError(t, err)
	_, err = s.ChangePage(t.Context(), "owner", p.ID, document.CoworkPageEdit{Body: ptr("two"), Version: p.Version})

	assert.ErrorIs(t, err, document.ErrStalePage)
	now, err := s.Page(t.Context(), p.ID)
	require.NoError(t, err)
	assert.Equal(t, "one", *now.Body)
}

func TestMovePage_OrdersSiblingsAndRefusesItself(t *testing.T) {
	s, root := open(t)
	a := createPage(t, s, "", "", "a")
	b := createPage(t, s, "", a.ID, "b")
	c := createPage(t, s, "", b.ID, "c")
	require.Equal(t, []string{"a", "b", "c"}, titles(t, s, ""))

	_, err := s.MovePage(t.Context(), "owner", c.ID, "", "")
	require.NoError(t, err)
	_, err = s.MovePage(t.Context(), "owner", b.ID, a.ID, "")
	require.NoError(t, err)

	assert.Equal(t, []string{"c", "a"}, titles(t, reopen(t, root), ""))
	assert.Equal(t, []string{"b"}, titles(t, s, a.ID))
	_, err = s.MovePage(t.Context(), "owner", a.ID, b.ID, "")
	assert.ErrorIs(t, err, document.ErrIntoItself)
}

func TestTrashPage_IsRestoredOrPurgedWithWhatItHolds(t *testing.T) {
	s, _ := open(t)
	a := createPage(t, s, "", "", "a")
	b := createPage(t, s, a.ID, "", "b")

	assert.ErrorIs(t, s.PurgePage(t.Context(), a.ID), document.ErrNotTrashed)
	require.NoError(t, s.TrashPage(t.Context(), "owner", a.ID))
	trashed, err := s.Pages(t.Context(), true)
	require.NoError(t, err)
	require.Len(t, trashed, 1)
	require.NoError(t, s.RestorePage(t.Context(), "owner", a.ID))
	assert.Equal(t, []string{"a"}, titles(t, s, ""))

	require.NoError(t, s.TrashPage(t.Context(), "owner", a.ID))
	require.NoError(t, s.PurgePage(t.Context(), a.ID))

	_, err = s.Page(t.Context(), b.ID)
	assert.ErrorIs(t, err, document.ErrUnknownNode)
}

func TestPages_LeavesOutWhatIsUnderAPageInTheTrash(t *testing.T) {
	s, _ := open(t)
	a := createPage(t, s, "", "", "a")
	b := createPage(t, s, a.ID, "", "b")
	createPage(t, s, b.ID, "", "c")

	require.NoError(t, s.TrashPage(t.Context(), "owner", a.ID))

	kept, err := s.Pages(t.Context(), false)
	require.NoError(t, err)
	assert.Empty(t, kept)
	require.NoError(t, s.RestorePage(t.Context(), "owner", a.ID))
	assert.Equal(t, []string{"b"}, titles(t, s, a.ID))
}

func TestSetPageValues_ChecksAgainstTheParentsProperties(t *testing.T) {
	s, _ := open(t)
	parent := createPage(t, s, "", "", "plans")
	sheet := cowork.NewSheet()
	sheet.Properties = []cowork.Definition{{Name: "Count", Kind: cowork.KindNumber}}
	parent, err := s.SetPageSheet(t.Context(), "owner", parent.ID, sheet, parent.Version)
	require.NoError(t, err)
	id := string(parent.Sheet.Properties[0].ID)
	require.NotEmpty(t, id, "a property sent without an ID is given one")
	child := createPage(t, s, parent.ID, "", "q1")

	_, err = s.SetPageValues(t.Context(), "owner", child.ID, map[string]json.RawMessage{id: json.RawMessage(`"four"`)})
	assert.Error(t, err)
	child, err = s.SetPageValues(t.Context(), "owner", child.ID, map[string]json.RawMessage{id: json.RawMessage(`4`)})
	require.NoError(t, err)
	assert.JSONEq(t, `4`, string(child.Properties[id]))

	child, err = s.SetPageValues(t.Context(), "owner", child.ID, map[string]json.RawMessage{id: json.RawMessage(`null`)})
	require.NoError(t, err)
	assert.NotContains(t, child.Properties, id)
}

func TestRevertPage_BringsBackANamedVersionAsANewOne(t *testing.T) {
	s, _ := open(t)
	p := createPage(t, s, "", "", "")
	first, err := s.ChangePage(t.Context(), "owner", p.ID, document.CoworkPageEdit{Body: ptr("first"), Version: p.Version})
	require.NoError(t, err)
	_, err = s.ChangePage(t.Context(), "owner", p.ID, document.CoworkPageEdit{Body: ptr("second"), Version: first.Version})
	require.NoError(t, err)
	require.NoError(t, s.NamePageVersion(t.Context(), p.ID, first.Version, "draft"))

	back, err := s.RevertPage(t.Context(), "owner", p.ID, first.Version, false)

	require.NoError(t, err)
	assert.Equal(t, "first", *back.Body)
	versions, err := s.PageVersions(t.Context(), p.ID)
	require.NoError(t, err)
	require.Len(t, versions, back.Version)
	assert.Equal(t, "draft", versions[first.Version-1].Name)
	assert.ErrorIs(t, s.NamePageVersion(t.Context(), p.ID, 99, "x"), document.ErrUnknownVersion)
}

func TestTakeBackPage_LeavesWhatAnotherChangedLater(t *testing.T) {
	s, _ := open(t)
	p := createPage(t, s, "", "", "mine")
	since := p.Version
	p, err := s.ChangePage(t.Context(), "bot", p.ID, document.CoworkPageEdit{Title: ptr("theirs"), Body: ptr("bot text"), Version: p.Version})
	require.NoError(t, err)
	_, err = s.ChangePage(t.Context(), "owner", p.ID, document.CoworkPageEdit{Title: ptr("kept"), Version: p.Version})
	require.NoError(t, err)

	back, err := s.TakeBackPage(t.Context(), "owner", p.ID, "bot", since)

	require.NoError(t, err)
	assert.Equal(t, "kept", back.Title)
	assert.Empty(t, back.Body)
}

// A screen reads an answer with no body as one that does not say, so a
// page answered whole says its empty body.
func TestCoworkPage_AnsweredWholeSaysAnEmptyBody(t *testing.T) {
	s, _ := open(t)
	p := createPage(t, s, "", "", "a")
	first := p.Version
	p, err := s.ChangePage(t.Context(), "owner", p.ID, document.CoworkPageEdit{Body: ptr("written"), Version: p.Version})
	require.NoError(t, err)

	reverted, err := s.RevertPage(t.Context(), "owner", p.ID, first, false)
	require.NoError(t, err)
	valued, err := s.SetPageValues(t.Context(), "owner", p.ID, map[string]json.RawMessage{"assignee": json.RawMessage(`"owner"`)})
	require.NoError(t, err)
	listed, err := s.Pages(t.Context(), false)
	require.NoError(t, err)
	versions, err := s.PageVersions(t.Context(), p.ID)
	require.NoError(t, err)

	for _, whole := range []any{reverted, valued, versions[0]} {
		data, err := json.Marshal(whole)
		require.NoError(t, err)
		assert.Contains(t, string(data), `"body":""`)
	}
	data, err := json.Marshal(listed)
	require.NoError(t, err)
	assert.NotContains(t, string(data), `"body"`, "a list comes without bodies")
}
