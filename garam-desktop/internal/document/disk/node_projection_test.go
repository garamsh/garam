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

// sheeted is a page with a sheet the node form cannot say in full, and a
// view of the reader's own, and a child holding values of it.
func sheeted(t *testing.T) (s *disk.Store, parent, child document.CoworkPage) {
	t.Helper()
	s, _ = open(t)
	parent = createPage(t, s, "", "", "Projects")
	sheet := cowork.NewSheet()
	sheet.Properties = []cowork.Definition{
		{ID: "crew", Name: "Crew", Kind: cowork.KindPeople},
		{ID: "stage", Name: "Stage", Kind: cowork.KindSelect, Options: []cowork.Option{{ID: "doing", Name: "Doing", Color: cowork.ColorGray}}},
		{ID: "span", Name: "Span", Kind: cowork.KindDate},
		{ID: "note", Name: "Note", Kind: cowork.KindText},
	}
	sheet.Views = append(sheet.Views, cowork.View{ID: "mine", Name: "Mine", Layout: cowork.LayoutBoard, GroupBy: "stage"})
	parent, err := s.SetPageSheet(t.Context(), "owner", parent.ID, sheet, parent.Version)
	require.NoError(t, err)
	child = createPage(t, s, parent.ID, "", "Launch")
	child, err = s.SetPageValues(t.Context(), "owner", child.ID, map[string]json.RawMessage{
		"crew": json.RawMessage(`["owner"]`), "stage": json.RawMessage(`"doing"`),
		"span":     json.RawMessage(`{"start":"2026-12-01","end":"2026-12-05"}`),
		"assignee": json.RawMessage(`"owner"`),
	})
	require.NoError(t, err)
	return s, parent, child
}

func TestChangeNode_LeavesWhatANodeCannotSayOfAPage(t *testing.T) {
	s, parent, child := sheeted(t)
	before, err := s.Page(t.Context(), child.ID)
	require.NoError(t, err)

	_, err = s.ChangeNode(t.Context(), "owner", parent.ID, document.NodeChange{Body: ptr("about")})
	require.NoError(t, err)
	_, err = s.ChangeNode(t.Context(), "owner", child.ID, document.NodeChange{Body: ptr("plan")})
	require.NoError(t, err)

	gotParent, err := s.Page(t.Context(), parent.ID)
	require.NoError(t, err)
	assert.Equal(t, parent.Sheet, gotParent.Sheet)
	got, err := s.Page(t.Context(), child.ID)
	require.NoError(t, err)
	assert.Equal(t, before.Properties, got.Properties)
}

func TestChangeNode_OfADrawerKeepsTheDefinitionsAndViewsItStillHas(t *testing.T) {
	s, parent, child := sheeted(t)
	n, err := s.Node(t.Context(), parent.ID)
	require.NoError(t, err)
	d := *n.Drawer
	d.Fields = append(d.Fields, document.Field{Name: "Cost", Kind: document.FieldNumber})

	_, err = s.ChangeNode(t.Context(), "owner", parent.ID, document.NodeChange{Drawer: &d})
	require.NoError(t, err)

	got, err := s.Page(t.Context(), parent.ID)
	require.NoError(t, err)
	require.Len(t, got.Sheet.Properties, 5)
	assert.Equal(t, parent.Sheet.Properties, got.Sheet.Properties[:4])
	assert.Equal(t, parent.Sheet.Views, got.Sheet.Views)
	kid, err := s.Page(t.Context(), child.ID)
	require.NoError(t, err)
	assert.Equal(t, child.Properties, kid.Properties)
}

func TestTrashNode_AndRestoreKeepAPagesValues(t *testing.T) {
	s, _, child := sheeted(t)

	_, err := s.TrashNode(t.Context(), "owner", child.ID)
	require.NoError(t, err)
	_, err = s.RestoreNode(t.Context(), "owner", child.ID)
	require.NoError(t, err)

	got, err := s.Page(t.Context(), child.ID)
	require.NoError(t, err)
	assert.Equal(t, child.Properties, got.Properties)
}
