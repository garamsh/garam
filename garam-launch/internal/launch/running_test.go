package launch_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-launch/internal/launch"
)

func TestLinux_GoneTellsAnAccountFromNone(t *testing.T) {
	const nobodys = 3_999_999_999
	me := os.Getuid()
	assert.Equal(t, map[int]bool{nobodys: true}, launch.Linux{}.Gone([]int{me, 0, nobodys}))
	assert.Empty(t, launch.Linux{}.Gone([]int{me, 0}))
	other := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(other, "getent"), []byte("#!/bin/sh\nexit 1\n"), 0o700)) //nolint:gosec // a program
	t.Setenv("PATH", other)
	assert.Empty(t, launch.Linux{}.Gone([]int{me, nobodys}), "with no answer, none is gone")
	t.Setenv("PATH", "")
	assert.Empty(t, launch.Linux{}.Gone([]int{me, nobodys}), "with no way to ask, none is gone")
}
