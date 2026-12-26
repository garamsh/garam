package workspaceaccess

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/sandboxworkspace"
)

// The services of the tests below, and a host a Bot names.
const (
	codehubService = "codehub"
	wikiService    = "wiki"
	namedHost      = "example.org"
	// hubHost is the host codehubService is served at.
	hubHost = "hub.example"
)

var (
	codehubDeclared   = DeclaredService{Name: codehubService, Server: "https://hub.example/git", Audience: hubHost, Scope: []string{"repo.read"}}
	wikiDeclared      = DeclaredService{Name: wikiService, Server: "https://wiki.example:8443", Audience: wikiService, Scope: []string{"read"}}
	codehubConnection = sandboxworkspace.Connection{Name: codehubService, Hosts: []string{hubHost}, PathPrefix: "/git/"}
	wikiConnection    = sandboxworkspace.Connection{Name: wikiService, Hosts: []string{"wiki.example:8443"}}
)

// providerNames are the model providers of a cluster, or its error.
type providerNames struct {
	names []string
	err   error
	reads *int
}

func (p providerNames) ProviderNames(context.Context) ([]string, error) {
	if p.reads != nil {
		*p.reads++
	}
	return p.names, p.err
}

// policies stands in for the provider's EgressPolicies.
type policies struct {
	mu    sync.Mutex
	held  map[workspace.Name]sandboxworkspace.Egress
	given int
	// err is the answer to every write but a close, and calls the writes asked, in their order.
	err   error
	calls []string
	// provider holds the workspaces whose labels are answered, and unread labels of ones it does not list.
	provider workspace.Provider
	unread   map[workspace.Name]map[string]string
	// refused is the workspace whose close is refused.
	refused workspace.Name
}

func (p *policies) Labels(ctx context.Context) (map[workspace.Name]map[string]string, error) {
	all, err := p.provider.List(ctx)
	if err != nil {
		return nil, err
	}
	labels := map[workspace.Name]map[string]string{}
	maps.Copy(labels, p.unread)
	for _, ws := range all {
		labels[ws.Name] = ws.Spec.Labels
	}
	return labels, nil
}

func (p *policies) CloseInternet(_ context.Context, name workspace.Name) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, "close "+string(name))
	if p.refused == name {
		return errors.New("the close is refused")
	}
	if egress, ok := p.held[name]; ok {
		egress.Internet = sandboxworkspace.InternetOff
		p.held[name] = egress
	}
	return nil
}

func (p *policies) SetEgress(_ context.Context, name workspace.Name, egress sandboxworkspace.Egress) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, "set "+string(name))
	if p.err != nil {
		return p.err
	}
	if p.held == nil {
		p.held = map[workspace.Name]sandboxworkspace.Egress{}
	}
	p.held[name] = egress
	p.given++
	return nil
}

func (p *policies) Connections(_ context.Context, name workspace.Name) ([]sandboxworkspace.Connection, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.held[name].Connections, p.err
}

func announcing(announced, read bool) func() (bool, bool) {
	return func() (bool, bool) { return announced, read }
}

func TestEgressOf_INET1_GivesTheInternetOnlyWhereItIsAnnouncedAndTheBotIsNotKeptToItsHosts(t *testing.T) {
	for name, test := range map[string]struct {
		announced  func() (bool, bool)
		hostsAlone bool
		want       sandboxworkspace.Internet
	}{
		"announced":                         {announced: announcing(true, true), want: sandboxworkspace.InternetOn},
		"not announced":                     {announced: announcing(false, true), want: sandboxworkspace.InternetOff},
		"not read":                          {announced: announcing(false, false), want: sandboxworkspace.InternetHeld},
		"a place that reads none":           {want: sandboxworkspace.InternetHeld},
		"announced, its hosts alone":        {announced: announcing(true, true), hostsAlone: true, want: sandboxworkspace.InternetOff},
		"not read, its hosts alone":         {announced: announcing(false, false), hostsAlone: true, want: sandboxworkspace.InternetOff},
		"a place that reads none, likewise": {hostsAlone: true, want: sandboxworkspace.InternetOff},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := egressOf(t.Context(), Place{AnnouncedInternet: test.announced},
				Declared{Hosts: []string{namedHost}, HostsAlone: test.hostsAlone})

			require.NoError(t, err)
			assert.Equal(t, sandboxworkspace.Egress{Hosts: []string{namedHost}, Internet: test.want}, got)
		})
	}
}

func TestEgressOf_GivesNothingWhereTheClusterDoesNotAnnounceEgress(t *testing.T) {
	place := Place{
		Announced:         func(capability string) bool { return capability != capabilityEgress },
		AnnouncedInternet: announcing(true, true),
	}

	got, err := egressOf(t.Context(), place, Declared{Hosts: []string{namedHost}, Services: []DeclaredService{codehubDeclared}})

	require.NoError(t, err)
	assert.Equal(t, sandboxworkspace.Egress{}, got)
}

func TestEgressOf_ConnectsEachServiceAtItsServerAndNoneOfAModelProvidersName(t *testing.T) {
	declared := Declared{HostsAlone: true, Services: []DeclaredService{codehubDeclared, wikiDeclared}}

	got, err := egressOf(t.Context(), Place{Providers: providerNames{names: []string{"anthropic"}}}, declared)
	require.NoError(t, err)
	assert.Equal(t, sandboxworkspace.Egress{Connections: []sandboxworkspace.Connection{codehubConnection, wikiConnection}}, got,
		"a Bot of no host is given none, its services' by their connections alone")

	got, err = egressOf(t.Context(), Place{Providers: providerNames{names: []string{codehubService}}}, declared)
	require.NoError(t, err)
	assert.Equal(t, []sandboxworkspace.Connection{wikiConnection}, got.Connections)

	_, err = egressOf(t.Context(), Place{Providers: providerNames{err: errors.New("the API server is down")}}, declared)
	assert.Error(t, err, "a name that may be a provider's is not connected on a guess")
}

func TestConnectionOf_EndsThePrefixAtASegmentAndRefusesAServerNoConnectionCanName(t *testing.T) {
	for server, want := range map[string]struct {
		host, prefix string
		ok           bool
	}{
		"https://hub.example":        {host: hubHost, ok: true},
		"https://hub.example/":       {host: hubHost, ok: true},
		"https://hub.example:443/a":  {host: hubHost, prefix: "/a/", ok: true},
		"https://hub.example:80/a/b": {host: "hub.example:80", prefix: "/a/b/", ok: true},
		"http://hub.example":         {},
		"https://hub.example/%zz":    {},
		"":                           {},
	} {
		got, ok := connectionOf(DeclaredService{Name: codehubService, Server: server})
		assert.Equal(t, want.ok, ok, server)
		if ok {
			assert.Equal(t, sandboxworkspace.Connection{Name: codehubService, Hosts: []string{want.host}, PathPrefix: want.prefix}, got, server)
		}
	}
}

// withPolicies is h with an egress host of its own at its place.
func (h *pluginHarness) withPolicies(change func(*Place)) *policies {
	place := h.service.cfg.Places[sandboxworkspace.Name]
	held := &policies{provider: place.Provider}
	place.EgressHost, place.AnnouncedInternet = held, announcing(true, true)
	if change != nil {
		change(&place)
	}
	h.service.cfg.Places[sandboxworkspace.Name] = place
	return held
}

func TestSyncEgress_AChangedDeclarationReachesARunningWorkspaceWithoutAnAcquire(t *testing.T) {
	h := newPluginHarness(t)
	held := h.withPolicies(func(p *Place) { p.Plugins = nil })
	before, err := h.service.cfg.Places[sandboxworkspace.Name].Provider.Get(t.Context(), h.name)
	require.NoError(t, err)

	h.service.syncEgress(t.Context())
	assert.Equal(t, sandboxworkspace.Egress{Internet: sandboxworkspace.InternetOn}, held.held[h.name],
		"a place that carries no plugin is given it too")

	h.bots.set(func(d *Declared) { d.Hosts, d.HostsAlone = []string{namedHost}, true })
	h.service.syncEgress(t.Context())
	assert.Equal(t, sandboxworkspace.Egress{Hosts: []string{namedHost}}, held.held[h.name])
	after, err := h.service.cfg.Places[sandboxworkspace.Name].Provider.Get(t.Context(), h.name)
	require.NoError(t, err)
	assert.Equal(t, before, after, "the workspace is the one it was")
}

func TestSyncEgress_AWorkspaceToBeClosedIsClosedWhateverElseFails(t *testing.T) {
	for name, test := range map[string]struct {
		change func(*Place, *policies)
		bot    func(*Declared)
	}{
		"the policy's write is refused": {
			change: func(_ *Place, held *policies) { held.err = errors.New("the policy is refused") },
			bot:    func(d *Declared) { d.HostsAlone = true },
		},
		"the model providers are not read": {
			change: func(p *Place, _ *policies) { p.Providers = providerNames{err: errors.New("the API server is down")} },
			bot:    func(d *Declared) { d.HostsAlone, d.Services = true, []DeclaredService{codehubDeclared} },
		},
		"the internet is no longer announced, and the write is refused": {
			change: func(p *Place, held *policies) {
				p.AnnouncedInternet, held.err = announcing(false, true), errors.New("the policy is refused")
			},
			bot: func(*Declared) {},
		},
		"egress is no longer announced, and the write is refused": {
			change: func(p *Place, held *policies) {
				p.Announced, held.err = func(string) bool { return false }, errors.New("the policy is refused")
			},
			bot: func(*Declared) {},
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newPluginHarness(t)
			held := h.withPolicies(nil)
			h.service.syncEgress(t.Context())
			require.Equal(t, sandboxworkspace.InternetOn, held.held[h.name].Internet, "control: it was open")
			place := h.service.cfg.Places[sandboxworkspace.Name]
			test.change(&place, held)
			h.service.cfg.Places[sandboxworkspace.Name] = place
			h.bots.set(test.bot)

			h.service.syncEgress(t.Context())

			assert.Equal(t, sandboxworkspace.InternetOff, held.held[h.name].Internet)
		})
	}
}

// another gives the harness's Bot one more workspace.
func (h *pluginHarness) another(t *testing.T, attachment string) workspace.Name {
	t.Helper()
	provider := h.service.cfg.Places[sandboxworkspace.Name].Provider
	first, err := provider.Get(t.Context(), h.name)
	require.NoError(t, err)
	spec := first.Spec
	spec.Labels = labelsOf(sweepRelease, mira, miraUID, attachment)
	name := workspaceName(sweepRelease, mira, miraUID, attachment)
	_, _, err = provider.Create(t.Context(), name, spec)
	require.NoError(t, err)
	return name
}

func TestSyncs_CloseEveryWorkspaceBeforeAnyIsGivenAnythingAndReadTheProvidersOnceAPass(t *testing.T) {
	h := newPluginHarness(t)
	reads := 0
	held := h.withPolicies(func(p *Place) { p.Providers = providerNames{reads: &reads} })
	h.another(t, "second")
	h.bots.set(func(d *Declared) { d.HostsAlone, d.Services = true, []DeclaredService{codehubDeclared} })

	h.service.syncEgress(t.Context())

	require.Len(t, held.calls, 4)
	for i, prefix := range []string{"close ", "close ", "set ", "set "} {
		assert.True(t, strings.HasPrefix(held.calls[i], prefix), "%v", held.calls)
	}
	assert.Equal(t, 1, reads, "the egress pass")

	h.service.syncPlugins(t.Context())
	assert.Equal(t, 2, reads, "the plugin pass")
	h.service.syncEgress(t.Context())
	assert.Equal(t, 3, reads, "the next pass reads them again")
}

func TestSyncEgress_AHostNoPolicyCanNameIsLeftOutAndSaidAndTheOthersAreGiven(t *testing.T) {
	h := newPluginHarness(t)
	held := h.withPolicies(nil)
	log := &bytes.Buffer{}
	h.service.cfg.Log = slog.New(slog.NewTextHandler(log, nil))
	long := strings.Repeat("a", 64) + ".example"
	h.bots.set(func(d *Declared) {
		d.Hosts, d.HostsAlone = []string{long, namedHost}, true
		d.Services = []DeclaredService{{Name: codehubService, Server: "https://" + long, Audience: hubHost, Scope: []string{"repo.read"}}, wikiDeclared}
	})

	h.service.syncEgress(t.Context())

	assert.Equal(t, sandboxworkspace.Egress{
		Hosts: []string{namedHost}, Connections: []sandboxworkspace.Connection{wikiConnection},
	}, held.held[h.name])
	assert.Equal(t, 1, strings.Count(log.String(), long), log.String())
	h.service.syncPlugins(t.Context())
	assert.Equal(t, []string{codehubService}, h.bots.last(t).Services.Unavailable, "the Bot's condition names the service")
}

func TestSyncEgress_TheHostsNoPolicyCanNameAreLoggedOnlyWhereTheyChanged(t *testing.T) {
	h := newPluginHarness(t)
	h.withPolicies(nil)
	h.another(t, "second")
	log := &bytes.Buffer{}
	h.service.cfg.Log = slog.New(slog.NewTextHandler(log, nil))
	const first, second = "First.example", "Second.example"
	for _, step := range []struct {
		hosts []string
		lines int
	}{
		{hosts: []string{first}, lines: 1},
		{hosts: []string{first}},
		{hosts: []string{first, second}, lines: 1},
		{hosts: []string{second, namedHost, first}},
		{hosts: []string{namedHost}},
		{hosts: []string{first, second}, lines: 1},
	} {
		log.Reset()
		h.bots.set(func(d *Declared) { d.Hosts = step.hosts })

		h.service.syncEgress(t.Context())

		assert.Equal(t, step.lines, strings.Count(log.String(), "are not reached"), "%v: %s", step.hosts, log)
	}
	assert.Equal(t, []string{first}, h.service.unnamed.note(mira, Declared{UID: "another", Hosts: []string{first}}),
		"a Bot made again is another")
}

func TestSyncEgress_AWorkspaceWhoseSpecCannotBeReadIsClosedByItsLabels(t *testing.T) {
	h := newPluginHarness(t)
	held := h.withPolicies(nil)
	name := workspaceName(sweepRelease, mira, miraUID, "unread")
	held.unread = map[workspace.Name]map[string]string{name: labelsOf(sweepRelease, mira, miraUID, "unread")}
	held.held = map[workspace.Name]sandboxworkspace.Egress{name: {Internet: sandboxworkspace.InternetOn}}
	held.err = errors.New("the record is not read")
	h.bots.set(func(d *Declared) { d.HostsAlone = true })

	h.service.syncEgress(t.Context())

	assert.Equal(t, sandboxworkspace.InternetOff, held.held[name].Internet)
}

func TestSyncEgress_AWorkspaceThatCannotBeClosedKeepsNoOtherOpen(t *testing.T) {
	h := newPluginHarness(t)
	held := h.withPolicies(nil)
	names := []workspace.Name{h.name, h.another(t, "second"), h.another(t, "third")}
	slices.Sort(names)
	h.service.syncEgress(t.Context())
	// Only the close can close them now.
	held.refused, held.err = names[0], errors.New("the policy is refused")
	h.bots.set(func(d *Declared) { d.HostsAlone = true })

	h.service.syncEgress(t.Context())

	assert.Equal(t, sandboxworkspace.InternetOn, held.held[names[0]].Internet, "control: its close is refused")
	for _, name := range names[1:] {
		assert.Equal(t, sandboxworkspace.InternetOff, held.held[name].Internet)
	}
}

func TestSyncEgress_AConfinedBotLeftWithNoHostReachesNothing(t *testing.T) {
	h := newPluginHarness(t)
	held := h.withPolicies(nil)
	h.bots.set(func(d *Declared) { d.Hosts = []string{namedHost} })
	h.service.syncEgress(t.Context())
	require.Equal(t, sandboxworkspace.Egress{Hosts: []string{namedHost}, Internet: sandboxworkspace.InternetOn}, held.held[h.name],
		"control: it reached the host and the internet")

	h.bots.set(func(d *Declared) { d.Hosts, d.HostsAlone = nil, true })
	h.service.syncEgress(t.Context())

	assert.Equal(t, sandboxworkspace.Egress{}, held.held[h.name])
}

func TestSyncEgress_ABotMadeAgainGivesTheOldOnesWorkspaceNothing(t *testing.T) {
	h := newPluginHarness(t)
	held := h.withPolicies(nil)
	h.bots.set(func(d *Declared) { d.UID = "another" })

	h.service.syncEgress(t.Context())

	assert.Zero(t, held.given)
}

func TestSyncs_LeaveTheWorkspaceOfABotGaramDidNotDeclareAsItIs(t *testing.T) {
	h := newPluginHarness(t)
	held := h.withPolicies(nil)
	h.bots.set(func(d *Declared) { d.NotFromGaram, d.Hosts = true, []string{namedHost} })

	h.service.syncEgress(t.Context())
	h.service.syncPlugins(t.Context())

	assert.Zero(t, held.given)
	h.bots.mu.Lock()
	defer h.bots.mu.Unlock()
	assert.Empty(t, h.bots.written, "nothing is written to its status")
}

func TestSyncEgress_AServiceOfAnAudienceOfThePlacesOwnIsNotConnected(t *testing.T) {
	h := newPluginHarness(t)
	held := h.withPolicies(nil)
	issuer, err := h.service.credentials.issuerURL(t.Context())
	require.NoError(t, err)
	h.service.cfg.ServiceAudiences = []string{"garam-connector"}
	for _, audience := range []string{h.service.cfg.Audience, "garam-connector", issuer} {
		own := codehubDeclared
		own.Audience = audience
		h.bots.set(func(d *Declared) { d.Services = []DeclaredService{own, wikiDeclared} })

		h.service.syncEgress(t.Context())

		assert.Equal(t, []sandboxworkspace.Connection{wikiConnection}, held.held[h.name].Connections, audience)
	}
}

func TestSyncs_AServiceOfNoScopeIsNotConnectedAndSaidUnavailable(t *testing.T) {
	h := newPluginHarness(t)
	held := h.withPolicies(nil)
	unscoped := codehubDeclared
	unscoped.Scope = nil
	h.bots.set(func(d *Declared) { d.Services = []DeclaredService{unscoped, wikiDeclared} })

	h.service.syncEgress(t.Context())
	h.service.syncPlugins(t.Context())

	assert.Equal(t, []sandboxworkspace.Connection{wikiConnection}, held.held[h.name].Connections)
	assert.Equal(t, []string{codehubService}, h.bots.last(t).Services.Unavailable)
}

func TestGiveEgress_AClusterWithoutTheDefinitionIsGivenNoneAndAnotherFailureIsAnswered(t *testing.T) {
	h := newPluginHarness(t)
	held := h.withPolicies(nil)
	at := target{name: h.name, place: h.service.cfg.Places[sandboxworkspace.Name]}

	held.err = sandboxworkspace.ErrNoEgressPolicies
	assert.NoError(t, h.service.giveEgress(t.Context(), at, mira, Declared{}))
	held.err = errors.New("the API server is down")
	assert.Error(t, h.service.giveEgress(t.Context(), at, mira, Declared{}))
}

func TestSyncPlugins_STA3_TheBotsServicesConditionSaysWhichServiceIsNotConnectedAndWhy(t *testing.T) {
	both := []DeclaredService{wikiDeclared, codehubDeclared}
	for name, test := range map[string]struct {
		connections []sandboxworkspace.Connection
		providers   ProviderNames
		services    []DeclaredService
		want        *ServicesReport
	}{
		"each service is connected": {
			connections: []sandboxworkspace.Connection{codehubConnection, wikiConnection}, services: both, want: &ServicesReport{},
		},
		"one is not": {
			connections: []sandboxworkspace.Connection{codehubConnection}, services: both,
			want: &ServicesReport{Unavailable: []string{wikiService}},
		},
		"one has the name of a model provider": {
			connections: []sandboxworkspace.Connection{codehubConnection}, services: both,
			providers: providerNames{names: []string{wikiService}},
			want:      &ServicesReport{Unavailable: []string{wikiService}, ProviderNamed: []string{wikiService}},
		},
		"a Bot that declares none has no condition": {connections: []sandboxworkspace.Connection{codehubConnection}},
	} {
		t.Run(name, func(t *testing.T) {
			h := newPluginHarness(t)
			held := h.withPolicies(func(p *Place) { p.Providers = test.providers })
			require.NoError(t, held.SetEgress(t.Context(), h.name, sandboxworkspace.Egress{Connections: test.connections}))
			h.bots.set(func(d *Declared) { d.Services = test.services })

			h.pass()

			assert.Equal(t, test.want, h.bots.last(t).Services)
		})
	}
}
