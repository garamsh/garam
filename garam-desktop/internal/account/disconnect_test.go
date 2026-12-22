package account_test

import (
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDisconnect_EmptiesTheKeychainOfTheKeyAndTheSession(t *testing.T) {
	server := httptest.NewServer(newFake())
	t.Cleanup(server.Close)
	getenv, _ := sessionEnvironment(t, server.URL)
	keyring := newRing(true)
	client := fromEnvironment(t, getenv, keyring)
	signIn(t, client, server)
	require.Len(t, keyring.values, 1, "the key and the session are in the keychain before")

	revoked, err := client.Disconnect(t.Context())

	require.NoError(t, err)
	assert.True(t, revoked)
	assert.Empty(t, keyring.values)
	assert.False(t, client.SignedIn(t.Context()))
}

func TestDisconnect_EmptiesTheKeychainWhereGaramCannotBeReached(t *testing.T) {
	server := httptest.NewServer(newFake())
	getenv, _ := sessionEnvironment(t, server.URL)
	keyring := newRing(true)
	client := fromEnvironment(t, getenv, keyring)
	signIn(t, client, server)
	require.Len(t, keyring.values, 1)
	server.Close()

	revoked, err := client.Disconnect(t.Context())

	assert.Error(t, err, "the person is told garam was not asked")
	assert.False(t, revoked)
	assert.Empty(t, keyring.values, "the device is cut off here all the same")
	assert.False(t, client.SignedIn(t.Context()))
}
