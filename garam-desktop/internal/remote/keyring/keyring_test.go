//go:build !darwin && !windows

package keyring_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/garam-desktop/internal/remote/keyring"
	"github.com/garamsh/garam/garam-desktop/internal/secretservice/secretservicetest"
)

func TestKeyring_KeepsReadsAndDeletes(t *testing.T) {
	fake := secretservicetest.Start(t)
	ring, ctx := keyring.Keyring{}, t.Context()
	require.NoError(t, ring.Available(ctx))
	require.NoError(t, ring.Unlock(ctx))
	require.NoError(t, ring.Set(ctx, "remote-device/a/identity", "k"))
	value, err := ring.Get(ctx, "remote-device/a/identity")
	require.NoError(t, err)
	assert.Equal(t, remote.Secret("k"), value)
	_, err = ring.Get(ctx, "remote-device/a/approval")
	assert.ErrorIs(t, err, remote.ErrKeyGone)

	fake.Lock()
	_, err = ring.Get(ctx, "remote-device/a/identity")
	assert.ErrorIs(t, err, remote.ErrKeyringLocked, "a locked keyring is not one that lost the key")
	assert.ErrorIs(t, ring.Set(ctx, "remote-device/a/identity", "l"), remote.ErrKeyringLocked)
	assert.ErrorIs(t, ring.Delete(ctx, "remote-device/a/identity"), remote.ErrKeyringLocked)
	assert.Zero(t, fake.Unlocks(), "only a step of the person's shows the prompt")

	fake.Open()
	require.NoError(t, ring.Delete(ctx, "remote-device/a/identity"))
	require.NoError(t, ring.Delete(ctx, "remote-device/a/identity"))
	assert.Empty(t, fake.Values())
}

// A computer without a keyring gets no key, and no file in its place.
func TestKeyring_WithoutOneItRefuses(t *testing.T) {
	secretservicetest.Bus(t)
	ring, ctx := keyring.Keyring{}, t.Context()
	assert.ErrorIs(t, ring.Available(ctx), remote.ErrNoKeyring)
	assert.ErrorIs(t, ring.Set(ctx, "remote-device/a/identity", "k"), remote.ErrNoKeyring)
}
