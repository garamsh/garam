package linuxsetup

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows/registry"
)

// A key of the test's own: the account's Run key is left alone.
func TestOnWindows_TheHolderStartsAtSignInUntilItIsTakenBack(t *testing.T) {
	item := runItem{key: `Software\garam-test\Run`, approved: `Software\garam-test\Approved`, command: `"C:\a folder\garam-linux-holder.exe"`}
	t.Cleanup(func() {
		_ = registry.DeleteKey(registry.CURRENT_USER, item.key)
		_ = registry.DeleteKey(registry.CURRENT_USER, item.approved)
		_ = registry.DeleteKey(registry.CURRENT_USER, `Software\garam-test`)
	})

	require.NoError(t, item.Unregister())
	assert.False(t, item.Registered())
	require.NoError(t, item.Register())
	assert.True(t, item.Registered())
	assert.False(t, runItem{key: item.key, command: `"D:\elsewhere.exe"`}.Registered())
	require.NoError(t, item.Unregister())
	assert.False(t, item.Registered())

	// As Task Manager writes one that the person turned off, and on again.
	assert.False(t, item.Blocked())
	approved, _, err := registry.CreateKey(registry.CURRENT_USER, item.approved, registry.SET_VALUE)
	require.NoError(t, err)
	defer func() { assert.NoError(t, approved.Close()) }()
	require.NoError(t, approved.SetBinaryValue(runName, []byte{3, 0, 0, 0, 1, 2, 3, 4, 5, 6, 7, 8}))
	require.NoError(t, item.Register())
	assert.True(t, item.Blocked(), "the person's turning it off was undone")
	require.NoError(t, approved.SetBinaryValue(runName, []byte{2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}))
	assert.False(t, item.Blocked())
}

func TestOnWindows_NoOtherProgramIsTakenForTheHolder(t *testing.T) {
	assert.False(t, IsHolder(os.Getpid()))
	assert.False(t, IsHolder(0))
}
