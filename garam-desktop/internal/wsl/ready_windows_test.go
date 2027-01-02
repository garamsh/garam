package wsl

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows/registry"
)

func TestPolicyForbids(t *testing.T) {
	const path = `SOFTWARE\garam-test-wsl-policy`
	forbidden, err := policyForbids(registry.CURRENT_USER, path)
	require.NoError(t, err)
	assert.False(t, forbidden)
	key, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	require.NoError(t, err)
	t.Cleanup(func() {
		assert.NoError(t, key.Close())
		assert.NoError(t, registry.DeleteKey(registry.CURRENT_USER, path))
	})
	forbidden, err = policyForbids(registry.CURRENT_USER, path)
	require.NoError(t, err)
	assert.False(t, forbidden, "a key without the value")
	for value, want := range map[uint32]bool{1: false, 0: true} {
		require.NoError(t, key.SetDWordValue("AllowWSL", value))
		forbidden, err = policyForbids(registry.CURRENT_USER, path)
		require.NoError(t, err)
		assert.Equal(t, want, forbidden)
	}
}

func TestHasService(t *testing.T) {
	has, err := hasService("RpcSs")
	require.NoError(t, err)
	assert.True(t, has)
	has, err = hasService("garam-no-such-service")
	require.NoError(t, err)
	assert.False(t, has)
}

// A GitHub runner has WSL 2 and its account is an administrator, who is
// asked nothing.
func TestOnWindows_ThisPCIsReadAsItIs(t *testing.T) {
	if os.Getenv("GARAM_TEST_WSL_SYSTEM") == "" {
		t.Skip("GARAM_TEST_WSL_SYSTEM names no system: not the runner with WSL 2")
	}
	p, err := ThisPC(filepath.Join(t.TempDir(), "linux"))
	require.NoError(t, err)

	state := p.Check(t.Context())

	assert.Equal(t, Ready, state.Finding, state.Said)
	shell := filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
	code, err := elevate(context.Background(), shell, "/c", "exit 3010")
	require.NoError(t, err)
	assert.Equal(t, 3010, code)
}
