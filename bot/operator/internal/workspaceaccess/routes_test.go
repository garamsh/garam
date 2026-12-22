package workspaceaccess_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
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

// A Bot's declared service the place reaches by a route of its gateway is bound in its workspace and
// answered the route's placeholder, and one it reaches by none is answered absent, with no binding, so the
// runtime holds it unavailable instead of presenting a placeholder nothing replaces (bot ADR 0108).
// serviceName is the service the place reaches by a route.
const (
	serviceName        = "codehub"
	servicePlaceholder = "{sandbox-route:codehub}"
	otherService       = "wiki"
)

func TestAcquire_BindsTheRouteOfEachServiceThePlaceReachesAndAnswersItsPlaceholder(t *testing.T) {
	for name, test := range map[string]struct {
		bindings    bool
		wantBound   []workspace.SecretBinding
		wantAnswers map[string]string
	}{
		"a provider that takes bindings": {
			bindings:    true,
			wantBound:   []workspace.SecretBinding{{Placeholder: servicePlaceholder, Secret: serviceName}},
			wantAnswers: map[string]string{serviceName: servicePlaceholder},
		},
		"control: a provider that takes none, which can bind nothing": {},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, options{secretBindings: test.bindings})
			h.issuer.routed = []string{serviceName}
			declared := h.bot()
			declared.Services = []string{serviceName, otherService}
			h.toolless(declared)
			p := h.instance(declared)

			answered := p.acquire()

			require.Equal(t, http.StatusOK, answered.status, answered.raw)
			var ws access.Workspace
			require.NoError(t, json.Unmarshal([]byte(answered.raw), &ws))
			assert.Equal(t, test.wantAnswers, ws.Services, "the service with a route; the one with none is absent")
			held, err := h.provider.List(t.Context())
			require.NoError(t, err)
			require.Len(t, held, 1)
			assert.Equal(t, test.wantBound, held[0].Spec.SecretBindings)
			read := p.call(http.MethodGet, mainPath, nil)
			assert.Equal(t, test.wantAnswers, workspaceOf(t, read).Services, "a read answers what the acquire did")
		})
	}
}

func TestRead_AnswersTheServicesTheWorkspaceIsBoundFor_NotTheRoutesThePlaceListsNow(t *testing.T) {
	h := newHarness(t, options{secretBindings: true})
	h.issuer.routed = []string{serviceName}
	declared := h.bot()
	declared.Services = []string{serviceName, otherService}
	h.toolless(declared)
	p := h.instance(declared)
	require.Equal(t, http.StatusOK, p.acquire().status)

	h.issuer.routed = []string{serviceName, otherService}

	read := workspaceOf(t, p.call(http.MethodGet, mainPath, nil))
	assert.Equal(t, map[string]string{serviceName: servicePlaceholder}, read.Services,
		"a route listed after the workspace was made is not answered: the workspace holds no binding for it")
}
