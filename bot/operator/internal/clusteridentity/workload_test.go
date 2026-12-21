package clusteridentity_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1/reference"
	"github.com/garamsh/garam/bot/operator/internal/clusteridentity"
)

const workloadRoute = "/cluster-connection/v1alpha1/clusters/self/workload-identity"

// workloadOf is a kubernetes identity holding one fresh key, and a function that reads it, or the error
// failure holds, and counts its reads.
type reader struct {
	mu       sync.Mutex
	identity clusteridentity.WorkloadIdentity
	failure  error
	reads    int
}

func newReader(t *testing.T) *reader {
	t.Helper()
	return &reader{identity: identityWith(t)}
}

func identityWith(t *testing.T) clusteridentity.WorkloadIdentity {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	set, err := json.Marshal(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "k1", Algorithm: "ES256", Use: "sig"}}})
	require.NoError(t, err)
	return clusteridentity.WorkloadIdentity{
		Kind: "kubernetes", Issuer: "https://oidc.example", Subject: "system:serviceaccount:garam-system:connector", JWKS: set,
	}
}

func (r *reader) read(context.Context) (clusteridentity.WorkloadIdentity, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reads++
	return r.identity, r.failure
}

func (r *reader) set(identity clusteridentity.WorkloadIdentity, failure error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.identity, r.failure = identity, failure
}

// held is the identity the reference server holds for the record, as its fixture reports it.
func held(h *harness, connection clusteridentity.Connection) clusteridentity.WorkloadIdentity {
	got := h.fix("workload-identity", reference.FixtureRequest{Cluster: reference.GRN(connection.Cluster())})
	encoded, err := json.Marshal(got["workloadIdentity"])
	require.NoError(h.t, err)
	var id clusteridentity.WorkloadIdentity
	require.NoError(h.t, json.Unmarshal(encoded, &id))
	return id
}

func TestWorkload_RegistrationCarriesTheIdentity(t *testing.T) {
	h := newHarness(t)
	r := newReader(t)
	h.workload = r.read

	connection := h.establish()

	got := held(h, connection)
	assert.Equal(t, r.identity.Issuer, got.Issuer)
	assert.Equal(t, r.identity.Subject, got.Subject)
	assert.Empty(t, h.sent(workloadRoute), "nothing is put before the sync runs")
}

func TestWorkload_RegistersWithoutAnIdentityThatCannotBeReadAndTheSyncSendsItLater(t *testing.T) {
	h := newHarness(t)
	r := newReader(t)
	r.set(clusteridentity.WorkloadIdentity{}, errors.New("the proof is not mounted yet"))
	h.workload = r.read
	connection := h.establish()
	require.Empty(t, held(h, connection).Issuer)
	assert.Contains(t, h.logged(), "registering without the workload identity")

	r.set(identityWith(t), nil)
	ctx, cancel := context.WithCancel(context.Background())
	h.onSleep = func(int, time.Duration) error { cancel(); return nil }
	err := connection.SyncWorkload(ctx)

	assert.ErrorIs(t, err, context.Canceled)
	assert.Len(t, h.sent(workloadRoute), 1)
	assert.Equal(t, r.identity.Subject, held(h, connection).Subject)
	assert.NoError(t, connection.WorkloadStatus())
}

func TestWorkload_ARegisteredClusterPutsItAtStartAndAgainOnlyWhenItChanges(t *testing.T) {
	h := newHarness(t)
	h.establish()
	r := newReader(t)
	h.workload = r.read
	connection := reestablish(t, h)
	ctx, cancel := context.WithCancel(context.Background())
	h.onSleep = func(n int, _ time.Duration) error {
		switch n {
		case 1:
			// Unchanged: nothing is sent.
		case 2:
			r.set(identityWith(t), nil)
		default:
			cancel()
		}
		return nil
	}

	_ = connection.SyncWorkload(ctx)

	puts := h.sent(workloadRoute)
	require.Len(t, puts, 2, "once at start, once for the change")
	assert.Equal(t, r.identity.Subject, held(h, connection).Subject)
	assert.Contains(t, h.logged(), "the cluster's workload identity is at garam")
}

func TestWorkload_AFailedSyncIsLoggedHeldAsStatusAndRetried(t *testing.T) {
	h := newHarness(t)
	h.establish()
	r := newReader(t)
	h.workload = r.read
	connection := reestablish(t, h)
	refusals := 2
	h.setIntercept(func(w http.ResponseWriter, req *http.Request, _ []byte, _ http.Handler) bool {
		if req.URL.Path != workloadRoute || refusals == 0 {
			return false
		}
		refusals--
		w.WriteHeader(http.StatusServiceUnavailable)
		return true
	})
	ctx, cancel := context.WithCancel(context.Background())
	var statuses []error
	h.onSleep = func(n int, _ time.Duration) error {
		statuses = append(statuses, connection.WorkloadStatus())
		if n == 3 {
			cancel()
		}
		return nil
	}

	_ = connection.SyncWorkload(ctx)

	require.Len(t, statuses, 3)
	assert.ErrorContains(t, statuses[0], "503")
	assert.Error(t, statuses[1])
	assert.NoError(t, statuses[2], "the third put took")
	assert.Len(t, h.sent(workloadRoute), 3)
	assert.Contains(t, h.logged(), "is not at garam; sending it again")
	assert.Equal(t, []time.Duration{time.Second, 2 * time.Second}, h.sleeps[:2], "the wait doubles")
}

func TestWorkload_NoReaderSendsNothing(t *testing.T) {
	h := newHarness(t)
	connection := h.establish()

	assert.NoError(t, connection.SyncWorkload(context.Background()))
	assert.Empty(t, h.sent(workloadRoute))
}

// reestablish is a Connection built over the stored State by a Service that now reads a workload.
func reestablish(t *testing.T, h *harness) clusteridentity.Connection {
	t.Helper()
	connection, err := h.service().Establish(context.Background())
	require.NoError(t, err)
	return connection
}
