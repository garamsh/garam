//go:build linux

package wsl_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/wsl"
)

func TestExe_HandsNoVariableOfThePersonsIntoADistribution(t *testing.T) {
	t.Setenv("WSLENV", "PATH/l")

	out, err := wsl.Exe{Path: "/bin/sh"}.Run(t.Context(), nil, "-c", "echo [$WSLENV] $WSL_UTF8")

	require.NoError(t, err)
	assert.Equal(t, "[] 1\n", string(out))
}
