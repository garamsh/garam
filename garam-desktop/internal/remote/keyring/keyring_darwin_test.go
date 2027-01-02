//go:build darwin && cgo

package keyring_test

import (
	"crypto/rand"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/garam-desktop/internal/remote/keyring"
)

// It keeps its value in the Keychain of whoever runs it, under a
// reference of its own that it forgets.
func TestKeyring_OnAMacKeepsReadsAndDeletes(t *testing.T) {
	ring, ctx := keyring.Keyring{}, t.Context()
	ref := "remote-device/test-" + rand.Text() + "/identity"
	t.Cleanup(func() { _ = ring.Delete(t.Context(), ref) })
	require.NoError(t, ring.Available(ctx))
	require.NoError(t, ring.Unlock(ctx))

	require.NoError(t, ring.Set(ctx, ref, "k"))
	value, err := ring.Get(ctx, ref)
	require.NoError(t, err)
	assert.Equal(t, remote.Secret("k"), value)

	require.NoError(t, ring.Delete(ctx, ref))
	require.NoError(t, ring.Delete(ctx, ref))
	_, err = ring.Get(ctx, ref)
	assert.ErrorIs(t, err, remote.ErrKeyGone)
}
