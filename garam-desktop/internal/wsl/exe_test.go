//go:build linux

package wsl_test

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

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

func TestExe_WaitsNoLongerForWhatARunLeftBehind(t *testing.T) {
	was := *wsl.PipeDelay
	*wsl.PipeDelay = 100 * time.Millisecond
	t.Cleanup(func() { *wsl.PipeDelay = was })
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	at := time.Now()

	// The sleep holds the output after the shell was killed.
	_, err := wsl.Exe{Path: "/bin/sh"}.Run(ctx, nil, "-c", "sleep 8 & wait")

	require.Error(t, err)
	assert.Less(t, time.Since(at), 5*time.Second)
}

func TestExe_HandsNoVariableOfThePersonsIntoADistribution(t *testing.T) {
	t.Setenv("WSLENV", "PATH/l")

	out, err := wsl.Exe{Path: "/bin/sh"}.Run(t.Context(), nil, "-c", "echo [$WSLENV] $WSL_UTF8")

	require.NoError(t, err)
	assert.Equal(t, "[] 1\n", string(out))
}
