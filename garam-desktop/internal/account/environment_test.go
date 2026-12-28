package account_test

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFromEnvironment_SignsInWithTheClientItBuilds: the client the app
// itself builds, not one a test hands an HTTP client, completes the
// browser sign-in with an empty config folder and no daemon.
func TestFromEnvironment_SignsInWithTheClientItBuilds(t *testing.T) {
	server := httptest.NewServer(newFake())
	t.Cleanup(server.Close)
	getenv, _ := sessionEnvironment(t, server.URL)
	client := fromEnvironment(t, getenv, newRing(true))

	signIn(t, client, server)
	assert.True(t, client.SignedIn(context.Background()))
	_, err := client.SignOut(context.Background())
	require.NoError(t, err)
}
