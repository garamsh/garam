package permission_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/orgpolicy"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	participantsqlite "github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/garam-desktop/internal/permission/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// organizations is an orgpolicy.Service that decides each bot's
// action on a target as a test sets it.
type organizations struct {
	decided map[string]orgpolicy.Decision
}

func (o organizations) Decide(_ context.Context, bot string, a orgpolicy.Action, target string) (orgpolicy.Decision, error) {
	return o.decided[bot+"/"+string(a)+"/"+target], nil
}

func (organizations) Forget(context.Context, string) error { return nil }

func (organizations) View(context.Context, string, []orgpolicy.Check) (orgpolicy.View, error) {
	return orgpolicy.View{}, nil
}

func governed(t *testing.T, decided map[string]orgpolicy.Decision) permission.Service {
	t.Helper()
	db, err := store.Open(t.Context(), t.TempDir()+"/hub.db")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	people := participant.NewService(participantsqlite.New(db), bots{})
	require.NoError(t, people.EnsureOwner(t.Context(), "Ada"))
	_, err = people.CreateBot(t.Context(), participant.NewBot{Name: "ann"})
	require.NoError(t, err)
	return permission.NewService(sqlite.New(db), people, &history{}, func() time.Time { return now },
		permission.WithOrganizations(organizations{decided: decided}))
}

func TestAnOrganizationDenyOverridesAPCAllow(t *testing.T) {
	denies := orgpolicy.Decision{Covered: true}
	svc := governed(t, map[string]orgpolicy.Decision{
		"ann/tool-call/files":   denies,
		"ann/secret-use/key":    denies,
		"ann/site-reach/x.test": denies,
	})
	for action, resource := range map[permission.Action]string{
		permission.ActionToolCall: "files", permission.ActionSecretUse: "key",
	} {
		require.NoError(t, svc.Grant(t.Context(), permission.Grant{Principal: "ann", Action: action, Resource: resource}))
		answer, err := svc.Check(t.Context(), "ann", action, resource, permission.About{})
		require.NoError(t, err)
		assert.Equal(t, permission.AnswerDeny, answer, action)
	}
	answer, err := svc.Check(t.Context(), "ann", permission.ActionSiteReach, "x.test", permission.About{})
	require.NoError(t, err)
	assert.Equal(t, permission.AnswerDeny, answer)
}

func TestAnOrganizationDenyTurnsANeededGrantIntoADeny(t *testing.T) {
	svc := governed(t, map[string]orgpolicy.Decision{"ann/tool-call/files": {Covered: true}})
	answer, err := svc.Check(t.Context(), "ann", permission.ActionToolCall, "files", permission.About{})
	require.NoError(t, err)
	assert.Equal(t, permission.AnswerDeny, answer)
}

func TestAnOrganizationAllowLiftsNoPCRule(t *testing.T) {
	svc := governed(t, map[string]orgpolicy.Decision{
		"ann/tool-call/files": {Covered: true, Allow: true},
	})
	answer, err := svc.Check(t.Context(), "ann", permission.ActionToolCall, "files", permission.About{})
	require.NoError(t, err)
	assert.Equal(t, permission.AnswerNeedsGrant, answer, "an allow grants nothing the owner has not")

	require.NoError(t, svc.Grant(t.Context(), permission.Grant{Principal: "ann", Action: permission.ActionToolCall, Resource: "files"}))
	answer, err = svc.Check(t.Context(), "ann", permission.ActionToolCall, "files", permission.About{})
	require.NoError(t, err)
	assert.Equal(t, permission.AnswerAllow, answer)
}

func TestACheckNoOrganizationCoversIsThePCsAlone(t *testing.T) {
	svc := governed(t, nil)
	require.NoError(t, svc.Grant(t.Context(), permission.Grant{Principal: "ann", Action: permission.ActionToolCall, Resource: "files"}))
	answer, err := svc.Check(t.Context(), "ann", permission.ActionToolCall, "files", permission.About{})
	require.NoError(t, err)
	assert.Equal(t, permission.AnswerAllow, answer)
	answer, err = svc.Check(t.Context(), "ann", permission.ActionSiteReach, "x.test", permission.About{})
	require.NoError(t, err)
	assert.Equal(t, permission.AnswerAllow, answer)
}

func TestDenialGivesTheOrganizationsReasonAndNothingForAPCDeny(t *testing.T) {
	svc := governed(t, map[string]orgpolicy.Decision{
		"ann/tool-call/files":   {Covered: true, Reason: "the organization acme denies this"},
		"ann/tool-call/notes":   {Covered: true, Allow: true},
		"ann/site-reach/x.test": {},
	})
	reason, err := svc.Denial(t.Context(), "ann", permission.ActionToolCall, "files")
	require.NoError(t, err)
	assert.Equal(t, "the organization acme denies this", reason)

	for action, resource := range map[permission.Action]string{
		permission.ActionToolCall: "notes", permission.ActionSiteReach: "x.test", permission.ActionChatSend: "bob",
	} {
		reason, err = svc.Denial(t.Context(), "ann", action, resource)
		require.NoError(t, err)
		assert.Empty(t, reason, "%s %s", action, resource)
	}
}
