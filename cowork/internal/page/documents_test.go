package page_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/cowork/internal/page"
	"github.com/garamsh/garam/cowork/internal/platform"
	"github.com/garamsh/garam/lib/grn"
)

var (
	bob   = platform.Caller{GRN: grn.New(grn.RootOwner, "user", "bob")}
	cyd   = platform.Caller{GRN: grn.New(grn.RootOwner, "user", "cyd")}
	scrib = grn.New("acme", "bot", "scribe")
)

func createDoc(t *testing.T, s page.Service, who platform.Caller, in page.CreateInput) page.Page {
	t.Helper()
	p, err := s.Create(context.Background(), who, "acme", in)
	require.NoError(t, err)
	return p
}

// TestCreate_AnOrdinaryPageIsAnOrganisationNoteOwnedByItsCreator is
// the compatibility the old API relies on: a create that names nothing
// of a document makes what every page was before.
func TestCreate_AnOrdinaryPageIsAnOrganisationNoteOwnedByItsCreator(t *testing.T) {
	s, _ := newService(t)
	p := create(t, s, "a", "")

	assert.Equal(t, page.KindNote, p.Kind)
	assert.Equal(t, page.ScopeOrganisation, p.Scope)
	assert.Equal(t, ada.GRN, p.Owner)
	assert.Empty(t, p.Team)
	assert.Empty(t, p.Attendees)
	assert.True(t, p.Assignee.IsZero())
	assert.Empty(t, p.Status)
	assert.Empty(t, p.Due)
}

// TestCreate_ADocumentCarriesWhatItIsGiven creates a meeting with
// attendees, a task with an assignee and a due date, and a team note,
// and reads each back through Get.
func TestCreate_ADocumentCarriesWhatItIsGiven(t *testing.T) {
	s, _ := newService(t)
	ctx := context.Background()

	meeting := createDoc(t, s, ada, page.CreateInput{
		Title: "sync", Kind: page.KindMeeting, Scope: page.ScopeMine,
		Attendees: []grn.GRN{bob.GRN, scrib, bob.GRN},
	})
	task := createDoc(t, s, ada, page.CreateInput{
		Title: "ship", Kind: page.KindTask, Assignee: scrib, Due: "2026-12-31",
	})
	team := createDoc(t, s, ada, page.CreateInput{Title: "plan", Scope: page.ScopeTeam, Team: "core", Owner: bob.GRN})

	got, err := s.Get(ctx, bob, "acme", meeting.ID)
	require.NoError(t, err)
	assert.Equal(t, []grn.GRN{bob.GRN, scrib}, got.Attendees, "a repeat is named once, in order")
	assert.Equal(t, page.ScopeMine, got.Scope)

	got, err = s.Get(ctx, ada, "acme", task.ID)
	require.NoError(t, err)
	assert.Equal(t, page.StatusTodo, got.Status, "a task with no status is todo")
	assert.Equal(t, scrib, got.Assignee)
	assert.Equal(t, "2026-12-31", got.Due)

	got, err = s.Get(ctx, ada, "acme", team.ID)
	require.NoError(t, err)
	assert.Equal(t, "core", got.Team)
	assert.Equal(t, bob.GRN, got.Owner)
}

// TestCreate_RefusesFieldsThatDoNotFit is each refusal once: nothing
// is stored for any, so the tree stays empty.
func TestCreate_RefusesFieldsThatDoNotFit(t *testing.T) {
	s, _ := newService(t)
	cases := map[string]struct {
		in   page.CreateInput
		want error
	}{
		"unknown kind":           {page.CreateInput{Kind: "wiki"}, page.ErrInvalidKind},
		"unknown scope":          {page.CreateInput{Scope: "world"}, page.ErrInvalidScope},
		"team scope without one": {page.CreateInput{Scope: page.ScopeTeam}, page.ErrTeamScope},
		"team without the scope": {page.CreateInput{Team: "core"}, page.ErrTeamScope},
		"status on a note":       {page.CreateInput{Status: page.StatusDone}, page.ErrTaskField},
		"assignee on a meeting":  {page.CreateInput{Kind: page.KindMeeting, Assignee: scrib}, page.ErrTaskField},
		"due on a note":          {page.CreateInput{Due: "2026-01-02"}, page.ErrTaskField},
		"unknown status":         {page.CreateInput{Kind: page.KindTask, Status: "stuck"}, page.ErrInvalidStatus},
		"due not a day":          {page.CreateInput{Kind: page.KindTask, Due: "tomorrow"}, page.ErrInvalidDue},
		"assignee not a member":  {page.CreateInput{Kind: page.KindTask, Assignee: grn.New("acme", "page", "x")}, page.ErrNotAMember},
		"attendee not a member":  {page.CreateInput{Attendees: []grn.GRN{{}}}, page.ErrNotAMember},
		"owner not a member":     {page.CreateInput{Owner: grn.New("acme", "page", "x")}, page.ErrNotAMember},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := s.Create(context.Background(), ada, "acme", c.in)
			assert.ErrorIs(t, err, c.want)
		})
	}
	pages, err := s.List(context.Background(), ada, "acme")
	require.NoError(t, err)
	assert.Empty(t, pages)
}

// TestCreate_ADocumentBeneathAnotherTakesItsScopeAndTeam creates under
// a team document, names the same scope (allowed), and names another
// (refused).
func TestCreate_ADocumentBeneathAnotherTakesItsScopeAndTeam(t *testing.T) {
	s, _ := newService(t)
	top := createDoc(t, s, ada, page.CreateInput{Title: "top", Scope: page.ScopeTeam, Team: "core"})

	child := createDoc(t, s, ada, page.CreateInput{Title: "c", Parent: top.ID, Kind: page.KindTask})
	assert.Equal(t, [2]any{page.ScopeTeam, "core"}, [2]any{child.Scope, child.Team})
	createDoc(t, s, ada, page.CreateInput{Title: "same", Parent: top.ID, Scope: page.ScopeTeam, Team: "core"})

	_, err := s.Create(context.Background(), ada, "acme", page.CreateInput{Title: "x", Parent: top.ID, Scope: page.ScopeOrganisation})
	assert.ErrorIs(t, err, page.ErrScopeFromParent)
	_, err = s.Create(context.Background(), ada, "acme", page.CreateInput{Title: "x", Parent: top.ID, Team: "ops"})
	assert.ErrorIs(t, err, page.ErrScopeFromParent)
}

// TestUpdate_ScopeAndMovesReachTheDocumentsBeneath changes a top
// document's scope and reads its descendants at the new one, refuses
// the same change on a child, and moves a document under a team
// document to read it take the team.
func TestUpdate_ScopeAndMovesReachTheDocumentsBeneath(t *testing.T) {
	s, _ := newService(t)
	ctx := context.Background()
	top := create(t, s, "top", "")
	child := create(t, s, "child", top.ID)
	grand := create(t, s, "grand", child.ID)
	team, mine := page.ScopeTeam, page.ScopeMine
	core := "core"

	_, err := s.Update(ctx, ada, "acme", top.ID, page.UpdateInput{Scope: &team})
	assert.ErrorIs(t, err, page.ErrTeamScope, "a team scope names its team")
	_, err = s.Update(ctx, ada, "acme", top.ID, page.UpdateInput{Scope: &team, Team: &core})
	require.NoError(t, err)
	got, err := s.Get(ctx, ada, "acme", grand.ID)
	require.NoError(t, err)
	assert.Equal(t, [2]any{page.ScopeTeam, "core"}, [2]any{got.Scope, got.Team})

	_, err = s.Update(ctx, ada, "acme", child.ID, page.UpdateInput{Scope: &mine})
	assert.ErrorIs(t, err, page.ErrScopeFromParent)

	other := create(t, s, "other", "")
	_, err = s.Update(ctx, ada, "acme", other.ID, page.UpdateInput{Parent: &top.ID})
	require.NoError(t, err)
	got, err = s.Get(ctx, ada, "acme", other.ID)
	require.NoError(t, err)
	assert.Equal(t, "core", got.Team)
}

// TestUpdate_ChangesATasksFieldsAndRefusesThemOnANote moves a task
// through its statuses, takes the assignee and due date off, and
// refuses a status on a note.
func TestUpdate_ChangesATasksFieldsAndRefusesThemOnANote(t *testing.T) {
	s, _ := newService(t)
	ctx := context.Background()
	task := createDoc(t, s, ada, page.CreateInput{Title: "t", Kind: page.KindTask, Assignee: scrib, Due: "2026-05-01"})
	doing, none, noDue := page.StatusDoing, grn.GRN{}, ""

	got, err := s.Update(ctx, ada, "acme", task.ID, page.UpdateInput{Status: &doing})
	require.NoError(t, err)
	assert.Equal(t, page.StatusDoing, got.Status)
	got, err = s.Update(ctx, ada, "acme", task.ID, page.UpdateInput{Assignee: &none, Due: &noDue})
	require.NoError(t, err)
	assert.True(t, got.Assignee.IsZero())
	assert.Empty(t, got.Due)
	assert.Equal(t, page.StatusDoing, got.Status, "what an update leaves out stays")

	note := create(t, s, "n", "")
	_, err = s.Update(ctx, ada, "acme", note.ID, page.UpdateInput{Status: &doing})
	assert.ErrorIs(t, err, page.ErrTaskField)
	bad := page.Status("stuck")
	_, err = s.Update(ctx, ada, "acme", task.ID, page.UpdateInput{Status: &bad})
	assert.ErrorIs(t, err, page.ErrInvalidStatus)
}

// TestMine_OnlyTheOwnerAndAttendeesReadWhatThePlatformAllows has the
// platform allow every caller and reads a `mine` document as its
// owner, an attendee and a third: the third is refused by Get, Update
// and Delete and finds nothing in the list, with the page beneath it.
// An organisation document is the control, read by all three.
func TestMine_OnlyTheOwnerAndAttendeesReadWhatThePlatformAllows(t *testing.T) {
	s, _ := newService(t)
	ctx := context.Background()
	mine := createDoc(t, s, ada, page.CreateInput{Title: "private", Scope: page.ScopeMine, Attendees: []grn.GRN{bob.GRN}})
	beneath := createDoc(t, s, ada, page.CreateInput{Title: "beneath", Parent: mine.ID})
	open := create(t, s, "open", "")
	title := "x"

	for _, who := range []platform.Caller{ada, bob} {
		for _, id := range []string{mine.ID, beneath.ID} {
			_, err := s.Get(ctx, who, "acme", id)
			assert.NoError(t, err, who.GRN.String())
		}
	}
	_, err := s.Get(ctx, cyd, "acme", mine.ID)
	assert.ErrorIs(t, err, page.ErrNotOnList)
	_, err = s.Get(ctx, cyd, "acme", beneath.ID)
	assert.ErrorIs(t, err, page.ErrNotOnList, "a page beneath takes its parent's list")
	_, err = s.Update(ctx, cyd, "acme", mine.ID, page.UpdateInput{Title: &title})
	assert.ErrorIs(t, err, page.ErrNotOnList)
	_, err = s.Delete(ctx, cyd, "acme", mine.ID)
	assert.ErrorIs(t, err, page.ErrNotOnList)
	_, err = s.Create(ctx, cyd, "acme", page.CreateInput{Title: "in", Parent: mine.ID})
	assert.ErrorIs(t, err, page.ErrNotOnList)
	_, err = s.Get(ctx, cyd, "acme", open.ID)
	assert.NoError(t, err)

	seen := map[string][]string{}
	for name, who := range map[string]platform.Caller{"ada": ada, "bob": bob, "cyd": cyd} {
		pages, err := s.List(ctx, who, "acme")
		require.NoError(t, err)
		seen[name] = titles(pages)
	}
	assert.ElementsMatch(t, []string{"private", "beneath", "open"}, seen["ada"])
	assert.ElementsMatch(t, []string{"private", "beneath", "open"}, seen["bob"])
	assert.Equal(t, []string{"open"}, seen["cyd"])
}

// TestMine_TheListNeverWidensWhatThePlatformDenies has the platform
// deny reading the page to an attendee: being on the list grants
// nothing.
func TestMine_TheListNeverWidensWhatThePlatformDenies(t *testing.T) {
	s, pol := newService(t)
	mine := createDoc(t, s, ada, page.CreateInput{Title: "p", Scope: page.ScopeMine, Attendees: []grn.GRN{bob.GRN}})
	pol.deny["cowork:page.read@"+mine.ID] = true

	_, err := s.Get(context.Background(), bob, "acme", mine.ID)
	assert.ErrorIs(t, err, platform.ErrNotAllowed)
}
