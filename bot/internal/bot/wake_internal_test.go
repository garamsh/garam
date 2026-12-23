package bot

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"encoding/pem"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// waitRefused is a workspace refused on every call with the code until allow is called, whose waits
// pass at once until one is hold long, which lasts until it is ended.
type waitRefused struct {
	code access.Code
	hold time.Duration

	mu    sync.Mutex
	good  bool
	waits []time.Duration
	held  chan struct{} // closed once the long wait began
	// during runs while the first call is under way.
	during func()
}

func (r *waitRefused) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.during != nil {
		r.during()
		r.during = nil
	}
	w.Header().Set("Content-Type", "application/json")
	if r.good {
		_ = json.NewEncoder(w).Encode(access.Workspace{Attachment: "main", Phase: workspace.PhasePending})
		return
	}
	w.WriteHeader(http.StatusServiceUnavailable)
	_ = json.NewEncoder(w).Encode(access.ErrorBody{Error: r.code})
}

func (r *waitRefused) sleep(ctx context.Context, d time.Duration) error {
	r.mu.Lock()
	r.waits = append(r.waits, d)
	long := d >= r.hold
	if long && r.held != nil {
		close(r.held)
		r.held = nil
	}
	r.mu.Unlock()
	if long {
		<-ctx.Done()
	}

	return ctx.Err()
}

func (r *waitRefused) waited() []time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.waits)
}

// runRefused runs a Workspace against r until its wait is as long as they get.
func runRefused(t *testing.T, r *waitRefused, wake *Wake) {
	t.Helper()
	held := make(chan struct{})
	r.hold, r.held = lastWait, held
	server := httptest.NewTLSServer(r)
	t.Cleanup(server.Close)
	dir := t.TempDir()
	trust, credential := filepath.Join(dir, "ca.crt"), filepath.Join(dir, "credential")
	require.NoError(t, os.WriteFile(trust, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0o600))
	require.NoError(t, os.WriteFile(credential, []byte("a credential the stand-in does not check"), 0o600))
	key, err := NewKey()
	require.NoError(t, err)
	w, err := NewWorkspace(WorkspaceConfig{
		URL: server.URL, TrustFile: trust, CredentialFile: credential, Attachment: "main", Key: key,
		Sleep: r.sleep, Wake: wake,
	})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.Run(ctx, func(error) {})
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	select {
	case <-held:
	case <-time.After(5 * time.Second):
		require.Fail(t, "the wait never grew to its longest")
	}
}

func TestWorkspace_AsksAgainAtOnceWhenItsLoginComesBack_ASSIGN4(t *testing.T) {
	r := &waitRefused{code: access.CodeWaitingForGateway}
	wake := &Wake{}
	runRefused(t, r, wake)
	before := len(r.waited())

	wake.Set(1)

	require.Eventually(t, func() bool { return len(r.waited()) > before }, 5*time.Second, time.Millisecond)
	assert.Equal(t, firstWait, r.waited()[before], "refused again, it waits from the shortest")
}

func TestWorkspace_KeepsAWaitThatIsForNoLogin_ASSIGN4(t *testing.T) {
	r := &waitRefused{code: access.CodeTemporarilyUnavailable}
	wake := &Wake{}
	runRefused(t, r, wake)
	before := r.waited()

	wake.Set(1)

	time.Sleep(50 * time.Millisecond)
	assert.Equal(t, before, r.waited())
}

func TestWorkspace_ALoginThatComesBackWhileItAsksEndsTheWaitAfterTheRefusal_ASSIGN4(t *testing.T) {
	r := &waitRefused{code: access.CodeWaitingForGateway}
	wake := &Wake{}
	r.during = func() { wake.Set(1) }
	runRefused(t, r, wake)

	assert.Equal(t, []time.Duration{firstWait, firstWait, 2 * firstWait}, r.waited()[:3], "the first wait is ended, and the back-off begins again")
}
