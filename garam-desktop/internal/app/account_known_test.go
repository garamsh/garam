package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/lib/session"
	"github.com/garamsh/garam/lib/session/issuertest"
)

// signedInClient is a client signed in to a server that knows one
// person, grn:user:u-1, in no organization.
func signedInClient(t *testing.T) *account.Client {
	t.Helper()
	client := signingIn(t)
	require.NoError(t, client.FinishSignIn(t.Context()))
	return client
}

// signingIn is signedInClient before its sign-in, approved in the
// browser, is finished.
func signingIn(t *testing.T) *account.Client {
	t.Helper()
	issuer := issuertest.New()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/api")
		switch {
		case path == "/v1/auth/logout":
			w.WriteHeader(http.StatusNoContent)
		case issuertest.Handles(path):
			issuer.ServeHTTP(w, r)
		case path == "/v1/me":
			w.Header().Set("Content-Type", "application/json")
			assert.NoError(t, json.NewEncoder(w).Encode(map[string]string{"grn": "grn:user:u-1", "nickname": "sam"}))
		case path == "/v1/orgs":
			w.Header().Set("Content-Type", "application/json")
			assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{"items": []any{}}))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	path := filepath.Join(t.TempDir(), "credentials")
	client := account.New(session.New(account.App, srv.URL, path, srv.Client()))
	shown, err := client.StartSignIn(t.Context())
	require.NoError(t, err)
	status, err := issuertest.Approve(srv.Client(), shown.URL)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	return client
}

func TestMe_TellsWhoIsKnownAndAnswersWhereThatFails(t *testing.T) {
	var told []string
	service := app.NewAccountServiceWith(signedInClient(t), app.NewNotifyGate(nil, nil), nil, &forgetting{},
		app.AccountHooks{Known: func(account string) error {
			told = append(told, account)
			return errors.New("the record does not open")
		}})

	person, err := service.Me(t.Context())

	require.NoError(t, err)
	assert.Equal(t, "grn:user:u-1", person.ID)
	assert.Equal(t, []string{"grn:user:u-1"}, told)
}

// What the hook asks an organization is not answered from the decisions
// kept for whoever signed in before.
func TestAccountHooks_RunOnceTheDecisionsAreDropped(t *testing.T) {
	decisions := &forgetting{}
	gate := app.NewNotifyGate(func(context.Context) (account.Notifications, error) { return account.Notifications{}, nil }, nil)
	var in, out []int
	service := app.NewAccountServiceWith(signingIn(t), gate, app.NewSpeech(nil, ""), decisions, app.AccountHooks{
		SignedIn:  func(context.Context) { in = append(in, len(decisions.forgot)) },
		SignedOut: func() { out = append(out, len(decisions.forgot)) },
	})

	require.NoError(t, service.FinishSignIn(t.Context()))
	_, _ = service.SignOut(t.Context())
	_, _ = service.SignOut(t.Context())

	assert.Equal(t, []int{1}, in)
	assert.Equal(t, []int{1, 2, 3}, out)
}

// Signing in again for a new list of devices does all that a sign-in
// does, and another person's nothing.
func TestFinishSignInAs_DoesWhatASignInDoes(t *testing.T) {
	for person, does := range map[string]bool{issuertest.Subject: true, "grn:user/eve": false} {
		decisions := &forgetting{}
		gate := app.NewNotifyGate(func(context.Context) (account.Notifications, error) { return account.Notifications{}, nil }, nil)
		in, out, another := 0, 0, 0
		service := app.NewAccountServiceWith(signingIn(t), gate, app.NewSpeech(nil, ""), decisions, app.AccountHooks{
			SignedIn: func(context.Context) { in++ }, SignedOut: func() { out++ },
			Another: func() { another++ },
		})

		err := app.FinishSignInAs(t.Context(), service, person)

		if !does {
			assert.ErrorIs(t, err, session.ErrOtherPerson)
			assert.Zero(t, in+out+len(decisions.forgot))
			continue
		}
		require.NoError(t, err)
		assert.Equal(t, []int{1, 1, 1}, []int{in, out, len(decisions.forgot)})
		// The page is not told of another: a PC that is joining asks for
		// this sign-in, and the screen it is on would close and end it.
		assert.Zero(t, another)
	}
}

// What is kept for the account alone goes as the person signs out, and
// at no sign-in.
func TestAccountHooks_LeftRunsOnlyWhereThePersonLeaves(t *testing.T) {
	gate := app.NewNotifyGate(func(context.Context) (account.Notifications, error) { return account.Notifications{}, nil }, nil)
	left, unbound, another := 0, 0, 0
	service := app.NewAccountServiceWith(signingIn(t), gate, app.NewSpeech(nil, ""), &forgetting{}, app.AccountHooks{
		Another: func() { another++ },
		Left:    func(context.Context) error { left++; return nil },
		Unbind:  func(context.Context) error { unbound++; return nil },
	})
	require.NoError(t, service.FinishSignIn(t.Context()))
	require.Zero(t, left+unbound, "a sign-in leaves them kept")
	require.Equal(t, 1, another, "a sign-in may be another's")

	out, err := service.SignOut(t.Context())

	require.NoError(t, err)
	assert.True(t, out.Revoked)
	assert.Equal(t, []int{1, 1}, []int{left, unbound})
	assert.Equal(t, 2, another)
}

// lockable is a keyring the screen can lock.
type lockable struct {
	locked atomic.Bool
	mu     sync.Mutex
	values map[string][]byte
}

func (l *lockable) Get(name string) ([]byte, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.locked.Load() {
		return nil, secret.ErrKeyringLocked
	}
	if v, ok := l.values[name]; ok {
		return v, nil
	}
	return nil, session.ErrNoValue
}

func (l *lockable) Set(name string, value []byte) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.locked.Load() {
		return secret.ErrKeyringLocked
	}
	l.values[name] = value
	return nil
}

func (l *lockable) Delete(name string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.locked.Load() {
		return secret.ErrKeyringLocked
	}
	delete(l.values, name)
	return nil
}

// A session that is still held behind a locked keyring keeps what is
// kept for it.
func TestAccountHooks_LeftWaitsWhereTheKeyringLockedWhileSigningOutFailed(t *testing.T) {
	keyring := &lockable{values: map[string][]byte{}}
	issuer := issuertest.New()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/api")
		if path == "/v1/auth/logout" {
			keyring.locked.Store(true)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		issuer.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	held := session.New(account.App, srv.URL, "", srv.Client())
	held.Store = session.Store{Vault: keyring}
	client := account.New(held)
	shown, err := client.StartSignIn(t.Context())
	require.NoError(t, err)
	_, err = issuertest.Approve(srv.Client(), shown.URL)
	require.NoError(t, err)
	gate := app.NewNotifyGate(func(context.Context) (account.Notifications, error) { return account.Notifications{}, nil }, nil)
	left, unbound := 0, 0
	service := app.NewAccountServiceWith(client, gate, app.NewSpeech(nil, ""), &forgetting{}, app.AccountHooks{
		Left:   func(context.Context) error { left++; return nil },
		Unbind: func(context.Context) error { unbound++; return nil },
	})
	require.NoError(t, service.FinishSignIn(t.Context()))

	_, err = service.SignOut(t.Context())

	require.Error(t, err, "the person is still signed in")
	assert.Zero(t, left+unbound)
}
