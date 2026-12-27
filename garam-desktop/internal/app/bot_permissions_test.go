package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/orgpolicy"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	participantsqlite "github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	permissionsqlite "github.com/garamsh/garam/garam-desktop/internal/permission/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

type noBots struct{}

func (noBots) Declare(context.Context, participant.Declaration) error           { return nil }
func (noBots) Holds(context.Context, participant.Declaration) (bool, error)     { return false, nil }
func (noBots) Remove(context.Context, string) error                             { return nil }
func (noBots) SetHarness(context.Context, string, string, []string) error       { return nil }
func (noBots) SetModel(context.Context, string, string) error                   { return nil }
func (noBots) Kinds(context.Context) ([]participant.KindStatus, error)          { return nil, nil }
func (noBots) SetKind(context.Context, string, participant.WorkspaceKind) error { return nil }

// failingOn is a permission service whose Grant fails for one action.
type failingOn struct {
	permission.Service
	action permission.Action
}

func (f failingOn) Grant(ctx context.Context, g permission.Grant) error {
	if g.Action == f.action {
		return errors.New("disk full")
	}
	return f.Service.Grant(ctx, g)
}

type noHistory struct{}

func (noHistory) Received(context.Context, string, string) (string, bool, error) {
	return "", false, nil
}
func (noHistory) MailsSince(context.Context, string, time.Time) (int, error)   { return 0, nil }
func (noHistory) LettersSince(context.Context, string, time.Time) (int, error) { return 0, nil }
func (noHistory) RefusedMail(context.Context, string, string) (bool, error)    { return false, nil }

func botPermissions(t *testing.T) (*app.BotPermissionService, permission.Service, participant.Service) {
	t.Helper()
	db, err := store.Open(t.Context(), t.TempDir()+"/hub.db")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	people := participant.NewService(participantsqlite.New(db), noBots{})
	perms := permission.NewService(permissionsqlite.New(db), people, noHistory{}, time.Now)
	require.NoError(t, people.EnsureOwner(t.Context(), "Ada"))
	for _, name := range []string{"ann", "bob", "cal"} {
		_, err := people.CreateBot(t.Context(), participant.NewBot{Name: name})
		require.NoError(t, err)
	}
	require.NoError(t, participantsqlite.New(db).Add(t.Context(),
		participant.Participant{ID: "pat", Kind: participant.KindPerson, Name: "pat"}))
	return app.NewBotPermissionService(perms, people, nil, nil, nil), perms, people
}

func idOf(t *testing.T, people participant.Service, name string) string {
	t.Helper()
	all, err := people.List(t.Context())
	require.NoError(t, err)
	for _, p := range all {
		if p.Name == name {
			return p.ID
		}
	}
	require.FailNow(t, "no participant "+name)
	return ""
}

func TestBotPermissions_AllowThenTakeBack(t *testing.T) {
	svc, perms, people := botPermissions(t)
	ann, bob, cal := idOf(t, people, "ann"), idOf(t, people, "bob"), idOf(t, people, "cal")

	before, err := svc.Permissions(t.Context(), ann)
	require.NoError(t, err)
	assert.Empty(t, before.Senders)
	assert.Len(t, before.Others, 3)

	require.NoError(t, svc.Allow(t.Context(), ann, bob))
	after, err := svc.Permissions(t.Context(), ann)
	require.NoError(t, err)
	require.Len(t, after.Senders, 1)
	assert.Equal(t, bob, after.Senders[0].ID)
	assert.Equal(t, []permission.Action{permission.ActionMailSend}, after.Senders[0].Actions,
		"a bot is allowed to mail alone")
	assert.True(t, after.Senders[0].MailOnly)
	assert.Equal(t, cal, after.Others[0].ID)

	// The allow is the one the check reads.
	answer, err := perms.Check(t.Context(), bob, permission.ActionMailSend, ann, permission.About{})
	require.NoError(t, err)
	assert.Equal(t, permission.AnswerAllow, answer)

	require.NoError(t, svc.TakeBack(t.Context(), ann, bob))
	gone, err := svc.Permissions(t.Context(), ann)
	require.NoError(t, err)
	assert.Empty(t, gone.Senders)
	answer, err = perms.Check(t.Context(), bob, permission.ActionMailSend, ann, permission.About{})
	require.NoError(t, err)
	assert.NotEqual(t, permission.AnswerAllow, answer)
}

func TestBotPermissions_APersonIsAllowedEveryWayAndABotByMailAlone(t *testing.T) {
	svc, perms, people := botPermissions(t)
	ann, bob := idOf(t, people, "ann"), idOf(t, people, "bob")
	require.NoError(t, svc.Allow(t.Context(), ann, "pat"))
	require.NoError(t, svc.Allow(t.Context(), ann, bob))
	require.NoError(t, perms.SetSettings(t.Context(), permission.Settings{MailsPerHour: 7, WakeDepth: 2, Wakes: 3}))

	got, err := svc.Permissions(t.Context(), ann)
	require.NoError(t, err)
	require.Len(t, got.Senders, 2)
	assert.Equal(t, app.Sender{ID: bob, Name: "bob", Kind: participant.KindBot,
		Actions: []permission.Action{permission.ActionMailSend}, MailOnly: true}, got.Senders[0])
	assert.Equal(t, app.Sender{ID: "pat", Name: "pat", Kind: participant.KindPerson,
		Actions: []permission.Action{permission.ActionChatSend, permission.ActionMailSend, permission.ActionWake}}, got.Senders[1])
	assert.Equal(t, permission.Settings{MailsPerHour: 7, WakeDepth: 2, Wakes: 3}, got.Limits)
}

func TestBotPermissions_AllowIsAllOrNothing(t *testing.T) {
	_, perms, people := botPermissions(t)
	ann := idOf(t, people, "ann")
	svc := app.NewBotPermissionService(failingOn{Service: perms, action: permission.ActionWake}, people, nil, nil, nil)

	require.ErrorContains(t, svc.Allow(t.Context(), ann, "pat"), "disk full")

	for _, action := range []permission.Action{permission.ActionChatSend, permission.ActionMailSend} {
		who, err := perms.Principals(t.Context(), action, ann)
		require.NoError(t, err)
		assert.Empty(t, who, action)
	}
}

func TestBotPermissions_AllowRefusesWhatCannotBeTakenBack(t *testing.T) {
	svc, perms, people := botPermissions(t)
	ann := idOf(t, people, "ann")

	require.ErrorIs(t, svc.Allow(t.Context(), ann, ann), app.ErrNotAllowable)
	require.ErrorIs(t, svc.Allow(t.Context(), ann, participant.OwnerID), app.ErrNotAllowable)
	require.Error(t, svc.Allow(t.Context(), ann, "nobody"))
	require.Error(t, svc.Allow(t.Context(), "nobody", ann))

	who, err := perms.Principals(t.Context(), permission.ActionChatSend, ann)
	require.NoError(t, err)
	assert.Empty(t, who)
	_, err = svc.Permissions(t.Context(), "nobody")
	require.Error(t, err)
}

func TestBotPermissions_TheLimitsStandOverAnAllow(t *testing.T) {
	svc, perms, people := botPermissions(t)
	ann, bob := idOf(t, people, "ann"), idOf(t, people, "bob")
	require.NoError(t, svc.Allow(t.Context(), ann, bob))
	asks := func(action permission.Action) permission.Answer {
		answer, err := perms.Check(t.Context(), bob, action, ann, permission.About{})
		require.NoError(t, err)
		return answer
	}
	require.Equal(t, permission.AnswerAllow, asks(permission.ActionMailSend))

	assert.Equal(t, permission.AnswerDeny, asks(permission.ActionChatSend), "a bot does not chat a bot")
	assert.Equal(t, permission.AnswerDeny, asks(permission.ActionWake), "a bot does not wake a bot")

	require.NoError(t, perms.SetSettings(t.Context(), permission.Settings{MailsPerHour: 0, WakeDepth: 8, Wakes: 32}))
	assert.Equal(t, permission.AnswerDeny, asks(permission.ActionMailSend))
}

type listedConnectors struct {
	connectors.Service
	all []connectors.Connector
}

func (l listedConnectors) List(context.Context) ([]connectors.Connector, error) { return l.all, nil }

type listedSecrets struct {
	secret.Service
	all []secret.Secret
}

func (l listedSecrets) List(context.Context) ([]secret.Secret, error) { return l.all, nil }

// asking records what the tab asks the organizations.
type asking struct {
	orgpolicy.Service
	bot    string
	checks []orgpolicy.Check
}

func (a *asking) View(_ context.Context, bot string, checks []orgpolicy.Check) (orgpolicy.View, error) {
	a.bot, a.checks = bot, checks
	return orgpolicy.View{Organizations: []orgpolicy.Organization{{ID: "acme"}}}, nil
}

func TestBotPermissions_AsksTheOrganizationsAboutWhatTheBotIsGiven(t *testing.T) {
	_, perms, people := botPermissions(t)
	asked := &asking{}
	svc := app.NewBotPermissionService(perms, people, asked,
		listedConnectors{all: []connectors.Connector{
			{ID: "notes", Name: "Notes", Bots: []string{"ann"}},
			{ID: "mail", Name: "Mail", Bots: []string{"bob"}},
		}},
		listedSecrets{all: []secret.Secret{{
			ID: "key", Name: "Key", Sites: []string{"api.example.com:8443", "*.cdn.example"},
			Uses: []secret.Use{{Bot: "ann"}},
		}, {ID: "other", Name: "Other", Sites: []string{"b.example"}, Uses: []secret.Use{{Bot: "bob"}}}}})

	got, err := svc.Organizations(t.Context(), "ann", []string{"Docs.Example"})
	require.NoError(t, err)

	assert.Equal(t, "ann", asked.bot)
	assert.Equal(t, []orgpolicy.Check{
		{Action: orgpolicy.ToolCall, Target: "notes"},
		{Action: orgpolicy.SecretUse, Target: "key"},
		{Action: orgpolicy.SiteReach, Target: "api.example.com"},
		{Action: orgpolicy.SiteReach, Target: "docs.example"},
	}, asked.checks)
	assert.Equal(t, map[string]string{"notes": "Notes", "key": "Key"}, got.Labels)
	require.Len(t, got.Organizations, 1)
}
