package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRun_WriteThroughALinkedMissingDirectoryExitsLink(t *testing.T) {
	dir := realDir(t)
	elsewhere, linked := filepath.Join(dir, "elsewhere"), filepath.Join(dir, "agent")
	require.NoError(t, os.Mkdir(elsewhere, 0o700))
	require.NoError(t, os.Symlink(elsewhere, linked))

	var out, errOut bytes.Buffer
	assert.Equal(t, exitLink, run([]string{"write", filepath.Join(linked, "deeper", "token")}, strings.NewReader("token"), &out, &errOut))
	entries, err := os.ReadDir(elsewhere)
	require.NoError(t, err)
	assert.Empty(t, entries, "no directory is made through the link")
}
