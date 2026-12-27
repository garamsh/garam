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

// templated is a page "Plan" with a body, a property for its children
// and one of its own with a value, a page inside and a comment, and the
// template saved from it.
func templated(t *testing.T) (*disk.Store, document.CoworkPage, document.CoworkPage) {
	t.Helper()
	s, _ := open(t)
	src := createPage(t, s, "", "", "Plan")
	src, err := s.ChangePage(t.Context(), "owner", src.ID, document.CoworkPageEdit{Body: ptr("agenda"), Version: src.Version})
	require.NoError(t, err)
	src, err = s.SetPageSheet(t.Context(), "owner", src.ID, cowork.Sheet{
		Properties: []cowork.Definition{{Name: "Count", Kind: cowork.KindNumber}},
		Own:        []cowork.Definition{{Name: "Place", Kind: cowork.KindText}},
		Template:   "for a page inside",
	}, src.Version)
	require.NoError(t, err)
	src, err = s.SetPageValues(t.Context(), "owner", src.ID,
		map[string]json.RawMessage{string(src.Sheet.Own[0].ID): json.RawMessage(`"Hall"`)})
	require.NoError(t, err)
	createPage(t, s, src.ID, "", "inside")
	saidBy(t, s, "owner", src.ID, document.CommentDraft{Body: "a remark"})
	tpl, err := s.SaveTemplate(t.Context(), "owner", src.ID)
	require.NoError(t, err)
	return s, src, tpl
}

func ids(pages []document.CoworkPage) []string {
	out := []string{}
	for _, p := range pages {
		out = append(out, p.ID)
	}
	return out
}

func TestSaveTemplate_CopiesTitleBodyAndDefinitionsAlone(t *testing.T) {
	s, src, tpl := templated(t)

	got, err := s.Page(t.Context(), tpl.ID)

	require.NoError(t, err)
	assert.NotEqual(t, src.ID, got.ID)
	assert.Empty(t, got.Parent)
	assert.Equal(t, "Plan", got.Title)
	assert.Equal(t, "agenda", *got.Body)
	assert.True(t, got.Sheet.AsTemplate)
	assert.Equal(t, src.Sheet.Properties, got.Sheet.Properties)
	assert.Equal(t, src.Sheet.Own, got.Sheet.Own)
	assert.Empty(t, got.Sheet.Template)
	assert.Empty(t, got.Properties, "no values")
	said, err := s.Conversations(t.Context(), got.ID, document.CommentQuery{})
	require.NoError(t, err)
	assert.Empty(t, said.Threads, "no comments")
	node, err := s.Node(t.Context(), got.ID)
	require.NoError(t, err)
	assert.Equal(t, document.NodePage, node.Type, "definitions make no drawer")
}

func TestATemplate_IsInNoListOfPages(t *testing.T) {
	s, src, tpl := templated(t)

	listed, err := s.Templates(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{tpl.ID}, ids(listed))
	assert.Nil(t, listed[0].Body)
	pages, err := s.Pages(t.Context(), false)
	require.NoError(t, err)
	assert.Contains(t, ids(pages), src.ID)
	assert.NotContains(t, ids(pages), tpl.ID)
	tree, err := s.Tree(t.Context())
	require.NoError(t, err)
	children, err := s.Children(t.Context(), "")
	require.NoError(t, err)
	found, err := s.Search(t.Context(), "", "agenda")
	require.NoError(t, err)
	for name, nodes := range map[string][]document.Node{"tree": tree, "children": children, "search": found} {
		var got []string
		for _, n := range nodes {
			got = append(got, n.ID)
		}
		assert.Contains(t, got, src.ID, name)
		assert.NotContains(t, got, tpl.ID, name)
	}
	folder, err := s.CreateFolder(t.Context(), "owner", "", "")
	require.NoError(t, err)
	_, err = s.MovePage(t.Context(), "owner", src.ID, folder.ID, "")
	require.NoError(t, err)
	_, err = s.SaveTemplate(t.Context(), "owner", src.ID)
	require.NoError(t, err)
	inSearch, err := s.SearchPages(t.Context(), folder.ID, "agenda")
	require.NoError(t, err)
	assert.Equal(t, []string{src.ID}, ids(inSearch))
}

func TestATemplate_TakesNoPathFromAPageOfItsName(t *testing.T) {
	s, _ := open(t)
	src := createPage(t, s, "", "", "Plan")
	tpl, err := s.SaveTemplate(t.Context(), "owner", src.ID)
	require.NoError(t, err)
	require.NoError(t, s.TrashPage(t.Context(), "owner", src.ID))

	made, err := s.CreateNode(t.Context(), "owner", document.NodeDraft{Name: "Plan", Type: document.NodeDrawer})

	require.NoError(t, err)
	all, err := s.Children(t.Context(), "")
	require.NoError(t, err)
	var got []document.Node
	for _, n := range all {
		if n.Reserved == "" {
			got = append(got, n)
		}
	}
	require.Len(t, got, 1)
	assert.Equal(t, made.ID, got[0].ID)
	assert.NotEqual(t, tpl.ID, made.ID)
	inside, err := s.CreateNode(t.Context(), "owner", document.NodeDraft{Parent: "Plan", Name: "in"})
	require.NoError(t, err)
	got1, err := s.Node(t.Context(), inside.ID)
	require.NoError(t, err)
	assert.Equal(t, "Plan/in", got1.Path, "the path names the folder, not the template")
}

func TestATemplate_HasNoTaskMeetingOrNotice(t *testing.T) {
	s, _ := open(t)
	src := createPage(t, s, "", "", "Plan")
	tpl, err := s.SaveTemplate(t.Context(), "owner", src.ID)
	require.NoError(t, err)
	when := `{"start":"` + tomorrow.Format("2006-01-02T15:04:05Z07:00") + `"}`
	values := map[string]json.RawMessage{
		string(cowork.PropertyWhen): json.RawMessage(when), string(cowork.PropertyAssignee): json.RawMessage(`"bot-1"`),
	}
	_, err = s.SetPageValues(t.Context(), "owner", src.ID, values)
	require.NoError(t, err)
	_, err = s.SetPageValues(t.Context(), "owner", tpl.ID, values)
	require.NoError(t, err)
	for _, id := range []string{src.ID, tpl.ID} {
		saidBy(t, s, "bot-1", id, document.CommentDraft{Body: toOwner + " look"})
	}

	meetings, err := s.Meetings(t.Context())
	require.NoError(t, err)
	require.Len(t, meetings, 1)
	assert.Equal(t, src.ID, meetings[0].ID)
	tasks, err := s.TaskPages(t.Context())
	require.NoError(t, err)
	require.Len(t, tasks, 1)
	assert.Equal(t, src.ID, tasks[0].ID)
	notices, err := s.CommentNotices(t.Context(), "owner")
	require.NoError(t, err)
	require.NotEmpty(t, notices)
	for _, n := range notices {
		assert.Equal(t, src.ID, n.Page)
	}
}

func TestATemplate_HoldsNoPagesAndIsMovedUnderNone(t *testing.T) {
	s, src, tpl := templated(t)
	ctx := t.Context()
	other := createPage(t, s, "", "", "other")
	_, err := s.CreateNode(ctx, "owner", document.NodeDraft{Name: "drawer", Type: document.NodeDrawer})
	require.NoError(t, err)

	_, err = s.CreatePage(ctx, "owner", tpl.ID, "")
	assert.ErrorIs(t, err, cowork.ErrTemplate, "create")
	_, err = s.MovePage(ctx, "owner", other.ID, tpl.ID, "")
	assert.ErrorIs(t, err, cowork.ErrTemplate, "move under it")
	_, err = s.MovePage(ctx, "owner", tpl.ID, other.ID, "")
	assert.ErrorIs(t, err, cowork.ErrTemplate, "move it")
	_, err = s.MoveNode(ctx, "owner", tpl.ID, document.NodeMove{Parent: "drawer"})
	assert.ErrorIs(t, err, cowork.ErrTemplate, "move its node")
	_, err = s.StartUpload(ctx, document.CoworkUploadStart{Name: "a", Size: 1, Parent: tpl.ID})
	assert.ErrorIs(t, err, cowork.ErrTemplate, "upload")
	_, err = s.MakeTaskPage(ctx, "owner", "", tpl.ID, "ask", "", func(*document.TaskPage) error { return nil })
	assert.ErrorIs(t, err, cowork.ErrTemplate, "task")
	_, err = s.StartTemplate(ctx, "owner", tpl.ID, tpl.ID, "")
	assert.ErrorIs(t, err, cowork.ErrTemplate, "start under it")

	_, err = s.MovePage(ctx, "owner", other.ID, src.ID, "")
	assert.NoError(t, err, "an ordinary page holds pages")
}

func TestATemplate_IsFoundInTheTrash(t *testing.T) {
	s, _, tpl := templated(t)

	require.NoError(t, s.TrashPage(t.Context(), "owner", tpl.ID))

	trashed, err := s.Pages(t.Context(), true)
	require.NoError(t, err)
	assert.Equal(t, []string{tpl.ID}, ids(trashed))
	listed, err := s.Templates(t.Context())
	require.NoError(t, err)
	assert.Empty(t, listed)
	_, err = s.StartTemplate(t.Context(), "owner", tpl.ID, "", "")
	assert.ErrorIs(t, err, cowork.ErrTemplate)
	require.NoError(t, s.RestorePage(t.Context(), "owner", tpl.ID))
	listed, err = s.Templates(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{tpl.ID}, ids(listed))
}

func TestStartTemplate_MakesAnOrdinaryPage(t *testing.T) {
	s, src, tpl := templated(t)

	made, err := s.StartTemplate(t.Context(), "owner", tpl.ID, "", src.ID)

	require.NoError(t, err)
	assert.Equal(t, "Plan", made.Title)
	assert.Equal(t, "agenda", *made.Body)
	assert.False(t, made.Sheet.AsTemplate)
	assert.Equal(t, tpl.Sheet.Properties, made.Sheet.Properties)
	assert.Equal(t, tpl.Sheet.Own, made.Sheet.Own)
	assert.Empty(t, made.Properties)
	assert.Equal(t, []string{"Plan", "Plan"}, titles(t, s, ""))
	node, err := s.Node(t.Context(), made.ID)
	require.NoError(t, err)
	assert.Equal(t, document.NodeDrawer, node.Type, "it has properties for pages inside")
	_, err = s.StartTemplate(t.Context(), "owner", src.ID, "", "")
	assert.ErrorIs(t, err, cowork.ErrTemplate, "an ordinary page starts nothing")
}

func TestSaveTemplate_RefusesAFileAndTheTrash(t *testing.T) {
	s, _ := open(t)
	ctx := t.Context()
	p := createPage(t, s, "", "", "p")
	file := send(t, s, "a.txt", "", 0, []byte("a"))
	_, err := s.SaveTemplate(ctx, "owner", p.ID)
	require.NoError(t, err)

	_, err = s.SaveTemplate(ctx, "owner", file.Page)
	assert.ErrorIs(t, err, cowork.ErrTemplate, "a file")
	require.NoError(t, s.TrashPage(ctx, "owner", p.ID))
	_, err = s.SaveTemplate(ctx, "owner", p.ID)
	assert.ErrorIs(t, err, cowork.ErrTemplate, "the trash")
}
