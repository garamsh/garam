package app_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/lib/session"
	"github.com/garamsh/garam/lib/session/issuertest"
)

// signOutDeletes counts what a sign-out deletes, and fails as it is told to.
type signOutDeletes struct {
	left, unbound      int
	leftErr, unbindErr error
}

func (d *signOutDeletes) hooks(path string) app.AccountHooks {
	return app.AccountHooks{
		Left:       func(context.Context) error { d.left++; return d.leftErr },
		Unbind:     func(context.Context) error { d.unbound++; return d.unbindErr },
		Unfinished: app.OpenUnfinishedSignOut(path),
	}
}

func accountWith(client *account.Client, hooks app.AccountHooks) *app.AccountService {
	gate := app.NewNotifyGate(func(context.Context) (account.Notifications, error) { return account.Notifications{}, nil }, nil)
	return app.NewAccountServiceWith(client, gate, app.NewSpeech(nil, ""), &forgetting{}, hooks)
}

func TestSignOut_SaysGaramWasNotReachedAndDeletesAllTheSame(t *testing.T) {
	issuer := issuertest.New()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.TrimPrefix(r.URL.Path, "/api") == "/v1/auth/logout" {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		issuer.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	path, err := account.SessionPath(t.TempDir())
	require.NoError(t, err)
	client := account.New(session.New(account.App, srv.URL, path, srv.Client()))
	shown, err := client.StartSignIn(t.Context())
	require.NoError(t, err)
	_, err = issuertest.Approve(srv.Client(), shown.URL)
	require.NoError(t, err)
	require.NoError(t, client.FinishSignIn(t.Context()))
	d := &signOutDeletes{}
	service := accountWith(client, d.hooks(filepath.Join(t.TempDir(), "unfinished")))

	out, err := service.SignOut(t.Context())

	require.NoError(t, err)
	assert.False(t, out.Revoked)
	assert.Equal(t, []int{1, 1}, []int{d.left, d.unbound})
	assert.False(t, client.HasSession(t.Context()))
}

// What could not be deleted does not keep the person signed in, is done
// again, and is not left beside the next person.
func TestSignOut_DeletesAgainWhatItCouldNotBeforeAnyoneSignsIn(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "unfinished")
	client := signedInClient(t)
	d := &signOutDeletes{leftErr: errors.New("the list is not deleted")}

	out, err := accountWith(client, d.hooks(marker)).SignOut(t.Context())

	require.NoError(t, err)
	assert.True(t, out.Revoked)
	require.FileExists(t, marker)

	// The app starts again.
	service := accountWith(client, d.hooks(marker))
	app.FinishSignOut(t.Context(), service)
	assert.Equal(t, 2, d.left)
	assert.FileExists(t, marker)

	_, err = service.StartSignIn(t.Context())
	require.ErrorIs(t, err, d.leftErr)
	require.ErrorIs(t, service.FinishSignIn(t.Context()), d.leftErr)

	d.leftErr = nil
	app.FinishSignOut(t.Context(), service)
	assert.NoFileExists(t, marker)
	_, err = service.StartSignIn(t.Context())
	require.NoError(t, err)
}

func TestSignOut_UnbindsAgainAtTheNextStartAndHoldsNoSignInForIt(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "unfinished")
	client := signedInClient(t)
	d := &signOutDeletes{unbindErr: errors.New("the gateway does not run")}

	_, err := accountWith(client, d.hooks(marker)).SignOut(t.Context())

	require.NoError(t, err)
	assert.Equal(t, 1, d.left, "what is kept for the account is deleted though the gateway was not told")
	require.FileExists(t, marker)
	service := accountWith(client, d.hooks(marker))
	app.FinishSignOut(t.Context(), service)
	assert.Equal(t, 2, d.unbound)
	_, err = service.StartSignIn(t.Context())
	require.NoError(t, err)
	assert.NoFileExists(t, marker)
}

// What an earlier sign-out left is nothing of the person signed in now.
func TestFinishSignOut_DeletesNothingWhileSomeoneIsSignedIn(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "unfinished")
	require.NoError(t, os.WriteFile(marker, nil, 0o600))
	d := &signOutDeletes{}

	app.FinishSignOut(t.Context(), accountWith(signedInClient(t), d.hooks(marker)))

	assert.Zero(t, d.left+d.unbound)
}

// goneKeyring is a keyring that went away, as the vault over it answers:
// it holds nothing that can be read.
type goneKeyring struct {
	session.Vault
	gone bool
}

func (u *goneKeyring) Get(name string) ([]byte, error) {
	if u.gone {
		return nil, session.ErrNoValue
	}
	return u.Vault.Get(name)
}

func (u *goneKeyring) Reachable() error {
	if u.gone {
		return errors.New("no keyring answers")
	}
	return nil
}

// unconfirming counts how often the kept organizations are said to
// maybe be another account's.
type unconfirming struct{ count int }

func (u *unconfirming) Unconfirm(context.Context) error { u.count++; return nil }

func TestSignOut_FailsAndDeletesNothingWhereTheKeyringCannotBeRead(t *testing.T) {
	issuer := issuertest.New()
	srv := httptest.NewServer(issuer)
	t.Cleanup(srv.Close)
	vault := &goneKeyring{Vault: session.NewMemoryVault()}
	held := session.New(account.App, srv.URL, "", srv.Client())
	held.Store = session.Store{Vault: vault}
	client := account.New(held)
	shown, err := client.StartSignIn(t.Context())
	require.NoError(t, err)
	_, err = issuertest.Approve(srv.Client(), shown.URL)
	require.NoError(t, err)
	require.NoError(t, client.FinishSignIn(t.Context()))
	d, list := &signOutDeletes{}, &unconfirming{}
	service := app.WithOrganizationList(accountWith(client, d.hooks("")), list)
	vault.gone = true

	_, err = service.SignOut(t.Context())

	require.Error(t, err)
	assert.Zero(t, d.left+d.unbound)
	assert.Zero(t, list.count, "a sign-out that failed changed no account")
}
