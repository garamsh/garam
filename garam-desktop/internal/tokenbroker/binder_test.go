package tokenbroker_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/garam-desktop/internal/tokenbroker"
	"github.com/garamsh/garam/lib/errorx"
)

// registrations are ann's and bea's with acme, cy's with acme whose
// credential this PC lost, dee's ended with acme and eve's with globex.
type registrations struct{}

func (registrations) List(context.Context) ([]registeredbot.Registration, error) {
	return []registeredbot.Registration{
		{ID: "REG1", Organization: "acme", Slug: "ann", Bot: "ann-local", State: registeredbot.StateActive, Credentialed: true},
		{ID: "REG2", Organization: "acme", Slug: "bea", Bot: "bea-local", State: registeredbot.StateActive, Credentialed: true},
		{ID: "REG3", Organization: "acme", Slug: "cy", Bot: "cy-local", State: registeredbot.StateActive},
		{ID: "REG4", Organization: "acme", Slug: "dee", Bot: "dee-local", State: registeredbot.StateEnded, Credentialed: true},
		{ID: "REG5", Organization: "globex", Slug: "eve", Bot: "eve-local", State: registeredbot.StateActive, Credentialed: true},
	}, nil
}

func (registrations) Acting(_ context.Context, bot string) (registeredbot.Acting, error) {
	switch bot {
	case "ann-local":
		return registeredbot.Acting{Organization: "acme", Slug: "ann", Token: "ann-credential"}, nil
	case "cy-local":
		return registeredbot.Acting{}, registeredbot.ErrNoCredential
	}
	return registeredbot.Acting{}, registeredbot.ErrNotRegistered
}

// platform answers acme's connections: mail for ann alone, drive for
// every bot, chat whose provider names no hosts and wiki for dee; and
// globex's as unreadable while fail is set.
type platform struct {
	garam
	fail error
}

func (p *platform) Connections(_ context.Context, org string) ([]tokenbroker.Connection, error) {
	if org == "globex" {
		if p.fail != nil {
			return nil, p.fail
		}
		return []tokenbroker.Connection{{Name: "crm", AllBots: true, Hosts: []string{"api.crm.example"}}}, nil
	}
	return []tokenbroker.Connection{
		{Name: "mail", Bots: []string{"grn:acme/iam/bot/ann"}, Hosts: []string{"gmail.googleapis.com"}},
		{Name: "drive", AllBots: true, Hosts: []string{"www.googleapis.com"}},
		{Name: "chat", AllBots: true},
		{Name: "wiki", Bots: []string{"grn:acme/iam/bot/dee", "grn:globex/iam/bot/ann"}, Hosts: []string{"wiki.example"}},
	}, nil
}

type apps struct{ set [][]egress.App }

func (a *apps) SetApps(_ context.Context, set []egress.App) error {
	a.set = append(a.set, set)
	return nil
}

func TestBind_BindsEachCredentialedRegisteredBotTheConnectionsItsAllowListsGrant(t *testing.T) {
	gw := &apps{}
	p := &platform{}
	b := tokenbroker.NewBinder(registrations{}, p, gw)

	require.NoError(t, b.Bind(t.Context()))

	want := []egress.App{
		{Bot: "ann-local", Registration: "REG1", Organization: "acme", Connection: "mail", Hosts: []string{"gmail.googleapis.com"}},
		{Bot: "ann-local", Registration: "REG1", Organization: "acme", Connection: "drive", Hosts: []string{"www.googleapis.com"}},
		{Bot: "bea-local", Registration: "REG2", Organization: "acme", Connection: "drive", Hosts: []string{"www.googleapis.com"}},
		{Bot: "eve-local", Registration: "REG5", Organization: "globex", Connection: "crm", Hosts: []string{"api.crm.example"}},
	}
	require.Len(t, gw.set, 1)
	assert.Equal(t, want, gw.set[0], "an allow list names a bot by its organization's GRN; a bot with no credential or an ended registration is bound none")
	assert.Equal(t, want[:2], b.Of("ann-local"))
	assert.Empty(t, b.Of("cy-local"))

	p.fail = errorx.New(errorx.KindUnavailable, "garam.sh did not answer")
	err := b.Bind(t.Context())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "globex")
	assert.Equal(t, want, gw.set[1], "an organization garam did not answer for keeps what it had")

	p.fail = errorx.New(errorx.KindPermissionDenied, "not a member")
	require.Error(t, b.Bind(t.Context()))
	assert.Equal(t, want[:3], gw.set[2], "an organization the owner may not read is bound nothing")
}

func TestActingFor_NamesTheActiveRegisteredBotOfTheSandboxAlone(t *testing.T) {
	b := tokenbroker.NewBinder(registrations{}, &platform{}, &apps{})

	acting, ok, err := b.ActingFor(t.Context(), egresssocket.ID("ann-local"), "REG1")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, registeredbot.Acting{Organization: "acme", Slug: "ann", Token: "ann-credential"}, acting)

	for name, sandbox := range map[string][2]string{
		"another registration's id":     {egresssocket.ID("ann-local"), "REG2"},
		"the bot's name, not its id":    {"ann-local", "REG1"},
		"an ended registration":         {egresssocket.ID("dee-local"), "REG4"},
		"a registration with no secret": {egresssocket.ID("cy-local"), "REG3"},
	} {
		_, ok, err := b.ActingFor(t.Context(), sandbox[0], sandbox[1])
		require.NoError(t, err, name)
		assert.False(t, ok, name)
	}
}
