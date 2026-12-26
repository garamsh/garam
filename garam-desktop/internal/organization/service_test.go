package organization_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/organization"
	organizationsqlite "github.com/garamsh/garam/garam-desktop/internal/organization/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	participantsqlite "github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
	"github.com/garamsh/garam/lib/errorx"
)

var joinedAt = time.Date(2026, time.December, 11, 10, 0, 0, 0, time.UTC)

// account is the account on garam.sh: signed in where it lists orgs.
type account struct {
	locked  bool
	orgs    []organization.Organization
	err     error
	role    string
	owner   string
	usage   organization.BotUsage
	members []organization.Member
	// changes records what the member calls asked, as "verb org member
	// argument".
	changes []string
}

func (a *account) SignedIn(context.Context) bool      { return a.orgs != nil }
func (a *account) KeyringLocked(context.Context) bool { return a.locked }

func (a *account) Owner(context.Context) string { return a.owner }

func (a *account) Organizations(context.Context) ([]organization.Organization, error) {
	return a.orgs, a.err
}

func (a *account) Role(context.Context, string) (string, error) { return a.role, a.err }

func (a *account) BotUsage(context.Context, string) (organization.BotUsage, error) {
	return a.usage, a.err
}

func (a *account) Members(context.Context, string) ([]organization.Member, error) {
	return a.members, a.err
}

func (a *account) SetMemberRole(_ context.Context, id, member, role string) error {
	a.changes = append(a.changes, "role "+id+" "+member+" "+role)
	return a.err
}

func (a *account) RemoveMember(_ context.Context, id, member string) error {
	a.changes = append(a.changes, "remove "+id+" "+member)
	return a.err
}

func (a *account) TransferOwnership(_ context.Context, id, member string) error {
	a.changes = append(a.changes, "transfer "+id+" "+member)
	return a.err
}

func (a *account) Profile(context.Context, string) (organization.Profile, error) {
	return organization.Profile{}, a.err
}

func (a *account) RenameOrg(_ context.Context, id, name string) error {
	a.changes = append(a.changes, "rename "+id+" "+name)
	return a.err
}

func (a *account) SetErrands(_ context.Context, id string, on bool) error {
	a.changes = append(a.changes, fmt.Sprint("errands ", id, " ", on))
	return a.err
}

func (a *account) LeaveOrg(_ context.Context, id string) error {
	a.changes = append(a.changes, "leave "+id)
	return a.err
}

var (
	acme   = organization.Organization{ID: "acme", Name: "Acme"}
	globex = organization.Organization{ID: "globex", Name: "Globex"}
)

type hub struct {
	db      *sql.DB
	account *account
	organization.Service
}

// newHub is the service over a fresh hub.db holding the owner and the
// bots named, each with its role.
func newHub(t *testing.T, bots ...participant.Participant) *hub {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	people := participantsqlite.New(db)
	require.NoError(t, people.Add(t.Context(),
		participant.Participant{ID: participant.OwnerID, Kind: participant.KindPerson, Name: "Ada"}))
	for _, b := range bots {
		b.Kind = participant.KindBot
		require.NoError(t, people.Add(t.Context(), b))
	}
	h := &hub{db: db, account: &account{owner: "Ada", orgs: []organization.Organization{globex, acme}}}
	h.Service = organization.NewService(organizationsqlite.New(db), people, h.account,
		func() time.Time { return joinedAt })
	return h
}

// Join reads the account's list holding id and the ones kept, and
// chooses id.
func (h *hub) Join(ctx context.Context, id string) (organization.Joined, error) {
	o, err := h.Overview(ctx)
	if err != nil {
		return organization.Joined{}, err
	}
	listed := h.account.orgs
	h.account.orgs = slices.DeleteFunc(slices.Clone(listed), func(a organization.Organization) bool {
		return a.ID != id && !slices.ContainsFunc(o.Joined, func(j organization.Joined) bool { return j.ID == a.ID })
	})
	defer func() { h.account.orgs = listed }()
	if _, err := h.Follow(ctx); err != nil {
		return organization.Joined{}, err
	}
	if err := h.Choose(ctx, id); err != nil {
		return organization.Joined{}, err
	}
	o, err = h.Overview(ctx)
	if err != nil {
		return organization.Joined{}, err
	}
	i := slices.IndexFunc(o.Joined, func(j organization.Joined) bool { return j.ID == id })
	return o.Joined[i], nil
}

var (
	mira = participant.Participant{ID: "mira", Name: "Mira", Role: "researcher"}
	noa  = participant.Participant{ID: "noa", Name: "Noa", Role: participant.DefaultRole}
	ori  = participant.Participant{ID: "ori", Name: "Ori", Role: "writer"}
)

func TestRename_KeepsTheNameOnThisPCOnceThePlatformTookIt(t *testing.T) {
	h := newHub(t)
	_, err := h.Join(t.Context(), "acme")
	require.NoError(t, err)
	_, err = h.Join(t.Context(), "globex")
	require.NoError(t, err)

	h.account.err = errors.New("refused")
	require.Error(t, h.Rename(t.Context(), "acme", "Refused"))
	h.account.err = nil
	require.NoError(t, h.Rename(t.Context(), "acme", "Acme Two"))

	o, err := h.Overview(t.Context())
	require.NoError(t, err)
	i := slices.IndexFunc(o.Joined, func(j organization.Joined) bool { return j.ID == "acme" })
	require.GreaterOrEqual(t, i, 0)
	assert.Equal(t, "Acme Two", o.Joined[i].Name)
	assert.Equal(t, "globex", o.Current, "a rename changes no chosen organization")
}

func TestJoin_MakesTheOrganizationCurrentAndShowsItNoBot(t *testing.T) {
	h := newHub(t, mira, noa, ori)
	j, err := h.Join(t.Context(), "acme")
	require.NoError(t, err)
	assert.Equal(t, organization.Joined{
		ID: "acme", Name: "Acme", JoinedAt: joinedAt, Registered: []string{},
	}, j)

	o, err := h.Overview(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "acme", o.Current)
	assert.Equal(t, []organization.Joined{j}, o.Joined)
}

func TestJoin_ShowsNoBotOfTheOwner(t *testing.T) {
	h := newHub(t, ori, mira)
	j, err := h.Join(t.Context(), "acme")
	require.NoError(t, err)
	assert.Empty(t, j.Registered)
	shown, err := h.Showing(t.Context(), "mira")
	require.NoError(t, err)
	assert.Empty(t, shown, "joining shows an organization none of the owner's bots")
}

func TestJoin_ABotMadeAfterwardsIsNotShown(t *testing.T) {
	h := newHub(t)
	j, err := h.Join(t.Context(), "acme")
	require.NoError(t, err)
	assert.Empty(t, j.Registered)

	require.NoError(t, participantsqlite.New(h.db).Add(t.Context(),
		participant.Participant{ID: "noa", Kind: participant.KindBot, Name: "Noa", Role: participant.DefaultRole}))
	o, err := h.Overview(t.Context())
	require.NoError(t, err)
	assert.Empty(t, o.Joined[0].Registered)
}

func TestJoin_AgainKeepsTheSettingsAndTakesTheNewName(t *testing.T) {
	h := newHub(t, mira, noa)
	_, err := h.Join(t.Context(), "acme")
	require.NoError(t, err)
	_, err = h.SetRegistered(t.Context(), "acme", []string{"mira"})
	require.NoError(t, err)
	require.NoError(t, h.Choose(t.Context(), ""))

	h.account.orgs = []organization.Organization{{ID: "acme", Name: "Acme Corp"}}
	j, err := h.Join(t.Context(), "acme")
	require.NoError(t, err)
	assert.Equal(t, "Acme Corp", j.Name)
	assert.Equal(t, []string{"mira"}, j.Registered)
	o, err := h.Overview(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "acme", o.Current)
	assert.Len(t, o.Joined, 1)
}

func TestChoose_SwitchesBetweenThisPCAndJoinedOrganizations(t *testing.T) {
	h := newHub(t, noa)
	_, err := h.Join(t.Context(), "acme")
	require.NoError(t, err)
	_, err = h.Join(t.Context(), "globex")
	require.NoError(t, err)

	current := func() string {
		o, err := h.Overview(t.Context())
		require.NoError(t, err)
		return o.Current
	}
	assert.Equal(t, "globex", current())
	require.NoError(t, h.Choose(t.Context(), "acme"))
	assert.Equal(t, "acme", current())
	require.NoError(t, h.Choose(t.Context(), ""))
	assert.Equal(t, "", current())

	assert.ErrorIs(t, h.Choose(t.Context(), "initech"), organization.ErrUnknown)
	assert.Equal(t, "", current())
}

func TestSetRegistered_KeepsThisPCsBotsSortedOnce(t *testing.T) {
	h := newHub(t, mira, noa, ori)
	_, err := h.Join(t.Context(), "acme")
	require.NoError(t, err)

	j, err := h.SetRegistered(t.Context(), "acme", []string{"ori", "noa", "mira", "ori"})
	require.NoError(t, err)
	assert.Equal(t, []string{"mira", "noa", "ori"}, j.Registered)

	_, err = h.SetRegistered(t.Context(), "acme", []string{"mira", participant.OwnerID})
	assert.ErrorIs(t, err, organization.ErrBot)
	_, err = h.SetRegistered(t.Context(), "globex", []string{"mira"})
	assert.ErrorIs(t, err, organization.ErrUnknown)

	j, err = h.SetRegistered(t.Context(), "acme", nil)
	require.NoError(t, err)
	assert.Equal(t, []string{}, j.Registered)
}

func TestEndRegistration_TheOrganizationNoLongerListsTheBotAndTheOwnerKeepsIt(t *testing.T) {
	h := newHub(t, mira, noa, ori)
	_, err := h.Join(t.Context(), "acme")
	require.NoError(t, err)
	_, err = h.Join(t.Context(), "globex")
	require.NoError(t, err)
	for _, id := range []string{"acme", "globex"} {
		_, err = h.SetRegistered(t.Context(), id, []string{"mira", "ori"})
		require.NoError(t, err)
	}

	j, err := h.EndRegistration(t.Context(), "acme", "mira")
	require.NoError(t, err)
	assert.Equal(t, []string{"ori"}, j.Registered)

	o, err := h.Overview(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "Ada", o.Owner)
	assert.Equal(t, []string{"ori"}, o.Joined[0].Registered, "acme lists the one left")
	assert.Equal(t, []string{"mira", "ori"}, o.Joined[1].Registered, "another organization keeps its registration")
	people, err := participantsqlite.New(h.db).List(t.Context())
	require.NoError(t, err)
	ids := make([]string, 0, len(people))
	for _, p := range people {
		ids = append(ids, p.ID)
	}
	assert.Contains(t, ids, "mira", "the bot stays with its owner")

	again, err := h.EndRegistration(t.Context(), "acme", "mira")
	require.NoError(t, err)
	assert.Equal(t, []string{"ori"}, again.Registered, "ending it twice changes nothing")
	_, err = h.EndRegistration(t.Context(), "initech", "mira")
	assert.ErrorIs(t, err, organization.ErrUnknown)
}

func TestLeave_ForgetsTheOrganizationAndKeepsThePCsBots(t *testing.T) {
	h := newHub(t, mira, noa)
	_, err := h.Join(t.Context(), "acme")
	require.NoError(t, err)
	_, err = h.SetRegistered(t.Context(), "acme", []string{"mira"})
	require.NoError(t, err)

	require.NoError(t, h.Leave(t.Context(), "acme"))
	o, err := h.Overview(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "", o.Current)
	assert.Empty(t, o.Joined)

	bots, err := participantsqlite.New(h.db).List(t.Context())
	require.NoError(t, err)
	assert.Len(t, bots, 3)
	var registered int
	require.NoError(t, h.db.QueryRowContext(t.Context(), "SELECT count(*) FROM organization_bots").Scan(&registered))
	assert.Zero(t, registered)

	assert.ErrorIs(t, h.Leave(t.Context(), "acme"), organization.ErrUnknown)
}

func TestLeaveMembership_LeavesOnThePlatformAndLeavesThisPCToLeave(t *testing.T) {
	h := newHub(t, noa)
	_, err := h.Join(t.Context(), "acme")
	require.NoError(t, err)

	require.NoError(t, h.LeaveMembership(t.Context(), "acme"))

	assert.Equal(t, []string{"leave acme"}, h.account.changes)
	o, err := h.Overview(t.Context())
	require.NoError(t, err)
	assert.Len(t, o.Joined, 1, "this PC forgets it by Leave, which can be retried alone")

	require.NoError(t, h.Leave(t.Context(), "acme"))
	assert.Equal(t, []string{"leave acme"}, h.account.changes, "forgetting does not leave again")
	o, err = h.Overview(t.Context())
	require.NoError(t, err)
	assert.Empty(t, o.Joined)
}

func TestLeaveMembership_ARefusalChangesNothing(t *testing.T) {
	h := newHub(t, noa)
	_, err := h.Join(t.Context(), "acme")
	require.NoError(t, err)
	h.account.err = errors.New("last owner")

	assert.EqualError(t, h.LeaveMembership(t.Context(), "acme"), "last owner")

	h.account.err = nil
	o, err := h.Overview(t.Context())
	require.NoError(t, err)
	assert.Len(t, o.Joined, 1)
}

func TestLeaveMembership_NeedsASignedInAccount(t *testing.T) {
	h := newHub(t, noa)
	_, err := h.Join(t.Context(), "acme")
	require.NoError(t, err)
	h.account.orgs, h.account.changes = nil, nil

	assert.ErrorIs(t, h.LeaveMembership(t.Context(), "acme"), organization.ErrSignedOut)
	assert.Empty(t, h.account.changes)
}

func TestLeave_AnotherOrganizationKeepsTheCurrentOne(t *testing.T) {
	h := newHub(t, noa)
	_, err := h.Join(t.Context(), "acme")
	require.NoError(t, err)
	_, err = h.Join(t.Context(), "globex")
	require.NoError(t, err)

	require.NoError(t, h.Leave(t.Context(), "acme"))
	o, err := h.Overview(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "globex", o.Current)
	require.Len(t, o.Joined, 1)
	assert.Equal(t, "globex", o.Joined[0].ID)
}

func TestFollow_FailsWithAnAccountThatFailsToList(t *testing.T) {
	h := newHub(t)
	h.account.err = errorx.New(errorx.KindUnavailable, "garam.sh did not answer")
	_, err := h.Follow(t.Context())
	assert.Equal(t, errorx.KindUnavailable, errorx.KindOf(err))
}

func TestBotUsage_IsTheAccountsAndNeedsASignedInAccount(t *testing.T) {
	h := newHub(t, noa)
	h.account.usage = organization.BotUsage{Period: "2026-12-01",
		Notices: []organization.UsageNotice{{Kind: "disk-full", At: time.Unix(60, 0).UTC(), Bot: "rev"}}}
	got, err := h.BotUsage(t.Context(), "acme")
	require.NoError(t, err)
	assert.Equal(t, h.account.usage, got)

	h.account.orgs = nil
	_, err = h.BotUsage(t.Context(), "acme")
	assert.ErrorIs(t, err, organization.ErrSignedOut)
}

func TestMembers_AreTheAccountsAndNeedASignedInAccount(t *testing.T) {
	h := newHub(t, noa)
	h.account.members = []organization.Member{{ID: "grn:user:u-1", Name: "Sam", Role: "owner", You: true}}
	got, err := h.Members(t.Context(), "acme")
	require.NoError(t, err)
	assert.Equal(t, h.account.members, got)

	h.account.orgs = nil
	_, err = h.Members(t.Context(), "acme")
	assert.ErrorIs(t, err, organization.ErrSignedOut)
}

func TestMemberChanges_GoToTheAccountAndNeedASignedInAccount(t *testing.T) {
	h := newHub(t, noa)
	require.NoError(t, h.SetMemberRole(t.Context(), "acme", "grn:user:u-2", "admin"))
	require.NoError(t, h.RemoveMember(t.Context(), "acme", "grn:user:u-3"))
	require.NoError(t, h.TransferOwnership(t.Context(), "acme", "grn:user:u-4"))
	assert.Equal(t, []string{
		"role acme grn:user:u-2 admin",
		"remove acme grn:user:u-3",
		"transfer acme grn:user:u-4",
	}, h.account.changes)

	h.account.orgs, h.account.changes = nil, nil
	assert.ErrorIs(t, h.SetMemberRole(t.Context(), "acme", "grn:user:u-2", "admin"), organization.ErrSignedOut)
	assert.ErrorIs(t, h.RemoveMember(t.Context(), "acme", "grn:user:u-3"), organization.ErrSignedOut)
	assert.ErrorIs(t, h.TransferOwnership(t.Context(), "acme", "grn:user:u-4"), organization.ErrSignedOut)
	assert.Empty(t, h.account.changes, "nothing reaches the account while signed out")
}

func TestRole_IsTheAccountsInTheOrganizationAndNeedsASignedInAccount(t *testing.T) {
	h := newHub(t, noa)
	h.account.role = "admin"
	got, err := h.Role(t.Context(), "acme")
	require.NoError(t, err)
	assert.Equal(t, "admin", got)

	h.account.orgs = nil
	_, err = h.Role(t.Context(), "acme")
	assert.ErrorIs(t, err, organization.ErrSignedOut)
}

func kept(t *testing.T, h *hub) (string, []string) {
	t.Helper()
	o, err := h.Overview(t.Context())
	require.NoError(t, err)
	names := []string{}
	for _, j := range o.Joined {
		names = append(names, j.Name)
	}
	return o.Current, names
}

func TestFollow_KeepsEveryOrganizationOfTheAccountAndChoosesTheFirstByName(t *testing.T) {
	h := newHub(t)
	gone, err := h.Follow(t.Context())
	require.NoError(t, err)
	assert.Empty(t, gone)
	current, names := kept(t, h)
	assert.Equal(t, "acme", current)
	assert.ElementsMatch(t, []string{"Acme", "Globex"}, names)

	h.account.orgs = []organization.Organization{{ID: "acme", Name: "Acme Corp"}, globex}
	_, err = h.Follow(t.Context())
	require.NoError(t, err)
	_, names = kept(t, h)
	assert.ElementsMatch(t, []string{"Acme Corp", "Globex"}, names)
}

func TestFollow_LeavesAChoiceAsItIsAndReturnsToTheOneLastChosen(t *testing.T) {
	h := newHub(t)
	_, err := h.Follow(t.Context())
	require.NoError(t, err)
	require.NoError(t, h.Choose(t.Context(), "globex"))
	_, err = h.Follow(t.Context())
	require.NoError(t, err)
	current, _ := kept(t, h)
	assert.Equal(t, "globex", current)

	require.NoError(t, h.Leave(t.Context(), "globex"))
	current, _ = kept(t, h)
	assert.Equal(t, "acme", current, "another is chosen, and none is left empty")

	_, err = h.Follow(t.Context())
	require.NoError(t, err)
	require.NoError(t, h.Choose(t.Context(), ""))
	_, err = h.Follow(t.Context())
	require.NoError(t, err)
	current, _ = kept(t, h)
	assert.Equal(t, "globex", current, "the one last chosen comes before the first by name")
}

func TestFollow_AnswersWhatAWholeListNoLongerHoldsAndNothingElse(t *testing.T) {
	h := newHub(t)
	_, err := h.Follow(t.Context())
	require.NoError(t, err)

	h.account.orgs, h.account.err = []organization.Organization{acme}, errors.New("half a list")
	gone, err := h.Follow(t.Context())
	require.Error(t, err)
	assert.Empty(t, gone)
	h.account.orgs, h.account.err = nil, nil
	gone, err = h.Follow(t.Context())
	require.NoError(t, err)
	assert.Empty(t, gone, "signed out reads nothing")
	_, names := kept(t, h)
	assert.Len(t, names, 2)

	h.account.orgs = []organization.Organization{acme}
	gone, err = h.Follow(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{"globex"}, gone)
}

func TestUnconfirm_HoldsUntilTheListIsRead(t *testing.T) {
	h := newHub(t)
	require.NoError(t, h.Unconfirm(t.Context()))
	confirmed, err := h.Confirmed(t.Context())
	require.NoError(t, err)
	assert.False(t, confirmed)

	h.account.err = errors.New("unreachable")
	_, err = h.Follow(t.Context())
	require.Error(t, err)
	confirmed, err = h.Confirmed(t.Context())
	require.NoError(t, err)
	assert.False(t, confirmed)

	h.account.err = nil
	_, err = h.Follow(t.Context())
	require.NoError(t, err)
	confirmed, err = h.Confirmed(t.Context())
	require.NoError(t, err)
	assert.True(t, confirmed)
}
