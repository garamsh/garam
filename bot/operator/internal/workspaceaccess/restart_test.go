package workspaceaccess_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/keypins"
)

// restarted is a service started after h over what it left: the API server and its Pods, the Bots, and the
// key pins stores keep.
func (h *harness) restarted(stores keypins.Stores) *harness {
	h.t.Helper()
	again := newHarness(h.t, options{pins: stores, bindingFresh: time.Nanosecond})
	again.api.key = h.api.key
	again.api.pods = h.api.pods
	again.namespaces.bots = h.namespaces.bots
	return again
}

// of is p calling h's service.
func (p *process) of(h *harness) *process {
	moved := *p
	moved.h = h
	return &moved
}

// A connector that keeps its pins takes, after a restart, the credential it took before it under the key
// pinned to the instance, and under no other (PIN-1, ADR 0131).
func TestHandler_ARestartedConnectorServesThePinnedKeyAndNoOther(t *testing.T) {
	stores := keypins.Stores{keypins.NewMemory(time.Now())}
	h := newHarness(t, options{pins: stores, bindingFresh: time.Nanosecond})
	p := h.instance(h.bot())
	require.Equal(t, http.StatusOK, p.acquire().status)
	time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second)))
	next := h.restarted(stores)

	other := p.of(next)
	other.key = h.key()
	refused := other.acquire()
	assert.Equal(t, http.StatusUnauthorized, refused.status)
	assert.Equal(t, access.CodeInvalidKey, refused.code)
	assert.Equal(t, http.StatusOK, p.of(next).acquire().status, "the pinned key")

	// Control: a connector whose pins begin after the credential was issued refuses it.
	forgetful := h.restarted(nil)
	assert.Equal(t, access.CodeInvalidCredential, p.of(forgetful).acquire().code)
}
