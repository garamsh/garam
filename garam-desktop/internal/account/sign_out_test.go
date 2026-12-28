package account_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/lib/session"
	"github.com/garamsh/garam/lib/session/issuertest"
)

// signedInKeeping is a client signed in to a server that answers no
// sign-out, keeping its session in keyring.
func signedInKeeping(t *testing.T, keyring *ring) *account.Client {
	t.Helper()
	issuer := issuertest.New()
	ended := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.TrimPrefix(r.URL.Path, "/api") == "/v1/auth/logout" {
			select {
			case <-r.Context().Done():
			case <-ended:
			}
			return
		}
		issuer.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(ended) })
	held := session.New(account.App, srv.URL, "", srv.Client())
	held.Store = session.Store{Vault: account.NewVault(t.Context(), keyring)}
	client := account.New(held)
	shown, err := client.StartSignIn(t.Context())
	require.NoError(t, err)
	_, err = issuertest.Approve(srv.Client(), shown.URL)
	require.NoError(t, err)
	require.NoError(t, client.FinishSignIn(t.Context()))
	return client
}

func TestClient_SignOutDeletesTheSessionWhereGaramDoesNotAnswer(t *testing.T) {
	keyring := newRing(true)
	client := signedInKeeping(t, keyring)
	account.SetSignOutLimit(client, 100*time.Millisecond)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	revoked, err := client.SignOut(ctx)

	require.Error(t, err)
	require.NoError(t, ctx.Err(), "the sign-out gave up on garam by its own limit")
	assert.False(t, revoked)
	assert.Empty(t, keyring.values)
}

// A keyring that went away keeps what it holds, so nothing is said to be
// deleted.
func TestClient_SignOutFailsWhereTheKeyringCannotBeRead(t *testing.T) {
	keyring := newRing(true)
	client := signedInKeeping(t, keyring)
	keyring.mu.Lock()
	keyring.failing = true
	keyring.mu.Unlock()

	_, err := client.SignOut(t.Context())

	require.ErrorIs(t, err, errBroken)
	assert.NotEmpty(t, keyring.values)
}

func TestNewVault_SaysAValueTheKeyringDidNotDeleteIsStillHeld(t *testing.T) {
	keyring := newRing(true)
	vault := account.NewVault(t.Context(), keyring)
	require.NoError(t, vault.Set("credentials", []byte("v1")))
	keyring.mu.Lock()
	keyring.failing = true
	keyring.mu.Unlock()

	assert.ErrorIs(t, vault.Delete("credentials"), errBroken)
}
