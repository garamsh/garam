package identity_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/garamsh/garam-bot/api/cluster-connection/v1alpha1/reference"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/connector/internal/identity"
	"github.com/garamsh/garam/connector/internal/identity/clusterconnection"
	"github.com/garamsh/garam/connector/internal/identity/file"
)

// fault is what happens to the next request of a path.
type fault int

const (
	// throttled answers 429 and serves nothing.
	throttled fault = iota + 1
	// lost serves the request and drops the answer.
	lost
	// unauthorized answers 401, conflict 409, invalid 400 and down
	// 503; none serves anything.
	unauthorized
	conflict
	invalid
	down
	// badGrant answers an exchange 400 invalid_grant.
	badGrant
	// invalidClient answers an exchange 400 invalid_client with no
	// reason, as an untimely or replayed assertion earns.
	invalidClient
	// revoked answers an exchange 400 invalid_client with the reason
	// garam gives a record whose key it withdrew.
	revoked
)

// harness is a connector identity over interface 4's reference server,
// with one clock for both.
type harness struct {
	t      *testing.T
	garam  *reference.Server
	config identity.Config
	dir    string
	store  *file.Store

	mu     sync.Mutex
	now    time.Time
	faults map[string][]fault
	sent   map[string]int
	slept  []time.Duration
}

const (
	registrations = "/cluster-connection/v1alpha1/registrations"
	keys          = "/cluster-connection/v1alpha1/clusters/self/keys"
)

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{t: t, dir: filepath.Join(t.TempDir(), "state"), now: time.Now(),
		faults: map[string][]fault{}, sent: map[string]int{}}
	listening := httptest.NewUnstartedServer(nil)
	base := "https://" + listening.Listener.Addr().String()
	h.garam = reference.New(reference.Config{BaseURL: base,
		PageSize: 10, RegistrationLimit: 100, Now: h.clock, Random: rand.Reader})
	served := h.garam.Handler()
	listening.Config.Handler = http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			h.mu.Lock()
			h.sent[r.URL.Path]++
			var next fault
			if queued := h.faults[r.URL.Path]; len(queued) > 0 {
				next, h.faults[r.URL.Path] = queued[0], queued[1:]
			}
			h.mu.Unlock()
			switch next {
			case throttled:
				w.Header().Set("Retry-After", "7")
				w.WriteHeader(http.StatusTooManyRequests)
			case lost:
				served.ServeHTTP(httptest.NewRecorder(), r)
				panic(http.ErrAbortHandler)
			case unauthorized:
				w.WriteHeader(http.StatusUnauthorized)
			case conflict:
				w.WriteHeader(http.StatusConflict)
			case invalid:
				w.WriteHeader(http.StatusBadRequest)
			case down:
				w.WriteHeader(http.StatusServiceUnavailable)
			case badGrant:
				w.WriteHeader(http.StatusBadRequest)
				_, err := w.Write([]byte(`{"error":"invalid_grant"}`))
				assert.NoError(t, err)
			case invalidClient:
				w.WriteHeader(http.StatusBadRequest)
				_, err := w.Write([]byte(`{"error":"invalid_client"}`))
				assert.NoError(t, err)
			case revoked:
				w.WriteHeader(http.StatusBadRequest)
				_, err := w.Write([]byte(`{"error":"invalid_client","reason":"client_revoked"}`))
				assert.NoError(t, err)
			default:
				served.ServeHTTP(w, r)
			}
		})
	listening.StartTLS()
	t.Cleanup(listening.Close)
	client, err := clusterconnection.New(clusterconnection.Config{
		BaseURL: base, Version: "test", Now: h.clock,
		RootPEM: pem.EncodeToMemory(&pem.Block{
			Type: "CERTIFICATE", Bytes: listening.Certificate().Raw}),
	})
	require.NoError(t, err)
	h.config = identity.Config{Garam: client, Now: h.clock,
		Sleep: func(_ context.Context, d time.Duration) error {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.slept = append(h.slept, d)
			return nil
		}}
	return h
}

func (h *harness) clock() time.Time {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.now
}

func (h *harness) advance(d time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.now = h.now.Add(d)
}

// fail queues what happens to the next requests of a path.
func (h *harness) fail(path string, f ...fault) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.faults[path] = append(h.faults[path], f...)
}

func (h *harness) count(path string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.sent[path]
}

// start answers a service over what the directory holds, as a restart
// of the process does.
func (h *harness) start() identity.Service {
	h.t.Helper()
	if h.store != nil {
		require.NoError(h.t, h.store.Close())
	}
	store, err := file.Open(h.dir, slog.Default())
	require.NoError(h.t, err)
	h.store = store
	config := h.config
	config.Store = store
	service, err := identity.NewService(context.Background(), config)
	require.NoError(h.t, err)
	return service
}

func (h *harness) mint() identity.RegistrationToken {
	h.t.Helper()
	recorder := httptest.NewRecorder()
	h.garam.Fixture().ServeHTTP(recorder, httptest.NewRequest(
		http.MethodPost, "/mint-token", bytes.NewBufferString("{}")))
	require.Equal(h.t, http.StatusOK, recorder.Code, recorder.Body.String())
	var minted struct {
		RegistrationToken identity.RegistrationToken `json:"registrationToken"`
	}
	require.NoError(h.t, json.Unmarshal(recorder.Body.Bytes(), &minted))
	return minted.RegistrationToken
}

// stored answers the identity file.
func (h *harness) stored() string {
	h.t.Helper()
	data, err := os.ReadFile(h.dir + "/identity.json")
	require.NoError(h.t, err)
	return string(data)
}

func (h *harness) keyOf(state string) string {
	h.t.Helper()
	var read struct {
		Binding struct {
			Key string `json:"key"`
		} `json:"binding"`
	}
	require.NoError(h.t, json.Unmarshal([]byte(state), &read))
	require.NotEmpty(h.t, read.Binding.Key)
	return read.Binding.Key
}

func TestRegister_BindsTheRecordAndKeepsItAcrossARestart(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	service := h.start()
	_, err := service.Token(ctx)
	require.ErrorIs(t, err, identity.ErrNotRegistered)

	record, err := service.Register(ctx, h.mint())

	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(record.GRN, "grn:"), record.GRN)
	token, err := h.start().Token(ctx)
	require.NoError(t, err)
	assert.NotEmpty(t, token)
}

// TestToken_ClearsTheRecordOnlyOnGaramsRevokedReason holds the signal
// garam's token endpoint tells apart (garam#2227): an invalid_client
// with no reason may be an untimely or replayed assertion, which a
// retry repairs, while one garam marks `client_revoked` is a record
// whose key it withdrew, which the connector must forget.
func TestToken_ClearsTheRecordOnlyOnGaramsRevokedReason(t *testing.T) {
	for name, tc := range map[string]struct {
		fault fault
		want  error
		kept  bool
	}{
		"an untimely or replayed assertion": {fault: invalidClient, want: identity.ErrInvalidClient, kept: true},
		"a key garam withdrew":              {fault: revoked, want: identity.ErrClientRevoked},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			service := h.start()
			_, err := service.Register(context.Background(), h.mint())
			require.NoError(t, err)

			h.fail("/oauth/token", tc.fault)
			_, err = service.Token(context.Background())

			require.ErrorIs(t, err, tc.want)
			_, _, registered := service.Registration()
			assert.Equal(t, tc.kept, registered)
		})
	}
}

func TestRegister_WaitsOutA429AndSendsTheSameToken(t *testing.T) {
	h := newHarness(t)
	h.fail(registrations, throttled)

	_, err := h.start().Register(context.Background(), h.mint())

	require.NoError(t, err)
	assert.Equal(t, 2, h.count(registrations))
	assert.Equal(t, []time.Duration{7 * time.Second}, h.slept)
}

func TestRegister_NeverPresentsATokenTwice(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	h.fail(registrations, lost)
	token := h.mint()
	service := h.start()
	_, err := service.Register(ctx, token)
	require.ErrorIs(t, err, identity.ErrUnanswered)

	_, err = service.Register(ctx, token)
	require.ErrorIs(t, err, identity.ErrTokenPresented)
	_, err = h.start().Register(ctx, token)
	require.ErrorIs(t, err, identity.ErrTokenPresented)

	assert.Equal(t, 1, h.count(registrations))
}

func TestRegister_ARefusalLeavesTheIdentityHeld(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	service := h.start()
	_, err := service.Register(ctx, h.mint())
	require.NoError(t, err)
	before := h.keyOf(h.stored())

	_, err = service.Register(ctx, "no-such-token")

	require.ErrorIs(t, err, identity.ErrRefused)
	assert.Equal(t, before, h.keyOf(h.stored()))
}

func TestMaintain_RotatesTheKeyWhenDue(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	service := h.start()
	_, err := service.Register(ctx, h.mint())
	require.NoError(t, err)
	first := h.keyOf(h.stored())
	wait, err := service.Maintain(ctx)
	require.NoError(t, err)
	assert.Positive(t, wait)
	assert.Zero(t, h.count(keys))

	h.advance(31 * 24 * time.Hour)
	_, err = service.Maintain(ctx)

	require.NoError(t, err)
	assert.Equal(t, 1, h.count(keys))
	assert.NotEqual(t, first, h.keyOf(h.stored()))
	assert.NotContains(t, h.stored(), `"successor"`)
	_, err = h.start().Token(ctx)
	assert.NoError(t, err)
}

func TestMaintain_SettlesARotationWhoseAnswerWasLost(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	service := h.start()
	_, err := service.Register(ctx, h.mint())
	require.NoError(t, err)
	first := h.keyOf(h.stored())
	h.advance(31 * 24 * time.Hour)
	h.fail(keys, lost)

	// The successor's exchange shows that the rotation took place.
	_, err = service.Maintain(ctx)

	require.NoError(t, err)
	assert.NotEqual(t, first, h.keyOf(h.stored()))
}

// ROT-5: the successor already stored is the one sent again.
func TestMaintain_ResumesAStoredSuccessorAfterARestart(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	service := h.start()
	_, err := service.Register(ctx, h.mint())
	require.NoError(t, err)
	first := h.keyOf(h.stored())
	h.advance(31 * 24 * time.Hour)
	h.fail(keys, throttled)
	wait, err := service.Maintain(ctx)
	require.Error(t, err)
	assert.Equal(t, 7*time.Second, wait)
	var interrupted struct {
		Binding struct {
			Successor string `json:"successor"`
		} `json:"binding"`
	}
	require.NoError(t, json.Unmarshal([]byte(h.stored()), &interrupted))
	require.NotEmpty(t, interrupted.Binding.Successor)

	_, err = h.start().Maintain(ctx)

	require.NoError(t, err)
	assert.NotEqual(t, first, h.keyOf(h.stored()))
	assert.Equal(t, interrupted.Binding.Successor, h.keyOf(h.stored()))
	assert.NotContains(t, h.stored(), `"successor"`)
}

// due answers a registered service whose key is due, with the path its
// tokens are exchanged at.
func (h *harness) due() (identity.Service, string) {
	h.t.Helper()
	service := h.start()
	record, err := service.Register(context.Background(), h.mint())
	require.NoError(h.t, err)
	exchange, err := url.Parse(record.TokenURL)
	require.NoError(h.t, err)
	h.advance(31 * 24 * time.Hour)
	return service, exchange.Path
}

// successor answers the stored successor, empty where none.
func (h *harness) successor() string {
	h.t.Helper()
	var read struct {
		Binding struct {
			Successor string `json:"successor"`
		} `json:"binding"`
	}
	require.NoError(h.t, json.Unmarshal([]byte(h.stored()), &read))
	return read.Binding.Successor
}

func TestMaintain_SendsOnceMoreAfterA401(t *testing.T) {
	h := newHarness(t)
	service, _ := h.due()
	first := h.keyOf(h.stored())
	h.fail(keys, unauthorized)

	_, err := service.Maintain(context.Background())

	require.NoError(t, err)
	assert.Equal(t, 2, h.count(keys))
	assert.NotEqual(t, first, h.keyOf(h.stored()))
}

func TestMaintain_BacksOffAfterASecond401(t *testing.T) {
	h := newHarness(t)
	service, _ := h.due()
	h.fail(keys, unauthorized, unauthorized)

	wait, err := service.Maintain(context.Background())

	require.ErrorIs(t, err, identity.ErrUnauthorized)
	assert.Equal(t, time.Second, wait)
	assert.Equal(t, 2, h.count(keys))
	assert.NotEmpty(t, h.successor())
}

// The successor's exchange answers invalid_client, so it is not live.
func TestMaintain_AbandonsARefusedSuccessorThatIsNotLive(t *testing.T) {
	for name, f := range map[string]fault{"409": conflict, "400": invalid} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			service, _ := h.due()
			first := h.keyOf(h.stored())
			h.fail(keys, f)

			_, err := service.Maintain(context.Background())

			require.Error(t, err)
			assert.Equal(t, 1, h.count(keys))
			assert.Empty(t, h.successor())
			assert.Equal(t, first, h.keyOf(h.stored()))
		})
	}
}

// ROT-5: a refused rotation whose successor cannot be probed is kept,
// reported and never sent again, across a restart too.
func TestMaintain_NeverResendsARefusedRotation(t *testing.T) {
	for name, f := range map[string]fault{"409": conflict, "400": invalid} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			ctx := context.Background()
			service, exchange := h.due()
			h.fail(keys, f)
			// The predecessor's exchange succeeds, the successor's
			// does not.
			h.fail(exchange, 0, down)
			_, err := service.Maintain(ctx)
			require.Error(t, err)
			kept := h.successor()
			require.NotEmpty(t, kept)
			h.fail(exchange, down)

			_, err = h.start().Maintain(ctx)

			require.ErrorIs(t, err, identity.ErrRefused)
			assert.Equal(t, kept, h.successor())
			assert.Equal(t, 1, h.count(keys))
		})
	}
}

func TestMaintain_KeepsTheSuccessorWhenTheExchangeIsRefused(t *testing.T) {
	h := newHarness(t)
	service, exchange := h.due()
	// The predecessor's exchange is refused, which says nothing of the
	// rotation, so the successor stays even though it is not live yet.
	h.fail(exchange, badGrant)

	_, err := service.Maintain(context.Background())

	require.ErrorIs(t, err, identity.ErrRefused)
	assert.NotEmpty(t, h.successor())
	assert.Zero(t, h.count(keys))
}
