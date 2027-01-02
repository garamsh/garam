package app

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/lib/session"
	"github.com/garamsh/garam/lib/session/issuertest"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/organization"
	"github.com/garamsh/garam/garam-desktop/internal/skill"
	skillsqlite "github.com/garamsh/garam/garam-desktop/internal/skill/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// orgSkill is one skill of the fake garam's organization acme.
type orgSkill struct {
	// status other than 200 is what a read is answered with.
	status int
	// routeless answers 404 with no problem, as a server without the
	// route does.
	routeless bool
	latest    int
	// hangs answers nothing until the request is given up.
	hangs bool
}

// orgGaram is a garam that answers an organization's skills in use, and
// keeps what it was asked of them.
type orgGaram struct {
	mu     sync.Mutex
	skills map[string]orgSkill
	asked  []string
	srv    *httptest.Server
	// who is the person the session is of, u-1 where empty.
	who string
	// whoFails answers nobody who is signed in.
	whoFails bool
	// whoAsked is how often that was asked.
	whoAsked int
}

func (g *orgGaram) signIn(who string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.who = who
}

func (g *orgGaram) me() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return cmp.Or(g.who, "u-1")
}

func (g *orgGaram) set(id string, s orgSkill) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.skills[id] = s
}

func (g *orgGaram) requests() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.asked...)
}

// orgWords is the text of the version of a skill of the fake.
func orgWords(id string, version int) string {
	return "Words of " + id + " " + string(rune('0'+version)) + ".\n"
}

func (g *orgGaram) current(w http.ResponseWriter, r *http.Request, id string) {
	g.mu.Lock()
	s, known := g.skills[id]
	g.asked = append(g.asked, r.Method+" "+id+"?"+r.URL.RawQuery)
	g.mu.Unlock()
	if s.hangs {
		<-r.Context().Done()
		return
	}
	version := s.latest
	if asked := r.URL.Query().Get("accepted"); asked != "" {
		version = int(asked[0] - '0')
	}
	w.Header().Set("Content-Type", "application/json")
	status := s.status
	switch {
	case !known || version > s.latest:
		status = http.StatusNotFound
	case status == 0:
		status = http.StatusOK
	}
	if s.routeless {
		http.NotFound(w, r)
		return
	}
	w.WriteHeader(status)
	if status != http.StatusOK {
		_, _ = w.Write([]byte(`{"detail":"refused"}`))
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"name": strings.ToUpper(id), "summary": "When " + id + ".", "body": orgWords(id, version),
		"version": version, "latest": s.latest,
	})
}

// orgSignedIn is a fake garam and a client signed in to it.
func orgSignedIn(t *testing.T) (*orgGaram, *account.Client) {
	t.Helper()
	g := &orgGaram{skills: map[string]orgSkill{}}
	issuer := issuertest.New()
	g.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/api")
		id, isCurrent := strings.CutSuffix(strings.TrimPrefix(path, "/v1/orgs/acme/skills/"), "/current")
		switch {
		case issuertest.Handles(path):
			issuer.ServeHTTP(w, r)
		case isCurrent:
			g.current(w, r, id)
		case path == "/v1/me":
			g.mu.Lock()
			g.whoAsked++
			fails := g.whoFails
			g.mu.Unlock()
			if fails {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"grn":"grn:user:` + g.me() + `","nickname":"sam"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(g.srv.Close)
	path := filepath.Join(t.TempDir(), "credentials")
	client := account.New(session.New(account.App, g.srv.URL, path, g.srv.Client()))
	shown, err := client.StartSignIn(t.Context())
	require.NoError(t, err)
	status, err := issuertest.Approve(g.srv.Client(), shown.URL)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	require.NoError(t, client.FinishSignIn(t.Context()))
	return g, client
}

// signedIn is the account a screen reads while g has it signed in.
func signedIn(g *orgGaram) string { return "grn:user:" + g.me() }

// listedOrgs are the organizations this PC lists.
type listedOrgs []string

func (l listedOrgs) Named(_ context.Context, id string) (string, error) {
	if !slices.Contains(l, id) {
		return "", organization.ErrUnknown
	}
	return id, nil
}

// referring is the person's skills over a fresh store, in which mira
// and noor are bots, read from a fake garam.
func referring(t *testing.T, personal skill.Personal) (
	*SkillService, ownSkills, *orgGaram, *account.Client, string,
) {
	t.Helper()
	g, client := orgSignedIn(t)
	path := filepath.Join(t.TempDir(), "hub.db")
	db, err := store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	for _, bot := range []string{"mira", "noor"} {
		_, err := db.ExecContext(t.Context(),
			"INSERT INTO participants (id, kind, name, role) VALUES (?, 'bot', ?, 'r')", bot, bot)
		require.NoError(t, err)
	}
	if personal == nil {
		personal = func(context.Context, string) (bool, error) { return true, nil }
	}
	kept := skill.NewService(skillsqlite.New(db), personal, time.Now)
	orgs := account.SkillAdmin{Client: client}
	return NewSkillService(kept, SkillSources{Applied: orgs, Listed: listedOrgs{"acme"}}), ownSkills{skills: kept, orgs: orgs}, g, client, path
}

// turnOn has mira read the skill id, at the version in use.
func turnOn(t *testing.T, s *SkillService, id string, target skill.Target) {
	t.Helper()
	shown, err := s.PreviewOrg(t.Context(), "acme", id)
	require.NoError(t, err)
	as, err := skill.SignedIn(t.Context(), s.from.Applied)
	require.NoError(t, err)
	require.NoError(t, s.AddOrg(t.Context(), as.Account(), "acme", id, shown.Seen, target))
}

func listedIDs(t *testing.T, o ownSkills, bot string) ([]string, int) {
	t.Helper()
	listed, err := o.List(t.Context(), bot)
	unread := 0
	if part, ok := err.(hubtool.UnreadSkills); ok {
		unread = part.N
	} else {
		require.NoError(t, err)
	}
	ids := []string{}
	for _, one := range listed {
		assert.Equal(t, "organization", one.From)
		ids = append(ids, one.ID)
	}
	return ids, unread
}

func TestOrgSkills_AreReadAtEachCallAtTheAcceptedVersionAndNeverKept(t *testing.T) {
	s, bots, garam, _, path := referring(t, nil)
	garam.set("mail", orgSkill{latest: 1})
	turnOn(t, s, "mail", skill.Target{Bots: []string{"mira"}})
	garam.set("mail", orgSkill{latest: 2})

	listed, err := bots.List(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, []hubtool.Skill{{ID: "mail", Name: "MAIL", Summary: "When mail.", From: "organization",
		Places: []hubtool.SkillPlace{{Kind: "bot"}}}}, listed)
	text, err := bots.Read(t.Context(), "mira", "mail")
	require.NoError(t, err)
	assert.Equal(t, orgWords("mail", 1), text.Body, "a newer version waits for the person")
	_, err = bots.Read(t.Context(), "noor", "mail")
	assert.ErrorIs(t, err, hubtool.ErrUnknownSkill)

	shown, err := s.OrgReferences(t.Context())
	require.NoError(t, err)
	require.Len(t, shown, 1)
	require.NotNil(t, shown[0].Newer)
	assert.Equal(t, orgWords("mail", 1), shown[0].Body)
	assert.Equal(t, orgWords("mail", 2), shown[0].Newer.Body)

	garam.set("mail", orgSkill{latest: 3})
	assert.ErrorIs(t, s.TakeOrgVersion(t.Context(), signedIn(garam), "acme", "mail", shown[0].Newer.Seen), skill.ErrChanged)
	shown, err = s.OrgReferences(t.Context())
	require.NoError(t, err)
	require.NoError(t, s.TakeOrgVersion(t.Context(), signedIn(garam), "acme", "mail", shown[0].Newer.Seen))
	text, err = bots.Read(t.Context(), "mira", "mail")
	require.NoError(t, err)
	assert.Equal(t, orgWords("mail", 3), text.Body)

	for _, request := range garam.requests() {
		assert.Regexp(t, `^GET mail\?(accepted=\d)?$`, request, "nothing is told the organization")
	}
	for _, file := range []string{path, path + "-wal"} {
		raw, err := os.ReadFile(file)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), "Words of")
		assert.NotContains(t, string(raw), "When mail.")
	}
}

func TestOrgSkills_AreNotAddedFromATextThatChangedSinceItWasShown(t *testing.T) {
	s, bots, garam, _, _ := referring(t, nil)
	garam.set("mail", orgSkill{latest: 1})
	shown, err := s.PreviewOrg(t.Context(), "acme", "mail")
	require.NoError(t, err)
	garam.set("mail", orgSkill{latest: 2})

	err = s.AddOrg(t.Context(), signedIn(garam), "acme", "mail", shown.Seen, skill.Target{AllBots: true})

	assert.ErrorIs(t, err, skill.ErrChanged)
	ids, _ := listedIDs(t, bots, "mira")
	assert.Empty(t, ids)
}

func TestOrgSkills_OffIsNotGivenAndOnAgainIsAndLostPermissionIsUnread(t *testing.T) {
	s, bots, garam, _, _ := referring(t, nil)
	garam.set("mail", orgSkill{latest: 1})
	turnOn(t, s, "mail", skill.Target{AllBots: true})

	garam.set("mail", orgSkill{latest: 1, status: http.StatusNotFound})
	ids, unread := listedIDs(t, bots, "mira")
	assert.Empty(t, ids)
	assert.Zero(t, unread)
	_, err := bots.Read(t.Context(), "mira", "mail")
	assert.ErrorIs(t, err, hubtool.ErrUnknownSkill)
	shown, err := s.OrgReferences(t.Context())
	require.NoError(t, err)
	require.Len(t, shown, 1)
	assert.Equal(t, skillGone, shown[0].State)
	assert.Empty(t, shown[0].Body)

	garam.set("mail", orgSkill{latest: 1})
	ids, _ = listedIDs(t, bots, "mira")
	assert.Equal(t, []string{"mail"}, ids)

	garam.set("mail", orgSkill{latest: 1, status: http.StatusForbidden})
	ids, unread = listedIDs(t, bots, "mira")
	assert.Empty(t, ids)
	assert.Equal(t, 1, unread)
	_, err = bots.Read(t.Context(), "mira", "mail")
	assert.ErrorIs(t, err, hubtool.ErrSkillsUnread)
	shown, err = s.OrgReferences(t.Context())
	require.NoError(t, err)
	assert.Equal(t, skillDenied, shown[0].State)

	require.NoError(t, s.RemoveOrg(t.Context(), signedIn(garam), "acme", "mail"))
	ids, unread = listedIDs(t, bots, "mira")
	assert.Empty(t, ids)
	assert.Zero(t, unread)
}

func TestOrgSkills_AServerWithoutTheRouteDoesNotSayASkillIsGone(t *testing.T) {
	s, bots, garam, _, _ := referring(t, nil)
	garam.set("mail", orgSkill{latest: 1})
	turnOn(t, s, "mail", skill.Target{AllBots: true})
	garam.set("mail", orgSkill{latest: 1, routeless: true})

	ids, unread := listedIDs(t, bots, "mira")

	assert.Empty(t, ids)
	assert.Equal(t, 1, unread)
	shown, err := s.OrgReferences(t.Context())
	require.NoError(t, err)
	require.Len(t, shown, 1)
	assert.Equal(t, skillUnread, shown[0].State)
}

func TestOrgSkills_SignedOutAndOfflineAreUnreadAndNeverSaidToBeNone(t *testing.T) {
	for name, cut := range map[string]func(t *testing.T, g *orgGaram, c *account.Client){
		"signed out": func(t *testing.T, _ *orgGaram, c *account.Client) {
			// The fake ends no session: the device forgets it anyway.
			_, _ = c.SignOut(t.Context())
		},
		"offline": func(_ *testing.T, g *orgGaram, _ *account.Client) { g.srv.Close() },
	} {
		t.Run(name, func(t *testing.T) {
			s, bots, garam, client, _ := referring(t, nil)
			garam.set("mail", orgSkill{latest: 1})
			turnOn(t, s, "mail", skill.Target{AllBots: true})
			cut(t, garam, client)
			before := len(garam.requests())

			ids, unread := listedIDs(t, bots, "mira")

			assert.Empty(t, ids)
			assert.Equal(t, 1, unread)
			_, err := bots.Read(t.Context(), "mira", "mail")
			assert.ErrorIs(t, err, hubtool.ErrSkillsUnread)
			assert.Len(t, garam.requests(), before)
			shown, err := s.OrgReferences(t.Context())
			require.NoError(t, err)
			require.Len(t, shown, 1)
			assert.Equal(t, skillUnread, shown[0].State, "not drawn as turned off")
			assert.Empty(t, shown[0].Body)
		})
	}
}

func TestOrgSkills_OneThatDoesNotAnswerIsGivenUpAndTheOthersAreListed(t *testing.T) {
	s, bots, garam, _, _ := referring(t, nil)
	garam.set("mail", orgSkill{latest: 1})
	garam.set("slow", orgSkill{latest: 1})
	turnOn(t, s, "mail", skill.Target{AllBots: true})
	turnOn(t, s, "slow", skill.Target{AllBots: true})
	garam.set("slow", orgSkill{latest: 1, hangs: true})
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()

	listed, err := bots.List(ctx, "mira")

	require.NoError(t, ctx.Err(), "given up well before the call was")
	assert.Equal(t, hubtool.UnreadSkills{N: 1}, err)
	require.Len(t, listed, 1)
	assert.Equal(t, "mail", listed[0].ID)
}

func TestOrgSkills_AreGivenToThePersonsOwnBotsAlone(t *testing.T) {
	personal := ownBots(namedParticipants{}, func(_ context.Context, bot string) (bool, error) {
		return bot == "sam", nil
	})
	s, bots, garam, _, _ := referring(t, personal)
	garam.set("mail", orgSkill{latest: 1})
	turnOn(t, s, "mail", skill.Target{AllBots: true})

	for bot, want := range map[string]int{
		"mira": 1, "sam": 0, "owner": 0, "team": 0, "errand-1": 0,
	} {
		ids, unread := listedIDs(t, bots, bot)
		assert.Len(t, ids, want, bot)
		assert.Zero(t, unread, bot)
		_, err := bots.Read(t.Context(), bot, "mail")
		assert.Equal(t, want == 1, err == nil, bot)
	}
}

func TestOrgSkills_AnotherAccountOfTheOrganizationIsGivenNoneOfThem(t *testing.T) {
	s, bots, garam, _, _ := referring(t, nil)
	garam.set("mail", orgSkill{latest: 1})
	turnOn(t, s, "mail", skill.Target{AllBots: true})
	shownBefore, err := s.PreviewOrg(t.Context(), "acme", "mail")
	require.NoError(t, err)

	stale := signedIn(garam)
	garam.signIn("u-2")
	before := len(garam.requests())

	ids, unread := listedIDs(t, bots, "mira")
	assert.Empty(t, ids)
	assert.Zero(t, unread)
	_, err = bots.Read(t.Context(), "mira", "mail")
	assert.ErrorIs(t, err, hubtool.ErrUnknownSkill)
	shown, err := s.OrgReferences(t.Context())
	require.NoError(t, err)
	assert.Empty(t, shown)
	assert.Len(t, garam.requests(), before, "the skill is not read for them")
	// A screen still showing the first person's changes nothing.
	for step, err := range map[string]error{
		"add":    s.AddOrg(t.Context(), stale, "acme", "mail", shownBefore.Seen, skill.Target{}),
		"take":   s.TakeOrgVersion(t.Context(), stale, "acme", "mail", shownBefore.Seen),
		"give":   s.GiveOrg(t.Context(), stale, "acme", "mail", skill.Target{}),
		"remove": s.RemoveOrg(t.Context(), stale, "acme", "mail"),
	} {
		assert.ErrorIs(t, err, organization.ErrOtherAccount, step)
	}
	assert.ErrorIs(t, s.TakeOrgVersion(t.Context(), signedIn(garam), "acme", "mail", shownBefore.Seen), skill.ErrUnknown)
	assert.ErrorIs(t, s.GiveOrg(t.Context(), signedIn(garam), "acme", "mail", skill.Target{}), skill.ErrUnknown)
	require.NoError(t, s.RemoveOrg(t.Context(), signedIn(garam), "acme", "mail"))

	garam.signIn("u-1")
	ids, _ = listedIDs(t, bots, "mira")
	assert.Equal(t, []string{"mail"}, ids, "the first person's stays theirs")
}

func TestOrgSkills_AsksWhoIsSignedInOnceForAList(t *testing.T) {
	s, bots, garam, _, _ := referring(t, nil)
	garam.set("mail", orgSkill{latest: 1})
	garam.set("news", orgSkill{latest: 1})
	turnOn(t, s, "mail", skill.Target{AllBots: true})
	turnOn(t, s, "news", skill.Target{AllBots: true})
	// The one in use is read too, which asks no more of who it is.
	garam.set("mail", orgSkill{latest: 2})
	asked := func() int { garam.mu.Lock(); defer garam.mu.Unlock(); return garam.whoAsked }

	before := asked()
	shown, err := s.OrgReferences(t.Context())
	require.NoError(t, err)
	require.Len(t, shown, 2)
	assert.NotNil(t, shown[0].Newer)
	assert.Equal(t, 1, asked()-before)

	before = asked()
	ids, _ := listedIDs(t, bots, "mira")
	assert.Len(t, ids, 2)
	assert.Equal(t, 1, asked()-before)
}

func TestOrgSkills_AnAccountOutsideTheOrganizationForgetsNothingOfAnothers(t *testing.T) {
	s, bots, garam, client, _ := referring(t, nil)
	garam.set("mail", orgSkill{latest: 1})
	turnOn(t, s, "mail", skill.Target{AllBots: true})
	left := LeftSkills(s.skills, account.SkillAdmin{Client: client})

	// u-2's list of organizations holds no acme, so this PC lets it go.
	garam.signIn("u-2")
	require.NoError(t, left(t.Context(), "acme"))
	garam.signIn("u-1")
	ids, _ := listedIDs(t, bots, "mira")
	assert.Equal(t, []string{"mail"}, ids)

	require.NoError(t, left(t.Context(), "acme"))
	ids, _ = listedIDs(t, bots, "mira")
	assert.Empty(t, ids, "one's own is forgotten as its organization is left")
}

func TestOrgSkills_AreShownAsUnreadWhereWhoIsSignedInCannotBeRead(t *testing.T) {
	s, _, garam, _, _ := referring(t, nil)
	garam.set("mail", orgSkill{latest: 1})
	turnOn(t, s, "mail", skill.Target{Bots: []string{"mira"}})
	garam.signIn("u-2")
	turnOn(t, s, "mail", skill.Target{Bots: []string{"noor"}})
	garam.mu.Lock()
	garam.whoFails = true
	garam.mu.Unlock()
	before := len(garam.requests())

	shown, err := s.OrgReferences(t.Context())

	require.NoError(t, err)
	require.Len(t, shown, 1)
	assert.Equal(t, skillUnread, shown[0].State)
	assert.Equal(t, []string{"mira", "noor"}, shown[0].Bots)
	assert.Empty(t, shown[0].Body)
	assert.Len(t, garam.requests(), before)
}

func TestOrgSkills_AreTurnedOnOnlyFromAnOrganizationThisPCLists(t *testing.T) {
	s, _, garam, _, _ := referring(t, nil)
	garam.set("mail", orgSkill{latest: 1})
	shown, err := s.PreviewOrg(t.Context(), "acme", "mail")
	require.NoError(t, err)
	s.from.Listed = listedOrgs{"other"}

	err = s.AddOrg(t.Context(), signedIn(garam), "acme", "mail", shown.Seen, skill.Target{AllBots: true})

	assert.ErrorIs(t, err, organization.ErrUnknown)
	kept, err := s.OrgReferences(t.Context())
	require.NoError(t, err)
	assert.Empty(t, kept)
}
