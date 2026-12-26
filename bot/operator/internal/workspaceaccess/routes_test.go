package workspaceaccess_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
	"github.com/garamsh/garam/bot/pkg/sandboxworkspace"
)

// The workspace of a Bot whose accounts name model routes binds each of them where its provider takes
// bindings (operator ADR 0120), and is answered the gateway's listener at the path of the route its
// place takes now.
func TestAcquire_BindsTheBotsModelRoutesAndAnswersTheListenerAtTheRouteItsPlaceTakes(t *testing.T) {
	for name, test := range map[string]struct {
		bindings bool
		want     []workspace.SecretBinding
	}{
		"a provider that takes bindings": {bindings: true, want: []workspace.SecretBinding{
			{Placeholder: "{route:" + issuerRoute + "}", Secret: issuerRoute}, {Placeholder: "{route:openai}", Secret: "openai"}}},
		"control: a provider that takes none": {},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, options{secretBindings: test.bindings})
			declared := h.bot()
			declared.Accounts = []string{issuerRoute, "openai"}
			h.toolless(declared)
			p := h.instance(declared)

			answered := p.acquire()

			require.Equal(t, http.StatusOK, answered.status, answered.raw)
			var ws access.Workspace
			require.NoError(t, json.Unmarshal([]byte(answered.raw), &ws))
			assert.Equal(t, "https://gateway.invalid/v1/llm/anthropic/", ws.Model.BaseURL,
				"the listener's path of the route the place takes")
			held, err := h.provider.List(t.Context())
			require.NoError(t, err)
			require.Len(t, held, 1)
			assert.Equal(t, test.want, held[0].Spec.SecretBindings)
		})
	}
}

func TestAcquire_AnswersTheListenerAloneWhileThePlaceTakesNoRouteOfTheBot(t *testing.T) {
	h := newHarness(t, options{secretBindings: true})
	declared := h.bot()
	declared.Accounts = []string{issuerRoute}
	h.toolless(declared)
	h.issuer.mu.Lock()
	h.issuer.unavailable = true
	h.issuer.mu.Unlock()
	p := h.instance(declared)

	answered := p.acquire()

	require.Equal(t, http.StatusOK, answered.status, answered.raw)
	var ws access.Workspace
	require.NoError(t, json.Unmarshal([]byte(answered.raw), &ws))
	assert.Equal(t, "https://gateway.invalid/v1", ws.Model.BaseURL)
	refused := p.tokens()
	assert.Equal(t, http.StatusServiceUnavailable, refused.status, refused.raw)
	assert.Equal(t, access.CodeWaitingForGateway, refused.code, "no key until the place takes a route of the Bot")
}

// A model route's key is a paid API key, so a Bot whose paidKeys is not true binds none and is given
// no key, whatever its accounts name (interface 1 ACCT-2).
func TestAcquire_BindsNoRouteOfABotThatAllowsNoPaidKey(t *testing.T) {
	h := newHarness(t, options{secretBindings: true})
	declared := h.bot()
	declared.Accounts = []string{issuerRoute}
	declared.PaidKeys = false
	h.toolless(declared)
	p := h.instance(declared)

	answered := p.acquire()

	require.Equal(t, http.StatusOK, answered.status, answered.raw)
	var ws access.Workspace
	require.NoError(t, json.Unmarshal([]byte(answered.raw), &ws))
	assert.Equal(t, "https://gateway.invalid/v1", ws.Model.BaseURL, "the listener alone, at no route")
	held, err := h.provider.List(t.Context())
	require.NoError(t, err)
	require.Len(t, held, 1)
	assert.Empty(t, held[0].Spec.SecretBindings)
	refused := p.tokens()
	assert.Equal(t, access.CodeWaitingForGateway, refused.code, "no key for a Bot that allows none")
}

// A workspace of a provider that serves gateway hosts reaches the place's tool proxy through the egress
// gateway's proxy alone, so it is given the proxy, a NO_PROXY of the loopback names alone and the tool proxy's host (GATE-1).
func TestAcquire_GivesAGatewayHostsWorkspaceTheProxyAndTheToolProxysHost(t *testing.T) {
	h := newHarness(t, options{gatewayHosts: true})
	declared := h.bot()
	h.toolless(declared)
	p := h.instance(declared)

	answered := p.acquire()

	require.Equal(t, http.StatusOK, answered.status, answered.raw)
	held, err := h.provider.List(t.Context())
	require.NoError(t, err)
	require.Len(t, held, 1)
	assert.Equal(t, []string{gatewayToolHost}, held[0].Spec.GatewayHosts)
	// A read answers each value redacted (LIFE-2), so the names alone are read back.
	assert.Equal(t, map[string]string{
		"HTTPS_PROXY": workspace.Redacted, "https_proxy": workspace.Redacted,
		"NO_PROXY": workspace.Redacted, "no_proxy": workspace.Redacted,
	}, held[0].Spec.Env)
}

func TestAcquire_GivesAWorkspaceOfAProviderWithoutGatewayHostsNeitherProxyNorHost(t *testing.T) {
	h := newHarness(t, options{})
	declared := h.bot()
	h.toolless(declared)
	p := h.instance(declared)

	answered := p.acquire()

	require.Equal(t, http.StatusOK, answered.status, answered.raw)
	held, err := h.provider.List(t.Context())
	require.NoError(t, err)
	require.Len(t, held, 1)
	assert.Empty(t, held[0].Spec.GatewayHosts)
	assert.Empty(t, held[0].Spec.Env)
}

// serviceName is a service a Bot declares, and otherService one whose name a model provider has.
const (
	serviceName        = "codehub"
	servicePlaceholder = "{sandbox-route:codehub}"
	otherService       = "wiki"
)

// egressHost is a place's egress host that keeps what each workspace is given, and fails with err.
type egressHost struct {
	mu   sync.Mutex
	held map[workspace.Name]sandboxworkspace.Egress
	err  error
}

// Labels answers none, as no pass runs over it.
func (e *egressHost) Labels(context.Context) (map[workspace.Name]map[string]string, error) {
	return nil, nil
}

// CloseInternet closes a workspace whatever err is, as it reads and writes nothing else.
func (e *egressHost) CloseInternet(_ context.Context, name workspace.Name) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if egress, ok := e.held[name]; ok {
		egress.Internet = sandboxworkspace.InternetOff
		e.held[name] = egress
	}
	return nil
}

func (e *egressHost) SetEgress(_ context.Context, name workspace.Name, egress sandboxworkspace.Egress) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.err != nil {
		return e.err
	}
	e.held[name] = egress
	return nil
}

func (e *egressHost) Connections(_ context.Context, name workspace.Name) ([]sandboxworkspace.Connection, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.held[name].Connections, nil
}

// serving is a Bot that names a host, two services and the model provider it uses, at a place that says
// what its workspaces reach.
func serving(t *testing.T) (*harness, workspaceaccess.Declared, *egressHost) {
	t.Helper()
	host := &egressHost{held: map[workspace.Name]sandboxworkspace.Egress{}}
	h := newHarness(t, options{secretBindings: true, egress: host})
	h.issuer.providers = []string{otherService}
	declared := h.bot()
	declared.Accounts = []string{issuerRoute}
	declared.Hosts = []string{"example.org"}
	declared.Services = []workspaceaccess.DeclaredService{
		{Name: serviceName, Server: "https://hub.example", Scope: []string{"read"}}, {Name: otherService, Server: "https://wiki.example", Scope: []string{"read"}},
	}
	h.toolless(declared)
	return h, declared, host
}

// What a Bot may reach is given its workspace beside its spec, and a service it is connected to is
// answered its placeholder: one it is not is absent, so the runtime holds it unavailable instead of
// presenting a placeholder nothing replaces (bot ADR 0108).
func TestAcquire_GivesTheWorkspaceWhatItsBotMayReachAndAnswersTheServicesItIsConnectedTo(t *testing.T) {
	h, declared, host := serving(t)
	p := h.instance(declared)

	answered := p.acquire()

	require.Equal(t, http.StatusOK, answered.status, answered.raw)
	assert.Equal(t, map[string]string{serviceName: servicePlaceholder}, workspaceOf(t, answered).Services)
	held, err := h.provider.List(t.Context())
	require.NoError(t, err)
	require.Len(t, held, 1)
	assert.Equal(t, []workspace.SecretBinding{{Placeholder: "{route:" + issuerRoute + "}", Secret: issuerRoute}},
		held[0].Spec.SecretBindings, "the model providers its accounts name, and no service")
	assert.Equal(t, sandboxworkspace.Egress{
		Hosts: []string{"example.org"}, Internet: sandboxworkspace.InternetHeld,
		Connections: []sandboxworkspace.Connection{{Name: serviceName, Hosts: []string{"hub.example"}}},
	}, host.held[held[0].Name], "and no model provider's host")
	read := workspaceOf(t, p.call(http.MethodGet, mainPath, nil))
	assert.Equal(t, map[string]string{serviceName: servicePlaceholder}, read.Services, "a read answers what the acquire did")
}

func TestRead_AnswersTheServicesTheWorkspaceIsGivenAndNotTheOnesTheBotDeclaresNow(t *testing.T) {
	h, declared, host := serving(t)
	p := h.instance(declared)
	require.Equal(t, http.StatusOK, p.acquire().status)
	host.mu.Lock()
	clear(host.held)
	host.mu.Unlock()

	read := workspaceOf(t, p.call(http.MethodGet, mainPath, nil))

	assert.Empty(t, read.Services)
}

func TestAcquire_AWorkspaceWhoseReachCouldNotBeWrittenIsNotAcquired(t *testing.T) {
	h, declared, host := serving(t)
	host.err = errors.New("the API server is down")

	answered := h.instance(declared).acquire()

	assert.Equal(t, http.StatusServiceUnavailable, answered.status, answered.raw)
}

func TestAcquire_AWorkspaceToBeKeptFromTheInternetIsClosedThoughTheRestCannotBeWritten(t *testing.T) {
	h, declared, host := serving(t)
	p := h.instance(declared)
	require.Equal(t, http.StatusOK, p.acquire().status)
	host.mu.Lock()
	for name, egress := range host.held {
		egress.Internet = sandboxworkspace.InternetOn
		host.held[name] = egress
	}
	host.err = errors.New("the policy is refused")
	host.mu.Unlock()
	declared.HostsAlone = true
	h.toolless(declared)

	assert.Equal(t, http.StatusServiceUnavailable, p.acquire().status)

	host.mu.Lock()
	defer host.mu.Unlock()
	require.Len(t, host.held, 1)
	for _, egress := range host.held {
		assert.Equal(t, sandboxworkspace.InternetOff, egress.Internet)
	}
}
