package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

type oneRegistration bool

func (o oneRegistration) Active(context.Context, string) (registeredbot.Registration, bool, error) {
	return registeredbot.Registration{Organization: "acme", Slug: "keeper"}, bool(o), nil
}

// ownedGaram is garam where owner owns the bot and the signed-in person
// is grn:user/ada.
type ownedGaram struct {
	registeredbot.Platform
	owner string
	err   error
}

func (ownedGaram) Identity(context.Context) (string, error) { return "grn:user/ada", nil }

func (g ownedGaram) Get(context.Context, string, string) (registeredbot.Remote, error) {
	return registeredbot.Remote{Owner: g.owner}, nil
}

func (g ownedGaram) WorkerConnections(context.Context, string) ([]account.WorkerConnection, error) {
	return []account.WorkerConnection{
		{Name: "team", Provider: "slack", AllBots: true},
		{Name: "code", Provider: "github", Bots: []string{"grn:acme/iam/bot/keeper"}},
		{Name: "theirs", Provider: "github", Bots: []string{"grn:acme/iam/bot/other"}},
	}, g.err
}

func TestWorkerConnections_NamesTheAllowedOnesAndNothingElseOfThem(t *testing.T) {
	s := app.NewWorkerConnectionService(oneRegistration(true), ownedGaram{owner: "grn:user/ada"})

	got, err := s.Allowed(t.Context(), "bot-1")

	require.NoError(t, err)
	sent, err := json.Marshal(got)
	require.NoError(t, err)
	assert.JSONEq(t, `[{"name":"team","provider":"slack"},{"name":"code","provider":"github"}]`, string(sent))
}

func TestWorkerConnections_AreNoneForAnyoneButTheBotsOwner(t *testing.T) {
	for name, s := range map[string]*app.WorkerConnectionService{
		"another owns it":    app.NewWorkerConnectionService(oneRegistration(true), ownedGaram{owner: "grn:user/bo"}),
		"it is no org's bot": app.NewWorkerConnectionService(oneRegistration(false), ownedGaram{owner: "grn:user/ada"}),
	} {
		got, err := s.Allowed(t.Context(), "bot-1")
		require.NoError(t, err, name)
		assert.Empty(t, got, name)
	}
}

func TestWorkerConnections_SaysWhereTheyCannotBeRead(t *testing.T) {
	unread := errors.New("unreachable")
	s := app.NewWorkerConnectionService(oneRegistration(true), ownedGaram{owner: "grn:user/ada", err: unread})

	_, err := s.Allowed(t.Context(), "bot-1")
	require.ErrorIs(t, err, unread)

	signedOut := app.NewWorkerConnectionService(oneRegistration(true), nil)
	_, err = signedOut.Allowed(t.Context(), "bot-1")
	require.Error(t, err)
}
