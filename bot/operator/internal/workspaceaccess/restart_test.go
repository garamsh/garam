package workspaceaccess_test

import (
	"context"
	"maps"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/keypins"
)

// startedAgo is how long ago a connector started that takes every proof signed now, and begunAgo how long
// ago the pins it found began.
const (
	startedAgo = 10 * time.Second
	begunAgo   = 20 * time.Second
)

// restarted is a service started ago, after h, over what it left: the API server and its Pods, the Bots, and the
// key pins stores keep.
func (h *harness) restarted(stores keypins.Stores, ago time.Duration) *harness {
	h.t.Helper()
	again := newHarness(h.t, options{pins: stores, bindingFresh: time.Nanosecond, startedAgo: ago})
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
	stores := keypins.Stores{keypins.NewMemory(time.Now().Add(-begunAgo))}
	h := newHarness(t, options{pins: stores, bindingFresh: time.Nanosecond, startedAgo: startedAgo})
	p := h.instance(h.bot())
	require.Equal(t, http.StatusOK, p.acquire().status)
	time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second)))
	next := h.restarted(stores, startedAgo)

	other := p.of(next)
	other.key = h.key()
	refused := other.acquire()
	assert.Equal(t, http.StatusUnauthorized, refused.status)
	assert.Equal(t, access.CodeInvalidKey, refused.code)
	assert.Equal(t, http.StatusOK, p.of(next).acquire().status, "the pinned key")

	// Control: a connector whose pins begin after the credential was issued refuses it.
	forgetful := h.restarted(nil, 0)
	assert.Equal(t, access.CodeInvalidCredential, p.of(forgetful).acquire().code)
}

// A proof as old as the start may be one the connector before took, so the credential's next one is served.
func TestHandler_ARestartedConnectorRefusesAProofSignedAsItStarted(t *testing.T) {
	stores := keypins.Stores{keypins.NewMemory(time.Now().Add(-begunAgo))}
	h := newHarness(t, options{pins: stores, bindingFresh: time.Nanosecond, startedAgo: startedAgo})
	p := h.instance(h.bot())
	require.Equal(t, http.StatusOK, p.acquire().status)

	refused := p.of(h.restarted(stores, 0)).acquire()
	assert.Equal(t, http.StatusUnauthorized, refused.status)
	assert.Equal(t, access.CodeInvalidDPoPProof, refused.code)
	assert.Equal(t, http.StatusOK, p.of(h.restarted(stores, startedAgo)).acquire().status, "control: started before it")
}

// readOnly is a Store whose writes fail while its reads are answered.
type readOnly struct{ keypins.Store }

func (r readOnly) Change(ctx context.Context, change func(*keypins.Entry) (bool, error)) error {
	return r.Store.Change(ctx, func(kept *keypins.Entry) (bool, error) {
		copied := keypins.Entry{Since: kept.Since, Pins: maps.Clone(kept.Pins)}
		if changed, err := change(&copied); err != nil || !changed {
			return false, err
		}
		return false, keypins.ErrUnavailable
	})
}

// A key that is not kept is served nothing (PIN-1).
func TestHandler_ServesNothingWhereThePinIsNotKept(t *testing.T) {
	store := keypins.NewMemory(time.Now().Add(-begunAgo))
	h := newHarness(t, options{pins: keypins.Stores{readOnly{store}}, startedAgo: startedAgo})
	p := h.instance(h.bot())
	before := h.provider.called()

	refused := p.acquire()

	assert.Equal(t, http.StatusServiceUnavailable, refused.status)
	assert.Equal(t, access.CodeTemporarilyUnavailable, refused.code)
	assert.Equal(t, before, h.provider.called(), "the provider is not called")

	kept := h.restarted(keypins.Stores{store}, startedAgo)
	assert.Equal(t, http.StatusOK, p.of(kept).acquire().status, "control: the pin is kept")
	assert.Positive(t, kept.provider.called())
}
