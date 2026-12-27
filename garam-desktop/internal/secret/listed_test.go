package secret_test

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/garamsh/sluice/egressapi"
	"github.com/garamsh/sluice/sealed"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/lib/errorx"
)

// place is a PC's gateway folder with a gateway's control API on its
// socket. off answers nothing though it runs, and dying answers its health alone.
type place struct {
	dir        string
	gateway    *egress.Gateway
	off, dying atomic.Bool
	// refuses has it take no table.
	refuses atomic.Bool
	// table is the last one it took.
	table atomic.Pointer[egressapi.Table]
}

// confirmed is an owner who confirmed no address inside a network.
func confirmed(context.Context, string) ([]netip.Addr, error) { return nil, nil }

// holds are the bots whose secrets the gateway puts in.
func (p *place) holds() []string {
	bots := []string{}
	for _, w := range p.table.Load().Workspaces {
		if len(w.Bindings) > 0 {
			bots = append(bots, w.ID)
		}
	}
	return bots
}

func placeOf(t *testing.T) *place {
	t.Helper()
	dir, err := os.MkdirTemp("", "eg")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(dir), 0o700))
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)
	p := &place{dir: dir, gateway: egress.New(dir, confirmed)}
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
	mux.HandleFunc("PUT /v1/table", func(w http.ResponseWriter, r *http.Request) {
		var table egressapi.Table
		err := json.NewDecoder(r.Body).Decode(&table)
		if err == nil {
			_, err = table.Check()
		}
		if err == nil && p.refuses.Load() {
			err = errors.New("it is refused")
		}
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(egressapi.ErrorAnswer{Message: err.Error()})
			return
		}
		p.table.Store(&table)
		w.WriteHeader(http.StatusNoContent)
	})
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
		"the gateway runs and does not answer": {
			breaks: func(p *place, _ *keyring) { p.off.Store(true) },
			mends:  func(p *place, _ *keyring) { p.off.Store(false) },
			err:    secret.ErrGateway, behind: true,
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
			require.NoError(t, secrets.SyncGateway(t.Context()), "as the app's start does")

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
	secrets, k, repository := withGatewayRepository(t, p.gateway, secret.WithCheck(func(_ context.Context, bot, _ string) (bool, time.Time, error) {
		return bot != refused, time.Time{}, nil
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

// The hub takes a site and a value the gateway does not, and the gateway
// takes a table whole or not at all.
func TestGive_ASecretTheGatewayDoesNotTakeHoldsNoOtherBack(t *testing.T) {
	for name, bad := range map[string]secret.NewSecret{
		"a site that is an address":    {Name: "Home", Value: value, Sites: []string{"192.168.0.10:8123"}},
		"a value longer than it takes": {Name: "Home", Value: strings.Repeat("v", egressapi.MaxValue+1), Sites: []string{"api.example.com"}},
	} {
		t.Run(name, func(t *testing.T) {
			p := placeOf(t)
			secrets, _ := withGateway(t, p.gateway)
			home, err := secrets.Add(t.Context(), bad)
			require.NoError(t, err)

			err = secrets.Give(t.Context(), home.ID, "ann")
			require.ErrorIs(t, err, secret.ErrGateway)
			require.ErrorContains(t, err, home.ID)
			assert.True(t, p.listed(t), "no bot was given a model key")
			assert.False(t, secrets.GatewayBehind(), "another try changes nothing")

			key := claude(t, secrets, "ann", "bob")
			for _, bot := range []string{"ann", "bob"} {
				require.Len(t, p.models(t, bot), 1)
				assert.Equal(t, secret.GatewayName(key.ID, bot), p.models(t, bot)[0].Secret)
			}
			require.ErrorIs(t, secrets.SyncGateway(t.Context()), secret.ErrGateway)
			assert.True(t, p.listed(t))
			bound, err := secrets.Bindings(t.Context())
			require.NoError(t, err)
			assert.Len(t, bound["ann"], 1, "the model key alone")
			require.ErrorIs(t, secrets.Give(t.Context(), home.ID, "bob"), secret.ErrGateway)
			require.NoError(t, secrets.TakeBack(t.Context(), home.ID, "bob"), "his is gone, whatever hers is")
		})
	}
}

// A grant left of a renamed bot names one the hub knows no more.
func TestSyncGateway_ACheckThatFailsHoldsNoOtherBotBack(t *testing.T) {
	for name, tt := range map[string]struct {
		err    error
		behind bool
	}{
		"the bot is not known":  {participant.ErrUnknown, false},
		"the check cannot tell": {errorx.New(errorx.KindInternal, "the database did not answer"), true},
	} {
		t.Run(name, func(t *testing.T) {
			p := placeOf(t)
			var fails error
			secrets, _ := withGateway(t, p.gateway, secret.WithCheck(func(_ context.Context, bot, _ string) (bool, time.Time, error) {
				if bot == "ann" {
					return false, time.Time{}, fails
				}
				return true, time.Time{}, nil
			}))
			fails = tt.err
			key := claude(t, secrets)
			require.ErrorIs(t, secrets.Give(t.Context(), key.ID, "ann"), tt.err)
			require.ErrorIs(t, secrets.Give(t.Context(), key.ID, "bob"), tt.err, "it is of the same key")

			assert.True(t, p.listed(t))
			assert.Equal(t, tt.behind, secrets.GatewayBehind())
			assert.Equal(t, []egresssocket.Model{{Provider: "anthropic", Missing: egresssocket.MissingRefused}}, p.models(t, "ann"))
			require.Len(t, p.models(t, "bob"), 1)
			assert.Equal(t, secret.GatewayName(key.ID, "bob"), p.models(t, "bob")[0].Secret)
			require.NoError(t, secrets.TakeBack(t.Context(), key.ID, "bob"))
			github(t, secrets, "bob")
		})
	}
}

// An organization whose decision cannot be had denies, and allows once
// garam.sh is reached.
func TestSyncGateway_AKeyACheckDeniedIsTriedAgain(t *testing.T) {
	p := placeOf(t)
	allows := false
	secrets, _ := withGateway(t, p.gateway, secret.WithCheck(func(context.Context, string, string) (bool, time.Time, error) {
		assert.True(t, p.listed(t), "no bot waits while the checks are asked")
		return allows, time.Time{}, nil
	}))
	key := claude(t, secrets, "ann")
	require.Equal(t, []egresssocket.Model{{Provider: "anthropic", Missing: egresssocket.MissingRefused}}, p.models(t, "ann"))
	assert.True(t, secrets.GatewayBehind())

	allows = true
	require.NoError(t, secrets.SyncGateway(t.Context()))
	require.Len(t, p.models(t, "ann"), 1)
	assert.Equal(t, secret.GatewayName(key.ID, "ann"), p.models(t, "ann")[0].Secret)
	assert.False(t, secrets.GatewayBehind())
}

// asking is a permission check that hands out where to answer each
// question and waits for it, whatever its ctx.
type asking chan chan bool

func (a asking) check(context.Context, string, string) (bool, time.Time, error) {
	answer := make(chan bool)
	a <- answer
	return <-answer, time.Time{}, nil
}

// A garam that does not answer, which the check asks, keeps no secret with
// a bot it is taken back from, and its late answer gives none back.
func TestTakeBack_WaitsForNoPermissionCheck(t *testing.T) {
	p := placeOf(t)
	a := make(asking)
	secrets, _ := withGateway(t, p.gateway, secret.WithCheck(a.check))
	key := claude(t, secrets)
	given := make(chan error, 1)
	give := func(answer bool) {
		go func() { given <- secrets.Give(t.Context(), key.ID, "ann") }()
		<-a <- answer
		require.NoError(t, <-given)
	}
	give(true)
	require.Equal(t, secret.GatewayName(key.ID, "ann"), p.models(t, "ann")[0].Secret)

	synced, taken := make(chan error, 1), make(chan error, 1)
	go func() { synced <- secrets.SyncGateway(t.Context()) }()
	late := <-a
	go func() { taken <- secrets.TakeBack(t.Context(), key.ID, "ann") }()
	select {
	case err := <-taken:
		require.NoError(t, err)
	case <-time.After(10 * time.Second):
		require.Fail(t, "taking a secret back waits for the check")
	}
	assert.Empty(t, p.models(t, "ann"))
	assert.True(t, p.listed(t))

	// It is given again meanwhile, and the check denies it now.
	give(false)
	late <- true
	require.NoError(t, <-synced)
	assert.Equal(t, []egresssocket.Model{{Provider: "anthropic", Missing: egresssocket.MissingRefused}}, p.models(t, "ann"),
		"what was asked before it was taken back says nothing of it now")
}

// A check that has no answer in time takes no secret from a bot, and one
// step waits for it a bounded time in all.
func TestSyncGateway_ACheckThatIsNotAnsweredInTimeChangesNothing(t *testing.T) {
	p := placeOf(t)
	silent := false
	secrets, _ := withGateway(t, p.gateway, secret.WithCheck(func(ctx context.Context, _, _ string) (bool, time.Time, error) {
		if silent {
			<-ctx.Done()
			return false, time.Time{}, ctx.Err()
		}
		return true, time.Time{}, nil
	}))
	key := claude(t, secrets, "ann", "bob")
	secret.SetAskLimit(secrets, 20*time.Millisecond)
	silent = true

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	require.NoError(t, secrets.SyncGateway(ctx))
	require.NoError(t, ctx.Err())
	for _, bot := range []string{"ann", "bob"} {
		require.Len(t, p.models(t, bot), 1)
		assert.Equal(t, secret.GatewayName(key.ID, bot), p.models(t, bot)[0].Secret)
	}
}

// The mark an earlier run left says nothing of what was given since.
func TestSyncGateway_TheFirstOfARunTakesTheMarkOfAnEarlierOneBack(t *testing.T) {
	p := placeOf(t)
	open, _, _ := restartable(t)
	claude(t, open(p.gateway), "ann")
	require.True(t, p.listed(t))

	asked := false
	next := open(egress.New(p.dir, confirmed), secret.WithCheck(func(context.Context, string, string) (bool, time.Time, error) {
		asked = true
		assert.False(t, p.listed(t))
		return true, time.Time{}, nil
	}))
	require.NoError(t, next.SyncGateway(t.Context()))
	assert.True(t, asked)
	assert.True(t, p.listed(t))
}

// A gateway that runs may hold a key still, though it does not say so.
func TestTakeBack_TheLastKeyOfAGatewayThatDoesNotAnswerIsTriedAgain(t *testing.T) {
	p := placeOf(t)
	secrets, _ := withGateway(t, p.gateway)
	key := claude(t, secrets, "ann")
	p.off.Store(true)
	require.ErrorIs(t, secrets.TakeBack(t.Context(), key.ID, "ann"), secret.ErrGateway)
	assert.True(t, secrets.GatewayBehind())
	assert.False(t, p.listed(t))

	p.off.Store(false)
	require.NoError(t, secrets.SyncGateway(t.Context()))
	assert.Empty(t, p.models(t, "ann"))
	assert.True(t, p.listed(t))
}
