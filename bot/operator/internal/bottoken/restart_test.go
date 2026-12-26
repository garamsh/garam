package bottoken_test

import (
	"context"
	"maps"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/operator/internal/bottoken"
	"github.com/garamsh/garam/bot/operator/internal/keypins"
)

const invalidCredential = "invalid_credential"

// pinStore is a Store that outlives a connector, and fails its reads or its writes where a test asks.
type pinStore struct {
	*keypins.Memory
	mu                      sync.Mutex
	failReads, failsToWrite bool
}

// newPinStore is a Store whose pins began now, for the credentials issued from now on.
func newPinStore() *pinStore { return &pinStore{Memory: keypins.NewMemory(time.Now())} }

func (p *pinStore) fail(reads, writes bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.failReads, p.failsToWrite = reads, writes
}

func (p *pinStore) Change(ctx context.Context, change func(*keypins.Entry) (bool, error)) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.failReads {
		return keypins.ErrUnavailable
	}
	return p.Memory.Change(ctx, func(entry *keypins.Entry) (bool, error) {
		if entry.Pins == nil {
			entry.Pins = map[string]keypins.Pin{}
		}
		if !p.failsToWrite {
			return change(entry)
		}
		copied := keypins.Entry{Since: entry.Since, Pins: maps.Clone(entry.Pins)}
		if changed, err := change(&copied); err != nil || !changed {
			return false, err
		}
		return false, keypins.ErrUnavailable
	})
}

func (p *pinStore) kept(t *testing.T) keypins.Entry {
	t.Helper()
	entry, err := keypins.Open(t.Context(), p.Memory, time.Now)
	require.NoError(t, err)
	return entry
}

// keepingPins has a connector keep its pins in store, its clock ahead by after.
func keepingPins(store *pinStore, after time.Duration) options {
	return func(cfg *bottoken.Config) {
		cfg.Pins = keypins.Stores{store}
		cfg.Now = func() time.Time { return time.Now().Add(after) }
	}
}

// A connector that keeps its pins takes, after a restart, the credential it took before it, for the same key
// alone, and one no key has obtained a token for (CRED-3).
func TestServe_ARestartedConnectorServesThePinnedKeyAndNoOther(t *testing.T) {
	store := newPinStore()
	s := start(t, keepingPins(store, 0))
	used, unused := s.api.credentialFor(t, watched, mira), s.api.credentialFor(t, watched, mira)
	process, other := newProcess(t), newProcess(t)
	require.Equal(t, http.StatusOK, s.obtain(t, used, process).status)

	restarted := s.restart(t, keepingPins(store, 5*time.Second))

	refused := restarted.obtain(t, used, other)
	assert.Equal(t, http.StatusUnauthorized, refused.status, "another key")
	assert.Equal(t, invalidCredential, refused.code())
	answered := restarted.obtain(t, used, process)
	require.Equal(t, http.StatusOK, answered.status, answered.body)
	assert.Equal(t, http.StatusOK, restarted.obtain(t, unused, process).status,
		"a credential issued before the restart that obtained no token")
	assert.Equal(t, http.StatusUnauthorized, restarted.obtain(t, unused, other).status, "and is pinned by it")
}

func TestServe_AContainerThatRestartedWhileTheConnectorWasDownPinsItsOwnKey(t *testing.T) {
	store := newPinStore()
	s := start(t, keepingPins(store, 0))
	running := func(container string, restarts int32) {
		s.pods.set(watched, workloadPod(mira), bottoken.Pod{UID: podUID(mira), ServiceAccount: mira,
			BotUID: botUID(mira), Container: container, Restarts: restarts}, true)
	}
	running("containerd://one", 0)
	credential := s.api.credentialFor(t, watched, mira)
	before, after := newProcess(t), newProcess(t)
	require.Equal(t, http.StatusOK, s.obtain(t, credential, before).status)

	restarted := s.restart(t, keepingPins(store, 0))
	assert.Equal(t, http.StatusUnauthorized, restarted.obtain(t, credential, after).status, "control: the same container")
	running("containerd://two", 1)

	assert.Equal(t, http.StatusOK, restarted.obtain(t, credential, after).status)
	assert.Equal(t, http.StatusUnauthorized, restarted.obtain(t, credential, before).status)
}

// Pins that began after a credential was issued may lack the one it had, as at the first start of a
// connector that keeps them.
func TestServe_RefusesACredentialIssuedBeforeItsPinsBegan(t *testing.T) {
	s := start(t)
	credential := s.api.credentialFor(t, watched, mira)
	process := newProcess(t)
	require.Equal(t, http.StatusOK, s.obtain(t, credential, process).status)

	upgraded := s.restart(t, keepingPins(&pinStore{Memory: &keypins.Memory{}}, 5*time.Second))

	refused := upgraded.obtain(t, credential, process)
	assert.Equal(t, http.StatusUnauthorized, refused.status)
	assert.Equal(t, invalidCredential, refused.code())
}

func TestServe_AnswersNoTokenWhereThePinIsNotReadOrNotKept(t *testing.T) {
	store := newPinStore()
	s := start(t, keepingPins(store, 0))
	credential := s.api.credentialFor(t, watched, mira)
	process := newProcess(t)

	store.fail(false, true)
	refused := s.obtain(t, credential, process)
	assert.Equal(t, http.StatusServiceUnavailable, refused.status, "a pin that is not kept")
	assert.Equal(t, unavailable, refused.code())
	assert.NotContains(t, refused.body, "access_token")
	assert.Empty(t, store.kept(t).Pins)
	require.Len(t, s.mint.read(), 1, "garam was asked before the pin was written")

	store.fail(true, false)
	unread := s.obtain(t, credential, process)
	assert.Equal(t, http.StatusServiceUnavailable, unread.status, "pins that are not read")
	assert.Equal(t, unavailable, unread.code())
	assert.Len(t, s.mint.read(), 1, "garam is not asked")

	store.fail(false, false)
	assert.Equal(t, http.StatusOK, s.obtain(t, credential, process).status, "control: the store answers")
}

// What is kept names no credential, and a pin leaves once its credential can no longer verify.
func TestServe_KeepsNoCredentialAndDropsThePinOfAnExpiredOne(t *testing.T) {
	store := newPinStore()
	s := start(t, keepingPins(store, 0))
	first := s.api.credentialFor(t, watched, mira)
	process := newProcess(t)
	require.Equal(t, http.StatusOK, s.obtain(t, first, process).status)
	kept := store.kept(t).Pins
	require.Len(t, kept, 1)
	for subject, pin := range kept {
		assert.Regexp(t, `^[0-9a-f]{64}$`, subject)
		assert.Equal(t, process.thumbprint(), pin.Key)
	}

	require.NoError(t, store.Change(t.Context(), func(entry *keypins.Entry) (bool, error) {
		entry.Pins["expired"] = keypins.Pin{Key: "a-thumbprint", Until: time.Now().Add(-time.Second)}
		return true, nil
	}))
	require.Len(t, store.kept(t).Pins, 2)
	require.Equal(t, http.StatusOK, s.obtain(t, s.api.credentialFor(t, watched, mira), process).status)
	after := store.kept(t).Pins
	assert.Len(t, after, 2, "the live credentials'")
	assert.NotContains(t, after, "expired")
}

// Two connectors that overlap keep one set of pins, so of two keys at once one obtains the token.
func TestServe_TwoConnectorsServeOneKeyOfACredential(t *testing.T) {
	store := newPinStore()
	first := start(t, keepingPins(store, 0))
	first.mint.set(nil, 50*time.Millisecond)
	second := first.restart(t, keepingPins(store, 0))
	for range 5 {
		credential := first.api.credentialFor(t, watched, mira)
		answers := make([]answer, 2)
		var calls sync.WaitGroup
		for i, s := range []*server{first, second} {
			process := newProcess(t)
			calls.Go(func() { answers[i] = s.obtain(t, credential, process) })
		}
		calls.Wait()
		statuses := []int{answers[0].status, answers[1].status}
		assert.ElementsMatch(t, []int{http.StatusOK, http.StatusUnauthorized}, statuses)
	}
}
