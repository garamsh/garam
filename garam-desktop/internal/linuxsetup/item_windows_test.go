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
	item := runItem{key: `Software\garam-test\Run`, command: `"C:\a folder\garam-linux-holder.exe"`}
	t.Cleanup(func() {
		_ = registry.DeleteKey(registry.CURRENT_USER, item.key)
		_ = registry.DeleteKey(registry.CURRENT_USER, `Software\garam-test`)
	})

	require.NoError(t, item.Unregister())
	assert.False(t, item.Registered())
	require.NoError(t, item.Register())
	assert.True(t, item.Registered())
	assert.False(t, runItem{key: item.key, command: `"D:\elsewhere.exe"`}.Registered())
	require.NoError(t, item.Unregister())
	assert.False(t, item.Registered())
}

func TestOnWindows_NoOtherProgramIsTakenForTheHolder(t *testing.T) {
	assert.False(t, IsHolder(os.Getpid()))
	assert.False(t, IsHolder(0))
}
