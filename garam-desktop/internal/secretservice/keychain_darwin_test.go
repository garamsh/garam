//go:build darwin && cgo

package secretservice_test

import (
	"crypto/rand"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/secretservice"
)

// It keeps its values in the Keychain of whoever runs it, under
// references of its own that it forgets.
func TestKeychain(t *testing.T) { keyringSuite(t) }

func TestKeychain_AnItemAnyAppMayReadIsMadeAnewBeforeAValueGoesIn(t *testing.T) {
	ref := "garam-test/" + rand.Text()
	t.Cleanup(func() { _ = secretservice.Delete(ref) })
	require.NoError(t, secretservice.Set(ref, "own"))
	require.False(t, secretservice.Loose(ref), "an item the app made is its own")
	require.NoError(t, secretservice.Delete(ref))
	// -A lets every app read it without asking.
	out, err := exec.Command("/usr/bin/security", "add-generic-password",
		"-A", "-s", "garam-desktop", "-a", ref, "-w", "planted").CombinedOutput()
	require.NoError(t, err, string(out))
	require.True(t, secretservice.Loose(ref))

	require.NoError(t, secretservice.Set(ref, "real"))

	assert.False(t, secretservice.Loose(ref))
	got, err := secretservice.Get(ref)
	require.NoError(t, err)
	assert.Equal(t, "real", got)
}
