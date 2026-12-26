package permission_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	participantsqlite "github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/garam-desktop/internal/permission/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// standings answers each bot's standing and, for an active one, its
// organization's channel, or an error where one is set.
type standings struct {
	standing map[string]permission.Standing
	err      error
}

func (s standings) Standing(_ context.Context, bot string) (permission.Standing, string, error) {
	if s.err != nil {
		return "", "", s.err
	}
	st := s.standing[bot]
	if st == permission.StandingActive {
		return st, "org:acme", nil
	}
	return st, "", nil
}

func registered(t *testing.T, st standings) (permission.Service, map[string]string) {
	t.Helper()
	db, err := store.Open(t.Context(), t.TempDir()+"/hub.db")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	people := participant.NewService(participantsqlite.New(db), bots{})
	require.NoError(t, people.EnsureOwner(t.Context(), "Ada"))
	require.NoError(t, people.EnsureCorrespondent(t.Context(), "org:acme", "acme"))
	require.NoError(t, people.EnsureCorrespondent(t.Context(), "org:other", "other"))
	ids := map[string]string{"owner": participant.OwnerID, "acme": "org:acme", "other": "org:other"}
	for _, name := range []string{"personal", "reg", "reg2", "gone", "left"} {
		b, err := people.CreateBot(t.Context(), participant.NewBot{Name: name})
		require.NoError(t, err)
		ids[name] = b.ID
	}
	standing := map[string]permission.Standing{}
	for name, s := range map[string]permission.Standing{
		"reg": permission.StandingActive, "reg2": permission.StandingActive, "gone": permission.StandingEnded,
		"left": permission.StandingLeft,
	} {
		standing[ids[name]] = s
	}
	st.standing = standing
	return permission.NewService(sqlite.New(db), people, &history{}, func() time.Time { return now },
		permission.WithRegistrations(st)), ids
}

// TestARegisteredBotSendsOnlyToItsOrganizationsChannel holds ADR 0084:
// for chat, mail and wake alike, a registered bot reaches the
// participant for its organization's members and nothing else on the
// PC, the owner's bots and the owner included, and a grant of the owner
// does not change it.
func TestARegisteredBotSendsOnlyToItsOrganizationsChannel(t *testing.T) {
	svc, ids := registered(t, standings{})
	for _, action := range []permission.Action{permission.ActionChatSend, permission.ActionMailSend, permission.ActionWake} {
		for _, to := range []string{"owner", "personal", "reg2", "other", "gone"} {
			require.NoError(t, svc.Grant(t.Context(), permission.Grant{Principal: ids["reg"], Action: action, Resource: ids[to]}))
			answer, err := svc.Check(t.Context(), ids["reg"], action, ids[to], permission.About{})
			require.NoError(t, err)
			assert.Equal(t, permission.AnswerDeny, answer, "%s to %s, though granted", action, to)
		}
	}
	answer, err := svc.Check(t.Context(), ids["reg"], permission.ActionMailSend, ids["acme"], permission.About{})
	require.NoError(t, err)
	assert.NotEqual(t, permission.AnswerDeny, answer, "its organization's channel is left to the PC's other rules")
}

// TestARegisteredBotIsSentToOnlyByTheOwnerAndItsChannel holds the other
// direction: the owner, who may open any bot on the PC, and the
// organization's channel reach it; a personal bot, another registered
// bot and another organization's channel do not.
func TestARegisteredBotIsSentToOnlyByTheOwnerAndItsChannel(t *testing.T) {
	svc, ids := registered(t, standings{})
	for from, want := range map[string]bool{"owner": true, "acme": true, "personal": false, "reg2": false, "other": false} {
		answer, err := svc.Check(t.Context(), ids[from], permission.ActionChatSend, ids["reg"], permission.About{})
		require.NoError(t, err)
		if want {
			assert.NotEqual(t, permission.AnswerDeny, answer, "from %s", from)
		} else {
			assert.Equal(t, permission.AnswerDeny, answer, "from %s", from)
		}
	}
}

func TestABotWhoseRegistrationEndedSendsAndIsSentNothing(t *testing.T) {
	svc, ids := registered(t, standings{})
	for _, pair := range [][2]string{{"gone", "owner"}, {"owner", "gone"}, {"personal", "gone"}, {"gone", "acme"}} {
		answer, err := svc.Check(t.Context(), ids[pair[0]], permission.ActionChatSend, ids[pair[1]], permission.About{})
		require.NoError(t, err)
		assert.Equal(t, permission.AnswerDeny, answer, "%v", pair)
	}
}

func TestABotThatLeftItsOrganizationTalksWithItsOwnerAlone(t *testing.T) {
	svc, ids := registered(t, standings{})
	for _, pair := range [][2]string{{"left", "owner"}, {"owner", "left"}} {
		answer, err := svc.Check(t.Context(), ids[pair[0]], permission.ActionChatSend, ids[pair[1]], permission.About{})
		require.NoError(t, err)
		assert.Equal(t, permission.AnswerAllow, answer, "%v", pair)
	}
	for _, pair := range [][2]string{{"personal", "left"}, {"left", "personal"}, {"left", "acme"}, {"acme", "left"}} {
		answer, err := svc.Check(t.Context(), ids[pair[0]], permission.ActionChatSend, ids[pair[1]], permission.About{})
		require.NoError(t, err)
		assert.Equal(t, permission.AnswerDeny, answer, "%v", pair)
	}
}

func TestAPersonalBotKeepsThePCsRulesAlone(t *testing.T) {
	svc, ids := registered(t, standings{})
	answer, err := svc.Check(t.Context(), ids["personal"], permission.ActionChatSend, ids["owner"], permission.About{})
	require.NoError(t, err)
	assert.Equal(t, permission.AnswerAllow, answer)
}

func TestAStandingThePCCannotReadRefuses(t *testing.T) {
	svc, ids := registered(t, standings{err: assert.AnError})
	_, err := svc.Check(t.Context(), ids["personal"], permission.ActionChatSend, ids["owner"], permission.About{})
	require.ErrorIs(t, err, assert.AnError)
}

// TestABotThatWorksForAnOrganizationIsGivenNothingOfTheOwners holds
// ADR-0394 decision 7: not by the owner's own grant, and not by one
// kept from before.
func TestABotThatWorksForAnOrganizationIsGivenNothingOfTheOwners(t *testing.T) {
	db, err := store.Open(t.Context(), t.TempDir()+"/hub.db")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	people := participant.NewService(participantsqlite.New(db), bots{})
	require.NoError(t, people.EnsureOwner(t.Context(), "Ada"))
	b, err := people.CreateBot(t.Context(), participant.NewBot{Name: "reg"})
	require.NoError(t, err)
	at := standings{standing: map[string]permission.Standing{}}
	svc := permission.NewService(sqlite.New(db), people, &history{}, func() time.Time { return now },
		permission.WithRegistrations(at),
		permission.WithModelKeys(func(_ context.Context, id string) (bool, error) { return id == "key", nil }))
	grants := []permission.Grant{
		{Principal: b.ID, Action: permission.ActionToolCall, Resource: "github"},
		{Principal: b.ID, Action: permission.ActionSecretUse, Resource: "token"},
		{Principal: b.ID, Action: permission.ActionSecretUse, Resource: "key"},
	}
	for _, g := range grants {
		require.NoError(t, svc.Grant(t.Context(), g))
	}

	for _, standing := range []permission.Standing{
		permission.StandingActive, permission.StandingEnded, permission.StandingLeft,
	} {
		at.standing[b.ID] = standing
		for _, g := range grants {
			answer, err := svc.Check(t.Context(), g.Principal, g.Action, g.Resource, permission.About{})
			require.NoError(t, err)
			if g.Resource == "key" {
				assert.Equal(t, permission.AnswerAllow, answer, "the member's model key, %s", standing)
				require.NoError(t, svc.Grant(t.Context(), g))
				continue
			}
			assert.Equal(t, permission.AnswerDeny, answer, "%s of %s", g.Resource, standing)
			assert.ErrorIs(t, svc.Grant(t.Context(), g), permission.ErrRegistered)
			require.NoError(t, svc.Revoke(t.Context(), g), "what was given can still be taken back")
			require.ErrorIs(t, svc.Grant(t.Context(), g), permission.ErrRegistered)
		}
	}
}
