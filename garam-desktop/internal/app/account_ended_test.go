package app_test

import (
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/lib/session"
	"github.com/garamsh/garam/lib/session/issuertest"
)

// signedInFor is a sign-in beside the garam that issued it, and what ends
// the life of its access token.
func signedInFor(t *testing.T) (*account.Client, *issuertest.Issuer, *httptest.Server, func()) {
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
	lapse := func() {
		require.NoError(t, sess.Store.Update(func(f *session.File) (bool, error) {
			f.Endpoints[sess.Endpoint].AccessExpiresAt = time.Now()
			return true, nil
		}))
	}
	return client, issuer, srv, lapse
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
