//go:build unix

package wsl_test

import (
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/wsl"
)

func TestExe_KeepsTheStartOfWhatAStreamSaysOfItsEnd(t *testing.T) {
	var said strings.Builder
	exe := wsl.Exe{Path: "/bin/sh", Said: &said}

	c, err := exe.Stream("-c", "echo why >&2; head -c 20000 /dev/zero >&2")
	require.NoError(t, err)
	_, err = io.ReadAll(c)
	require.NoError(t, err)
	require.NoError(t, c.Close())

	assert.True(t, strings.HasPrefix(said.String(), "why\n"))
	assert.Equal(t, 8<<10, said.Len())
}
