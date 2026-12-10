package keyring_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/connectors/keyring"
)

// A session bus that does not answer is no keyring, and nothing falls
// back to a file.
func TestAvailable_WithoutASessionBusIsNoKeyring(t *testing.T) {
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+filepath.Join(t.TempDir(), "no-bus"))

	err := keyring.Keyring{}.Available(t.Context())

	require.ErrorIs(t, err, connectors.ErrNoKeyring)
}
