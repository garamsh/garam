package egress_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The gateway's unit is refused io_uring, which opens a socket its address families do not cover.
func TestUnit_TheGatewaysUnitTakesNoIOUringCall(t *testing.T) {
	unit, err := os.ReadFile(filepath.Join("..", "..", "packaging", "garam-egress@.service"))
	require.NoError(t, err)

	assert.Contains(t, string(unit), "\nSystemCallFilter=~io_uring_setup:EPERM io_uring_enter:EPERM io_uring_register:EPERM\n")
}
