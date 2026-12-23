package secret_test

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/garamsh/sluice/egressapi"
	"github.com/garamsh/sluice/sealed"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// place is a PC's gateway folder with a gateway's control API on its
// socket. off answers nothing, and dying answers its health alone.
type place struct {
	dir        string
	gateway    *egress.Gateway
	off, dying atomic.Bool
}

func placeOf(t *testing.T) *place {
	t.Helper()
	dir, err := os.MkdirTemp("", "eg")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(dir), 0o700))
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)
	p := &place{dir: dir, gateway: egress.New(dir)}
	l, err := net.Listen("unix", egresssocket.Control(dir))
	require.NoError(t, err)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/health", func(w http.ResponseWriter, _ *http.Request) { _ = json.NewEncoder(w).Encode(egressapi.Health{}) })
	mux.HandleFunc("GET /v1/keys", func(w http.ResponseWriter, _ *http.Request) {
		if p.dying.Load() {
			panic(http.ErrAbortHandler)
		}
		pub := key.PublicKey().Bytes()
		_ = json.NewEncoder(w).Encode(egressapi.Keys{Keys: []egressapi.Key{{ID: sealed.KeyID(pub), PublicKey: pub}}})
	})
	mux.HandleFunc("PUT /v1/table", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("GET /v1/workspaces/{id}/ca", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(egressapi.ErrorAnswer{Message: "no such workspace"})
	})
	srv := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p.off.Load() {
			panic(http.ErrAbortHandler)
		}
		mux.ServeHTTP(w, r)
	})}
	go func() { _ = srv.Serve(l) }()
	t.Cleanup(func() { _ = srv.Close() })
	return p
}

func (p *place) listed(t *testing.T) bool {
	t.Helper()
	listed, err := egresssocket.ModelsListed(p.dir)
	require.NoError(t, err)
	return listed
}

func (p *place) models(t *testing.T, bot string) []egresssocket.Model {
	t.Helper()
	models, err := egresssocket.ReadModels(p.dir, bot)
	require.NoError(t, err)
	return models
}

// A bot given a model key the daemon was not told of looks, while the
// lists count as complete, as one with no key, and would run on the
// owner's login.
func TestGive_AKeyTheDaemonIsNotToldOfLeavesTheListsIncomplete(t *testing.T) {
	for name, tt := range map[string]struct {
		breaks func(*place, *keyring)
		mends  func(*place, *keyring)
		err    error
		behind bool
	}{
		"the gateway does not run": {
			breaks: func(p *place, _ *keyring) { p.off.Store(true) },
			mends:  func(p *place, _ *keyring) { p.off.Store(false) },
			behind: true,
		},
		"the keyring is locked": {
			breaks: func(_ *place, k *keyring) { k.locked = true },
			mends:  func(_ *place, k *keyring) { k.locked = false },
			err:    secret.ErrKeyringLocked,
		},
		"the gateway stops answering once it was ready": {
			breaks: func(p *place, _ *keyring) { p.dying.Store(true) },
			mends:  func(p *place, _ *keyring) { p.dying.Store(false) },
			err:    secret.ErrGateway, behind: true,
		},
		"its list cannot be written, and the apps are set after": {
			breaks: func(p *place, _ *keyring) {
				require.NoError(t, os.MkdirAll(filepath.Join(egresssocket.ModelsFile(p.dir, "ann"), "in-the-way"), 0o700))
			},
			mends: func(p *place, _ *keyring) {
				require.NoError(t, os.RemoveAll(egresssocket.ModelsFile(p.dir, "ann")))
				require.NoError(t, p.gateway.SetApps(t.Context(), nil))
			},
			err: secret.ErrGateway, behind: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := placeOf(t)
			secrets, k := withGateway(t, p.gateway)
			key := claude(t, secrets)
			require.True(t, p.listed(t), "no bot was given a key")

			tt.breaks(p, k)
			err := secrets.Give(t.Context(), key.ID, "ann")
			if tt.err == nil {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, tt.err)
			}
			assert.False(t, p.listed(t))
			assert.Equal(t, tt.behind, secrets.GatewayBehind())
			tt.mends(p, k)
			assert.False(t, p.listed(t), "nothing but a sync completes the lists")

			require.NoError(t, secrets.SyncGateway(t.Context()))
			assert.True(t, p.listed(t))
			assert.False(t, secrets.GatewayBehind())
			require.Len(t, p.models(t, "ann"), 1)
			assert.Equal(t, secret.GatewayName(key.ID, "ann"), p.models(t, "ann")[0].Secret)
		})
	}
}

func TestSyncGateway_OneThatFailsLeavesTheListsIncomplete(t *testing.T) {
	p := placeOf(t)
	secrets, k := withGateway(t, p.gateway)
	claude(t, secrets, "ann")
	require.True(t, p.listed(t))

	k.locked = true
	require.ErrorIs(t, secrets.SyncGateway(t.Context()), secret.ErrKeyringLocked)
	assert.False(t, p.listed(t))
}

func TestSetApps_KeepsTheListsCompleteWhereTheLastSetWas(t *testing.T) {
	p := placeOf(t)
	secrets, _ := withGateway(t, p.gateway)
	claude(t, secrets, "ann")
	require.NoError(t, p.gateway.SetApps(t.Context(), nil))
	assert.True(t, p.listed(t))

	// Bea's list cannot be written, and then can.
	blocked := egresssocket.ModelsFile(p.dir, "bea")
	require.NoError(t, os.MkdirAll(filepath.Join(blocked, "in-the-way"), 0o700))
	mail := []egress.App{{Bot: "bea", Registration: "REG1", Organization: "acme", Connection: "mail", Hosts: []string{"gmail.googleapis.com"}}}
	require.Error(t, p.gateway.SetApps(t.Context(), mail))
	assert.False(t, p.listed(t))
	require.NoError(t, os.RemoveAll(blocked))
	require.NoError(t, p.gateway.SetApps(t.Context(), mail))
	assert.True(t, p.listed(t))

	require.NoError(t, p.gateway.UnlistModelKeys(t.Context()))
	require.NoError(t, p.gateway.SetApps(t.Context(), nil))
	assert.False(t, p.listed(t))
}

func TestGranting_TheListsAreIncompleteBeforeTheGrantIsKept(t *testing.T) {
	p := placeOf(t)
	secrets, _ := withGateway(t, p.gateway)
	key, http := claude(t, secrets), github(t, secrets)
	for id, listed := range map[string]bool{key.ID: false, http.ID: true} {
		require.NoError(t, secrets.Granting(t.Context(), id, func(context.Context) error {
			assert.Equal(t, listed, p.listed(t), id)
			return nil
		}))
		assert.True(t, p.listed(t))
	}
}

// A sync that read the grants before a key was given would write the
// lists without it.
func TestGive_WaitsForASyncUnderWay(t *testing.T) {
	p := placeOf(t)
	secrets, k := withGateway(t, p.gateway)
	key := claude(t, secrets)
	github(t, secrets, "bob")

	reads, goOn := make(chan struct{}), make(chan struct{})
	var first atomic.Bool
	k.reading = func() {
		if first.CompareAndSwap(false, true) {
			close(reads)
			<-goOn
		}
	}
	synced, given := make(chan error, 1), make(chan error, 1)
	go func() { synced <- secrets.SyncGateway(t.Context()) }()
	<-reads
	go func() { given <- secrets.Give(t.Context(), key.ID, "ann") }()
	select {
	case err := <-given:
		assert.Fail(t, "the key was given while a sync was under way", "%v", err)
		given <- err
	case <-time.After(100 * time.Millisecond):
	}
	close(goOn)
	require.NoError(t, <-synced)
	require.NoError(t, <-given)

	assert.True(t, p.listed(t))
	assert.Len(t, p.models(t, "ann"), 1)
}

// A key the bot has no use of is told to the daemon, so that the bot
// waits rather than runs on the owner's login.
func TestSyncGateway_TellsOfAKeyTheBotHasNoUseOf(t *testing.T) {
	p := placeOf(t)
	refused := ""
	secrets, k, repository := withGatewayRepository(t, p.gateway, secret.WithCheck(func(_ context.Context, bot, _ string) (bool, error) {
		return bot != refused, nil
	}))
	key := claude(t, secrets, "ann", "bob")
	github(t, secrets, "ann")
	usable := p.models(t, "bob")

	refused = "ann"
	require.NoError(t, secrets.SyncGateway(t.Context()))
	assert.True(t, p.listed(t))
	assert.Equal(t, []egresssocket.Model{{Provider: "anthropic", Missing: egresssocket.MissingRefused}}, p.models(t, "ann"))
	assert.Equal(t, usable, p.models(t, "bob"))

	refused = ""
	delete(k.values, "secret/"+key.ID)
	require.NoError(t, secrets.SyncGateway(t.Context()))
	assert.True(t, p.listed(t))
	for _, bot := range []string{"ann", "bob"} {
		assert.Equal(t, []egresssocket.Model{{Provider: "anthropic", Missing: egresssocket.MissingValue}}, p.models(t, bot))
	}
	bound, err := secrets.Bindings(t.Context())
	require.NoError(t, err)
	assert.Len(t, bound["ann"], 1, "her HTTP secret alone")
	assert.NotContains(t, bound, "bob")

	before, err := repository.Get(t.Context(), key.ID)
	require.NoError(t, err)
	before.AllowedModels = nil
	require.NoError(t, repository.Change(t.Context(), before))
	require.ErrorIs(t, secrets.SyncGateway(t.Context()), secret.ErrNoModels)
	assert.True(t, p.listed(t))
	assert.False(t, secrets.GatewayBehind())
	assert.Equal(t, []egresssocket.Model{{Provider: "anthropic", Missing: egresssocket.MissingRefused}}, p.models(t, "bob"))
}
