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
)

const botPrincipal = "grn:acme/iam/bot/b-1"

// principals is a place that names whom each workspace acts for, as the agent-sandbox provider does on
// its Sandbox: a write reaches only a workspace the provider holds.
type principals struct {
	provider *provider

	mu      sync.Mutex
	written map[workspace.Name]string
	failing error
}

func (p *principals) SetPrincipal(ctx context.Context, name workspace.Name, principal string) error {
	if _, err := p.provider.Get(ctx, name); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.failing != nil {
		return p.failing
	}
	p.written[name] = principal
	return nil
}

func (p *principals) of(name workspace.Name) (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	principal, ok := p.written[name]
	return principal, ok
}

// A workspace is named for the Bot it acts for when it is acquired, so the egress gateway's token
// broker secrets are bound for it (garam root ADR-0344).
func TestAcquire_NamesWhomTheWorkspaceActsForWhereItsPlaceTakesIt(t *testing.T) {
	h := newHarness(t, options{principal: botPrincipal})
	declared := h.bot()
	p := h.instance(declared)

	answered := p.acquire()

	require.Equal(t, http.StatusOK, answered.status, answered.raw)
	held, err := h.provider.List(t.Context())
	require.NoError(t, err)
	require.Len(t, held, 1)
	principal, ok := h.principals.of(held[0].Name)
	require.True(t, ok, "the workspace was not named")
	assert.Equal(t, botPrincipal, principal)
}

// A workspace that could not be named is not answered as acquired, so the Bot asks again rather than
// run without the broker's tokens.
func TestAcquire_AWorkspaceItCouldNotNameIsNotAcquired(t *testing.T) {
	h := newHarness(t, options{principal: botPrincipal})
	p := h.instance(h.bot())
	h.principals.mu.Lock()
	h.principals.failing = errors.New("the API server is down at 10.0.0.1")
	h.principals.mu.Unlock()

	refused := p.acquire()

	assert.Equal(t, http.StatusServiceUnavailable, refused.status, refused.raw)
	assert.Equal(t, access.CodeTemporarilyUnavailable, refused.code)
	assert.NotContains(t, refused.raw, "10.0.0.1")
	// Control: the same call is answered once the place takes the name.
	h.principals.mu.Lock()
	h.principals.failing = nil
	h.principals.mu.Unlock()
	assert.Equal(t, http.StatusOK, p.acquire().status)
}

// The workspace answers what garam calls the Bot and its owner, as the service is told them (WS-1).
func TestAcquire_AnswersWhatGaramCallsTheBotAndItsOwner(t *testing.T) {
	named := &access.Identity{Name: "mira", Owner: "Acme"}
	h := newHarness(t, options{identity: named})

	answered := h.instance(h.bot()).acquire()

	require.Equal(t, http.StatusOK, answered.status, answered.raw)
	var space access.Workspace
	require.NoError(t, json.Unmarshal([]byte(answered.raw), &space))
	assert.Equal(t, named, space.Identity)
}
