package scenario_test

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/garamsh/sluice/egressapi"
	"github.com/garamsh/sluice/sealed"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/orgpolicy"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/lib/errorx"
)

// serveGateway is the control API of a PC's egress gateway, in a folder
// of its own.
func serveGateway(t *testing.T) (dir string) {
	t.Helper()
	return newControl(t).dir
}

// control is a gateway in dir that keeps the table it was last given and
// answers records until they are forgotten.
type control struct {
	dir string

	mu      sync.Mutex
	table   egressapi.Table
	records []egressapi.Record

	// silent has it answer nothing, and hold what it was given.
	silent atomic.Bool
}

// paused is until when the gateway puts the bots' keys in for nobody.
func (c *control) paused() []time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	until := []time.Time{}
	for _, w := range c.table.Workspaces {
		for _, b := range w.Bindings {
			if b.Paused != nil {
				until = append(until, b.Paused.Until)
			}
		}
	}
	return until
}

// puts are the names of the secrets the gateway puts in.
func (c *control) puts() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	names := []string{}
	for _, s := range c.table.Secrets {
		names = append(names, s.Name)
	}
	return names
}

// linkedSluice is the sluice release the app links, as a gateway of the
// app's own release says of itself.
func linkedSluice() string {
	built, _ := debug.ReadBuildInfo()
	if built == nil {
		return ""
	}
	for _, m := range built.Deps {
		if m.Path == "github.com/garamsh/sluice/egressapi" {
			return m.Version
		}
	}
	return ""
}

func newControl(t *testing.T) *control {
	t.Helper()
	c := &control{}
	// A socket's path holds about 100 bytes, which a test's own folder may
	// be longer than.
	dir, err := os.MkdirTemp("", "eg")
	require.NoError(t, err)
	c.dir = dir
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(dir), 0o700))
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)
	pub := key.PublicKey().Bytes()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/health", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(egressapi.Health{Version: linkedSluice()})
	})
	mux.HandleFunc("GET /v1/keys", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(egressapi.Keys{Keys: []egressapi.Key{{ID: sealed.KeyID(pub), PublicKey: pub}}})
	})
	mux.HandleFunc("PUT /v1/table", func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.table = egressapi.Table{}
		if err := json.NewDecoder(r.Body).Decode(&c.table); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /v1/records", func(w http.ResponseWriter, _ *http.Request) {
		c.mu.Lock()
		defer c.mu.Unlock()
		_ = json.NewEncoder(w).Encode(egressapi.Records{Epoch: "e", Records: c.records})
	})
	mux.HandleFunc("DELETE /v1/records", func(w http.ResponseWriter, _ *http.Request) {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.records = nil
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /v1/workspaces/{id}/ca", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(egressapi.ErrorAnswer{Message: "no such workspace"})
	})
	l, err := net.Listen("unix", egresssocket.Control(dir))
	require.NoError(t, err)
	srv := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c.silent.Load() {
			panic(http.ErrAbortHandler)
		}
		mux.ServeHTTP(w, r)
	})}
	go func() { _ = srv.Serve(l) }()
	t.Cleanup(func() { _ = srv.Close() })
	return c
}

// leaving is garam as signedIn has it, until it is away.
type leaving struct {
	signedIn
	away *atomic.Bool
}

func (l leaving) Account(ctx context.Context) (string, error) {
	if l.away.Load() {
		return "", errorx.New(errorx.KindUnavailable, "garam does not answer")
	}
	return l.signedIn.Account(ctx)
}

var _ orgpolicy.Platform = leaving{}

// A model key's copy in the egress gateway outlives neither the day what
// the organization allowed stands, nor the account it was allowed to.
func TestRegisteredBot_ItsModelKeyLeavesTheGatewayWithWhatItsOrganizationAllowed(t *testing.T) {
	for name, ends := range map[string]func(*testing.T, *story){
		"a day without garam": func(_ *testing.T, s *story) { s.clock.advance(orgpolicy.DefaultMaxAge + time.Minute) },
		"another account":     func(t *testing.T, s *story) { require.NoError(t, s.hub.Decisions.Forget(t.Context(), "")) },
	} {
		t.Run(name, func(t *testing.T) {
			dir, away := serveGateway(t), &atomic.Bool{}
			s, _, r := registeredScout(t, func(p *app.HubParts) { p.EgressDir, p.Account = dir, leaving{away: away} })
			_, err := s.hub.Participants.CreateBot(t.Context(), participant.NewBot{Name: "own"})
			require.NoError(t, err)
			key, err := s.hub.Secrets.Add(t.Context(), secret.NewSecret{
				Name: "Claude", Kind: secret.KindModel, Provider: secret.ProviderAnthropic, Value: "sk-ant-1", AllowedModels: []string{"claude-opus-5-6"},
			})
			require.NoError(t, err)
			for _, bot := range []string{r.Bot, "own"} {
				require.NoError(t, s.hub.Secrets.Give(t.Context(), key.ID, bot))
			}
			held := func(bot string) string {
				models, err := egresssocket.ReadModels(dir, bot)
				require.NoError(t, err)
				require.Len(t, models, 1)
				return models[0].Secret
			}
			away.Store(true)
			s.clock.advance(time.Hour)
			require.NoError(t, s.hub.Secrets.SyncGateway(t.Context()))
			require.Equal(t, secret.GatewayName(key.ID, r.Bot), held(r.Bot), "what it was allowed stands without garam")

			ends(t, s)
			bound, err := s.hub.Secrets.Bindings(t.Context())
			require.NoError(t, err)
			assert.Empty(t, bound[r.Bot], "before garam is asked anew")
			assert.Len(t, bound["own"], 1)
			require.NoError(t, s.hub.Secrets.SyncGateway(t.Context()))

			assert.Empty(t, held(r.Bot))
			assert.Equal(t, secret.GatewayName(key.ID, "own"), held("own"), "no organization decides for it")
		})
	}
}

// What the gateway records of a key's use reaches the limit its owner
// set of a day, and the day after gives the key back.
func TestModelKey_IsPausedOnceItsLimitOfTheDayIsReached(t *testing.T) {
	c := newControl(t)
	s, _, _ := registeredScout(t, func(p *app.HubParts) { p.EgressDir = c.dir })
	_, err := s.hub.Participants.CreateBot(t.Context(), participant.NewBot{Name: "own"})
	require.NoError(t, err)
	key, err := s.hub.Secrets.Add(t.Context(), secret.NewSecret{
		Name: "Claude", Kind: secret.KindModel, Provider: secret.ProviderAnthropic, Value: "sk-ant-1", AllowedModels: []string{"m"},
		Limits: secret.Limits{TokensPerDay: 100},
	})
	require.NoError(t, err)
	require.NoError(t, s.hub.Secrets.Give(t.Context(), key.ID, "own"))
	name := secret.GatewayName(key.ID, "own")
	uses := func(seq, tokens int64) {
		c.mu.Lock()
		c.records = []egressapi.Record{{Seq: seq, LLMUsage: &egressapi.LLMUsage{Secret: egressapi.SecretRef{Caller: egress.Caller, Name: name},
			Model: "m", Minute: s.clock.Now(), Requests: 1, OutputTokens: tokens}}}
		c.mu.Unlock()
		require.NoError(t, s.hub.LLMUsage.Step(t.Context()))
	}

	uses(1, 99)
	assert.Empty(t, c.paused())
	uses(2, 1)
	y, m, d := s.clock.Now().UTC().Date()
	assert.Equal(t, []time.Time{time.Date(y, m, d+1, 0, 0, 0, 0, time.UTC)}, c.paused())
	spent, err := s.hub.Secrets.Spent(t.Context())
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"own": true}, spent)
	s.clock.advance(24 * time.Hour)
	require.NoError(t, s.hub.LLMUsage.Step(t.Context()))
	assert.Empty(t, c.paused())
	assert.Equal(t, []string{name}, c.puts())
}
