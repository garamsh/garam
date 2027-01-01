package engineprograms

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A link of a system folder into the person's home is a command they
// have and no bot runs.
func TestElsewhereNamesALinkOutOfWhatAWorkspaceSees(t *testing.T) {
	system, file := t.TempDir(), filepath.Join(t.TempDir(), "opencode")
	require.NoError(t, os.WriteFile(file, []byte("#!/bin/sh\n"), 0o700))
	assert.False(t, elsewhere([]string{"opencode"}, "", "", []string{system}))
	require.NoError(t, os.Symlink(file, filepath.Join(system, "opencode")))
	assert.True(t, elsewhere([]string{"opencode"}, "", "", []string{system}))
}
