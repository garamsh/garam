package account_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
)

func titled(pages []document.CoworkPage) []string {
	got := []string{}
	for _, p := range pages {
		got = append(got, p.Parent+"/"+p.Title)
	}
	return got
}

func TestOrgPages_ReadsTheTreeAndLeavesTheReservedAndWhatIsUnderItOut(t *testing.T) {
	api := &coworkAPI{}
	c := api.client(t)

	list, err := c.OrgPages(t.Context(), "acme", false)

	require.NoError(t, err)
	assert.Equal(t, []string{"/Plans", "/Notes", "a/Q1"}, titled(list.Pages))
	assert.Equal(t, "edit", list.Pages[0].Role)
	assert.Nil(t, list.Pages[0].Body, "a list asked for no bodies")
	assert.True(t, list.Folders)
}

func TestOrgPages_ReadsThatAServerKnowsFoldersByTheirNewName(t *testing.T) {
	api := &coworkAPI{renamed: true}

	list, err := api.client(t).OrgPages(t.Context(), "acme", false)

	require.NoError(t, err)
	assert.True(t, list.Folders)
}

func TestOrgPages_WalksEveryLevelOfAServerWithoutTheTree(t *testing.T) {
	api := &coworkAPI{noTree: true}
	c := api.client(t)

	list, err := c.OrgPages(t.Context(), "acme", false)

	require.NoError(t, err)
	assert.Equal(t, []string{"/Plans", "/Notes", "a/Q1"}, titled(list.Pages))
	pages := list.Pages
	assert.Equal(t, []int{1, 2, 1}, []int{pages[0].Order, pages[1].Order, pages[2].Order})
	assert.False(t, list.Folders, "a server that says nothing is not known to keep folders")
}

func TestOrgPageChildren_ReadsThoseOfOnePageAlone(t *testing.T) {
	api := &coworkAPI{}
	c := api.client(t)

	pages, err := c.OrgPageChildren(t.Context(), "acme", "a")

	require.NoError(t, err)
	assert.Equal(t, []string{"a/Q1"}, titled(pages))
}

func TestOrgPageChildren_ReadsTheTopWithoutAParent(t *testing.T) {
	api := &coworkAPI{}
	c := api.client(t)

	pages, err := c.OrgPageChildren(t.Context(), "acme", "")

	require.NoError(t, err)
	assert.Equal(t, []string{"/Plans", "/Notes"}, titled(pages))
}

func TestOrgChangePage_NamesTheVersionItWritesOver(t *testing.T) {
	api := &coworkAPI{}
	c := api.client(t)
	title := "Plans 2"

	p, err := c.OrgChangePage(t.Context(), "acme", "a", document.CoworkPageEdit{Title: &title, Version: 3})

	require.NoError(t, err)
	assert.Equal(t, "Plans 2", p.Title)
	require.NotNil(t, p.Body, "a page answered whole has a body, if an empty one")
	assert.Empty(t, *p.Body)
	assert.JSONEq(t, `{"title":"Plans 2","version":3}`, api.changed)
}

func TestOrgChangePage_TellsAWriteThatChangesNothingApart(t *testing.T) {
	api := &coworkAPI{}
	c := api.client(t)
	title := "Plans "

	_, err := c.OrgChangePage(t.Context(), "acme", "a", document.CoworkPageEdit{Title: &title, Version: 3})

	assert.ErrorIs(t, err, document.ErrNoChange)
}

func TestOrgSearchPages_AsksUnderThePageAndLeavesTheReservedOut(t *testing.T) {
	api := &coworkAPI{}
	c := api.client(t)

	found, err := c.OrgSearchPages(t.Context(), "acme", "a", "q")

	require.NoError(t, err)
	assert.Equal(t, []string{"a/Q1"}, titled(found))
	require.Len(t, api.searched, 1)
	assert.Equal(t, "q", api.searched[0].Get("q"))
	assert.Equal(t, "a", api.searched[0].Get("under"))
}

func TestOrgTrashPage_ReadsARefusal(t *testing.T) {
	api := &coworkAPI{}
	c := api.client(t)

	assert.Error(t, c.OrgTrashPage(t.Context(), "acme", "a"))
}

// A server without the route says nothing to read: the person is told so,
// and it is not taken for the network being down.
func TestOrgRestorePage_ReadsABare404AsAServerWithoutTheRoute(t *testing.T) {
	api := &coworkAPI{bare: true}
	c := api.client(t)

	err := c.OrgRestorePage(t.Context(), "acme", "a")

	code, _, _ := errorx.CodeOf(err)
	assert.Equal(t, "server.unsupported", code, "%v", err)
	assert.False(t, errorx.IsKind(err, errorx.KindUnavailable))
}

func TestOrgTemplates_ReadsEveryPageOfTheList(t *testing.T) {
	api := &coworkAPI{}

	found, err := api.client(t).OrgTemplates(t.Context(), "acme")

	require.NoError(t, err)
	assert.Equal(t, []string{"/Visit", "/Weekly"}, titled(found))
}

func TestOrgSaveTemplate_NamesThePageItIsMadeOfAndNothingElse(t *testing.T) {
	api := &coworkAPI{}

	_, err := api.client(t).OrgSaveTemplate(t.Context(), "acme", "a")

	require.NoError(t, err)
	assert.Equal(t, []map[string]any{{"templateOf": "a"}}, api.drafted)
}

func TestOrgStartTemplate_NamesTheTemplateAndWhereThePageStands(t *testing.T) {
	api := &coworkAPI{}

	_, err := api.client(t).OrgStartTemplate(t.Context(), "acme", "t1", "a", "b")

	require.NoError(t, err)
	assert.Equal(t, []map[string]any{{"fromTemplate": "t1", "parent": "a", "after": "b"}}, api.drafted)
}
