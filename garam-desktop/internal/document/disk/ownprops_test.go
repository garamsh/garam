package disk_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/lib/cowork"
)

// ownPage is a page at the top with a text property of its own, filled.
func ownPage(t *testing.T, s *disk.Store) (document.CoworkPage, cowork.PropertyID) {
	t.Helper()
	p := createPage(t, s, "", "", "")
	sheet := cowork.NewSheet()
	sheet.Own = []cowork.Definition{{Name: "Venue", Kind: cowork.KindText}}
	p, err := s.SetPageSheet(t.Context(), "owner", p.ID, sheet, p.Version)
	require.NoError(t, err)
	id := p.Sheet.Own[0].ID
	require.NotEmpty(t, id)
	p, err = s.SetPageValues(t.Context(), "owner", p.ID, map[string]json.RawMessage{string(id): []byte(`"Hall"`)})
	require.NoError(t, err)
	return p, id
}

func TestOwnProperties_APageKeepsThemUnderAnotherPage(t *testing.T) {
	s, _ := open(t)
	p, id := ownPage(t, s)
	top := createPage(t, s, "", "", "")

	moved, err := s.MovePage(t.Context(), "owner", p.ID, top.ID, "")
	require.NoError(t, err)
	set, err := s.SetPageValues(t.Context(), "owner", p.ID, map[string]json.RawMessage{string(id): []byte(`"Room"`)})

	require.NoError(t, err)
	assert.JSONEq(t, `"Hall"`, string(moved.Properties[string(id)]))
	assert.Equal(t, "Venue", moved.Sheet.Own[0].Name)
	assert.JSONEq(t, `"Room"`, string(set.Properties[string(id)]))
}

func TestOwnProperties_AnEarlierVersionBringsThemBack(t *testing.T) {
	s, _ := open(t)
	p, id := ownPage(t, s)
	require.NoError(t, s.NamePageVersion(t.Context(), p.ID, p.Version, "filled"))
	sheet := p.Sheet
	sheet.Own = []cowork.Definition{}
	gone, err := s.SetPageSheet(t.Context(), "owner", p.ID, sheet, p.Version)
	require.NoError(t, err)
	assert.Empty(t, gone.Sheet.Own)
	assert.NotContains(t, gone.Properties, string(id))

	back, err := s.RevertPage(t.Context(), "owner", p.ID, p.Version, false)

	require.NoError(t, err)
	assert.Equal(t, "Venue", back.Sheet.Own[0].Name)
	assert.JSONEq(t, `"Hall"`, string(back.Properties[string(id)]))
}

func TestOwnProperties_ASheetThatSaysNothingOfThemKeepsThem(t *testing.T) {
	s, _ := open(t)
	p, id := ownPage(t, s)

	next, err := s.SetPageSheet(t.Context(), "owner", p.ID, cowork.NewSheet(), p.Version)

	require.NoError(t, err)
	assert.Len(t, next.Sheet.Own, 1)
	assert.JSONEq(t, `"Hall"`, string(next.Properties[string(id)]))
}

func TestOwnProperties_ATaskOrAnEventGivenOneStaysWhatItIs(t *testing.T) {
	for name, draft := range map[string]document.NodeDraft{
		"a to-do": {Name: "Receipts", Type: document.NodeTodo, Todo: &document.Todo{Assignee: "loa"}},
		"a schedule": {Name: "Review", Type: document.NodeSchedule, Schedule: &document.Schedule{
			Start: time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC), Attendees: []string{},
		}},
	} {
		t.Run(name, func(t *testing.T) {
			s, _ := open(t)
			n := create(t, s, draft)
			p, err := s.Page(t.Context(), n.ID)
			require.NoError(t, err)
			// As the screen sends it: empty lists where a view has none.
			sheet := p.Sheet
			for i := range sheet.Views {
				sheet.Views[i].Filter, sheet.Views[i].Sort = []cowork.Condition{}, []cowork.SortKey{}
			}
			sheet.Own = []cowork.Definition{{Name: "Venue", Kind: cowork.KindText}}
			given, err := s.SetPageSheet(t.Context(), "owner", p.ID, sheet, p.Version)
			require.NoError(t, err)
			after, err := s.Node(t.Context(), n.ID)
			require.NoError(t, err)
			assert.Equal(t, draft.Type, after.Type)

			sheet = given.Sheet
			sheet.Own = []cowork.Definition{}
			_, err = s.SetPageSheet(t.Context(), "owner", p.ID, sheet, given.Version)
			require.NoError(t, err)
			after, err = s.Node(t.Context(), n.ID)
			require.NoError(t, err)
			assert.Equal(t, draft.Type, after.Type, "with the property gone again")
		})
	}
}

func TestOwnProperties_ADrawerThatHoldsNothingStaysADrawer(t *testing.T) {
	s, _ := open(t)
	n := create(t, s, document.NodeDraft{Name: "Box", Type: document.NodeDrawer})
	p, err := s.Page(t.Context(), n.ID)
	require.NoError(t, err)

	_, err = s.SetPageSheet(t.Context(), "owner", p.ID, p.Sheet, p.Version)
	if err != nil {
		require.ErrorIs(t, err, document.ErrNoChange)
	}

	after, err := s.Node(t.Context(), n.ID)
	require.NoError(t, err)
	assert.Equal(t, document.NodeDrawer, after.Type)
}

// A drawer made through the node API with no field carries no mark, and
// its sheet reads as one made for properties of its own would.
func TestOwnProperties_ADrawerWithNoFieldGivenOneStaysADrawer(t *testing.T) {
	s, _ := open(t)
	box := create(t, s, document.NodeDraft{Name: "Box", Type: document.NodeDrawer})
	note := create(t, s, document.NodeDraft{Parent: "Box", Name: "Note", Type: document.NodePage})
	todo := create(t, s, document.NodeDraft{Parent: "Box", Name: "Receipts", Type: document.NodeTodo, Todo: &document.Todo{Assignee: "loa"}})
	p, err := s.Page(t.Context(), box.ID)
	require.NoError(t, err)

	sheet := p.Sheet
	sheet.Own = []cowork.Definition{{Name: "Venue", Kind: cowork.KindText}}
	given, err := s.SetPageSheet(t.Context(), "owner", p.ID, sheet, p.Version)
	require.NoError(t, err)
	sheet = given.Sheet
	sheet.Own = []cowork.Definition{}
	_, err = s.SetPageSheet(t.Context(), "owner", p.ID, sheet, given.Version)
	require.NoError(t, err)

	after, err := s.Node(t.Context(), box.ID)
	require.NoError(t, err)
	assert.Equal(t, document.NodeDrawer, after.Type)
	body := "written after"
	_, err = s.ChangeNode(t.Context(), "owner", note.ID, document.NodeChange{Body: &body, Version: note.Version})
	require.NoError(t, err)
	todos, err := s.MyTodos(t.Context())
	require.NoError(t, err)
	require.Len(t, todos, 1)
	assert.Equal(t, todo.ID, todos[0].ID)
}

func TestOwnProperties_APageTheyWereMadeForBecomesADrawerOnceGivenFields(t *testing.T) {
	s, _ := open(t)
	n := create(t, s, document.NodeDraft{Name: "Plans", Type: document.NodePage})
	p, err := s.Page(t.Context(), n.ID)
	require.NoError(t, err)
	sheet := p.Sheet
	sheet.Own = []cowork.Definition{{Name: "Venue", Kind: cowork.KindText}}
	p, err = s.SetPageSheet(t.Context(), "owner", p.ID, sheet, p.Version)
	require.NoError(t, err)
	before, err := s.Node(t.Context(), n.ID)
	require.NoError(t, err)
	assert.Equal(t, document.NodePage, before.Type)

	sheet = p.Sheet
	sheet.Properties = []cowork.Definition{{Name: "Stage", Kind: cowork.KindText}}
	_, err = s.SetPageSheet(t.Context(), "owner", p.ID, sheet, p.Version)
	require.NoError(t, err)

	after, err := s.Node(t.Context(), p.ID)
	require.NoError(t, err)
	assert.Equal(t, document.NodeDrawer, after.Type)
}
