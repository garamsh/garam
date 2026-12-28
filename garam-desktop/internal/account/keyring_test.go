//go:build linux

// What runs here needs the Secret Service over D-Bus, which Linux alone
// has; the Keychain and DPAPI are tested where they are (package
// secretservice).

package account_test

import (
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	secretkeyring "github.com/garamsh/garam/garam-desktop/internal/secret/keyring"
	"github.com/garamsh/garam/garam-desktop/internal/secretservice/secretservicetest"
	"github.com/garamsh/garam/lib/session"
)

func TestSession_ALockedKeyringKeepsTheStoredSignInAsItIs(t *testing.T) {
	fake := secretservicetest.Start(t)
	server := httptest.NewServer(newFake())
	t.Cleanup(server.Close)
	s := session.New(account.App, server.URL, filepath.Join(t.TempDir(), "credentials"), server.Client())
	s.Store.Vault = account.NewVault(t.Context(), secretkeyring.Keyring{})
	client := account.New(s)
	signIn(t, client, server)
	stored := fake.Values()
	require.Len(t, stored, 1)
	fake.Lock()

	signedIn, err := client.ReadSignedIn(t.Context())
	assert.ErrorIs(t, err, secret.ErrKeyringLocked, "locked is not signed out")
	assert.False(t, signedIn)
	assert.ErrorIs(t, client.SignOut(t.Context()), secret.ErrKeyringLocked)
	_, err = client.Disconnect(t.Context())
	assert.ErrorIs(t, err, secret.ErrKeyringLocked)
	assert.ErrorIs(t, s.SetOrg("other"), secret.ErrKeyringLocked)
	assert.ErrorIs(t, s.Store.Vault.Delete("credentials"), secret.ErrKeyringLocked)

	assert.Equal(t, stored, fake.Values())
	assert.Zero(t, fake.Unlocks())

	fake.Open()
	signedIn, err = client.ReadSignedIn(t.Context())
	require.NoError(t, err)
	assert.True(t, signedIn)
}
