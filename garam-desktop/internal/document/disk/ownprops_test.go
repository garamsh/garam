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
