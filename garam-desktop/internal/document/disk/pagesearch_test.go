package disk_test

import (
	"testing"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func found(t *testing.T, pages []document.CoworkPage) []string {
	t.Helper()
	out := []string{}
	for _, p := range pages {
		out = append(out, p.Title)
	}
	return out
}

func TestSearchPages_ReadsThoseBelowOnePageByTitleOrBody(t *testing.T) {
	s, _ := open(t)
	top := createPage(t, s, "", "", "Invoices")
	child := createPage(t, s, top.ID, "", "March INVOICE")
	grandchild := createPage(t, s, child.ID, "", "Notes")
	body := "the invoice is late"
	_, err := s.ChangePage(t.Context(), "owner", grandchild.ID, document.CoworkPageEdit{Body: &body, Version: grandchild.Version})
	require.NoError(t, err)
	createPage(t, s, top.ID, "", "Receipts")
	createPage(t, s, "", "", "invoice elsewhere")

	got, err := s.SearchPages(t.Context(), top.ID, " invoice ")

	require.NoError(t, err)
	// The latest changed first; the page searched under is not one of them.
	assert.Equal(t, []string{"Notes", "March INVOICE"}, found(t, got))
}

func TestSearchPages_LeavesTheTrashedOutUnlessTheDrawerIsThere(t *testing.T) {
	s, _ := open(t)
	top := createPage(t, s, "", "", "Plans")
	gone := createPage(t, s, top.ID, "", "old plan")
	createPage(t, s, top.ID, "", "new plan")
	require.NoError(t, s.TrashPage(t.Context(), "owner", gone.ID))

	got, err := s.SearchPages(t.Context(), top.ID, "plan")
	require.NoError(t, err)
	assert.Equal(t, []string{"new plan"}, found(t, got))

	require.NoError(t, s.TrashPage(t.Context(), "owner", top.ID))
	got, err = s.SearchPages(t.Context(), top.ID, "plan")
	require.NoError(t, err)
	assert.Contains(t, found(t, got), "new plan")
}

func TestSearchPages_RefusesAQueryOfSpacesAndAPageThatIsNotThere(t *testing.T) {
	s, _ := open(t)
	top := createPage(t, s, "", "", "Plans")

	_, err := s.SearchPages(t.Context(), top.ID, "  ")
	assert.ErrorIs(t, err, document.ErrQuery)

	_, err = s.SearchPages(t.Context(), "nothing", "plan")
	assert.Error(t, err)
}
