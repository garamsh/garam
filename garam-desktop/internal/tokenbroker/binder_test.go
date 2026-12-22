package tokenbroker_test

import (
	"context"
	"testing"
	"time"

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

func TestPrincipalFor_NamesTheActiveRegisteredBotOfTheSandboxAlone(t *testing.T) {
	b := tokenbroker.NewBinder(registrations{}, &platform{}, &apps{})

	principal, ok, err := b.PrincipalFor(t.Context(), egresssocket.ID("ann-local"), "REG1")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "grn:acme/iam/bot/ann", principal.Bot)
	acting, held, err := principal.Acting(t.Context())
	require.NoError(t, err)
	require.True(t, held)
	assert.Equal(t, registeredbot.Acting{Organization: "acme", Slug: "ann", Token: "ann-credential"}, acting)

	for name, sandbox := range map[string][2]string{
		"another registration's id":  {egresssocket.ID("ann-local"), "REG2"},
		"the bot's name, not its id": {egresssocket.ID("ann-local")[1:], "REG1"},
		"an ended registration":      {egresssocket.ID("dee-local"), "REG4"},
	} {
		_, ok, err := b.PrincipalFor(t.Context(), sandbox[0], sandbox[1])
		require.NoError(t, err, name)
		assert.False(t, ok, name)
	}

	lost, ok, err := b.PrincipalFor(t.Context(), egresssocket.ID("cy-local"), "REG3")
	require.NoError(t, err)
	require.True(t, ok, "a bot whose credential this PC lost is still a bot of this PC")
	_, held, err = lost.Acting(t.Context())
	require.NoError(t, err)
	assert.False(t, held, "and holds no credential to ask garam with")
}

// personal is the personal bots of a PC: pat, unless bots is set. err
// fails the read, declareErr the declaring, and declared counts it.
type personal struct {
	bots       []tokenbroker.PersonalBot
	err        error
	declareErr error
	declared   int
	slow       bool
}

func (p *personal) Declare(context.Context) error {
	p.declared++
	return p.declareErr
}

func (p *personal) PersonalBots(ctx context.Context) ([]tokenbroker.PersonalBot, error) {
	if p.slow {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if p.err != nil {
		return nil, p.err
	}
	if p.bots != nil {
		return p.bots, nil
	}
	return []tokenbroker.PersonalBot{{Bot: "pat-local", GRN: "grn:root/iam/bot/p1"}}, nil
}

var garamService = tokenbroker.Service{Audience: "codehub", Scope: []string{"read"}, Hosts: []string{"api.garam.example"},
	Header: tokenbroker.Header{Name: "Authorization", Scheme: "DPoP"}}

func TestBind_BindsTheServicesToEveryBotOfThisPCPersonalOnesIncluded(t *testing.T) {
	gw := &apps{}
	b := tokenbroker.NewBinder(registrations{}, &platform{}, gw,
		tokenbroker.WithServices(map[string]tokenbroker.Service{"garam": garamService}),
		tokenbroker.WithPersonalBots(&personal{}))

	require.NoError(t, b.Bind(t.Context()))

	bound := func(bot string) []string {
		var names []string
		for _, a := range b.Of(bot) {
			names = append(names, a.Connection)
		}
		return names
	}
	assert.Equal(t, []string{"garam", "mail", "drive"}, bound("ann-local"))
	assert.Equal(t, []string{"garam"}, bound("cy-local"), "a bot with no credential on this PC is bound the services, which need none")
	assert.Equal(t, []string{"garam"}, bound("pat-local"))
	assert.Empty(t, bound("dee-local"), "an ended registration is bound nothing")
	assert.Contains(t, gw.set[0], egress.App{Bot: "pat-local", Registration: "grn:root/iam/bot/p1", Organization: "root",
		Connection: "garam", Hosts: []string{"api.garam.example"}})
}

func TestBind_TheServiceAnswersTheConnectionOfItsNameAndNoOrganizationsOne(t *testing.T) {
	gw := &apps{}
	b := tokenbroker.NewBinder(registrations{}, &platform{}, gw,
		tokenbroker.WithServices(map[string]tokenbroker.Service{"drive": garamService}))

	require.NoError(t, b.Bind(t.Context()))

	for _, a := range b.Of("ann-local") {
		if a.Connection == "drive" {
			assert.Equal(t, []string{"api.garam.example"}, a.Hosts, "the organization's drive does not shadow the desktop's")
		}
	}
	assert.Len(t, b.Of("ann-local"), 2)
}

func TestBind_KeepsThePersonalBotsItHadWhereTheyCannotBeRead(t *testing.T) {
	gw := &apps{}
	p := &personal{}
	b := tokenbroker.NewBinder(registrations{}, &platform{}, gw,
		tokenbroker.WithServices(map[string]tokenbroker.Service{"garam": garamService}), tokenbroker.WithPersonalBots(p))
	require.NoError(t, b.Bind(t.Context()))

	p.err = errorx.New(errorx.KindUnavailable, "garam.sh did not answer")
	err := b.Bind(t.Context())

	require.Error(t, err)
	assert.Equal(t, []string{"garam"}, func() (n []string) {
		for _, a := range b.Of("pat-local") {
			n = append(n, a.Connection)
		}
		return
	}())
}

func TestPrincipalFor_NamesThePersonalBotByItsGRNAndSandbox(t *testing.T) {
	b := tokenbroker.NewBinder(registrations{}, &platform{}, &apps{}, tokenbroker.WithPersonalBots(&personal{}))
	require.NoError(t, b.Bind(t.Context()))

	principal, ok, err := b.PrincipalFor(t.Context(), egresssocket.ID("pat-local"), "grn:root/iam/bot/p1")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "grn:root/iam/bot/p1", principal.Bot)
	assert.Nil(t, principal.Acting, "a personal bot holds no credential")

	_, ok, err = b.PrincipalFor(t.Context(), egresssocket.ID("pat-local"), "grn:root/iam/bot/p2")
	require.NoError(t, err)
	assert.False(t, ok, "another bot's GRN")
}

func TestPrincipalFor_AnswersFromTheLastBindAndReadsNoList(t *testing.T) {
	p := &personal{}
	b := tokenbroker.NewBinder(registrations{}, &platform{}, &apps{}, tokenbroker.WithPersonalBots(p))

	_, ok, err := b.PrincipalFor(t.Context(), egresssocket.ID("pat-local"), "grn:root/iam/bot/p1")
	require.NoError(t, err)
	assert.False(t, ok, "a bot no Bind has read is not known")

	require.NoError(t, b.Bind(t.Context()))
	p.err = errorx.New(errorx.KindUnavailable, "garam.sh did not answer")
	for range 3 {
		_, ok, err = b.PrincipalFor(t.Context(), egresssocket.ID("pat-local"), "grn:root/iam/bot/p1")
		require.NoError(t, err)
		assert.True(t, ok, "a request neither reads garam's list nor loses the bot when garam is down")
	}
	assert.Equal(t, 1, p.declared, "only a Bind declares")
}

func TestBind_TwoPersonalBotsOfOneGRNAreBoundToNeitherAndTwoOfTheirOwnToBoth(t *testing.T) {
	gw := &apps{}
	p := &personal{bots: []tokenbroker.PersonalBot{
		{Bot: "pat-local", GRN: "grn:root/iam/bot/p1"}, {Bot: "quin-local", GRN: "grn:root/iam/bot/p1"},
		{Bot: "rae-local", GRN: "grn:root/iam/bot/p3"}, {Bot: "sol-local", GRN: "grn:root/iam/bot/p4"},
	}}
	b := tokenbroker.NewBinder(registrations{}, &platform{}, gw,
		tokenbroker.WithServices(map[string]tokenbroker.Service{"garam": garamService}), tokenbroker.WithPersonalBots(p))

	require.NoError(t, b.Bind(t.Context()))

	assert.Empty(t, b.Of("pat-local"), "a GRN two bots claim is neither's")
	assert.Empty(t, b.Of("quin-local"))
	assert.Len(t, b.Of("rae-local"), 1)
	assert.Len(t, b.Of("sol-local"), 1)
	for _, c := range []struct{ name, uid string }{{"pat-local", "grn:root/iam/bot/p1"}, {"quin-local", "grn:root/iam/bot/p1"}} {
		_, ok, err := b.PrincipalFor(t.Context(), egresssocket.ID(c.name), c.uid)
		require.NoError(t, err)
		assert.False(t, ok, c.name)
	}
	rae, ok, err := b.PrincipalFor(t.Context(), egresssocket.ID("rae-local"), "grn:root/iam/bot/p3")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "grn:root/iam/bot/p3", rae.Bot)
}

func TestPrincipalFor_RefusesAPersonalSandboxSentWithAnotherBotsUid(t *testing.T) {
	p := &personal{bots: []tokenbroker.PersonalBot{
		{Bot: "rae-local", GRN: "grn:root/iam/bot/p3"}, {Bot: "sol-local", GRN: "grn:root/iam/bot/p4"},
	}}
	b := tokenbroker.NewBinder(registrations{}, &platform{}, &apps{}, tokenbroker.WithPersonalBots(p))
	require.NoError(t, b.Bind(t.Context()))

	_, ok, err := b.PrincipalFor(t.Context(), egresssocket.ID("rae-local"), "grn:root/iam/bot/p4")

	require.NoError(t, err)
	assert.False(t, ok, "rae's workspace does not act as sol")
}

func TestBind_DeclaresBeforeItReadsAndBindsTheBotsWhoseDeclaringFailedOnceTheyAreDeclared(t *testing.T) {
	p := &personal{declareErr: errorx.New(errorx.KindUnavailable, "garam.sh did not answer")}
	gw := &apps{}
	b := tokenbroker.NewBinder(registrations{}, &platform{}, gw,
		tokenbroker.WithServices(map[string]tokenbroker.Service{"garam": garamService}), tokenbroker.WithPersonalBots(p))

	err := b.Bind(t.Context())

	require.Error(t, err)
	assert.Len(t, b.Of("pat-local"), 1, "the bots garam holds are bound whatever failed to be declared")
	assert.Equal(t, 1, p.declared)
}

func TestBind_AskedOfPersonalBotsWithinTheTimeOfOneRequestToGaram(t *testing.T) {
	t.Parallel()
	p := &personal{slow: true}
	b := tokenbroker.NewBinder(registrations{}, &platform{}, &apps{}, tokenbroker.WithPersonalBots(p))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)

	go func() { done <- b.Bind(ctx) }()

	select {
	case err := <-done:
		require.Error(t, err)
	case <-time.After(15 * time.Second):
		t.Fatal("Bind waited past the time of one request")
	}
}

func TestUnbind_TakesEveryAppFromTheGatewayAndForgetsTheBots(t *testing.T) {
	gw := &apps{}
	b := tokenbroker.NewBinder(registrations{}, &platform{}, gw)
	require.NoError(t, b.Bind(t.Context()))
	require.NotEmpty(t, gw.set[0])

	require.NoError(t, b.Unbind(t.Context()))

	assert.Empty(t, gw.set[len(gw.set)-1], "the gateway holds no app")
}
