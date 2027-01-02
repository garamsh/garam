package app_test

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/session"
	"github.com/garamsh/garam/lib/session/issuertest"
)

// signedInFor is a sign-in beside the garam that issued it, and what ends
// the life of its access token.
func signedInFor(t *testing.T) (*account.Client, *issuertest.Issuer, *httptest.Server, func()) {
	t.Helper()
	client, sess, issuer, srv := signedInWith(t)
	lapse := func() {
		require.NoError(t, sess.Store.Update(func(f *session.File) (bool, error) {
			f.Endpoints[sess.Endpoint].AccessExpiresAt = time.Now()
			return true, nil
		}))
	}
	return client, issuer, srv, lapse
}

// signedInWith is a sign-in, the session that keeps it and the garam that
// issued it.
func signedInWith(t *testing.T) (*account.Client, *session.Session, *issuertest.Issuer, *httptest.Server) {
	t.Helper()
	issuer := issuertest.New()
	srv := httptest.NewServer(issuer)
	t.Cleanup(srv.Close)
	sess := session.New(account.App, srv.URL, filepath.Join(t.TempDir(), "credentials"), srv.Client())
	client := account.New(sess)
	shown, err := client.StartSignIn(t.Context())
	require.NoError(t, err)
	_, err = issuertest.Approve(srv.Client(), shown.URL)
	require.NoError(t, err)
	require.NoError(t, client.FinishSignIn(t.Context()))
	return client, sess, issuer, srv
}

// A sign-in garam ended stops what a sign-out stops, once, and deletes
// nothing kept on this PC.
func TestSignInEnded_StopsOnceAndDeletesNothing(t *testing.T) {
	client, issuer, _, lapse := signedInFor(t)
	d := &signOutDeletes{}
	stopped, another := 0, 0
	hooks := d.hooks(filepath.Join(t.TempDir(), "unfinished"))
	hooks.SignedOut = func() { stopped++ }
	hooks.Another = func() { another++ }
	service := accountWith(client, hooks)

	ended, err := service.SignInEnded(t.Context())
	require.NoError(t, err)
	require.False(t, ended)

	issuer.Revoke()
	lapse()
	for range 2 {
		ended, err = service.SignInEnded(t.Context())
		require.NoError(t, err)
		assert.True(t, ended)
	}

	assert.Equal(t, 1, stopped)
	assert.Equal(t, 1, another, "the page is told that nobody is signed in")
	assert.Zero(t, d.left+d.unbound)
}

// A garam out of reach ends no sign-in.
func TestSignInEnded_IsNotSaidWhileGaramIsNotReached(t *testing.T) {
	client, _, srv, lapse := signedInFor(t)
	stopped := 0
	service := accountWith(client, app.AccountHooks{SignedOut: func() { stopped++ }})

	srv.Close()
	lapse()
	ended, err := service.SignInEnded(t.Context())

	require.NoError(t, err)
	assert.False(t, ended)
	assert.Zero(t, stopped)
}

// A sign-in whose file is gone while the app runs is over, and the
// account's reads say that the PC is signed out.
func TestSignInEnded_IsSaidOnceWhatKeptTheSignInIsGone(t *testing.T) {
	client, sess, _, _ := signedInWith(t)
	d := &signOutDeletes{}
	stopped := 0
	hooks := d.hooks(filepath.Join(t.TempDir(), "unfinished"))
	hooks.SignedOut = func() { stopped++ }
	service := accountWith(client, hooks)
	ended, err := service.SignInEnded(t.Context())
	require.NoError(t, err)
	require.False(t, ended)

	require.NoError(t, os.Remove(sess.Store.Path))

	for range 2 {
		ended, err = service.SignInEnded(t.Context())
		require.NoError(t, err)
		assert.True(t, ended)
	}
	assert.Equal(t, 1, stopped)
	assert.Zero(t, d.left+d.unbound, "nothing kept on this PC is deleted")
	_, ways := service.SignInWays(t.Context())
	_, sessions := service.Sessions(t.Context())
	for _, err := range []error{ways, sessions} {
		code, _, _ := errorx.CodeOf(err)
		assert.Equal(t, "account.signed_out", code)
	}
}

// A PC signed out of by the person, or never signed in, lost no sign-in.
func TestSignInEnded_IsNotSaidAfterASignOut(t *testing.T) {
	client, _, _, _ := signedInWith(t)
	service := accountWith(client, app.AccountHooks{})
	ended, err := service.SignInEnded(t.Context())
	require.NoError(t, err)
	require.False(t, ended)

	_, err = service.SignOut(t.Context())
	require.NoError(t, err)

	ended, err = service.SignInEnded(t.Context())
	require.NoError(t, err)
	assert.False(t, ended)

	ended, err = accountWith(client, app.AccountHooks{}).SignInEnded(t.Context())
	require.NoError(t, err)
	assert.False(t, ended, "the app started signed out")
}
