package account_test

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
)

// TestFromEnvironment_SignsInWithTheClientItBuilds: the client the app
// itself builds, not one a test hands an HTTP client, completes the
// device grant with an empty config folder and no daemon.
func TestFromEnvironment_SignsInWithTheClientItBuilds(t *testing.T) {
	server := httptest.NewServer(newFake())
	t.Cleanup(server.Close)
	env := map[string]string{"GARAM_ENDPOINT": server.URL, "XDG_CONFIG_HOME": t.TempDir()}
	client, err := account.FromEnvironment(func(key string) string { return env[key] },
		func() (string, error) { return t.TempDir(), nil })
	require.NoError(t, err)

	signIn, err := client.StartSignIn(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "ABCD-EFGH", signIn.UserCode)
	require.NoError(t, client.FinishSignIn(context.Background()))
	assert.True(t, client.SignedIn(context.Background()))
	require.NoError(t, client.SignOut(context.Background()))
}
